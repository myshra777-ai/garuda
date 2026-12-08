// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/myshra777-ai/garuda/internal/version"
)

func TestPortableToolRegistry_All60UniqueAndClientSafe(t *testing.T) {
	if len(defaultToolRegistry.canonicalTools) != version.MCPToolCount {
		t.Fatalf("canonical count = %d, want %d", len(defaultToolRegistry.canonicalTools), version.MCPToolCount)
	}
	if len(defaultToolRegistry.portableTools) != version.MCPToolCount {
		t.Fatalf("portable count = %d, want %d", len(defaultToolRegistry.portableTools), version.MCPToolCount)
	}

	seen := make(map[string]bool, version.MCPToolCount)
	for i, canon := range defaultToolRegistry.canonicalTools {
		port := defaultToolRegistry.portableTools[i]
		cName, _ := canon["name"].(string)
		pName, _ := port["name"].(string)

		if !portableToolNameRe.MatchString(pName) {
			t.Fatalf("portable name %q fails client regex", pName)
		}
		if len("mcp_garuda_"+pName) > 64 {
			t.Fatalf("client-prefixed name %q exceeds 64 chars (len=%d)", "mcp_garuda_"+pName, len("mcp_garuda_"+pName))
		}
		if seen[pName] {
			t.Fatalf("collision on portable name %q", pName)
		}
		seen[pName] = true

		if canon["description"] != port["description"] {
			t.Fatalf("description mismatch for %q vs %q", cName, pName)
		}
		if !reflect.DeepEqual(canon["inputSchema"], port["inputSchema"]) {
			t.Fatalf("inputSchema mismatch for %q vs %q", cName, pName)
		}
	}
}

func TestBuildToolNamingRegistry_DetectsCollisions(t *testing.T) {
	colliding := []map[string]interface{}{
		{"name": "garuda.policy.list", "description": "a", "inputSchema": map[string]interface{}{}},
		{"name": "garuda.policy_list", "description": "b", "inputSchema": map[string]interface{}{}},
	}
	if _, err := buildToolNamingRegistry(colliding); err == nil {
		t.Fatal("expected collision error when two canonical tools map to the same portable name")
	}
}

func TestResolveToolNamingProfile_StrictSelection(t *testing.T) {
	t.Setenv("GARUDA_MCP_TOOL_NAMING", "")
	if prof, err := resolveToolNamingProfile(nil); err != nil || prof != namingProfileCanonical {
		t.Fatalf("default profile = (%q, %v), want (%q, nil)", prof, err, namingProfileCanonical)
	}

	t.Setenv("GARUDA_MCP_TOOL_NAMING", "portable")
	if prof, err := resolveToolNamingProfile(nil); err != nil || prof != namingProfilePortable {
		t.Fatalf("env portable profile = (%q, %v), want (%q, nil)", prof, err, namingProfilePortable)
	}

	if prof, err := resolveToolNamingProfile([]string{"--tool-naming", "canonical"}); err != nil || prof != namingProfileCanonical {
		t.Fatalf("flag override = (%q, %v), want canonical", prof, err)
	}
	if _, err := resolveToolNamingProfile([]string{"--tool-naming=invalid-profile"}); err == nil {
		t.Fatal("expected error for invalid --tool-naming profile")
	}
}

