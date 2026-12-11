// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/myshra777-ai/garuda/internal/tenant"
	"github.com/myshra777-ai/garuda/internal/testsafety"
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
	if err := testsafety.RequireDisposableDatabase(dbURL); err != nil {
		t.Fatal(err)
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

func TestProductionScope_BenchAndFixtureParentPath(t *testing.T) {
	ctx := context.Background()
	st := getTestPostgresStore(t)

	tenantID := uuid.New()
	wsBenchID := uuid.New()
	wsBenchmarkID := uuid.New()
	cleanup := func() {
		_, _ = st.Pool().Exec(context.Background(), `DELETE FROM claims WHERE tenant_id = $1`, tenantID)
		_, _ = st.Pool().Exec(context.Background(), `DELETE FROM entities WHERE tenant_id = $1`, tenantID)
		_, _ = st.Pool().Exec(context.Background(), `DELETE FROM workspaces WHERE tenant_id = $1`, tenantID)
		_, _ = st.Pool().Exec(context.Background(), `DELETE FROM tenants WHERE id = $1`, tenantID)
	}
	cleanup()
	t.Cleanup(cleanup)

	if _, err := st.Pool().Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, $2)`, tenantID, "ga54-"+tenantID.String()[:8]); err != nil {
		t.Fatal(err)
	}

	// Case 1: Checkout path literally inside .../garuda-bench/synth-app with root_path recorded
	benchRoot := "/tmp/parent/garuda-bench/synth-app"
	if _, err := st.Pool().Exec(ctx, `INSERT INTO workspaces (id, tenant_id, name, root_path) VALUES ($1, $2, $3, $4)`, wsBenchID, tenantID, "ws-ga54-bench", benchRoot); err != nil {
		t.Fatal(err)
	}
	callerID, hubID, mockID, fixID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	for _, e := range []struct {
		id   uuid.UUID
		name string
		fp   string
	}{
		{callerID, "HandleRefund", benchRoot + "/internal/api/refund.go"},
		{hubID, "RecordRefund", benchRoot + "/internal/billing/ledger.go"},
		{mockID, "BenchMock", benchRoot + "/garuda-bench/mock.go"},
		{fixID, "FixtureStub", benchRoot + "/fixtures/sample.go"},
	} {
		if _, err := st.Pool().Exec(ctx, `
			INSERT INTO entities (id, tenant_id, workspace_id, name, kind, package, file_path, line, is_exported, language)
			VALUES ($1, $2, $3, $4, 'function', 'pkg', $5, 1, true, 'go')
		`, e.id, tenantID, wsBenchID, e.name, e.fp); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.Pool().Exec(ctx, `
		INSERT INTO claims (id, tenant_id, workspace_id, from_entity_id, to_entity_id, claim_type, confidence, resolution_status, file_path, line_start)
		VALUES ($1, $2, $3, $4, $5, 'CALLS', 1.0, 'RESOLVED', $6, 1)
	`, uuid.New(), tenantID, wsBenchID, callerID, hubID, benchRoot+"/internal/api/refund.go"); err != nil {
		t.Fatal(err)
	}

	counts, err := st.GetWorkspaceCounts(ctx, wsBenchID)
	if err != nil {
		t.Fatalf("GetWorkspaceCounts(wsBench): %v", err)
	}
	if counts.Entities != 2 {
		t.Fatalf("GetWorkspaceCounts(wsBench) = %d, want 2 (exclude internal garuda-bench & fixtures, keep prod)", counts.Entities)
	}
	hubs, err := st.GetTopArchitecturalHubs(ctx, wsBenchID, 10)
	if err != nil {
		t.Fatalf("GetTopArchitecturalHubs(wsBench): %v", err)
	}
	if len(hubs) != 1 || hubs[0].Name != "RecordRefund" {
		t.Fatalf("GetTopArchitecturalHubs(wsBench) = %+v, want [RecordRefund]", hubs)
	}

	// Case 2: Outer checkout path contains garuda-benchmark WITHOUT root_path set ('.') -> still preserved
	if _, err := st.Pool().Exec(ctx, `INSERT INTO workspaces (id, tenant_id, name, root_path) VALUES ($1, $2, $3, '.')`, wsBenchmarkID, tenantID, "ws-ga54-benchmark"); err != nil {
		t.Fatal(err)
	}
	prodID := uuid.New()
	if _, err := st.Pool().Exec(ctx, `
		INSERT INTO entities (id, tenant_id, workspace_id, name, kind, package, file_path, line, is_exported, language)
		VALUES ($1, $2, $3, 'BenchmarkProdFn', 'function', 'billing', '/home/user/garuda-benchmark/app/billing/fn.go', 1, true, 'go')
	`, prodID, tenantID, wsBenchmarkID); err != nil {
		t.Fatal(err)
	}
	bmCounts, err := st.GetWorkspaceCounts(ctx, wsBenchmarkID)
	if err != nil || bmCounts.Entities != 1 {
		t.Fatalf("GetWorkspaceCounts(garuda-benchmark parent) = (%+v, %v), want Entities=1", bmCounts, err)
	}
}
