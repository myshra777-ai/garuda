// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package policy_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/myshra777-ai/garuda/internal/policy"
	"github.com/myshra777-ai/garuda/internal/store"
	"github.com/myshra777-ai/garuda/internal/testsafety"
)

func openTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		dbURL = os.Getenv("DATABASE_URL")
	}
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL or DATABASE_URL must be set to run policy engine tests")
	}
	if err := testsafety.RequireDisposableDatabase(dbURL); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(context.Background(), dbURL)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	if err := pool.Ping(context.Background()); err != nil {
		pool.Close()
		t.Fatalf("ping: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func seedTenantWorkspace(t *testing.T, pool *pgxpool.Pool) (uuid.UUID, uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	tenantID := uuid.New()
	workspaceID := uuid.New()
	suffix := tenantID.String()[:8]

	if _, err := pool.Exec(ctx, `
		INSERT INTO tenants (id, name, created_at, updated_at)
		VALUES ($1, $2, NOW(), NOW())
	`, tenantID, "policy-test-"+suffix); err != nil {
		t.Fatalf("seed tenant: %v", err)
	}

	if _, err := pool.Exec(ctx, `
		INSERT INTO workspaces (id, tenant_id, name, created_at, updated_at)
		VALUES ($1, $2, $3, NOW(), NOW())
	`, workspaceID, tenantID, "policy-test-ws-"+suffix); err != nil {
		_, _ = pool.Exec(ctx, `DELETE FROM tenants WHERE id = $1`, tenantID)
		t.Fatalf("seed workspace: %v", err)
	}

	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = pool.Exec(ctx, `DELETE FROM policy_evaluations WHERE tenant_id = $1`, tenantID)
		_, _ = pool.Exec(ctx, `DELETE FROM policies WHERE tenant_id = $1`, tenantID)
		_, _ = pool.Exec(ctx, `DELETE FROM workspaces WHERE id = $1`, workspaceID)
		_, _ = pool.Exec(ctx, `DELETE FROM tenants WHERE id = $1`, tenantID)
	})

	return tenantID, workspaceID
}

func writeTestPolicies(t *testing.T, n int) string {
	t.Helper()
	dir := t.TempDir()
	for i := 0; i < n; i++ {
		id := fmt.Sprintf("test-allow-%02d", i)
		body := fmt.Sprintf(`id: %s
version: v1
title: "Test Allow %02d"
description: Auto-generated test policy.
priority: 100
language: any
authority: "test@example.com"

scope:
  domain: test

when:
  - type: claim_exists
    params:
      claim_type: IMPORTS
      from_name_pattern: "^never-matches-.*$"
      to_name_pattern: "^never-matches-.*$"

then:
  decision: ALLOW
  reason: |
    Auto-generated test policy. Never matches in an empty test
    workspace; exists so the engine has a valid policy to evaluate.
`, id, i)
		path := filepath.Join(dir, id+".yaml")
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatalf("write policy %d: %v", i, err)
		}
	}
	return dir
}

func evaluationCount(t *testing.T, pool *pgxpool.Pool, tenantID uuid.UUID) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(),
		`SELECT COUNT(*)::int FROM policy_evaluations WHERE tenant_id = $1`,
		tenantID).Scan(&n); err != nil {
		t.Fatalf("count evaluations: %v", err)
	}
	return n
}

func listMerkleTables(t *testing.T, pool *pgxpool.Pool) []string {
	t.Helper()
	rows, err := pool.Query(context.Background(), `
		SELECT table_name
		FROM information_schema.tables
		WHERE table_schema = current_schema()
		  AND table_name LIKE 'merkle%'
		ORDER BY table_name
	`)
	if err != nil {
		t.Fatalf("discover merkle tables: %v", err)
	}
	defer rows.Close()

	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatalf("scan table name: %v", err)
		}
		names = append(names, name)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate merkle tables: %v", err)
	}
	return names
}

func merkleSnapshot(t *testing.T, pool *pgxpool.Pool) map[string]int {
	t.Helper()
	ctx := context.Background()

	names := listMerkleTables(t, pool)

	out := make(map[string]int, len(names))
	for _, name := range names {
		quoted := pgx.Identifier{name}.Sanitize()
		var n int
		if err := pool.QueryRow(ctx, "SELECT COUNT(*)::int FROM "+quoted).Scan(&n); err != nil {
			t.Fatalf("count %s: %v", name, err)
		}
		out[name] = n
	}
	return out
}

