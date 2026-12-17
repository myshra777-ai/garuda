// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"
)

// Schema budget gate: every advertised byte is paid on each agent turn by
// clients that load tool schemas eagerly. Raise a budget only deliberately,
// with the --schema-costs ledger in the PR description.
const (
	coreToolsetBudgetChars = 9700  // 9,212 at introduction
	fullToolsetBudgetChars = 38000 // 36,425 at introduction
)

func TestToolsetSchemaBudgets(t *testing.T) {
	core := (&MCPServer{toolset: toolsetCore}).toolsForClient()
	full := (&MCPServer{toolset: toolsetFull}).toolsForClient()
	if got := toolListChars(core); got > coreToolsetBudgetChars {
		t.Errorf("core toolset schema is %d chars, budget %d; top costs: %+v", got, coreToolsetBudgetChars, toolSchemaCosts(core)[:3])
	}
	if got := toolListChars(full); got > fullToolsetBudgetChars {
		t.Errorf("full toolset schema is %d chars, budget %d; top costs: %+v", got, fullToolsetBudgetChars, toolSchemaCosts(full)[:3])
	}
	if len(core) != len(coreToolNames) {
		t.Errorf("core toolset advertises %d tools, want %d (a core name is missing from allTools?)", len(core), len(coreToolNames))
	}
	if len(full) != len(allTools) {
		t.Errorf("full toolset advertises %d tools, want all %d", len(full), len(allTools))
	}
}

func TestCoreToolsetPortableNamesAndDispatch(t *testing.T) {
	srv := &MCPServer{toolset: toolsetCore, namingProfile: namingProfilePortable}
	tools := srv.toolsForClient()
	if len(tools) != len(coreToolNames) {
		t.Fatalf("portable core toolset advertises %d tools, want %d", len(tools), len(coreToolNames))
	}
	for _, tool := range tools {
		if name, _ := tool["name"].(string); strings.Contains(name, ".") {
			t.Errorf("portable profile advertised canonical name %q", name)
		}
	}

	resp := (&MCPServer{toolset: toolsetCore}).handleToolsCall(MCPRequest{
		JSONRPC: "2.0", ID: 1, Method: "tools/call",
		Params: map[string]interface{}{"name": "garuda.audit_export", "arguments": map[string]interface{}{}},
	})
	if resp.Error == nil || !strings.Contains(resp.Error.Message, "GARUDA_MCP_TOOLSET=full") {
		t.Fatalf("core toolset dispatched a tool it does not advertise: %+v", resp)
	}
}

func TestToolsetParsing(t *testing.T) {
	t.Setenv("GARUDA_MCP_TOOLSET", "core")
	if ts, err := resolveToolset(nil); err != nil || ts != toolsetCore {
		t.Fatalf("env core = (%q, %v)", ts, err)
	}
	if ts, err := resolveToolset([]string{"--toolset=full"}); err != nil || ts != toolsetFull {
		t.Fatalf("flag overrides env = (%q, %v)", ts, err)
	}
	if _, err := resolveToolset([]string{"--toolset", "tiny"}); err == nil {
		t.Fatal("unknown toolset accepted")
	}
	t.Setenv("GARUDA_MCP_TOOLSET", "")
	if (&MCPServer{}).activeToolset() != toolsetFull {
		t.Fatal("default toolset must stay full")
	}
}
