// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInspectMCPClients_AntigravityAndExistingClients(t *testing.T) {
	home := t.TempDir()
	wd := t.TempDir()

	// 1. Antigravity configured WITHOUT portable naming -> WARN & healthy=false
	agyDir := filepath.Join(home, ".gemini", "config")
	if err := os.MkdirAll(agyDir, 0o755); err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(agyDir, "mcp_config.json")
	_ = os.WriteFile(cfgPath, []byte(`{"mcpServers":{"garuda":{"command":"/bin/garuda-mcp","env":{"GARUDA_WORKSPACE":"w"}}}}`), 0o644)

	chk, healthy := inspectMCPClients(wd, home)
	if healthy || chk.Status != "WARN" || !strings.Contains(chk.Detail, "lacks portable tool naming") {
		t.Fatalf("expected unhealthy WARN for non-portable Antigravity config, got healthy=%v check=%+v", healthy, chk)
	}

	// 2. Antigravity configured WITH portable naming + Codex present -> PASS & healthy=true
	_ = os.WriteFile(cfgPath, []byte(`{"mcpServers":{"garuda":{"command":"/bin/garuda-mcp","env":{"GARUDA_MCP_TOOL_NAMING":"portable"}}}}`), 0o644)
	_ = os.MkdirAll(filepath.Join(home, ".codex"), 0o755)
	_ = os.WriteFile(filepath.Join(home, ".codex", "config.toml"), []byte("[mcp_servers.garuda]\ncommand = \"/bin/garuda-mcp\"\n"), 0o644)

	chk, healthy = inspectMCPClients(wd, home)
	if !healthy || chk.Status != "PASS" || !strings.Contains(chk.Detail, "Antigravity") || !strings.Contains(chk.Detail, "profile=portable") || !strings.Contains(chk.Detail, "Codex") {
		t.Fatalf("expected PASS with Antigravity portable + Codex, got healthy=%v check=%+v", healthy, chk)
	}
	if strings.Contains(chk.Detail, "Cursor") || strings.Contains(chk.Detail, "Claude Code") {
		t.Fatalf("doctor falsely reported unconfigured clients: %s", chk.Detail)
	}
}

func TestInspectTalonHooks_HonestPresenceCheck(t *testing.T) {
	wd := t.TempDir()
	_ = os.MkdirAll(filepath.Join(wd, ".garuda"), 0o755)
	_ = os.MkdirAll(filepath.Join(wd, ".cursor"), 0o755)
	_ = os.WriteFile(filepath.Join(wd, ".garuda", "TALON_CONTRACT.md"), []byte("# contract"), 0o644)
	_ = os.WriteFile(filepath.Join(wd, ".cursor", "mcp.json"), []byte("{}"), 0o644)

	chk := inspectTalonHooks(wd)
	if chk.Status != "PASS" {
		t.Fatalf("expected PASS, got %+v", chk)
	}
	if !strings.Contains(chk.Detail, "not present:") || !strings.Contains(chk.Detail, ".claude/settings.json") {
		t.Fatalf("expected absent .claude/settings.json to be reported honestly in detail, got: %s", chk.Detail)
	}
}
