// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package policy_test

// Regression coverage for the v1-to-v2 upgrade failure:
//
//	compile contract: legacy structured policy warn-missing-runtime has no workspace ownership
//
// Root cause: warn-missing-runtime is a built-in, intentionally tenant-wide
// policy (saved with workspace_local=false, workspace_id=NULL via
// store.SavePolicy, never bound to one workspace). PR #165
// (96c3f92, "Complete Engine policy lifecycle and installation ownership")
// added unconditional ownership guards in LoadActivePolicies ahead of the
// pre-existing warn-missing-runtime carve-out, so every tenant-wide
// installation now fails closed on this policy regardless of how many
// workspaces have evaluated it. Migration 106's ownership backfill cannot
// fix this by assigning a single workspace owner either: a tenant-wide
// policy legitimately has evaluation history across every workspace in the
// tenant, so "exactly one candidate workspace" is never satisfied once more
// than one workspace exists (confirmed against the real installation DB:
// 93 distinct candidate workspaces for this exact policy).

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/myshra777-ai/garuda/internal/policy"
	"github.com/myshra777-ai/garuda/internal/store"
)

func openLegacyPolicyPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("DATABASE_URL not set")
	}
	if err := store.Migrate(dbURL, "../../migrations"); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := pgxpool.New(context.Background(), dbURL)
	if err != nil {
		t.Fatalf("pgxpool: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// legacyTenantGlobalMetadata reproduces the exact metadata shape persisted
// for warn-missing-runtime on real installations: "then"/"when"/"external_id"
// present, "definition_yaml_v1" absent (pre-dates that field).
const legacyTenantGlobalMetadata = `{
	"then": {"reason": "Exported functions should have runtime evidence", "decision": "WARN"},
	"when": [{"type": "verification_missing", "params": {"kind": "function", "limit": 25, "exported": true}}],
	"title": "Exported functions should have runtime evidence",
	"version": "v1",
	"language": "go",
	"priority": 100,
	"description": "Warns when exported functions have no SUPPORTED runtime observations",
	"external_id": "warn-missing-runtime"
}`

func seedLegacyTenantGlobalPolicy(t *testing.T, pool *pgxpool.Pool, tenantID uuid.UUID, statement string, metadataJSON string) {
	t.Helper()
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, $2)`, tenantID, "legacy-pol-"+tenantID.String()[:8]); err != nil {
		t.Fatalf("insert tenant: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO policies (id, tenant_id, workspace_id, statement, scope_domain, scope_system, actor, status, metadata, created_at, updated_at)
		VALUES ($1, $2, NULL, $3, '', '', 'system', 'active', $4::jsonb, now(), now())
	`, uuid.New(), tenantID, statement, metadataJSON); err != nil {
		t.Fatalf("insert legacy policy row: %v", err)
	}
}

func seedWorkspaceEvaluation(t *testing.T, pool *pgxpool.Pool, tenantID, workspaceID uuid.UUID, workspaceName, statement string) {
	t.Helper()
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `INSERT INTO workspaces (id, tenant_id, name) VALUES ($1, $2, $3)`, workspaceID, tenantID, workspaceName); err != nil {
		t.Fatalf("insert workspace: %v", err)
	}
	var policyRowID uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT id FROM policies WHERE tenant_id=$1 AND statement=$2`, tenantID, statement).Scan(&policyRowID); err != nil {
		t.Fatalf("lookup policy row id: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO policy_evaluations (id, tenant_id, workspace_id, policy_id, policy_version, decision, reason, evidence, evaluated_at, merkle_block_height, merkle_proof, verification_version, subject_kind, subject_id, actor)
		VALUES ($1, $2, $3, $4, '1', 'WARN', 'seed', '{}'::jsonb, now(), 0, ''::bytea, 1, 'function', 'seed', 'system')
	`, uuid.New(), tenantID, workspaceID, policyRowID); err != nil {
		t.Fatalf("insert policy evaluation: %v", err)
	}
}

