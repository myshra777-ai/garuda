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
	if scopeFromEnv() != nil {
		t.Fatal("empty env should give no scope")
	}
	t.Setenv("GARUDA_MCP_HTTP_WORKSPACES", " a , b ")
	if sc := scopeFromEnv(); sc == nil || len(sc.workspaces) != 2 || sc.workspaces[1] != "b" {
		t.Fatalf("env parse: %+v", sc)
	}
}
