// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/myshra777-ai/garuda/internal/tenant"
)

// TestWorkspaceActivity_ListsIndexIngestAndCheck proves the Evidence &
// Ledger feed is not empty for a workspace that has been indexed, has a
// document ingested and has a saved change check. Before, the feed read
// only runtime traces, so a freshly added repository showed nothing.
func TestWorkspaceActivity_ListsIndexIngestAndCheck(t *testing.T) {
	pgStore := getTestPostgresStore(t)
	ctx := context.Background()
	tenantID := tenant.CanonicalID
	wsID := uuid.New()
	repoName := "activity-test-" + wsID.String()[:8]

	t.Cleanup(func() {
		c := context.Background()
		_, _ = pgStore.Pool().Exec(c, `DELETE FROM check_decisions WHERE workspace_id = $1`, wsID)
		_, _ = pgStore.Pool().Exec(c, `DELETE FROM workspace_documents WHERE workspace_id = $1`, wsID)
		_, _ = pgStore.Pool().Exec(c, `DELETE FROM repositories WHERE name = $1`, repoName)
	})

	if _, err := pgStore.Pool().Exec(ctx, `
		INSERT INTO repositories (tenant_id, workspace_id, name, module_path, current_commit, last_analyzed_at)
		VALUES ($1, $2, $3, 'example.com/activity', 'abcdef1234567890', NOW() - INTERVAL '1 hour')`,
		tenantID, wsID, repoName); err != nil {
		t.Skipf("repositories insert not supported by this schema: %v", err)
	}
	if _, err := pgStore.Pool().Exec(ctx, `
		INSERT INTO workspace_documents (id, tenant_id, workspace_id, title, doc_type, path, content)
		VALUES ($1, $2, $3, 'AGENTS.md', 'AGENT_RULES', 'AGENTS.md', 'x')`,
		uuid.New(), tenantID, wsID); err != nil {
		t.Fatalf("insert document: %v", err)
	}
	if _, err := pgStore.Pool().Exec(ctx, `
		INSERT INTO check_decisions (tenant_id, workspace_id, outcome, coverage, decision)
		VALUES ($1, $2, 'ALLOW', 'full', '{}'::jsonb)`, tenantID, wsID); err != nil {
		t.Fatalf("insert check: %v", err)
	}

	items := workspaceActivity(ctx, pgStore, wsID)
	if len(items) != 3 {
		t.Fatalf("want 3 activity items, got %d: %+v", len(items), items)
	}
	kinds := map[string]string{}
	for _, it := range items {
		kinds[it.Kind] = it.Summary
		if it.Timestamp == "" {
			t.Errorf("item %q has no timestamp", it.Summary)
		}
	}
	if s := kinds["Static analysis"]; !strings.Contains(s, "abcdef123456") {
		t.Errorf("index item should name the short commit, got %q", s)
	}
	if s := kinds["Document"]; !strings.Contains(s, "AGENTS.md") {
		t.Errorf("document item should name the file, got %q", s)
	}
	if s := kinds["Change check"]; !strings.Contains(s, "ALLOW") {
		t.Errorf("check item should carry the outcome, got %q", s)
	}
	// Newest first: the index run is an hour older than the other two.
	if items[len(items)-1].Kind != "Static analysis" {
		t.Errorf("want oldest (index run) last, got order %v", []string{items[0].Kind, items[1].Kind, items[2].Kind})
	}

	if got := workspaceActivity(ctx, pgStore, uuid.Nil); got != nil {
		t.Errorf("nil workspace should return nothing, got %d items", len(got))
	}
}
