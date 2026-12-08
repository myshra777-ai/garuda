// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/myshra777-ai/garuda/internal/policy"
	"github.com/myshra777-ai/garuda/internal/store"
)

func TestResolveTenant_RespectsEnvScopeAndErrors(t *testing.T) {
	t.Setenv("GARUDA_TENANT_ID", "10000000-0000-4000-8000-000000000002")
	srv := &MCPServer{}

	tid, err := srv.resolveTenant(map[string]interface{}{})
	if err != nil || tid.String() != "10000000-0000-4000-8000-000000000002" {
		t.Fatalf("resolveTenant env = (%v, %v), want 10000000-...-0002", tid, err)
	}

	if _, err := srv.resolveTenant(map[string]interface{}{"tenant_id": "not-a-uuid"}); err == nil {
		t.Fatal("expected error on invalid tenant_id")
	}

	t.Setenv("GARUDA_TENANT_ID", "not-a-uuid")
	if _, err := srv.resolveTenant(map[string]interface{}{}); err == nil {
		t.Fatal("expected error on invalid GARUDA_TENANT_ID")
	}

	t.Setenv("GARUDA_TENANT_ID", "")
	for _, tc := range []struct {
		name string
		args map[string]interface{}
	}{
		{"garuda.query", map[string]interface{}{"query": "Engine", "tenant_id": "bad-uuid"}},
		{"garuda.get_lineage", map[string]interface{}{"symbol": "Engine", "tenant_id": "bad-uuid"}},
		{"garuda.get_impact", map[string]interface{}{"symbol": "Engine", "tenant_id": "bad-uuid"}},
		{"garuda.docs_graph", map[string]interface{}{"tenant_id": "bad-uuid"}},
		{"garuda.propose_decision", map[string]interface{}{"title": "t", "tenant_id": "bad-uuid"}},
		{"garuda.create_workspace", map[string]interface{}{"workspace": "w", "tenant_id": "bad-uuid"}},
	} {
		resp := srv.handleToolsCall(MCPRequest{
			JSONRPC: "2.0",
			ID:      1,
			Method:  "tools/call",
			Params:  map[string]interface{}{"name": tc.name, "arguments": tc.args},
		})
		if resp.Error == nil {
			t.Fatalf("%s with invalid tenant_id should fail closed, got %+v", tc.name, resp.Result)
		}
	}
}

func TestStdioScope_RejectsCrossTenantAndWorkspace(t *testing.T) {
	t.Setenv("GARUDA_MCP_HTTP_TENANT_ID", "")
	t.Setenv("GARUDA_MCP_HTTP_WORKSPACES", "")
	t.Setenv("GARUDA_MCP_TENANT_SCOPE", "10000000-0000-4000-8000-000000000002")
	t.Setenv("GARUDA_MCP_WORKSPACES", "agy1-teams")

	srv := &MCPServer{scope: scopeFromEnv(), namingProfile: namingProfilePortable}
	resp := srv.handleToolsCall(MCPRequest{
		JSONRPC: "2.0",
		ID:      1,
		Method:  "tools/call",
		Params: map[string]interface{}{
			"name":      "garuda_briefing",
			"arguments": map[string]interface{}{"tenant_id": "10000000-0000-4000-8000-000000000001"},
		},
	})
	if resp.Error == nil || !strings.Contains(resp.Error.Message, "not allowed") {
		t.Fatalf("expected cross-tenant rejection, got %+v", resp)
	}

	resp = srv.handleToolsCall(MCPRequest{
		JSONRPC: "2.0",
		ID:      2,
		Method:  "tools/call",
		Params: map[string]interface{}{
			"name":      "garuda_briefing",
			"arguments": map[string]interface{}{"workspace": "agy1-engine"},
		},
	})
	if resp.Error == nil || !strings.Contains(resp.Error.Message, "not allowed") {
		t.Fatalf("expected cross-workspace rejection, got %+v", resp)
	}
}