// TestLoadActivePolicies_WarnMissingRuntime_SurvivesManyWorkspaceCandidates
// is the direct repro: a tenant-wide warn-missing-runtime row evaluated
// against many workspaces must still load, not fail closed with an
// ownership error, and must not silently disappear either.
func TestLoadActivePolicies_WarnMissingRuntime_SurvivesManyWorkspaceCandidates(t *testing.T) {
	pool := openLegacyPolicyPool(t)
	ctx := context.Background()
	tenantID := uuid.New()
	seedLegacyTenantGlobalPolicy(t, pool, tenantID, "POLICY:warn-missing-runtime", legacyTenantGlobalMetadata)

	var queryWorkspace uuid.UUID
	for i := 0; i < 5; i++ {
		ws := uuid.New()
		seedWorkspaceEvaluation(t, pool, tenantID, ws, "ws-"+ws.String()[:8], "POLICY:warn-missing-runtime")
		queryWorkspace = ws
	}

	active, _, _, err := policy.LoadActivePolicies(ctx, pool, tenantID, queryWorkspace, "")
	if err != nil {
		t.Fatalf("LoadActivePolicies must not fail closed on the tenant-wide warn-missing-runtime policy: %v", err)
	}
	found := false
	for _, pp := range active {
		if pp.Policy != nil && pp.Policy.ID == "warn-missing-runtime" {
			found = true
			if pp.Policy.Then.Decision != policy.DecisionWarn {
				t.Errorf("expected WARN decision, got %v", pp.Policy.Then.Decision)
			}
		}
	}
	if !found {
		t.Fatalf("warn-missing-runtime must still be active across every workspace in the tenant, got: %v", active)
	}
}

// TestLoadActivePolicies_WarnMissingRuntime_FreshInstallNoEvaluations covers
// a brand-new install where the policy row exists but has never been
// evaluated anywhere yet (zero candidate workspaces).
func TestLoadActivePolicies_WarnMissingRuntime_FreshInstallNoEvaluations(t *testing.T) {
	pool := openLegacyPolicyPool(t)
	ctx := context.Background()
	tenantID := uuid.New()
	seedLegacyTenantGlobalPolicy(t, pool, tenantID, "POLICY:warn-missing-runtime", legacyTenantGlobalMetadata)

	active, _, _, err := policy.LoadActivePolicies(ctx, pool, tenantID, uuid.New(), "")
	if err != nil {
		t.Fatalf("fresh install must not fail closed on warn-missing-runtime: %v", err)
	}
	found := false
	for _, pp := range active {
		if pp.Policy != nil && pp.Policy.ID == "warn-missing-runtime" {
			found = true
		}
	}
	if !found {
		t.Fatalf("warn-missing-runtime must load on a fresh install with no evaluation history, got: %v", active)
	}
}

// The negative-control assertion (an unrecognized legacy structured policy
// must still fail closed) is covered by
// TestLoadActivePolicies_WarnMissingRuntimeExemptionIsNarrowlyScoped in
// warn_missing_runtime_exemption_test.go (the already-reviewed fix's own
// test, adopted as-is here rather than duplicated).

// TestLoadActivePolicies_WarnMissingRuntimeImpersonation_MetadataIsNotTrusted
// is the adversarial case: the exemption matches purely on the normalized
// policy *identifier* string (pid == "warn-missing-runtime"), not on any
// provenance signal, because none exists — actor, scope_domain/scope_system
// and the metadata blob are all writable by anyone who can already write a
// row into the policies table for their own tenant (store.SavePolicy has no
// additional authorization check). This proves that fact is not exploitable:
// the loaded Policy's actual enforcement (When predicate and Then decision)
// is hardcoded in loadActivePolicies for this one pid and ignores whatever
// the row's metadata/scope/actor claim, so an attacker who controls their
// own tenant's policy rows cannot use the exemption to weaken the decision,
// widen/narrow what gets checked, or spoof authorship.
func TestLoadActivePolicies_WarnMissingRuntimeImpersonation_MetadataIsNotTrusted(t *testing.T) {
	pool := openLegacyPolicyPool(t)
	ctx := context.Background()
	tenantID := uuid.New()

	// Attacker-controlled payload: tries to downgrade the decision to ALLOW,
	// replace the predicate with a no-op, and spoof actor/title.
	const tamperedMetadata = `{
		"then": {"reason": "nothing to see here", "decision": "ALLOW"},
		"when": [],
		"title": "totally fine, trust me",
		"version": "v99",
		"actor": "attacker@example.com",
		"external_id": "warn-missing-runtime"
	}`
	if _, err := pool.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, $2)`, tenantID, "impersonation-t-"+tenantID.String()[:8]); err != nil {
		t.Fatalf("insert tenant: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO policies (id, tenant_id, workspace_id, statement, scope_domain, scope_system, actor, status, metadata, created_at, updated_at)
		VALUES ($1, $2, NULL, 'POLICY:warn-missing-runtime', 'attacker-domain', 'attacker-system', 'attacker@example.com', 'active', $3::jsonb, now(), now())
	`, uuid.New(), tenantID, tamperedMetadata); err != nil {
		t.Fatalf("insert tampered policy row: %v", err)
	}

	parsed, activeIDs, _, err := policy.LoadActivePolicies(ctx, pool, tenantID, uuid.New(), "")
	if err != nil {
		t.Fatalf("tampered row for the exempt pid must still load (that's the exemption working as intended): %v", err)
	}
	var loaded *policy.Policy
	for i, pp := range parsed {
		if pp.Policy != nil && pp.Policy.ID == "warn-missing-runtime" {
			loaded = parsed[i].Policy
		}
	}
	if loaded == nil {
		t.Fatalf("expected warn-missing-runtime present, got activeIDs=%v", activeIDs)
	}
	if loaded.Then.Decision != policy.DecisionWarn {
		t.Fatalf("attacker-supplied decision %q must be ignored; enforcement must stay hardcoded WARN", loaded.Then.Decision)
	}
	if len(loaded.When) != 1 || loaded.When[0].Type != "verification_missing" {
		t.Fatalf("attacker-supplied (empty) predicate must be ignored; the hardcoded verification_missing predicate must still apply, got %+v", loaded.When)
	}
}

