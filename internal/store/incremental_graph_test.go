// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"fmt"
	"sort"
	"testing"

	"github.com/google/uuid"
	"github.com/myshra777-ai/garuda/internal/analyzer"
)

func TestSaveIncrementalSemanticGraph_EquivalenceAndPreservation(t *testing.T) {
	st := getTestPostgresStore(t)
	ctx := context.Background()

	tenantID := uuid.New()
	_, err := st.Pool().Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, $2)`, tenantID, "tenant-incr-"+uuid.NewString()[:8])
	if err != nil {
		t.Fatalf("insert tenant: %v", err)
	}
	t.Cleanup(func() {
		_, _ = st.Pool().Exec(context.Background(), `DELETE FROM tenants WHERE id = $1`, tenantID)
	})

	wsIncr, err := st.RegisterWorkspace(ctx, tenantID, "ws-incr-"+uuid.NewString()[:8], "/tmp/repo-incr", false)
	if err != nil {
		t.Fatalf("register incremental workspace: %v", err)
	}
	wsFull, err := st.RegisterWorkspace(ctx, tenantID, "ws-full-"+uuid.NewString()[:8], "/tmp/repo-full", false)
	if err != nil {
		t.Fatalf("register full workspace: %v", err)
	}

	repoIncr := uuid.New()
	repoFull := uuid.New()
	for _, r := range []struct {
		id, ws uuid.UUID
		url    string
	}{
		{repoIncr, wsIncr, "file:///tmp/repo-incr"},
		{repoFull, wsFull, "file:///tmp/repo-full"},
	} {
		if _, err := st.Pool().Exec(ctx,
			`INSERT INTO repositories (id, workspace_id, url, default_branch, language) VALUES ($1, $2, $3, 'main', 'go')`,
			r.id, r.ws, r.url,
		); err != nil {
			t.Fatalf("insert repo: %v", err)
		}
	}

	// Build initial state: a.go calls b.TargetFunc; b.go defines TargetFunc + RemovedFunc;
	// old.go defines LegacyFunc; c.go is untouched and defines UntouchedFn -> UntouchedHelper.
	mkEntity := func(id, name, pkg, file string) analyzer.Entity {
		return analyzer.Entity{
			ID:          id,
			Name:        name,
			Kind:        analyzer.KindFunction,
			Package:     pkg,
			PackagePath: "example.com/app/" + pkg,
			ModulePath:  "example.com/app",
			File:        file,
			Line:        1,
			LineStart:   1,
			LineEnd:     5,
			Exported:    true,
			Language:    "go",
		}
	}
	mkRel := func(from, to, typ, file string) analyzer.Relationship {
		return analyzer.Relationship{
			From:             from,
			To:               to,
			Type:             typ,
			EpistemicClass:   "OBSERVATION",
			Confidence:       1.0,
			ResolutionStatus: "RESOLVED",
			ResolutionMethod: "GO_TYPES",
			Evidence:         analyzer.Evidence{File: file, Line: 3, LineStart: 3, LineEnd: 3},
		}
	}

	initialResult := &analyzer.Result{
		Entities: []analyzer.Entity{
			mkEntity("e-a", "CallerA", "pkga", "pkga/a.go"),
			mkEntity("e-target", "TargetFunc", "pkgb", "pkgb/b.go"),
			mkEntity("e-removed", "RemovedFunc", "pkgb", "pkgb/b.go"),
			mkEntity("e-old", "LegacyFunc", "pkgold", "pkgold/old.go"),
			mkEntity("e-c1", "UntouchedFn", "pkgc", "pkgc/c.go"),
			mkEntity("e-c2", "UntouchedHelper", "pkgc", "pkgc/c.go"),
		},
		Relationships: []analyzer.Relationship{
			mkRel("e-a", "e-target", "CALLS", "pkga/a.go"),
			mkRel("e-old", "e-target", "CALLS", "pkgold/old.go"),
			mkRel("e-c1", "e-c2", "CALLS", "pkgc/c.go"),
		},
	}

	rev1 := uuid.New()
	if err := st.SaveSemanticGraph(ctx, tenantID, wsIncr, repoIncr, rev1, initialResult, "commit-1"); err != nil {
		t.Fatalf("SaveSemanticGraph initial: %v", err)
	}

	// Verify FindDependentFiles locates pkga/a.go and pkgold/old.go as dependents of pkgb/b.go.
	deps, err := st.FindDependentFiles(ctx, wsIncr, repoIncr, "", []string{"pkgb/b.go"})
	if err != nil {
		t.Fatalf("FindDependentFiles: %v", err)
	}
	sort.Strings(deps)
	if fmt.Sprintf("%v", deps) != "[pkga/a.go pkgold/old.go]" {
		t.Fatalf("expected dependents [pkga/a.go pkgold/old.go], got %v", deps)
	}

	// Updated graph state:
	// - pkgb/b.go modified: keeps TargetFunc, deletes RemovedFunc, adds AddedFunc
	// - pkgold/old.go deleted
	// - pkgd/d.go added: NewFileFn calling TargetFunc
	// - pkga/a.go and pkgc/c.go NOT in invalidatedFiles (testing incoming claim + untouched preservation!)
	updatedResult := &analyzer.Result{
		Entities: []analyzer.Entity{
			mkEntity("e-a", "CallerA", "pkga", "pkga/a.go"),
			mkEntity("e-target", "TargetFunc", "pkgb", "pkgb/b.go"),
			mkEntity("e-added", "AddedFunc", "pkgb", "pkgb/b.go"),
			mkEntity("e-d", "NewFileFn", "pkgd", "pkgd/d.go"),
			mkEntity("e-c1", "UntouchedFn", "pkgc", "pkgc/c.go"),
			mkEntity("e-c2", "UntouchedHelper", "pkgc", "pkgc/c.go"),
		},
		Relationships: []analyzer.Relationship{
			mkRel("e-a", "e-target", "CALLS", "pkga/a.go"),
			mkRel("e-d", "e-target", "CALLS", "pkgd/d.go"),
			mkRel("e-c1", "e-c2", "CALLS", "pkgc/c.go"),
		},
	}

	// Record UntouchedFn's original analysis_id to prove it was NOT rewritten.
	var untouchedRevBefore uuid.UUID
	if err := st.Pool().QueryRow(ctx,
		`SELECT analysis_id FROM entities WHERE workspace_id = $1 AND repository_id = $2 AND name = 'UntouchedFn'`,
		wsIncr, repoIncr,
	).Scan(&untouchedRevBefore); err != nil {
		t.Fatalf("scan untouched before: %v", err)
	}

	rev2 := uuid.New()
	stats, err := st.SaveIncrementalSemanticGraph(
		ctx, tenantID, wsIncr, repoIncr, rev2, "",
		updatedResult, "commit-2",
		[]string{"pkgb/b.go", "pkgd/d.go"},
		[]string{"pkgold/old.go"},
	)
	if err != nil {
		t.Fatalf("SaveIncrementalSemanticGraph: %v", err)
	}
	if stats.EntitiesUpserted != 3 || stats.EntitiesDeleted != 2 {
		t.Fatalf("expected 3 upserted (TargetFunc, AddedFunc, NewFileFn) and 2 deleted (RemovedFunc, LegacyFunc), got %+v", stats)
	}

	// UntouchedFn must still hold rev1 (never touched or deleted).
	var untouchedRevAfter uuid.UUID
	if err := st.Pool().QueryRow(ctx,
		`SELECT analysis_id FROM entities WHERE workspace_id = $1 AND repository_id = $2 AND name = 'UntouchedFn'`,
		wsIncr, repoIncr,
	).Scan(&untouchedRevAfter); err != nil {
		t.Fatalf("scan untouched after: %v", err)
	}
	if untouchedRevAfter != untouchedRevBefore {
		t.Fatalf("untouched entity was unnecessarily rewritten: before=%s after=%s", untouchedRevBefore, untouchedRevAfter)
	}

	// Clean full index in isolated workspace wsFull.
	if err := st.SaveSemanticGraph(ctx, tenantID, wsFull, repoFull, uuid.New(), updatedResult, "commit-2"); err != nil {
		t.Fatalf("SaveSemanticGraph full control: %v", err)
	}

	snapshot := func(wsID, rID uuid.UUID) ([]string, []string) {
		eRows, qErr := st.Pool().Query(ctx,
			`SELECT name || '|' || kind || '|' || package FROM entities WHERE workspace_id = $1 AND repository_id = $2 AND kind <> 'external' ORDER BY 1`,
			wsID, rID,
		)
		if qErr != nil {
			t.Fatalf("query entities snapshot: %v", qErr)
		}
		var ents []string
		for eRows.Next() {
			var s string
			_ = eRows.Scan(&s)
			ents = append(ents, s)
		}
		eRows.Close()

		cRows, qErr := st.Pool().Query(ctx, `
			SELECT se.name || '->' || te.name || ':' || c.claim_type
			  FROM claims c
			  JOIN entities se ON se.id = c.from_entity_id
			  JOIN entities te ON te.id = c.to_entity_id
			 WHERE c.workspace_id = $1 AND c.repository_id = $2
			 ORDER BY 1
		`, wsID, rID)
		if qErr != nil {
			t.Fatalf("query claims snapshot: %v", qErr)
		}
		var cls []string
		for cRows.Next() {
			var s string
			_ = cRows.Scan(&s)
			cls = append(cls, s)
		}
		cRows.Close()
		return ents, cls
	}

	incrEnts, incrClaims := snapshot(wsIncr, repoIncr)
	fullEnts, fullClaims := snapshot(wsFull, repoFull)
	if fmt.Sprintf("%v", incrEnts) != fmt.Sprintf("%v", fullEnts) {
		t.Fatalf("incremental vs full entities differ:\nincr=%v\nfull=%v", incrEnts, fullEnts)
	}
	if fmt.Sprintf("%v", incrClaims) != fmt.Sprintf("%v", fullClaims) {
		t.Fatalf("incremental vs full claims differ:\nincr=%v\nfull=%v", incrClaims, fullClaims)
	}
}
