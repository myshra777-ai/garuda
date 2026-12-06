// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"sort"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/myshra777-ai/garuda/internal/knowledge"
)

// Saving one AGENTS.md must not erase another AGENTS.md's rules
// (openmeter: api/spec/AGENTS.md erased the root file's four rules), and
// re-saving a document under another spelling of its path replaces it.
func TestSaveClaimsReplacesOnlyTheSameDocument(t *testing.T) {
	s := getTestPostgresStore(t)
	ctx := context.Background()
	tenant := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	if _, err := s.pool.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, 'test') ON CONFLICT (id) DO NOTHING`, tenant); err != nil {
		t.Fatal(err)
	}
	cs := NewClaimStore(s.pool)

	run := func(t *testing.T, docs [][2]string, want []string) {
		ws := "claimpaths-" + uuid.NewString()[:8]
		wsID := uuid.New()
		if _, err := s.pool.Exec(ctx, `INSERT INTO workspaces (id, tenant_id, name) VALUES ($1, $2, $3)`, wsID, tenant, ws); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_, _ = s.pool.Exec(ctx, `DELETE FROM document_claims WHERE workspace_id = $1`, wsID)
			_, _ = s.pool.Exec(ctx, `DELETE FROM workspaces WHERE id = $1`, wsID)
		})
		for _, d := range docs {
			c := knowledge.ClaimIR{ID: uuid.New(), Workspace: ws, TenantID: tenant, DocumentPath: d[0],
				DocumentTitle: d[0], DocumentType: "ADR", LineStart: 1, LineEnd: 1, RawStatement: "x",
				Subject: knowledge.SubjectAnyCode, Modality: knowledge.ModalityMustNot,
				Predicate: knowledge.PredicateCalls, Object: d[1], Provenance: knowledge.ProvenanceExtracted,
				Confidence: 0.9, Status: knowledge.StatusUnverified}
			if err := cs.SaveClaims(ctx, []knowledge.ClaimIR{c}); err != nil {
				t.Fatal(err)
			}
		}
		rows, err := s.pool.Query(ctx, `SELECT object FROM document_claims WHERE workspace_id = $1`, wsID)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var got []string
		for rows.Next() {
			var o string
			_ = rows.Scan(&o)
			got = append(got, o)
		}
		sort.Strings(got)
		sort.Strings(want)
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Fatalf("claims = %v, want %v", got, want)
		}
	}

	t.Run("repository-relative documents with one name", func(t *testing.T) {
		run(t, [][2]string{
			{"AGENTS.md", "panic"},
			{"api/spec/AGENTS.md", "Common.SortQuery"},
			{"clients/AGENTS.md", "watch"},
			{"server/AGENTS.md", "session.commit"},
			{"CLAUDE.md", "os.Exit"},
		}, []string{"Common.SortQuery", "os.Exit", "panic", "session.commit", "watch"})
	})
	t.Run("absolute documents with one name", func(t *testing.T) {
		run(t, [][2]string{
			{"/repos/openmeter/AGENTS.md", "panic"},
			{"/repos/openmeter/api/spec/AGENTS.md", "Common.SortQuery"},
		}, []string{"Common.SortQuery", "panic"})
	})
	t.Run("a document with no rules left clears its old ones", func(t *testing.T) {
		ws := "claimpaths-" + uuid.NewString()[:8]
		wsID := uuid.New()
		if _, err := s.pool.Exec(ctx, `INSERT INTO workspaces (id, tenant_id, name) VALUES ($1, $2, $3)`, wsID, tenant, ws); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_, _ = s.pool.Exec(ctx, `DELETE FROM document_claims WHERE workspace_id = $1`, wsID)
			_, _ = s.pool.Exec(ctx, `DELETE FROM workspaces WHERE id = $1`, wsID)
		})
		for _, doc := range []string{"/home/me/dlt/docs/state.md", "AGENTS.md"} {
			c := knowledge.ClaimIR{ID: uuid.New(), Workspace: ws, TenantID: tenant, DocumentPath: doc,
				DocumentTitle: doc, DocumentType: "ADR", LineStart: 1, LineEnd: 1, RawStatement: "x",
				Subject: knowledge.SubjectAnyCode, Modality: knowledge.ModalityMustNot,
				Predicate: knowledge.PredicateCalls, Object: "x" + doc, Provenance: knowledge.ProvenanceExtracted,
				Confidence: 0.9, Status: knowledge.StatusUnverified}
			if err := cs.SaveClaims(ctx, []knowledge.ClaimIR{c}); err != nil {
				t.Fatal(err)
			}
		}
		if err := cs.ClearDocument(ctx, tenant, ws, "docs/state.md"); err != nil {
			t.Fatal(err)
		}
		var n int
		_ = s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM document_claims WHERE workspace_id = $1`, wsID).Scan(&n)
		if n != 1 {
			t.Fatalf("claims left = %d, want 1 (AGENTS.md)", n)
		}
	})
	t.Run("a document saved again under its relative path replaces itself", func(t *testing.T) {
		run(t, [][2]string{
			{"/home/me/polar/server/AGENTS.md", "session.commit"},
			{"server/AGENTS.md", "session.flush"},
		}, []string{"session.flush"})
	})
}
