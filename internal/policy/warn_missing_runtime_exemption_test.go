// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package policy_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/myshra777-ai/garuda/internal/policy"
)

// Regression test for the policy incident where a single tenant-wide
// legacy-structured policy with a real {"then": ..., "when": ...} payload
// (the shape every production warn-missing-runtime row actually has, not
// the title-only shape used elsewhere in this package's fixtures) made
// LoadActivePolicies fail for warn-missing-runtime even though a dedicated
// exemption named it explicitly, because a more general check above it
// ran first. It also proves the exemption stays scoped to that one policy
// ID rather than becoming a blanket bypass for any tenant-wide legacy row.
func TestLoadActivePolicies_WarnMissingRuntimeExemptionIsNarrowlyScoped(t *testing.T) {
	pool := openLifecyclePool(t)
	ctx := context.Background()

	tenantID := uuid.New()
	workspaceID := uuid.New()

	if _, err := pool.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, $2)`, tenantID, "exemption-t-"+tenantID.String()[:8]); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO workspaces (id, tenant_id, name, description) VALUES ($1, $2, $3, 'exemption test')`, workspaceID, tenantID, "exemption-ws-"+workspaceID.String()[:8]); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM policy_evaluations WHERE tenant_id = $1`, tenantID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM policies WHERE tenant_id = $1`, tenantID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM workspaces WHERE tenant_id = $1`, tenantID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM tenants WHERE id = $1`, tenantID)
	})

	const legacyMetadata = `{
		"title": "Exported functions should have runtime evidence",
		"version": "v1",
		"language": "go",
		"priority": 100,
		"description": "Warns when exported functions have no SUPPORTED runtime observations",
		"when": [{"type": "verification_missing", "params": {"kind": "function", "exported": true, "limit": 25}}],
		"then": {"decision": "WARN", "reason": "Exported functions should have runtime evidence"}
	}`

	// 1. The named exemption: a tenant-wide warn-missing-runtime row with the
	// real production metadata shape (including "then") must load successfully.
	if _, err := pool.Exec(ctx, `
		INSERT INTO policies (id, tenant_id, workspace_id, workspace_local, statement, scope_domain, scope_system, actor, status, metadata)
		VALUES ($1, $2, NULL, FALSE, 'POLICY:warn-missing-runtime', 'architecture', 'runtime', 'system', 'active', $3::jsonb)
	`, uuid.New(), tenantID, legacyMetadata); err != nil {
		t.Fatal(err)
	}

	parsed, active, _, err := policy.LoadActivePolicies(ctx, pool, tenantID, workspaceID, "")
	if err != nil {
		t.Fatalf("warn-missing-runtime with real {then,when} metadata should load, got error: %v", err)
	}
	if len(active) != 1 || active[0] != "warn-missing-runtime" {
		t.Fatalf("expected active=[warn-missing-runtime], got %v", active)
	}
	if len(parsed) != 1 || parsed[0].Policy.Then.Decision != policy.DecisionWarn {
		t.Fatalf("expected a single WARN-decision policy, got %+v", parsed)
	}

	// 2. A different tenant-wide legacy-structured policy (same shape, different
	// ID) must still fail closed: the exemption must not generalize into a
	// blanket bypass for every unresolved tenant-wide legacy row.
	if _, err := pool.Exec(ctx, `
		INSERT INTO policies (id, tenant_id, workspace_id, workspace_local, statement, scope_domain, scope_system, actor, status, metadata)
		VALUES ($1, $2, NULL, FALSE, 'POLICY:some-other-legacy-rule', 'architecture', 'runtime', 'system', 'active', $3::jsonb)
	`, uuid.New(), tenantID, legacyMetadata); err != nil {
		t.Fatal(err)
	}

	if _, _, _, err := policy.LoadActivePolicies(ctx, pool, tenantID, workspaceID, ""); err == nil {
		t.Fatal("expected an unresolved-ownership error for a non-exempt tenant-wide legacy policy, got nil")
	}
}