func TestAmbiguousWorkspace_FailsClosedAndResolvesWithExplicitTenant(t *testing.T) {
	srv := getTestMCPServer(t)
	t1 := uuid.MustParse("e1111111-1111-4111-8111-111111111111")
	t2 := uuid.MustParse("e2222222-2222-4222-8222-222222222222")
	cleanupTenantFixtures(t, srv, t1)
	cleanupTenantFixtures(t, srv, t2)
	t.Cleanup(func() {
		cleanupTenantFixtures(t, srv, t1)
		cleanupTenantFixtures(t, srv, t2)
	})

	const dupName = "agy1-dup-ws-probe"
	seedTenantWorkspace(t, srv, t1, dupName)
	seedTenantWorkspace(t, srv, t2, dupName)

	t.Setenv("GARUDA_TENANT_ID", "")
	t.Setenv("GARUDA_WORKSPACE", "")

	// Without explicit tenant_id or GARUDA_TENANT_ID, ambiguous workspace must fail closed.
	if _, _, err := srv.resolveTenantAndWorkspace(map[string]interface{}{"workspace": dupName}); err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Fatalf("expected ambiguous workspace error, got %v", err)
	}

	// Via handleToolsCall, ambiguous workspace must return JSON-RPC error, not silent fallback.
	resp := srv.handleToolsCall(MCPRequest{
		JSONRPC: "2.0",
		ID:      1,
		Method:  "tools/call",
		Params:  map[string]interface{}{"name": "garuda.briefing", "arguments": map[string]interface{}{"workspace": dupName}},
	})
	if resp.Error == nil || !strings.Contains(resp.Error.Message, "ambiguous") {
		t.Fatalf("expected JSON-RPC ambiguous error, got %+v", resp)
	}

	// With explicit tenant_id, both resolve unambiguously to their own workspace UUID.
	gotT1, ws1, err1 := srv.resolveTenantAndWorkspace(map[string]interface{}{"tenant_id": t1.String(), "workspace": dupName})
	gotT2, ws2, err2 := srv.resolveTenantAndWorkspace(map[string]interface{}{"tenant_id": t2.String(), "workspace": dupName})
	if err1 != nil || err2 != nil || gotT1 != t1 || gotT2 != t2 || ws1 == ws2 {
		t.Fatalf("explicit tenant resolution failed: (%v,%v,%v) vs (%v,%v,%v)", gotT1, ws1, err1, gotT2, ws2, err2)
	}

	// With GARUDA_TENANT_ID env, resolution also succeeds unambiguously.
	t.Setenv("GARUDA_TENANT_ID", t2.String())
	gotEnvT, gotEnvWs, errEnv := srv.resolveTenantAndWorkspace(map[string]interface{}{"workspace": dupName})
	if errEnv != nil || gotEnvT != t2 || gotEnvWs != ws2 {
		t.Fatalf("env GARUDA_TENANT_ID resolution = (%v,%v,%v), want (%v,%v,nil)", gotEnvT, gotEnvWs, errEnv, t2, ws2)
	}
}

func TestPolicyDirectoryIsolation_UnrelatedRepoAndTenantWideDBPolicy(t *testing.T) {
	srv := getTestMCPServer(t)
	ctx := context.Background()
	tenantID := uuid.MustParse("e3333333-3333-4333-8333-333333333333")
	cleanupTenantFixtures(t, srv, tenantID)
	_, _ = srv.store.Pool().Exec(ctx, `DELETE FROM policies WHERE tenant_id = $1`, tenantID)
	t.Cleanup(func() {
		_, _ = srv.store.Pool().Exec(ctx, `DELETE FROM policies WHERE tenant_id = $1`, tenantID)
		cleanupTenantFixtures(t, srv, tenantID)
	})

	seedTenantWorkspace(t, srv, tenantID, "unrelated-python-ws")
	wsID, err := store.ResolveWorkspaceID(ctx, srv.store.Pool(), tenantID, "unrelated-python-ws")
	if err != nil {
		t.Fatalf("resolve seeded workspace: %v", err)
	}
	if _, err := srv.store.Pool().Exec(ctx, `
		INSERT INTO repositories (tenant_id, workspace_id, name, url, module_path, language)
		VALUES ($1, $2, 'garuda-harness', 'https://github.com/myshra777-ai/garuda-harness.git', 'garuda-harness', 'python')
	`, tenantID, wsID); err != nil {
		t.Fatalf("seed repo: %v", err)
	}

	t.Setenv("GARUDA_POLICY_DIR", "")
	if dir := resolveMCPPolicyDirForWorkspace(ctx, srv.store.Pool(), wsID, "unrelated-python-ws", ""); dir != "" {
		t.Fatalf("unrelated repo workspace inherited policyDir=%q, want empty", dir)
	}

	// Without tenant-wide DB policies, policy.evaluate should see 0 policies, not Engine's 13 YAML files.
	resp, payload := callToolJSON(t, srv, "garuda.policy.evaluate", map[string]interface{}{
		"tenant_id": tenantID.String(),
		"workspace": "unrelated-python-ws",
	})
	if resp.Error != nil {
		b, _ := json.Marshal(resp)
		t.Fatalf("policy.evaluate failed: %s", string(b))
	}
	if got, _ := payload["active_policies_count"].(float64); got != 0 {
		t.Fatalf("unrelated repo active_policies_count = %v, want 0 (Engine YAML policies leaked)", got)
	}

	// Intentional tenant-wide DB policy (workspace_local=false) MUST still apply.
	if _, err := srv.store.Pool().Exec(ctx, `
		INSERT INTO policies (tenant_id, workspace_local, statement, scope_domain, scope_system, actor, status, metadata)
		VALUES ($1, FALSE, 'POLICY:warn-missing-runtime', 'global', 'all', 'architect', 'active', '{"title":"Exported functions should have runtime evidence","version":"v1"}'::jsonb)
	`, tenantID); err != nil {
		t.Fatalf("seed tenant-wide policy: %v", err)
	}
	active, activeIDs, _, err := policy.LoadActivePolicies(ctx, srv.store.Pool(), tenantID, wsID, resolveMCPPolicyDirForWorkspace(ctx, srv.store.Pool(), wsID, "unrelated-python-ws", ""))
	if err != nil {
		t.Fatalf("LoadActivePolicies: %v", err)
	}
	if len(active) != 1 || len(activeIDs) != 1 || activeIDs[0] != "warn-missing-runtime" {
		t.Fatalf("expected intentional tenant-wide policy warn-missing-runtime, got %v", activeIDs)
	}
}