func TestAll60PortableDispatchAndSafeguards(t *testing.T) {
	t.Setenv("GARUDA_MCP_READ_ONLY", "true")
	t.Setenv("GARUDA_TALON_ENFORCE", "true")

	portSrv := &MCPServer{clientName: "antigravity-test", namingProfile: namingProfilePortable}
	canonSrv := &MCPServer{clientName: "codex-test", namingProfile: namingProfileCanonical}

	// Verify initialize instructions & prompts match profile
	initResp := portSrv.handleInitialize(MCPRequest{JSONRPC: "2.0", ID: 1, Method: "initialize"})
	initMap := initResp.Result.(map[string]interface{})
	if instr, _ := initMap["instructions"].(string); !strings.Contains(instr, "garuda_talon_pre_edit") || strings.Contains(instr, "garuda.talon_pre_edit") {
		t.Fatalf("portable initialize instructions unexpected: %q", instr)
	}
	promptsResp := portSrv.handlePromptsList(MCPRequest{JSONRPC: "2.0", ID: 2, Method: "prompts/list"})
	prompts := promptsResp.Result.(map[string]interface{})["prompts"].([]map[string]interface{})
	if prompts[0]["name"] != "garuda_architectural_contract" {
		t.Fatalf("portable prompt name = %v, want garuda_architectural_contract", prompts[0]["name"])
	}

	// Verify discovery & dispatch consistency
	if resp := portSrv.handleToolsCall(MCPRequest{
		JSONRPC: "2.0", ID: 3, Method: "tools/call",
		Params: map[string]interface{}{"name": "garuda.briefing", "arguments": map[string]interface{}{}},
	}); resp.Error == nil || resp.Error.Code != -32601 {
		t.Fatalf("portable server should reject canonical dotted name, got %+v", resp)
	}
	if resp := canonSrv.handleToolsCall(MCPRequest{
		JSONRPC: "2.0", ID: 4, Method: "tools/call",
		Params: map[string]interface{}{"name": "garuda_briefing", "arguments": map[string]interface{}{}},
	}); resp.Error == nil || resp.Error.Code != -32601 {
		t.Fatalf("canonical server should reject portable underscore name, got %+v", resp)
	}

	// Verify all 60 portable tools map to canonical, pass filterArgs whitelist,
	// and never bypass read-only mode on mutating tools.
	mutating := []string{
		"garuda.propose_decision",
		"garuda.decide_logic_variant",
		"garuda.reconcile_data_audit",
		"garuda.reconcile_financial_audit",
		"garuda.approve_base_rulebook",
		"garuda.synthesize_rulebook",
		"garuda.docs_ingest",
		"garuda.create_task",
		"garuda.handoff",
		"garuda.resume",
		"garuda.reset_audit_state",
		"garuda.create_workspace",
	}
	mutatingSet := make(map[string]bool, len(mutating))
	for _, m := range mutating {
		mutatingSet[m] = true
	}

	for _, tool := range defaultToolRegistry.portableTools {
		pName := tool["name"].(string)
		canon, ok := portSrv.resolveToolName(pName)
		if !ok {
			t.Fatalf("portable tool %q failed resolution", pName)
		}
		if _, inWhitelist := toolArgWhitelist[canon]; !inWhitelist {
			t.Fatalf("resolved canonical tool %q missing from toolArgWhitelist", canon)
		}
		if mutatingSet[canon] {
			resp, payload := callToolJSON(t, portSrv, pName, map[string]interface{}{})
			if resp.Error != nil {
				t.Fatalf("mutating portable tool %q returned RPC error instead of read-only rejection: %+v", pName, resp.Error)
			}
			if payload["read_only"] != true || payload["status"] != "rejected" || payload["tool"] != pName {
				t.Fatalf("mutating portable tool %q bypassed read-only rejection: %v", pName, payload)
			}
		}
	}

	// Conditional mutating tools must also fail closed via portable names in read-only mode
	for _, tc := range []struct {
		name string
		args map[string]interface{}
	}{
		{"garuda_talon_verify_edit", map[string]interface{}{"save_to_ledger": true}},
		{"garuda_criticality_tiers", map[string]interface{}{"surface_name": "Payment"}},
	} {
		resp, payload := callToolJSON(t, portSrv, tc.name, tc.args)
		if resp.Error != nil || payload["read_only"] != true {
			b, _ := json.Marshal(resp)
			t.Fatalf("%s did not reject mutation in read-only mode: %s", tc.name, string(b))
		}
	}
}
