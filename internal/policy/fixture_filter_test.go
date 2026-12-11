// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package policy

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/myshra777-ai/garuda/internal/store"
	"github.com/myshra777-ai/garuda/internal/testsafety"
)

func TestCommonDirPrefix(t *testing.T) {
	cases := []struct {
		a, b, want string
	}{
		{"/tmp/my-fixture-dir/repo/src/a.mjs", "/tmp/my-fixture-dir/repo/src/b.mjs", "/tmp/my-fixture-dir/repo/src"},
		{"/tmp/my-fixture-dir/repo/api/a.go", "/tmp/my-fixture-dir/repo/db/b.go", "/tmp/my-fixture-dir/repo"},
		{"/tmp/single/src/a.go", "/tmp/single/src/a.go", "/tmp/single/src"},
		{"/a/x.go", "/b/y.go", ""},
	}
	for _, tc := range cases {
		if got := commonDirPrefix(tc.a, tc.b); got != tc.want {
			t.Errorf("commonDirPrefix(%q, %q) = %q, want %q", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestNonFixtureWhere_RelativeToRepoRoot(t *testing.T) {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("DATABASE_URL not set")
	}
	if err := testsafety.RequireDisposableDatabase(dbURL); err != nil {
		t.Fatal(err)
	}
	if err := store.Migrate(dbURL, "../../migrations"); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := pgxpool.New(context.Background(), dbURL)
	if err != nil {
		t.Fatalf("pgxpool: %v", err)
	}
	t.Cleanup(pool.Close)

	ctx := context.Background()
	tenantID := uuid.New()
	wsID := uuid.New()
	repoRoot := "/tmp/parent-fixture-garuda-benchmark/app-repo"

	if _, err := pool.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, $2)`, tenantID, "relfix-"+tenantID.String()[:8]); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO workspaces (id, tenant_id, name, root_path, description) VALUES ($1, $2, $3, $4, 'relfix test')`, wsID, tenantID, "ws-"+wsID.String()[:8], repoRoot); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM policy_evaluations WHERE tenant_id = $1`, tenantID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM policies WHERE tenant_id = $1`, tenantID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM claims WHERE tenant_id = $1`, tenantID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM entities WHERE tenant_id = $1`, tenantID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM workspaces WHERE tenant_id = $1`, tenantID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM tenants WHERE id = $1`, tenantID)
	})

	// Insert production entities whose parent checkout path contains BOTH "fixture" and "garuda-benchmark",
	// plus genuine repository-relative fixture entities and a non-fixture production helper named fixture_loader.go.
	apiEnt := uuid.New()
	dbEnt := uuid.New()
	loaderEnt := uuid.New()
	repoFixEnt := uuid.New()
	repoTestdataEnt := uuid.New()
	dotFixtureEnt := uuid.New()

	inserts := []struct {
		id   uuid.UUID
		name string
		pkg  string
		file string
	}{
		{apiEnt, "BlockedHandler", "blocked", repoRoot + "/blocked/entry.mjs"},
		{dbEnt, "SecretStore", "internal", repoRoot + "/internal/store.mjs"},
		{loaderEnt, "LoadSeed", "billing", repoRoot + "/billing/fixture_loader.mjs"},
		{repoFixEnt, "SampleMock", "fixtures", repoRoot + "/fixtures/sample.mjs"},
		{repoTestdataEnt, "DataCase", "testdata", repoRoot + "/testdata/case.mjs"},
		{dotFixtureEnt, "SpecData", "orders", repoRoot + "/orders/order.fixture.mjs"},
	}
	for _, ins := range inserts {
		if _, err := pool.Exec(ctx, `
			INSERT INTO entities (id, tenant_id, workspace_id, name, kind, package, file_path, line, is_exported, language)
			VALUES ($1, $2, $3, $4, 'function', $5, $6, 1, true, 'javascript')
		`, ins.id, tenantID, wsID, ins.name, ins.pkg, ins.file); err != nil {
			t.Fatal(err)
		}
	}
	// Production layer violation inside parent-fixture-garuda-benchmark checkout MUST be caught.
	if _, err := pool.Exec(ctx, `
		INSERT INTO claims (id, tenant_id, workspace_id, from_entity_id, to_entity_id, claim_type, confidence, resolution_status, file_path, line_start)
		VALUES ($1, $2, $3, $4, $5, 'IMPORTS', 1.0, 'RESOLVED', $6, 1)
	`, uuid.New(), tenantID, wsID, apiEnt, dbEnt, repoRoot+"/blocked/entry.mjs"); err != nil {
		t.Fatal(err)
	}
	// Genuine repo fixture violation MUST be ignored unless IncludeFixtures is true.
	if _, err := pool.Exec(ctx, `
		INSERT INTO claims (id, tenant_id, workspace_id, from_entity_id, to_entity_id, claim_type, confidence, resolution_status, file_path, line_start)
		VALUES ($1, $2, $3, $4, $5, 'IMPORTS', 1.0, 'RESOLVED', $6, 1)
	`, uuid.New(), tenantID, wsID, repoFixEnt, dbEnt, repoRoot+"/fixtures/sample.mjs"); err != nil {
		t.Fatal(err)
	}

	ev := NewEvaluator(pool)

	// 1. Production layer violation inside a *fixture*/*garuda-benchmark* outer path must BLOCK.
	blockPol := &Policy{
		ID:       "js-boundary-relfix",
		Title:    "JS Boundary",
		Language: "javascript",
		When: []Predicate{{
			Type:   "layer_violation",
			Params: map[string]any{"from_layer": "^blocked$", "to_layer": "^internal$"},
		}},
		Then: Outcome{Decision: DecisionBlock, Reason: "blocked imported internal"},
	}
	resBlock, err := ev.Evaluate(ctx, blockPol, tenantID, wsID, "workspace", "ws", "tester")
	if err != nil {
		t.Fatalf("evaluate blockPol: %v", err)
	}
	if resBlock.Decision != DecisionBlock || resBlock.ScopedEntityCount != 1 {
		t.Fatalf("expected BLOCK with ScopedEntityCount=1 inside parent *fixture* dir, got %s (scoped=%d, reason=%s)",
			resBlock.Decision, resBlock.ScopedEntityCount, resBlock.Reason)
	}

	// 2. Production file billing/fixture_loader.mjs must remain in scope (ALLOW, not 0-entity INCONCLUSIVE).
	loaderPol := &Policy{
		ID:       "loader-scope-check",
		Title:    "Loader Scope",
		Language: "javascript",
		Scope:    Scope{Package: "billing"},
		When: []Predicate{{
			Type:   "entity_exists",
			Params: map[string]any{"kind": "function", "name_pattern": "^MissingFn$"},
		}},
		Then: Outcome{Decision: DecisionBlock, Reason: "missing"},
	}
	resLoader, err := ev.Evaluate(ctx, loaderPol, tenantID, wsID, "workspace", "ws", "tester")
	if err != nil {
		t.Fatalf("evaluate loaderPol: %v", err)
	}
	if resLoader.Decision != DecisionAllow || resLoader.ScopedEntityCount != 1 {
		t.Fatalf("expected billing/fixture_loader.mjs to stay in scope (ALLOW, scoped=1), got %s (scoped=%d)", resLoader.Decision, resLoader.ScopedEntityCount)
	}

	// 3. Genuine repository fixtures/testdata/*.fixture.* must still be excluded (0-entity INCONCLUSIVE & fixture violation ignored).
	for _, pkg := range []string{"fixtures", "testdata", "orders"} {
		fixPol := &Policy{
			ID:       "exclude-" + pkg,
			Title:    "Exclude " + pkg,
			Language: "javascript",
			Scope:    Scope{Package: pkg},
			When: []Predicate{{
				Type:   "entity_exists",
				Params: map[string]any{"kind": "function"},
			}},
			Then: Outcome{Decision: DecisionBlock, Reason: "should skip fixtures"},
		}
		resFix, err := ev.Evaluate(ctx, fixPol, tenantID, wsID, "workspace", "ws", "tester")
		if err != nil {
			t.Fatalf("evaluate %s: %v", pkg, err)
		}
		if resFix.Decision != DecisionInconclusive || resFix.ScopedEntityCount != 0 {
			t.Fatalf("expected repo-relative %s fixture to be excluded (INCONCLUSIVE, scoped=0), got %s (scoped=%d)", pkg, resFix.Decision, resFix.ScopedEntityCount)
		}
	}

	// 4. Verify nonFixtureWhere skips parent path even without workspaces.root_path (falls back to commonDirPrefix/repo url).
	if _, err := pool.Exec(ctx, `UPDATE workspaces SET root_path = '.' WHERE id = $1`, wsID); err != nil {
		t.Fatal(err)
	}
	resFallback, err := ev.Evaluate(ctx, blockPol, tenantID, wsID, "workspace", "ws", "tester")
	if err != nil {
		t.Fatalf("evaluate fallback: %v", err)
	}
	if resFallback.Decision != DecisionBlock || resFallback.ScopedEntityCount != 1 {
		t.Fatalf("expected BLOCK via commonDirPrefix fallback even with root_path='.', got %s (scoped=%d)", resFallback.Decision, resFallback.ScopedEntityCount)
	}
	_ = filepath.Separator
}