func TestRun_DryRunWritesNothing(t *testing.T) {
	pool := openTestPool(t)
	tenantID, workspaceID := seedTenantWorkspace(t, pool)
	dir := writeTestPolicies(t, 3)

	evalBefore := evaluationCount(t, pool, tenantID)
	merkleBefore := merkleSnapshot(t, pool)

	engine := policy.NewEngine(pool)
	result, err := engine.Run(
		context.Background(),
		tenantID, workspaceID,
		dir,
		"manual", "test-subject", "test-actor",
		policy.RunOptions{DryRun: true, Reconcile: false},
	)
	if err != nil {
		t.Fatalf("Run (dry): %v", err)
	}

	if !result.Preview {
		t.Errorf("RunResult.Preview = false, want true")
	}
	if got, want := len(result.Evaluations), 3; got != want {
		t.Errorf("len(Evaluations) = %d, want %d", got, want)
	}

	if got := evaluationCount(t, pool, tenantID); got != evalBefore {
		t.Errorf("policy_evaluations count changed during dry run: before=%d after=%d", evalBefore, got)
	}

	merkleAfter := merkleSnapshot(t, pool)
	if !reflect.DeepEqual(merkleBefore, merkleAfter) {
		t.Errorf("Merkle ledger changed during dry run:\n  before=%v\n  after =%v",
			merkleBefore, merkleAfter)
	}
}

func TestRun_SaveWrites(t *testing.T) {
	pool := openTestPool(t)
	tenantID, workspaceID := seedTenantWorkspace(t, pool)
	dir := writeTestPolicies(t, 3)

	evalBefore := evaluationCount(t, pool, tenantID)

	engine := policy.NewEngine(pool)
	result, err := engine.Run(
		context.Background(),
		tenantID, workspaceID,
		dir,
		"manual", "test-subject", "test-actor",
		policy.RunOptions{DryRun: false, Reconcile: false},
	)
	if err != nil {
		t.Fatalf("Run (save): %v", err)
	}

	if result.Preview {
		t.Errorf("RunResult.Preview = true, want false")
	}

	if got, want := len(result.Evaluations), 3; got != want {
		t.Errorf("len(Evaluations) = %d, want %d", got, want)
	}

	evalAfter := evaluationCount(t, pool, tenantID)
	if got, want := evalAfter-evalBefore, len(result.Evaluations); got != want {
		t.Errorf("policy_evaluations delta = %d, want %d (before=%d after=%d)",
			got, want, evalBefore, evalAfter)
	}

	var unanchored int
	if err := pool.QueryRow(context.Background(), `
		SELECT COUNT(*)::int FROM policy_evaluations
		WHERE tenant_id = $1 AND merkle_block_height IS NULL
	`, tenantID).Scan(&unanchored); err != nil {
		t.Fatalf("count unanchored: %v", err)
	}
	if unanchored != 0 {
		t.Errorf("%d evaluations persisted without a Merkle anchor", unanchored)
	}
}

func TestParseDirectory_FailsClosedOnMalformedPolicy(t *testing.T) {
	dir := writeTestPolicies(t, 1)
	brokenYAML := `id: broken-policy
title: "Broken Policy"
when:
  - type: unsupported_predicate_xyz
then:
  decision: INVALID_DECISION
`
	if err := os.WriteFile(filepath.Join(dir, "broken.yaml"), []byte(brokenYAML), 0o644); err != nil {
		t.Fatalf("write broken policy: %v", err)
	}

	_, err := policy.ParseDirectory(dir)
	if err == nil {
		t.Fatalf("expected ParseDirectory to fail closed on malformed policy file, got nil error")
	}
}

