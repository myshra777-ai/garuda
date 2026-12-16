// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"
)

func TestUnknownToolArgumentIsRejectedWithAcceptedList(t *testing.T) {
	srv := &MCPServer{}
	resp := srv.handleToolsCall(MCPRequest{
		JSONRPC: "2.0", ID: 1, Method: "tools/call",
		Params: map[string]interface{}{
			"name":      "garuda.find_entity",
			"arguments": map[string]interface{}{"query": "PackageCache"},
		},
	})
	if resp.Error == nil {
		t.Fatalf("find_entity accepted an unknown argument: %+v", resp.Result)
	}
	for _, want := range []string{"query", "name_pattern", "file_path_contains"} {
		if !strings.Contains(resp.Error.Message, want) {
			t.Errorf("error %q does not mention %q", resp.Error.Message, want)
		}
	}
}

// Every argument a tool declares or a handler reads must stay accepted,
// otherwise the gate would reject calls that work today.
func TestDeclaredAndWhitelistedArgumentsAreAccepted(t *testing.T) {
	for _, tool := range allTools {
		name := tool["name"].(string)
		args := map[string]interface{}{"agent_id": "a"}
		if schema, ok := tool["inputSchema"].(map[string]interface{}); ok {
			if props, ok := schema["properties"].(map[string]interface{}); ok {
				for k := range props {
					args[k] = nil
				}
			}
		}
		for _, k := range toolArgWhitelist[name] {
			args[k] = nil
		}
		if unknown, _ := unknownToolArgs(name, args); len(unknown) > 0 {
			t.Errorf("%s rejects its own arguments %v", name, unknown)
		}
	}
	if unknown, _ := unknownToolArgs("garuda.resume", map[string]interface{}{"acknowledge_drift": true}); len(unknown) > 0 {
		t.Errorf("resume must accept acknowledge_drift, got unknown %v", unknown)
	}
}
