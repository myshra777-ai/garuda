// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package policy_test

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/myshra777-ai/garuda/internal/policy"
	"github.com/myshra777-ai/garuda/internal/store"
	"github.com/myshra777-ai/garuda/internal/testsafety"
)

func openLifecyclePoolWithMaxConns(t *testing.T, maxConns int32) *pgxpool.Pool {
	t.Helper()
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
	cfg, err := pgxpool.ParseConfig(dbURL)
	if err != nil {
		t.Fatalf("parse pgxpool config: %v", err)
	}
	if maxConns > 0 {
		cfg.MaxConns = maxConns
	}
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatalf("pgxpool: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func openLifecyclePool(t *testing.T) *pgxpool.Pool {
	return openLifecyclePoolWithMaxConns(t, 0)
}

func TestAGY2_PolicyLifecycleMatrix(t *testing.T) {
	pool := openLifecyclePool(t)
	ctx := context.Background()

	tenantA := uuid.New()
	tenantB := uuid.New()
	wsA := uuid.New()
	wsB := uuid.New()
	sharedName := "shared-ws-" + uuid.NewString()[:8]

	for _, pair := range []struct {
		tid, wid uuid.UUID
	}{{tenantA, wsA}, {tenantB, wsB}} {
		if _, err := pool.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, $2)`, pair.tid, "agy2-t-"+pair.tid.String()[:8]); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `INSERT INTO workspaces (id, tenant_id, name, description) VALUES ($1, $2, $3, 'agy2 lifecycle')`, pair.wid, pair.tid, sharedName); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM policy_evaluations WHERE tenant_id IN ($1, $2)`, tenantA, tenantB)
		_, _ = pool.Exec(context.Background(), `DELETE FROM policies WHERE tenant_id IN ($1, $2)`, tenantA, tenantB)
		_, _ = pool.Exec(context.Background(), `DELETE FROM entities WHERE tenant_id IN ($1, $2)`, tenantA, tenantB)
		_, _ = pool.Exec(context.Background(), `DELETE FROM workspaces WHERE tenant_id IN ($1, $2)`, tenantA, tenantB)
		_, _ = pool.Exec(context.Background(), `DELETE FROM merkle_roots WHERE tenant_id IN ($1, $2)`, tenantA, tenantB)
		_, _ = pool.Exec(context.Background(), `DELETE FROM tenants WHERE id IN ($1, $2)`, tenantA, tenantB)
	})

	// 1. Empty workspace / absent scope must NOT produce misleading ALLOW -> INCONCLUSIVE.
	absentDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(absentDir, "scoped.yaml"), []byte(`id: scoped-check
title: Scoped Package Rule
language: go
scope:
  package: internal/nonexistent
when:
  - type: entity_exists
    params:
      kind: function
then:
  decision: BLOCK
  reason: blocked
`), 0o600)

	eng := policy.NewEngine(pool)
	absentRes, err := eng.Run(ctx, tenantA, wsA, absentDir, "workspace", sharedName, "tester", policy.RunOptions{DryRun: true})
	if err != nil {
		t.Fatalf("absent scope run: %v", err)
	}
	if absentRes.FinalDecision != policy.DecisionInconclusive {
		t.Fatalf("absent scope returned misleading %s, want INCONCLUSIVE", absentRes.FinalDecision)
	}
	if len(absentRes.Evaluations) != 1 || absentRes.Evaluations[0].Decision != policy.DecisionInconclusive {
		t.Fatalf("expected single INCONCLUSIVE evaluation, got %+v", absentRes.Evaluations)
	}

	// Seed one Go entity in wsA (and none in wsB) to verify cross-tenant & same-name workspace isolation.
	if _, err := pool.Exec(ctx, `
		INSERT INTO entities (id, tenant_id, workspace_id, name, kind, package, file_path, line, is_exported, language)
		VALUES ($1, $2, $3, 'RunBilling', 'function', 'internal/billing', 'internal/billing/pay.go', 10, true, 'go')
	`, uuid.New(), tenantA, wsA); err != nil {
		t.Fatal(err)
	}

	// 2. Intentional tenant-wide policy on tenantA does not leak to tenantB.
	if _, err := pool.Exec(ctx, `
		INSERT INTO policies (id, tenant_id, workspace_id, workspace_local, statement, scope_domain, scope_system, actor, status, metadata)
		VALUES ($1, $2, NULL, FALSE, 'POLICY:warn-missing-runtime', 'architecture', 'runtime', 'system', 'active', '{"title":"Exported functions should have runtime evidence","version":"v1"}'::jsonb)
	`, uuid.New(), tenantA); err != nil {
		t.Fatal(err)
	}
	_, activeA, _, err := policy.LoadActivePolicies(ctx, pool, tenantA, wsA, "")
	if err != nil || len(activeA) != 1 || activeA[0] != "warn-missing-runtime" {
		t.Fatalf("expected intentional tenant-wide policy on tenantA, got activeA=%v err=%v", activeA, err)
	}
	_, activeB, _, err := policy.LoadActivePolicies(ctx, pool, tenantB, wsB, "")
	if err != nil || len(activeB) != 0 {
		t.Fatalf("tenantA tenant-wide policy leaked to tenantB: activeB=%v err=%v", activeB, err)
	}

	// 3. Create, update, retire, verify removed/empty dir, reactivate with explicit --reactivate, and reload across fresh engine.
	polDir := t.TempDir()
	emptyDir := t.TempDir()
	polPath := filepath.Join(polDir, "billing.yaml")
	writePol := func(decision string) {
		body := "id: billing-gate\ntitle: Billing Gate\nlanguage: go\nscope:\n  package: internal/billing\nwhen:\n  - type: entity_exists\n    params:\n      kind: function\nthen:\n  decision: " + decision + "\n  reason: billing rule\n"
		if err := os.WriteFile(polPath, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	writePol("BLOCK")
	created, err := eng.Run(ctx, tenantA, wsA, polDir, "workspace", sharedName, "tester", policy.RunOptions{})
	if err != nil || created.FinalDecision != policy.DecisionBlock {
		t.Fatalf("create BLOCK failed: %v %+v", err, created)
	}

	// Update to WARN and verify persisted reload across fresh Engine + DB pool.
	writePol("WARN")
	updated, err := eng.Run(ctx, tenantA, wsA, polDir, "workspace", sharedName, "tester", policy.RunOptions{})
	if err != nil || updated.FinalDecision != policy.DecisionWarn {
		t.Fatalf("update WARN failed: %v %+v", err, updated)
	}

	freshPool := openLifecyclePool(t)
	freshEng := policy.NewEngine(freshPool)
	reloaded, err := freshEng.Run(ctx, tenantA, wsA, "", "workspace", sharedName, "tester", policy.RunOptions{DryRun: true})
	if err != nil || reloaded.FinalDecision != policy.DecisionWarn {
		t.Fatalf("restart reload expected WARN, got err=%v res=%+v", err, reloaded)
	}

	// Retire via empty directory reconcile (workspace-local billing-gate retires, tenant-wide stays active).
	retired, err := freshEng.Run(ctx, tenantA, wsA, emptyDir, "workspace", sharedName, "tester", policy.RunOptions{Reconcile: true})
	if err != nil || retired.ReconcileCount != 1 {
		t.Fatalf("empty dir reconcile expected ReconcileCount=1, got err=%v res=%+v", err, retired)
	}

	// Re-running without Reactivate preserves tombstone even with file still in polDir.
	stillRetired, err := freshEng.Run(ctx, tenantA, wsA, polDir, "workspace", sharedName, "tester", policy.RunOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, ev := range stillRetired.Evaluations {
		if ev.PolicyExternalID == "billing-gate" {
			t.Fatalf("retired policy billing-gate silently resurrected without Reactivate")
		}
	}

	// Explicit Reactivate restores billing-gate cleanly.
	writePol("BLOCK")
	reactivated, err := freshEng.Run(ctx, tenantA, wsA, polDir, "workspace", sharedName, "tester", policy.RunOptions{Reactivate: true})
	if err != nil || reactivated.FinalDecision != policy.DecisionBlock {
		t.Fatalf("explicit Reactivate failed: err=%v res=%+v", err, reactivated)
	}

	// 4. Concurrent policy reconciliation against the same workspace must serialize without DB error/deadlock.
	var wg sync.WaitGroup
	errs := make(chan error, 6)
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			targetDir := polDir
			if idx%2 == 1 {
				targetDir = emptyDir
			}
			_, rErr := policy.NewEngine(freshPool).Run(ctx, tenantA, wsA, targetDir, "workspace", sharedName, "worker", policy.RunOptions{
				Reconcile:  true,
				Reactivate: idx%2 == 0,
			})
			errs <- rErr
		}(i)
	}
	wg.Wait()
	close(errs)
	for rErr := range errs {
		if rErr != nil {
			t.Fatalf("concurrent policy reconciliation failed: %v", rErr)
		}
	}
}