func TestWorkspacePolicyRegistryPreservesDefinition(t *testing.T) {
	pool := openTestPool(t)
	tenant, workspace := seedTenantWorkspace(t, pool)
	otherTenant, otherWorkspace := seedTenantWorkspace(t, pool)
	ctx := context.Background()
	for _, decision := range []string{"BLOCK", "ALLOW", "WARN", "REVIEW"} {
		t.Run(decision, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "rule.yaml")
			id := "roundtrip-" + strings.ToLower(decision)
			body := fmt.Sprintf("id: %s\ntitle: Scoped definition\nlanguage: any\nwhen:\n  - type: language_matches\n    params:\n      language: any\nthen:\n  decision: %s\n  reason: Fixture\n", id, decision)
			if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := policy.NewEngine(pool).Run(ctx, tenant, workspace, dir, "test", "registry", "tester", policy.RunOptions{}); err != nil {
				t.Fatal(err)
			}
			fresh := openTestPool(t)
			active, _, _, err := policy.LoadActivePolicies(ctx, fresh, tenant, workspace, "")
			if err != nil {
				t.Fatal(err)
			}
			expected, _, err := policy.ParseFile(path)
			if err != nil {
				t.Fatal(err)
			}
			for _, parsed := range active {
				if parsed.Policy.ID == expected.ID {
					if !reflect.DeepEqual(parsed.Policy, expected) {
						t.Fatalf("restored definition %#v differs from source %#v", parsed.Policy, expected)
					}
					return
				}
			}
			t.Fatalf("policy %s is missing", expected.ID)
		})
	}
	secondWorkspace := uuid.New()
	if _, err := pool.Exec(ctx, "INSERT INTO workspaces (id, tenant_id, name) VALUES ($1, $2, 'adjacent')", secondWorkspace, tenant); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, "DELETE FROM workspaces WHERE id = $1", secondWorkspace)
	})
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		dbURL = os.Getenv("DATABASE_URL")
	}
	if err := testsafety.RequireDisposableDatabase(dbURL); err != nil {
		t.Fatal(err)
	}
	registry, err := store.NewPostgresStore(dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer registry.Close()
	for _, tc := range []struct {
		tenant, workspace uuid.UUID
		count             int
	}{{tenant, workspace, 4}, {tenant, secondWorkspace, 0}, {otherTenant, otherWorkspace, 0}} {
		count, titles, err := registry.CountActivePolicies(ctx, tc.tenant, tc.workspace)
		if err != nil || count != tc.count || len(titles) != tc.count {
			t.Fatalf("briefing counted %d policies and %d titles, want %d: %v", count, len(titles), tc.count, err)
		}
	}
	for _, scope := range [][2]uuid.UUID{{tenant, secondWorkspace}, {otherTenant, otherWorkspace}} {
		active, _, _, err := policy.LoadActivePolicies(ctx, pool, scope[0], scope[1], "")
		if err != nil || len(active) != 0 {
			t.Fatalf("unrelated scope loaded %d definitions: %v", len(active), err)
		}
	}
	if _, err := pool.Exec(ctx, "UPDATE policies SET metadata = '{}' WHERE tenant_id = $1 AND workspace_id = $2", tenant, workspace); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := policy.LoadActivePolicies(ctx, pool, tenant, workspace, ""); err == nil {
		t.Fatal("malformed persisted definition was accepted")
	}
}

