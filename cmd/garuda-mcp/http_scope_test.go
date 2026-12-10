// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package main

import "testing"

func TestMCPScope(t *testing.T) {
	const tid = "11111111-2222-3333-4444-555555555555"
	sc := &mcpScope{tenantID: tid, workspaces: []string{"acme", "acme-web"}}

	args := map[string]interface{}{}
	if err := sc.apply(args); err != nil || args["tenant_id"] != tid || args["workspace"] != "acme" {
		t.Fatalf("defaults not filled: %v %v", args, err)
	}
	if err := sc.apply(map[string]interface{}{"workspace": "acme-web"}); err != nil {
		t.Fatalf("allowed workspace refused: %v", err)
	}
	if err := sc.apply(map[string]interface{}{"workspace": "other"}); err == nil {
		t.Fatal("other workspace allowed")
	}
	if err := sc.apply(map[string]interface{}{"tenant_id": "99999999-2222-3333-4444-555555555555"}); err == nil {
		t.Fatal("other tenant allowed")
	}
	var none *mcpScope
	if err := none.apply(map[string]interface{}{"workspace": "anything"}); err != nil {
		t.Fatal("nil scope must allow")
	}
	t.Setenv("GARUDA_MCP_HTTP_TENANT_ID", "")
	t.Setenv("GARUDA_MCP_HTTP_WORKSPACES", "")
	t.Setenv("GARUDA_MCP_TENANT_SCOPE", "")
	t.Setenv("GARUDA_MCP_WORKSPACES", "")
	t.Setenv("GARUDA_TENANT_ID", "")
	t.Setenv("GARUDA_WORKSPACE", "")
	if scopeFromEnv() != nil {
		t.Fatal("empty env should give no scope")
	}
	t.Setenv("GARUDA_MCP_HTTP_WORKSPACES", " a , b ")
	if sc := scopeFromEnv(); sc == nil || len(sc.workspaces) != 2 || sc.workspaces[1] != "b" {
		t.Fatalf("env parse: %+v", sc)
	}
	// Default enforcement: GARUDA_TENANT_ID and GARUDA_WORKSPACE must pin scope without opt-in flags.
	t.Setenv("GARUDA_MCP_HTTP_WORKSPACES", "")
	t.Setenv("GARUDA_TENANT_ID", tid)
	t.Setenv("GARUDA_WORKSPACE", "acme")
	sc = scopeFromEnv()
	if sc == nil || sc.tenantID != tid || len(sc.workspaces) != 1 || sc.workspaces[0] != "acme" {
		t.Fatalf("default env scope not enforced: %+v", sc)
	}
	if err := sc.apply(map[string]interface{}{"workspace": "other"}); err == nil {
		t.Fatal("cross-workspace override must be rejected when GARUDA_WORKSPACE is set")
	}
	if err := sc.apply(map[string]interface{}{"tenant_id": "99999999-2222-3333-4444-555555555555"}); err == nil {
		t.Fatal("cross-tenant override must be rejected when GARUDA_TENANT_ID is set")
	}
	// Admin opt-out: GARUDA_MCP_ALLOW_UNSCOPED_STDIO disables implicit stdio env pinning.
	t.Setenv("GARUDA_MCP_ALLOW_UNSCOPED_STDIO", "true")
	if scopeFromEnv() != nil {
		t.Fatal("expected nil scope when GARUDA_MCP_ALLOW_UNSCOPED_STDIO=true without explicit HTTP/MCP pins")
	}
}
