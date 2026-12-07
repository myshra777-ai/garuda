// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/myshra777-ai/garuda/internal/tenant"
)

func testDBURLOrSkip(t *testing.T) string {
	t.Helper()
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		dbURL = os.Getenv("GARUDA_DB_URL")
	}
	if dbURL == "" {
		t.Skip("DATABASE_URL not set")
	}
	return dbURL
}

// TestGetWorkspaceByName_HandlesDashboardNullColumns verifies that a workspace
// inserted without root_path / is_go_work (as created by the Web Dashboard)
// does not fail GetWorkspaceByName with a NULL scan error.
func TestGetWorkspaceByName_HandlesDashboardNullColumns(t *testing.T) {
	st, err := NewPostgresStore(testDBURLOrSkip(t))
	if err != nil {
		t.Fatalf("connect store: %v", err)
	}
	defer st.Close()

	ctx := context.Background()
	tid := uuid.New()
	wsID := uuid.New()
	wsName := "dash-null-ws-" + wsID.String()[:8]

	t.Cleanup(func() {
		_, _ = st.Pool().Exec(context.Background(), `DELETE FROM workspaces WHERE id = $1`, wsID)
		_, _ = st.Pool().Exec(context.Background(), `DELETE FROM tenants WHERE id = $1`, tid)
	})

	if _, err := st.Pool().Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, $2)`, tid, "t-"+tid.String()[:8]); err != nil {
		t.Fatalf("insert tenant: %v", err)
	}
	if _, err := st.Pool().Exec(ctx, `
		INSERT INTO workspaces (id, tenant_id, name, root_path, description)
		VALUES ($1, $2, $3, NULL, NULL)
	`, wsID, tid, wsName); err != nil {
		t.Fatalf("insert workspace with NULL cols: %v", err)
	}

	got, err := st.GetWorkspaceByName(ctx, tid.String(), wsName)
	if err != nil {
		t.Fatalf("GetWorkspaceByName failed on NULL columns: %v", err)
	}
	if got.ID != wsID || got.RootPath != "." || got.IsGoWork != false {
		t.Fatalf("unexpected workspace: %+v", got)
	}
}

// TestResolveTenantForWorkspace verifies automatic tenant resolution when
// GARUDA_TENANT_ID is unset while strictly preserving explicit GARUDA_TENANT_ID.
func TestResolveTenantForWorkspace(t *testing.T) {
	st, err := NewPostgresStore(testDBURLOrSkip(t))
	if err != nil {
		t.Fatalf("connect store: %v", err)
	}
	defer st.Close()

	ctx := context.Background()
	userTenantA := uuid.New()
	userTenantB := uuid.New()
	uniqueWs := "cli-resolve-unique-" + userTenantA.String()[:8]
	ambigWs := "cli-resolve-ambig-" + userTenantA.String()[:8]

	t.Cleanup(func() {
		_, _ = st.Pool().Exec(context.Background(), `DELETE FROM workspaces WHERE name IN ($1, $2)`, uniqueWs, ambigWs)
		_, _ = st.Pool().Exec(context.Background(), `DELETE FROM tenants WHERE id IN ($1, $2)`, userTenantA, userTenantB)
	})

	for _, tid := range []uuid.UUID{userTenantA, userTenantB} {
		if _, err := st.Pool().Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, $2)`, tid, "t-"+tid.String()[:8]); err != nil {
			t.Fatalf("insert tenant: %v", err)
		}
	}
	if _, err := st.Pool().Exec(ctx, `INSERT INTO workspaces (id, tenant_id, name) VALUES ($1, $2, $3)`, uuid.New(), userTenantA, uniqueWs); err != nil {
		t.Fatalf("insert unique ws: %v", err)
	}
	if _, err := st.Pool().Exec(ctx, `INSERT INTO workspaces (id, tenant_id, name) VALUES ($1, $2, $3)`, uuid.New(), userTenantA, ambigWs); err != nil {
		t.Fatalf("insert ambig ws A: %v", err)
	}
	if _, err := st.Pool().Exec(ctx, `INSERT INTO workspaces (id, tenant_id, name) VALUES ($1, $2, $3)`, uuid.New(), userTenantB, ambigWs); err != nil {
		t.Fatalf("insert ambig ws B: %v", err)
	}

	// 1. Unset GARUDA_TENANT_ID + uniquely named dashboard workspace -> resolves to userTenantA.
	if got := ResolveTenantForWorkspace(ctx, st.Pool(), tenant.CanonicalID, false, uniqueWs); got != userTenantA {
		t.Fatalf("want %s for unique dashboard workspace, got %s", userTenantA, got)
	}
	// 2. Explicit GARUDA_TENANT_ID always wins even if workspace belongs to userTenantA.
	if got := ResolveTenantForWorkspace(ctx, st.Pool(), tenant.CanonicalID, true, uniqueWs); got != tenant.CanonicalID {
		t.Fatalf("explicit GARUDA_TENANT_ID must not be overridden: got %s", got)
	}
	// 3. Ambiguous workspace name across 2 non-default tenants -> stays safely on CanonicalID.
	if got := ResolveTenantForWorkspace(ctx, st.Pool(), tenant.CanonicalID, false, ambigWs); got != tenant.CanonicalID {
		t.Fatalf("ambiguous workspace name must stay on CanonicalID, got %s", got)
	}
}
