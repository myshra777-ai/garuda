// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package policy

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/myshra777-ai/garuda/internal/store"
	"github.com/myshra777-ai/garuda/internal/testsafety"
)

func TestWave2LayerViolation_TypeOnlyAndTestIsolation(t *testing.T) {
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
	defer pool.Close()

	ctx := context.Background()
	tenantID := uuid.New()
	wsID := uuid.New()
	// Outer directory contains both "tests" and "api" to verify parent-dir isolation.
	repoRoot := "/tmp/tests/api-outer-checkout/app-repo"

	if _, err := pool.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, $2)`, tenantID, "w2pol-"+tenantID.String()[:8]); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO workspaces (id, tenant_id, name, root_path, description) VALUES ($1, $2, $3, $4, 'w2 policy test')`, wsID, tenantID, "ws-"+wsID.String()[:8], repoRoot); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM claims WHERE tenant_id = $1`, tenantID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM entities WHERE tenant_id = $1`, tenantID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM workspaces WHERE tenant_id = $1`, tenantID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM tenants WHERE id = $1`, tenantID)
	})

	apiTypeEnt := uuid.New()
	dbTypesEnt := uuid.New()
	testAPIEnt := uuid.New()
	internalStoreEnt := uuid.New()
	domainOuterEnt := uuid.New()

	entities := []struct {
		id   uuid.UUID
		name string
		pkg  string
		file string
	}{
		{apiTypeEnt, "src.api.typed", "src.api.typed", repoRoot + "/src/api/typed.ts"},
		{dbTypesEnt, "src.db.types", "src.db.types", repoRoot + "/src/db/types.ts"},
		{testAPIEnt, "tests.test_api", "tests.test_api", repoRoot + "/tests/test_api.py"},
		{internalStoreEnt, "internal.store", "internal.store", repoRoot + "/internal/store.py"},
		{domainOuterEnt, "src.domain.svc", "src.domain.svc", repoRoot + "/src/domain/svc.py"},
	}
	for _, ent := range entities {
		if _, err := pool.Exec(ctx, `
			INSERT INTO entities (id, tenant_id, workspace_id, name, kind, package, file_path, line, is_exported, language)
			VALUES ($1, $2, $3, $4, 'module', $5, $6, 1, true, 'typescript')
		`, ent.id, tenantID, wsID, ent.name, ent.pkg, ent.file); err != nil {
			t.Fatal(err)
		}
	}

	// 1. Type-only import: src/api/typed -> src/db/types (is_type_only = true)
	if _, err := pool.Exec(ctx, `
		INSERT INTO claims (id, tenant_id, workspace_id, from_entity_id, to_entity_id, claim_type, confidence, resolution_status, resolution_method, is_type_only, file_path, line_start)
		VALUES ($1, $2, $3, $4, $5, 'IMPORTS', 1.0, 'RESOLVED', 'TS_TYPE_ONLY', true, $6, 1)
	`, uuid.New(), tenantID, wsID, apiTypeEnt, dbTypesEnt, repoRoot+"/src/api/typed.ts"); err != nil {
		t.Fatal(err)
	}
	// 2. Test-suite import: tests/test_api.py -> internal.store (must NOT trigger runtime api->store block)
	if _, err := pool.Exec(ctx, `
		INSERT INTO claims (id, tenant_id, workspace_id, from_entity_id, to_entity_id, claim_type, confidence, resolution_status, resolution_method, is_type_only, file_path, line_start)
		VALUES ($1, $2, $3, $4, $5, 'IMPORTS', 1.0, 'RESOLVED', 'PYTHON_IMPORT', false, $6, 1)
	`, uuid.New(), tenantID, wsID, testAPIEnt, internalStoreEnt, repoRoot+"/tests/test_api.py"); err != nil {
		t.Fatal(err)
	}
	// 3. Domain import under outer "/api-outer-checkout/" dir: must NOT match from_layer: "api".
	if _, err := pool.Exec(ctx, `
		INSERT INTO claims (id, tenant_id, workspace_id, from_entity_id, to_entity_id, claim_type, confidence, resolution_status, resolution_method, is_type_only, file_path, line_start)
		VALUES ($1, $2, $3, $4, $5, 'IMPORTS', 1.0, 'RESOLVED', 'PYTHON_IMPORT', false, $6, 1)
	`, uuid.New(), tenantID, wsID, domainOuterEnt, internalStoreEnt, repoRoot+"/src/domain/svc.py"); err != nil {
		t.Fatal(err)
	}

	ev := NewEvaluator(pool)
	pType := &Policy{ID: "ts-type", When: []Predicate{{Type: "layer_violation", Params: map[string]any{"from_layer": "(src/)?api", "to_layer": "(src/)?db"}}}}
	matched, _, err := ev.evalLayerViolationWithOpts(ctx, pType, &pType.When[0], tenantID, wsID, "", false)
	if err != nil || matched {
		t.Fatalf("expected runtime layer_violation NOT to match type-only import, got matched=%v err=%v", matched, err)
	}

	// Opt-in include_type_only: true should still surface the type dependency.
	pTypeOpt := &Policy{ID: "ts-type-opt", When: []Predicate{{Type: "layer_violation", Params: map[string]any{"from_layer": "(src/)?api", "to_layer": "(src/)?db", "include_type_only": "true"}}}}
	matchedOpt, _, err := ev.evalLayerViolationWithOpts(ctx, pTypeOpt, &pTypeOpt.When[0], tenantID, wsID, "", false)
	if err != nil || !matchedOpt {
		t.Fatalf("expected include_type_only=true to match type-only import, got matched=%v err=%v", matchedOpt, err)
	}

	pTest := &Policy{ID: "py-test", When: []Predicate{{Type: "layer_violation", Params: map[string]any{"from_layer": "api", "to_layer": "internal\\.store"}}}}
	matchedTest, _, err := ev.evalLayerViolationWithOpts(ctx, pTest, &pTest.When[0], tenantID, wsID, "", false)
	if err != nil || matchedTest {
		t.Fatalf("expected tests/test_api.py and outer /api-outer-checkout/ domain file NOT to match from_layer=api, got matched=%v err=%v", matchedTest, err)
	}
}