func TestPolicyRegistryRetirementKeepsTombstone(t *testing.T) {
	pool := openTestPool(t)
	tenant, workspace := seedTenantWorkspace(t, pool)
	otherTenant, otherWorkspace := seedTenantWorkspace(t, pool)
	ctx := context.Background()
	dir, empty := t.TempDir(), t.TempDir()
	source := filepath.Join(dir, "managed.yaml")
	definition := "id: managed\ntitle: Managed\nwhen:\n  - type: language_matches\n    params:\n      language: any\nthen:\n  decision: BLOCK\n  reason: blocked by test\n"
	if err := os.WriteFile(source, []byte(definition), 0o600); err != nil {
		t.Fatal(err)
	}
	run := func(pool *pgxpool.Pool, tID, wID uuid.UUID, dir string, opts policy.RunOptions) (*policy.RunResult, error) {
		return policy.NewEngine(pool).Run(ctx, tID, wID, dir, "test", "lifecycle", "tester", opts)
	}
	for _, owner := range [][2]uuid.UUID{{tenant, workspace}, {otherTenant, otherWorkspace}} {
		first, err := run(pool, owner[0], owner[1], dir, policy.RunOptions{})
		if err != nil || first.FinalDecision != policy.DecisionBlock {
			t.Fatalf("initial save: %v %v", first, err)
		}
	}
	fresh := openTestPool(t)
	fingerprint, _, _, err := policy.EffectivePolicyFingerprint(ctx, fresh, tenant, workspace, dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := policy.SaveRulebookApproval(ctx, fresh, tenant, workspace, policy.RulebookApproval{
		Title: "Fixture", Content: "approved fixture", Approver: "owner@example.invalid",
		Digest: "fixture-integrity", Fingerprint: fingerprint, ApprovedAt: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	if a, stale, err := policy.CurrentRulebookApproval(ctx, fresh, tenant, workspace, dir); err != nil || stale || a == nil {
		t.Fatalf("fresh approval: %v %v %v", a, stale, err)
	}
	if _, err := run(fresh, tenant, workspace, dir, policy.RunOptions{}); err != nil {
		t.Fatal(err)
	}
	if a, stale, err := policy.CurrentRulebookApproval(ctx, fresh, tenant, workspace, dir); err != nil || stale || a == nil {
		t.Fatalf("unchanged save invalidated approval: %v %v %v", a, stale, err)
	}
	for _, decision := range []string{"WARN", "BLOCK"} {
		if err := os.WriteFile(source, []byte(strings.Replace(definition, "decision: BLOCK", "decision: "+decision, 1)), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := run(fresh, tenant, workspace, dir, policy.RunOptions{}); err != nil {
			t.Fatal(err)
		}
		if a, stale, err := policy.CurrentRulebookApproval(ctx, fresh, tenant, workspace, dir); err != nil || !stale || a != nil {
			t.Fatalf("changed policy approval %s: %v %v %v", decision, a, stale, err)
		}
	}
	missing := filepath.Join(dir, "missing")
	if _, err := run(fresh, tenant, workspace, missing, policy.RunOptions{Reconcile: true}); err == nil {
		t.Fatal("reconcile accepted nonexistent directory")
	}
	retired, err := run(fresh, tenant, workspace, empty, policy.RunOptions{Reconcile: true})
	if err != nil || retired.ReconcileCount != 1 || retired.FinalDecision != policy.DecisionAllow {
		t.Fatalf("retirement: %v %v", retired, err)
	}
	if a, stale, err := policy.CurrentRulebookApproval(ctx, fresh, tenant, workspace, dir); err != nil || !stale || a != nil {
		t.Fatalf("retirement approval: %v %v %v", a, stale, err)
	}
	for _, opts := range []policy.RunOptions{{DryRun: true}, {}} {
		reopened, err := run(fresh, tenant, workspace, dir, opts)
		if err != nil || len(reopened.Evaluations) != 0 {
			t.Fatalf("source resurrected retirement: %v %v", reopened, err)
		}
	}
	other, err := run(fresh, otherTenant, otherWorkspace, "", policy.RunOptions{DryRun: true})
	if err != nil || other.FinalDecision != policy.DecisionBlock {
		t.Fatalf("other tenant policy changed: %v %v", other, err)
	}
	if _, err := pool.Exec(ctx, "UPDATE policies SET statement='POLICY:' WHERE tenant_id=$1 AND workspace_id=$2", otherTenant, otherWorkspace); err != nil {
		t.Fatal(err)
	}
	if _, err := run(fresh, otherTenant, otherWorkspace, "", policy.RunOptions{DryRun: true}); err == nil || !strings.Contains(err.Error(), "empty registry identifier") {
		t.Fatalf("malformed persisted identifier did not fail closed: %v", err)
	}

	if _, err := pool.Exec(ctx, "UPDATE policies SET status = 'superseded' WHERE tenant_id=$1 AND workspace_id=$2", tenant, workspace); err != nil {
		t.Fatal(err)
	}
	reopened, err := run(fresh, tenant, workspace, dir, policy.RunOptions{DryRun: true})
	if err != nil || len(reopened.Evaluations) != 0 {
		t.Fatalf("source resurrected supersession: %v %v", reopened, err)
	}
}
