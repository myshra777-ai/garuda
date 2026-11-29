// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/myshra777-ai/garuda/internal/analyzer"
)

// Re-indexing a repository replaces its graph: a function deleted from the
// code, and the call that went with it, leave the graph, and indexing the
// same code twice gives the same counts.
func TestPruneStaleGraphReplacesTheRepositoryGraph(t *testing.T) {
	ctx := context.Background()
	st := getTestPostgresStore(t)
	tenantID := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	ws, err := st.CreateWorkspace(ctx, tenantID.String(), "prune-test-"+uuid.NewString()[:8], "PruneStaleGraph test")
	if err != nil {
		t.Fatalf("create workspace: %v", err)
	}
	t.Cleanup(func() {
		_, _ = st.Pool().Exec(ctx, `DELETE FROM claims WHERE workspace_id = $1`, ws.ID)
		_, _ = st.Pool().Exec(ctx, `DELETE FROM entities WHERE workspace_id = $1`, ws.ID)
		_, _ = st.Pool().Exec(ctx, `DELETE FROM repositories WHERE workspace_id = $1`, ws.ID)
		_, _ = st.Pool().Exec(ctx, `DELETE FROM workspaces WHERE id = $1`, ws.ID)
	})
	repo, err := st.AddRepository(ctx, ws.ID, "local", "file:///prune-test", "main", "go", "example.com/p")
	if err != nil {
		t.Fatalf("add repository: %v", err)
	}

	fn := func(name string, line int) analyzer.Entity {
		return analyzer.Entity{ID: "example.com/p." + name, Kind: "function", Name: name, Package: "example.com/p", File: "p.go", Line: line, LineStart: line, LineEnd: line + 2, Language: "go"}
	}
	call := func(from, to string) analyzer.Relationship {
		return analyzer.Relationship{From: "example.com/p." + from, To: "example.com/p." + to, Type: "CALLS", Confidence: 1, ResolutionStatus: "RESOLVED", ResolutionMethod: "GO_TYPES"}
	}
	save := func(res *analyzer.Result) {
		t.Helper()
		analysisID := uuid.New()
		if err := st.SaveSemanticGraph(ctx, tenantID, ws.ID, repo.ID, analysisID, res, "c1"); err != nil {
			t.Fatalf("save: %v", err)
		}
		if _, _, err := st.PruneStaleGraph(ctx, ws.ID, repo.ID, analysisID); err != nil {
			t.Fatalf("prune: %v", err)
		}
	}
	count := func() (entities, claims int) {
		t.Helper()
		_ = st.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM entities WHERE workspace_id = $1 AND kind <> 'external'`, ws.ID).Scan(&entities)
		_ = st.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM claims WHERE workspace_id = $1`, ws.ID).Scan(&claims)
		return
	}

	full := &analyzer.Result{
		Entities:      []analyzer.Entity{fn("A", 1), fn("B", 5), fn("C", 9)},
		Relationships: []analyzer.Relationship{call("A", "B"), call("B", "C")},
	}
	save(full)
	e1, c1 := count()
	save(full)
	if e2, c2 := count(); e2 != e1 || c2 != c1 {
		t.Fatalf("indexing the same code twice changed the graph: %d/%d then %d/%d", e1, c1, e2, c2)
	}

	// C is deleted from the code, and with it the call B -> C.
	smaller := &analyzer.Result{
		Entities:      []analyzer.Entity{fn("A", 1), fn("B", 5)},
		Relationships: []analyzer.Relationship{call("A", "B")},
	}
	save(smaller)
	if e, c := count(); e != 2 || c != 1 {
		t.Fatalf("after deleting C: %d entities, %d edges; want 2 and 1", e, c)
	}
}