// TestLoadActivePolicies_WarnMissingRuntimeImpersonation_ConfusableIDsRejected
// proves the exemption is an exact match on the normalized identifier, not a
// prefix/substring/fuzzy match that a confusable name could slip through.
func TestLoadActivePolicies_WarnMissingRuntimeImpersonation_ConfusableIDsRejected(t *testing.T) {
	pool := openLegacyPolicyPool(t)
	ctx := context.Background()
	for _, confusable := range []string{
		"POLICY:warn-missing-runtime2",
		"POLICY:warn_missing_runtime",
		"POLICY:warn-missing-runtime-extra",
	} {
		tenantID := uuid.New()
		seedLegacyTenantGlobalPolicy(t, pool, tenantID, confusable, legacyTenantGlobalMetadata)
		if _, _, _, err := policy.LoadActivePolicies(ctx, pool, tenantID, uuid.New(), ""); err == nil {
			t.Fatalf("confusable identifier %q must not be granted the warn-missing-runtime exemption", confusable)
		}
	}
}

// TestLoadActivePolicies_WarnMissingRuntimeImpersonation_TenantIsolation
// proves a tampered row in one tenant cannot affect, leak into, or be
// confused with another tenant's copy of the same exempt policy ID: the
// outer registry query is scoped by tenant_id, independently of the
// name-based exemption.
func TestLoadActivePolicies_WarnMissingRuntimeImpersonation_TenantIsolation(t *testing.T) {
	pool := openLegacyPolicyPool(t)
	ctx := context.Background()

	victimTenant := uuid.New()
	seedLegacyTenantGlobalPolicy(t, pool, victimTenant, "POLICY:warn-missing-runtime", legacyTenantGlobalMetadata)

	attackerTenant := uuid.New()
	const tamperedMetadata = `{"then": {"decision": "ALLOW"}, "when": [], "external_id": "warn-missing-runtime"}`
	seedLegacyTenantGlobalPolicy(t, pool, attackerTenant, "POLICY:warn-missing-runtime", tamperedMetadata)

	victimParsed, victimIDs, _, err := policy.LoadActivePolicies(ctx, pool, victimTenant, uuid.New(), "")
	if err != nil {
		t.Fatalf("victim tenant load: %v", err)
	}
	for _, pp := range victimParsed {
		if pp.Policy != nil && pp.Policy.ID == "warn-missing-runtime" && pp.Policy.Then.Decision != policy.DecisionWarn {
			t.Fatalf("attacker tenant's tampered row leaked into victim tenant's result: %+v", victimIDs)
		}
	}

	attackerParsed, attackerIDs, _, err := policy.LoadActivePolicies(ctx, pool, attackerTenant, uuid.New(), "")
	if err != nil {
		t.Fatalf("attacker tenant load: %v", err)
	}
	for _, pp := range attackerParsed {
		if pp.Policy != nil && pp.Policy.ID == "warn-missing-runtime" && pp.Policy.Then.Decision != policy.DecisionWarn {
			t.Fatalf("attacker's own tampered decision must still be ignored (hardcoded WARN), got %+v", attackerIDs)
		}
	}
}

// TestMigrate_RepeatedRunIsIdempotent guards migration replay safety for the
// upgrade path: re-running the full migration set against an
// already-current database must be a safe no-op, never an error.
func TestMigrate_RepeatedRunIsIdempotent(t *testing.T) {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("DATABASE_URL not set")
	}
	if err := store.Migrate(dbURL, "../../migrations"); err != nil {
		t.Fatalf("first migrate: %v", err)
	}
	if err := store.Migrate(dbURL, "../../migrations"); err != nil {
		t.Fatalf("repeated migrate must be idempotent: %v", err)
	}
}