func TestAGY2_ConcurrentPolicyRunSmallPool(t *testing.T) {
	pool := openLifecyclePoolWithMaxConns(t, 2)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	tenantID := uuid.New()
	wsID := uuid.New()
	wsName := "small-pool-" + uuid.NewString()[:8]

	if _, err := pool.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, $2)`, tenantID, "agy2-smallpool-"+tenantID.String()[:8]); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO workspaces (id, tenant_id, name, description) VALUES ($1, $2, $3, 'small pool concurrency')`, wsID, tenantID, wsName); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM policy_evaluations WHERE tenant_id = $1`, tenantID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM policies WHERE tenant_id = $1`, tenantID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM entities WHERE tenant_id = $1`, tenantID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM workspaces WHERE tenant_id = $1`, tenantID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM merkle_roots WHERE tenant_id = $1`, tenantID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM tenants WHERE id = $1`, tenantID)
	})

	if _, err := pool.Exec(ctx, `
		INSERT INTO entities (id, tenant_id, workspace_id, name, kind, package, file_path, line, is_exported, language)
		VALUES ($1, $2, $3, 'Process', 'function', 'internal/billing', 'internal/billing/proc.go', 5, true, 'go')
	`, uuid.New(), tenantID, wsID); err != nil {
		t.Fatal(err)
	}

	polDir := t.TempDir()
	emptyDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(polDir, "gate.yaml"), []byte("id: small-pool-gate\ntitle: Small Pool Gate\nlanguage: go\nscope:\n  package: internal/billing\nwhen:\n  - type: entity_exists\n    params:\n      kind: function\nthen:\n  decision: BLOCK\n  reason: blocked\n"), 0o600)

	var wg sync.WaitGroup
	errs := make(chan error, 6)
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			dir := polDir
			if idx%2 == 1 {
				dir = emptyDir
			}
			_, err := policy.NewEngine(pool).Run(ctx, tenantID, wsID, dir, "workspace", wsName, "worker", policy.RunOptions{
				Reconcile:  true,
				Reactivate: idx%2 == 0,
			})
			errs <- err
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent Run on MaxConns=2 failed (nested pool deadlock regression): %v", err)
		}
	}
}
