// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package talon

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
	"github.com/myshra777-ai/garuda/internal/analyzer"
	"github.com/myshra777-ai/garuda/internal/store"
	"github.com/myshra777-ai/garuda/internal/testsafety"
)

func TestTalonCache_DiskPersistenceAndStampInvalidation(t *testing.T) {
	dbURL := os.Getenv("GARUDA_TEST_DATABASE_URL")
	if dbURL == "" {
		dbURL = os.Getenv("DATABASE_URL")
	}
	if dbURL == "" {
		t.Skip("skipping DB-backed Talon cache test: neither GARUDA_TEST_DATABASE_URL nor DATABASE_URL is set")
	}
	if err := testsafety.RequireDisposableDatabase(dbURL); err != nil {
		t.Fatal(err)
	}

	st, err := store.NewPostgresStore(dbURL)
	if err != nil {
		t.Fatalf("connect postgres: %v", err)
	}
	t.Cleanup(func() { st.Close() })

	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	ClearTalonCache()

	ctx := context.Background()
	tenantID := uuid.New()
	wsName := "ws-talon-cache-" + uuid.NewString()[:8]
	if _, err := st.Pool().Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, $2)`, tenantID, "tenant-"+wsName); err != nil {
		t.Fatalf("insert tenant: %v", err)
	}
	t.Cleanup(func() {
		_, _ = st.Pool().Exec(context.Background(), `DELETE FROM tenants WHERE id = $1`, tenantID)
	})

	wsID, err := st.RegisterWorkspace(ctx, tenantID, wsName, "/tmp/"+wsName, false)
	if err != nil {
		t.Fatalf("register workspace: %v", err)
	}
	repoID := uuid.New()
	if _, err := st.Pool().Exec(ctx,
		`INSERT INTO repositories (id, workspace_id, url, default_branch, language) VALUES ($1, $2, $3, 'main', 'go')`,
		repoID, wsID, "file:///tmp/"+wsName,
	); err != nil {
		t.Fatalf("insert repo: %v", err)
	}

	policyDir := filepath.Join(t.TempDir(), "policies")
	if err := os.MkdirAll(policyDir, 0755); err != nil {
		t.Fatalf("mkdir policies: %v", err)
	}
	writePolicy := func(filename, id, title string) {
		content := "id: " + id + "\ntitle: \"" + title + "\"\nwhen:\n  - type: layer_violation\n    from: internal/api\n    to: database/sql\nthen:\n  decision: BLOCK\n  reason: \"No direct SQL in API\"\n"
		if err := os.WriteFile(filepath.Join(policyDir, filename), []byte(content), 0644); err != nil {
			t.Fatalf("write policy %s: %v", filename, err)
		}
	}
	writePolicy("p1.yaml", "w4-rule-one", "Rule One Initial")

	res := &analyzer.Result{
		Entities: []analyzer.Entity{
			{ID: "e1", Name: "Handler", Kind: analyzer.KindFunction, Package: "api", PackagePath: "example.com/api", ModulePath: "example.com", File: "internal/api/h.go", Exported: true, Language: "go"},
			{ID: "e2", Name: "StoreFn", Kind: analyzer.KindFunction, Package: "store", PackagePath: "example.com/store", ModulePath: "example.com", File: "internal/store/s.go", Exported: true, Language: "go"},
		},
		Relationships: []analyzer.Relationship{
			{From: "e1", To: "e2", Type: "CALLS", EpistemicClass: "OBSERVATION", Confidence: 1.0, ResolutionStatus: "RESOLVED", ResolutionMethod: "GO_TYPES", Evidence: analyzer.Evidence{File: "internal/api/h.go", Line: 5}},
		},
	}
	if err := st.SaveSemanticGraph(ctx, tenantID, wsID, repoID, uuid.New(), res, "c1"); err != nil {
		t.Fatalf("SaveSemanticGraph: %v", err)
	}

	// 1. Cold CompileContract & BuildImpactIndexCached populate disk gob cache.
	c1, err := CompileContract(ctx, st.Pool(), tenantID, wsID, wsName, policyDir)
	if err != nil {
		t.Fatalf("CompileContract cold: %v", err)
	}
	if c1.EntityCount != 2 || len(c1.Policies) != 1 || c1.Policies[0].Title != "Rule One Initial" {
		t.Fatalf("unexpected cold contract: entities=%d policies=%+v", c1.EntityCount, c1.Policies)
	}
	idx1, err := BuildImpactIndexCached(ctx, st, tenantID, wsID)
	if err != nil {
		t.Fatalf("BuildImpactIndexCached cold: %v", err)
	}

	// 2. Clear in-memory cache ONLY so disk gob cache is exercised across processes.
	ClearTalonCache()
	c2, err := CompileContract(ctx, st.Pool(), tenantID, wsID, wsName, policyDir)
	if err != nil {
		t.Fatalf("CompileContract warm disk: %v", err)
	}
	if c2.EntityCount != c1.EntityCount || len(c2.Policies) != len(c1.Policies) || c2.Policies[0].Title != "Rule One Initial" {
		t.Fatalf("disk-cached contract mismatch: %+v vs %+v", c2, c1)
	}
	idx2, err := BuildImpactIndexCached(ctx, st, tenantID, wsID)
	if err != nil {
		t.Fatalf("BuildImpactIndexCached warm disk: %v", err)
	}
	if len(idx2.Snapshot().Consumers) != len(idx1.Snapshot().Consumers) {
		t.Fatalf("disk-cached impact index consumer count mismatch")
	}

	// 3. Modify YAML policy + add an entity: stamp must invalidate cache automatically.
	writePolicy("p1.yaml", "w4-rule-one", "Rule One Updated")
	res.Entities = append(res.Entities, analyzer.Entity{
		ID: "e3", Name: "AddedFn", Kind: analyzer.KindFunction, Package: "store", PackagePath: "example.com/store", ModulePath: "example.com", File: "internal/store/s2.go", Exported: true, Language: "go",
	})
	if err := st.SaveSemanticGraph(ctx, tenantID, wsID, repoID, uuid.New(), res, "c2"); err != nil {
		t.Fatalf("SaveSemanticGraph second: %v", err)
	}

	c3, err := CompileContract(ctx, st.Pool(), tenantID, wsID, wsName, policyDir)
	if err != nil {
		t.Fatalf("CompileContract invalidated: %v", err)
	}
	if c3.EntityCount != 3 || len(c3.Policies) != 1 || c3.Policies[0].Title != "Rule One Updated" {
		t.Fatalf("expected invalidated contract (3 entities, updated title), got entities=%d policies=%+v", c3.EntityCount, c3.Policies)
	}
}

func TestRunGuardCache_SecurityIsolationCorruptionAndInvalidation(t *testing.T) {
	dbURL := os.Getenv("GARUDA_TEST_DATABASE_URL")
	if dbURL == "" {
		dbURL = os.Getenv("DATABASE_URL")
	}
	if dbURL == "" {
		t.Skip("skipping DB-backed Guard cache test: neither GARUDA_TEST_DATABASE_URL nor DATABASE_URL is set")
	}
	if err := testsafety.RequireDisposableDatabase(dbURL); err != nil {
		t.Fatal(err)
	}
	st, err := store.NewPostgresStore(dbURL)
	if err != nil {
		t.Fatalf("connect postgres: %v", err)
	}
	t.Cleanup(func() { st.Close() })

	cacheRoot := t.TempDir()
	t.Setenv("GARUDA_CACHE_DIR", cacheRoot)
	ClearTalonCache()

	ctx := context.Background()
	tenant1 := uuid.New()
	tenant2 := uuid.New()
	for _, tid := range []uuid.UUID{tenant1, tenant2} {
		if _, err := st.Pool().Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, $2)`, tid, "t-guard-"+tid.String()[:8]); err != nil {
			t.Fatalf("insert tenant: %v", err)
		}
	}
	t.Cleanup(func() {
		_, _ = st.Pool().Exec(context.Background(), `DELETE FROM tenants WHERE id IN ($1, $2)`, tenant1, tenant2)
	})

	repoDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(repoDir, "go.mod"), []byte("module example.com/gcache\n\ngo 1.22\n"), 0644)
	_ = os.MkdirAll(filepath.Join(repoDir, "internal/api"), 0755)
	_ = os.WriteFile(filepath.Join(repoDir, "internal/api/h.go"), []byte("package api\nfunc Handle() {}\n"), 0644)
	polDir := filepath.Join(repoDir, "policies")
	_ = os.MkdirAll(polDir, 0755)
	writePol := func(dec, reason string) {
		body := "id: gcache-api-rule\ntitle: \"API rule\"\nwhen:\n  - type: layer_violation\n    params:\n      from_layer: \"internal/api\"\n      to_layer: \"database/sql\"\nthen:\n  decision: " + dec + "\n  reason: \"" + reason + "\"\n"
		_ = os.WriteFile(filepath.Join(polDir, "arch.yaml"), []byte(body), 0644)
	}
	writePol("BLOCK", "initial")
	for _, args := range [][]string{
		{"init", "-q"}, {"add", "."},
		{"-c", "user.email=fixture@example.com", "-c", "user.name=Fixture", "commit", "-qm", "fixture"},
	} {
		if out, err := exec.Command("git", append([]string{"-C", repoDir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v (%s)", args, err, out)
		}
	}

	wsName1 := "ws-gcache-1-" + uuid.NewString()[:8]
	wsID1, err := st.RegisterWorkspace(ctx, tenant1, wsName1, repoDir, false)
	if err != nil {
		t.Fatalf("register ws1: %v", err)
	}
	repository, err := st.AddRepository(ctx, wsID1, "local", "file://"+repoDir, "main", "go", "example.com/gcache")
	if err != nil {
		t.Fatal(err)
	}
	checkout, err := ResolveCheckout(ctx, repoDir)
	if err != nil {
		t.Fatal(err)
	}
	digest, err := CheckoutSourceDigest(ctx, checkout.Root)
	if err != nil {
		t.Fatal(err)
	}
	ws, err := analyzer.DiscoverWorkspace(checkout.Root)
	if err != nil {
		t.Fatal(err)
	}
	res, err := analyzer.AnalyzeWorkspace(ctx, ws)
	if err != nil {
		t.Fatal(err)
	}
	_, revision, _, err := st.SaveAnalysisDecision(ctx, tenant1.String(), res)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.BeginTalonGraphRefresh(ctx, tenant1, wsID1, repository.ID, checkout); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveSemanticGraph(ctx, tenant1, wsID1, repository.ID, revision, res, res.BuildContext.CommitSHA); err != nil {
		t.Fatalf("save semantic graph: %v", err)
	}
	if err := st.PublishTalonGraph(ctx, tenant1, wsID1, repository.ID, revision, digest); err != nil {
		t.Fatal(err)
	}

	opts := GuardOptions{
		RepoDir:       repoDir,
		WorkspaceName: wsName1,
		PolicyDir:     polDir,
		ExplicitFiles: []string{"internal/api/h.go"},
		NetNewOnly:    true,
		SaveLedger:    false,
	}

	// 1. Cold run + disk cache warm hit
	v1, err := RunGuard(ctx, st, tenant1, wsID1, opts)
	if err != nil {
		t.Fatalf("RunGuard cold: %v", err)
	}
	if !v1.AgentShouldProceed || v1.EvidenceCoverage.Verdict != CoverageComplete || len(v1.TouchedSymbols) == 0 {
		t.Fatalf("eligible checkout was not authorized: %+v", v1)
	}
	ClearTalonCache()
	v2, err := RunGuard(ctx, st, tenant1, wsID1, opts)
	if err != nil {
		t.Fatalf("RunGuard warm disk: %v", err)
	}
	if v1.Outcome != v2.Outcome || v2.WorkspaceID != wsID1.String() {
		t.Fatalf("warm cache verdict mismatch: v1=%+v v2=%+v", v1.Outcome, v2.Outcome)
	}

	// 2. Different tenant MUST NOT receive tenant1's cached verdict (miss cleanly)
	wsName2 := "ws-gcache-2-" + uuid.NewString()[:8]
	wsID2, err := st.RegisterWorkspace(ctx, tenant2, wsName2, repoDir, false)
	if err != nil {
		t.Fatalf("register ws2: %v", err)
	}
	opts2 := opts
	opts2.WorkspaceName = wsName2
	vTenant2, err := RunGuard(ctx, st, tenant2, wsID2, opts2)
	if err != nil {
		t.Fatalf("RunGuard tenant2: %v", err)
	}
	if vTenant2.AgentShouldProceed || vTenant2.EvidenceCoverage.Verdict != CoverageInconclusive || len(vTenant2.TouchedSymbols) != 0 ||
		vTenant2.TenantID != tenant2.String() || vTenant2.WorkspaceID != wsID2.String() {
		t.Fatalf("cross-tenant cache leak detected! got tenant=%s ws=%s", vTenant2.TenantID, vTenant2.WorkspaceID)
	}

	mismatchedTenant, err := RunGuard(ctx, st, tenant2, wsID1, opts)
	if err != nil || mismatchedTenant.AgentShouldProceed || mismatchedTenant.EvidenceCoverage.Verdict != CoverageInconclusive ||
		len(mismatchedTenant.TouchedSymbols) != 0 {
		t.Fatalf("wrong tenant was credited with repository evidence: %+v, %v", mismatchedTenant, err)
	}
	t.Setenv("GARUDA_DISABLE_CACHE", "1")
	bypassCache, err := RunGuard(ctx, st, tenant1, wsID1, opts)
	if err != nil || bypassCache.Outcome != v1.Outcome || bypassCache.AgentShouldProceed != v1.AgentShouldProceed ||
		bypassCache.EvidenceCoverage.Verdict != v1.EvidenceCoverage.Verdict || bypassCache.GraphRevisionID != v1.GraphRevisionID {
		t.Fatalf("cached and uncached decisions differ: %+v, %v", bypassCache, err)
	}
	t.Setenv("GARUDA_DISABLE_CACHE", "0")

	// A cached authorization cannot credit rows that no longer belong to the publication.
	if _, err := st.Pool().Exec(ctx, `UPDATE entities SET analysis_id=NULL WHERE workspace_id=$1 AND name='Handle'`, wsID1); err != nil {
		t.Fatal(err)
	}
	mixed, err := RunGuard(ctx, st, tenant1, wsID1, opts)
	if err != nil || mixed.AgentShouldProceed || mixed.EvidenceCoverage.Verdict != CoverageInconclusive ||
		len(mixed.TouchedSymbols) != 0 {
		t.Fatalf("mixed graph publication was credited: %+v, %v", mixed, err)
	}
	if _, err := st.Pool().Exec(ctx, `UPDATE entities SET analysis_id=$2 WHERE workspace_id=$1 AND name='Handle'`, wsID1, revision); err != nil {
		t.Fatal(err)
	}

	// 3. Corrupted gob file on disk MUST self-heal cleanly (never fail or serve stale bytes)
	talonCacheDir := filepath.Join(cacheRoot, "talon_v1")
	entries, _ := os.ReadDir(talonCacheDir)
	corrupted := 0
	for _, ent := range entries {
		if filepath.Ext(ent.Name()) == ".gob" {
			_ = os.WriteFile(filepath.Join(talonCacheDir, ent.Name()), []byte("CORRUPTED_BYTES"), 0644)
			corrupted++
		}
	}
	if corrupted == 0 {
		t.Fatalf("expected talon cache gob files in %s", talonCacheDir)
	}
	ClearTalonCache()
	vCorruptRecover, err := RunGuard(ctx, st, tenant1, wsID1, opts)
	if err != nil || vCorruptRecover == nil || vCorruptRecover.Outcome != v1.Outcome {
		t.Fatalf("failed corrupt cache recovery: err=%v verdict=%+v", err, vCorruptRecover)
	}

	// 4. Editing file or policy invalidates GuardVerdict cache immediately
	_ = os.WriteFile(filepath.Join(repoDir, "internal/api/h.go"), []byte("package api\nfunc Handle() { _ = 1 }\n"), 0644)
	writePol("REVIEW", "updated")
	vAfterEdit, err := RunGuard(ctx, st, tenant1, wsID1, opts)
	if err != nil || vAfterEdit == nil || vAfterEdit.AgentShouldProceed ||
		vAfterEdit.EvidenceCoverage.Verdict != CoverageInconclusive || len(vAfterEdit.TouchedSymbols) != 0 {
		t.Fatalf("stale source was credited with cached evidence: %+v, %v", vAfterEdit, err)
	}
	if err := st.BeginTalonGraphRefresh(ctx, tenant1, wsID1, repository.ID, checkout); err != nil {
		t.Fatal(err)
	}
	unpublished, err := RunGuard(ctx, st, tenant1, wsID1, opts)
	if err != nil || unpublished.AgentShouldProceed || unpublished.Outcome != "BLOCK" ||
		unpublished.EvidenceCoverage.Verdict != CoverageInconclusive || len(unpublished.TouchedSymbols) != 0 {
		t.Fatalf("unpublished graph was credited: %+v, %v", unpublished, err)
	}
}
