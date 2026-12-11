// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/myshra777-ai/garuda/internal/analyzer"
	"github.com/myshra777-ai/garuda/internal/knowledge"
	"github.com/myshra777-ai/garuda/internal/testsafety"
)

func TestWave3_DocKnowledgeDirectivesAndResolvedInspect(t *testing.T) {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("DATABASE_URL not set; integration database required")
	}
	if err := testsafety.RequireDisposableDatabase(dbURL); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	st, err := NewPostgresStore(dbURL)
	if err != nil {
		t.Fatalf("connect to integration database: %v", err)
	}
	t.Cleanup(st.Close)

	tenantID := uuid.New()
	wsName := "wave3-store-test-" + uuid.NewString()[:8]
	_, err = st.Pool().Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, $2)`, tenantID, "tenant-"+wsName)
	if err != nil {
		t.Fatalf("insert tenant: %v", err)
	}
	t.Cleanup(func() {
		_, _ = st.Pool().Exec(context.Background(), `DELETE FROM tenants WHERE id = $1`, tenantID)
	})

	wsID, err := st.RegisterWorkspace(ctx, tenantID, wsName, "/tmp/"+wsName, false)
	if err != nil {
		t.Fatalf("RegisterWorkspace: %v", err)
	}
	repoID := uuid.New()
	_, err = st.Pool().Exec(ctx, `INSERT INTO repositories (id, workspace_id, url, default_branch) VALUES ($1, $2, $3, 'main')`,
		repoID, wsID, "https://example.com/pdf2zh.git")
	if err != nil {
		t.Fatalf("insert repository: %v", err)
	}

	// 1. Non-normative doc knowledge stays separate from normative document_claims.
	cs := NewClaimStore(st.Pool())
	err = cs.SaveDocumentKnowledge(ctx, tenantID, wsName, "docs/api/context.md", []knowledge.DocKnowledgeItem{
		{
			DocumentPath:   "docs/api/context.md",
			DocumentTitle:  "Context",
			DocFormat:      "markdown",
			SectionHeading: "ctx.cookies.set(name, value)",
			FactKind:       "section",
			Subject:        "ctx.cookies.set",
			Summary:        "Signs cookies via Keygrip with .sig suffix and res.statusCode.",
			CodeRefs:       []string{"Keygrip", "res.statusCode", ".sig"},
			LineStart:      10,
			LineEnd:        18,
			Normative:      false,
			RepoRevision:   "rev-abc",
			ContentSHA256:  "deadbeef",
		},
	})
	if err != nil {
		t.Fatalf("SaveDocumentKnowledge: %v", err)
	}
	hits, err := cs.SearchDocumentKnowledge(ctx, tenantID, wsID, "Keygrip", "", 10)
	if err != nil || len(hits) != 1 || hits[0].Normative {
		t.Fatalf("expected 1 non-normative hit, got err=%v hits=%+v", err, hits)
	}
	var claimCnt int
	_ = st.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM document_claims WHERE workspace_id = $1`, wsID).Scan(&claimCnt)
	if claimCnt != 0 {
		t.Fatalf("structural knowledge leaked into document_claims: %d", claimCnt)
	}

	// 2. InspectEntityDetails resolves qualified/suffix symbol names and encloses file IMPORTS.
	res := &analyzer.Result{
		Entities: []analyzer.Entity{
			{ID: "mod-high", Name: "pdf2zh.high_level", Kind: analyzer.EntityKind("module"), Package: "pdf2zh", File: "pdf2zh/high_level.py", LineStart: 1, Exported: true, Language: "python"},
			{ID: "fn-trans", Name: "translate", Kind: analyzer.KindFunction, Package: "pdf2zh.high_level", File: "pdf2zh/high_level.py", LineStart: 42, Exported: true, Language: "python"},
			{ID: "mod-fitz", Name: "fitz", Kind: analyzer.KindExternal, Package: "fitz"},
			{ID: "fn-stream", Name: "translate_stream", Kind: analyzer.KindFunction, Package: "pdf2zh.high_level", File: "pdf2zh/high_level.py", LineStart: 100, Exported: true, Language: "python"},
		},
		Relationships: []analyzer.Relationship{
			{From: "mod-high", To: "mod-fitz", Type: string(analyzer.RelImports)},
			{From: "fn-trans", To: "fn-stream", Type: string(analyzer.RelCalls)},
		},
	}
	if err := st.SaveSemanticGraph(ctx, tenantID, wsID, repoID, uuid.New(), res, "deadbeef"); err != nil {
		t.Fatalf("SaveSemanticGraph: %v", err)
	}

	insp, err := st.InspectEntityDetails(ctx, tenantID, wsID, "translate")
	if err != nil {
		t.Fatalf("InspectEntityDetails('translate') failed: %v", err)
	}
	joinedOut := strings.Join(insp.OutgoingClaims, "\n")
	if !strings.Contains(joinedOut, "translate_stream") || !strings.Contains(joinedOut, "fitz") {
		t.Fatalf("expected human-readable target names translate_stream & enclosing module fitz import, got:\n%s", joinedOut)
	}
	for _, s := range insp.OutgoingClaims {
		if strings.Contains(s, "00000000-") {
			t.Fatalf("unexpected raw UUID in OutgoingClaims: %s", s)
		}
	}

	inspMod, err := st.InspectEntityDetails(ctx, tenantID, wsID, "high_level")
	if err != nil || inspMod.Name != "pdf2zh.high_level" {
		t.Fatalf("expected suffix module match 'high_level' -> 'pdf2zh.high_level', got err=%v insp=%+v", err, inspMod)
	}
}
