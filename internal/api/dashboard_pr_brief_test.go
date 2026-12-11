// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
	"github.com/myshra777-ai/garuda/internal/store"
	"github.com/myshra777-ai/garuda/internal/testsafety"
)

// TestHandleDashboardPRBrief_TargetsLatestDiffAndLoadsCodeowners verifies that
// when no ?symbol= is passed, /api/v1/dashboard/pr-brief traces the latest
// saved diff check (rather than an unrelated high-centrality symbol) and loads
// CODEOWNERS via workspaceRepoRoot so impacted_owners is non-empty.
func TestHandleDashboardPRBrief_TargetsLatestDiffAndLoadsCodeowners(t *testing.T) {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		dbURL = os.Getenv("GARUDA_DB_URL")
	}
	if dbURL == "" {
		t.Skip("DATABASE_URL not set")
	}
	if err := testsafety.RequireDisposableDatabase(dbURL); err != nil {
		t.Fatal(err)
	}

	pgStore, err := store.NewPostgresStore(dbURL)
	if err != nil {
		t.Fatalf("connect store: %v", err)
	}
	defer pgStore.Close()

	ctx := context.Background()
	suffix := uuid.New().String()[:8]
	email := "prbrief-" + suffix + "@local"
	hash := "$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy"
	user, ws, err := pgStore.SignupUser(ctx, email, hash, "PR Brief User")
	if err != nil {
		t.Fatalf("SignupUser: %v", err)
	}
	tid := ws.TenantID
	wsName := ws.Name
	repoDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repoDir, ".github"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repoDir, ".github", "CODEOWNERS"), []byte("* @platform-team\n"), 0644); err != nil {
		t.Fatal(err)
	}
	repoID := uuid.New()
	diffEntID := uuid.New()
	callerEntID := uuid.New()
	hotEntID := uuid.New()

	t.Cleanup(func() {
		_, _ = pgStore.Pool().Exec(context.Background(), `DELETE FROM check_decisions WHERE workspace_id = $1`, ws.ID)
		_, _ = pgStore.Pool().Exec(context.Background(), `DELETE FROM claims WHERE workspace_id = $1`, ws.ID)
		_, _ = pgStore.Pool().Exec(context.Background(), `DELETE FROM entities WHERE workspace_id = $1`, ws.ID)
		_, _ = pgStore.Pool().Exec(context.Background(), `DELETE FROM repositories WHERE workspace_id = $1`, ws.ID)
		_, _ = pgStore.Pool().Exec(context.Background(), `DELETE FROM workspaces WHERE id = $1`, ws.ID)
		_, _ = pgStore.Pool().Exec(context.Background(), `DELETE FROM users WHERE email = $1`, email)
		_, _ = pgStore.Pool().Exec(context.Background(), `DELETE FROM tenants WHERE id = $1`, tid)
	})

	if _, err := pgStore.Pool().Exec(ctx, `
		INSERT INTO repositories (id, tenant_id, workspace_id, name, url, module_path)
		VALUES ($1, $2, $3, $4, $5, 'example.com/brief')
	`, repoID, tid, ws.ID, "brief-repo-"+repoID.String()[:6], "file://"+repoDir); err != nil {
		t.Fatalf("insert repo: %v", err)
	}

	for _, e := range []struct {
		id   uuid.UUID
		name string
		pkg  string
		file string
	}{
		{diffEntID, "SaveOrder", "internal/store", filepath.Join(repoDir, "internal/store/order.go")},
		{callerEntID, "HandleOrder", "internal/api", filepath.Join(repoDir, "internal/api/order.go")},
		{hotEntID, "HotHelper", "internal/util", filepath.Join(repoDir, "internal/util/hot.go")},
	} {
		if _, err := pgStore.Pool().Exec(ctx, `
			INSERT INTO entities (id, tenant_id, workspace_id, repository_id, canonical_name, name, kind, package, file_path, is_exported)
			VALUES ($1, $2, $3, $4, $5, $6, 'function', $7, $8, true)
		`, e.id, tid, ws.ID, repoID, e.pkg+"."+e.name, e.name, e.pkg, e.file); err != nil {
			t.Fatalf("insert entity %s: %v", e.name, err)
		}
	}

	// caller -> diffEnt (so tracing diffEnt reaches HandleOrder and loads CODEOWNERS)
	if _, err := pgStore.Pool().Exec(ctx, `
		INSERT INTO claims (id, tenant_id, workspace_id, repository_id, from_entity_id, to_entity_id, claim_type, epistemic_class, confidence, resolution_status, resolution_method)
		VALUES ($1, $2, $3, $4, $5, $6, 'CALLS', 'OBSERVATION', 0.95, 'RESOLVED', 'GO_TYPES')
	`, uuid.New(), tid, ws.ID, repoID, callerEntID, diffEntID); err != nil {
		t.Fatalf("insert claim: %v", err)
	}

	// Save a latest diff check touching SaveOrder with BLOCK outcome.
	decisionJSON := `{"target_symbol":"diff:head (1 symbols: SaveOrder)","governance_outcome":"BLOCK","touched_symbols":["internal/store.SaveOrder (order.go:10)"]}`
	if _, err := pgStore.Pool().Exec(ctx, `
		INSERT INTO check_decisions (tenant_id, workspace_id, outcome, diff_mode, coverage, decision)
		VALUES ($1, $2, 'BLOCK', 'head', 'COMPLETE', $3::jsonb)
	`, tid, ws.ID, decisionJSON); err != nil {
		t.Fatalf("insert check_decision: %v", err)
	}

	srv := &Server{store: pgStore}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/dashboard/pr-brief?workspace="+wsName, nil)
	req = req.WithContext(context.WithValue(req.Context(), sessionContextKey, &Session{UserID: user.ID, UserEmail: user.Email, Role: "owner"}))
	rr := httptest.NewRecorder()
	srv.HandleDashboardPRBrief(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
	var resp struct {
		Target string `json:"target"`
		Brief  struct {
			Outcome        string   `json:"outcome"`
			ImpactedOwners []string `json:"impacted_owners"`
		} `json:"brief"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp.Target != "diff:head (1 symbols: SaveOrder)" {
		t.Fatalf("expected target from latest diff check, got %q", resp.Target)
	}
	if resp.Brief.Outcome != "BLOCK" {
		t.Fatalf("expected brief outcome BLOCK from latest check, got %q", resp.Brief.Outcome)
	}
	if len(resp.Brief.ImpactedOwners) == 0 {
		t.Fatalf("expected CODEOWNERS @platform-team in impacted_owners, got empty slice")
	}
}
