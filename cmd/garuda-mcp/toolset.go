// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
)

// The toolset decides which tools tools/list advertises. Coding agents pick
// among every tool they are shown: in the GDP-01 held-out runs, showing the
// 13 core tools instead of all 60 cut billed cost 17% and turns 42% with no
// loss of accuracy. Optional-toolset presets and a schema budget gate are
// adapted from GemBridge (MIT, github.com/mingzi206-gh/GemBridge @ dcf3593,
// gateway/mcp/schemas.py); no code was copied.
type toolset string

const (
	toolsetFull toolset = "full"
	toolsetCore toolset = "core"
)

var coreToolNames = map[string]bool{
	"garuda.find_entity":       true,
	"garuda.neighbors":         true,
	"garuda.get_impact":        true,
	"garuda.blast_radius":      true,
	"garuda.implementers":      true,
	"garuda.inspect":           true,
	"garuda.snippet":           true,
	"garuda.preflight_bundle":  true,
	"garuda.talon_pre_edit":    true,
	"garuda.talon_verify_edit": true,
	"garuda.create_task":       true,
	"garuda.handoff":           true,
	"garuda.resume":            true,
}

func parseToolset(raw string) (toolset, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "full":
		return toolsetFull, nil
	case "core":
		return toolsetCore, nil
	default:
		return "", fmt.Errorf("unsupported toolset %q (expected full or core)", raw)
	}
}

func resolveToolset(args []string) (toolset, error) {
	ts, err := parseToolset(os.Getenv("GARUDA_MCP_TOOLSET"))
	if err != nil {
		return "", err
	}
	for i := 0; i < len(args); i++ {
		if args[i] == "--toolset" && i+1 < len(args) {
			return parseToolset(args[i+1])
		}
		if strings.HasPrefix(args[i], "--toolset=") {
			return parseToolset(strings.TrimPrefix(args[i], "--toolset="))
		}
	}
	return ts, nil
}

func (s *MCPServer) activeToolset() toolset {
	if s != nil && s.toolset != "" {
		return s.toolset
	}
	if ts, err := parseToolset(os.Getenv("GARUDA_MCP_TOOLSET")); err == nil {
		return ts
	}
	return toolsetFull
}

// toolAdvertised reports whether a canonical tool name is in the active toolset.
func (s *MCPServer) toolAdvertised(canonical string) bool {
	return s.activeToolset() == toolsetFull || coreToolNames[canonical]
}

func filterToolset(tools []map[string]interface{}, keep func(string) bool) []map[string]interface{} {
	out := make([]map[string]interface{}, 0, len(tools))
	for _, t := range tools {
		if name, _ := t["name"].(string); keep(name) {
			out = append(out, t)
		}
	}
	return out
}

type toolSchemaCost struct {
	Name      string `json:"name"`
	Chars     int    `json:"chars"`
	EstTokens int    `json:"est_tokens"`
	Core      bool   `json:"core"`
}

// toolSchemaCosts lists each advertised tool's compact-JSON definition size,
// largest first, so slimming work targets the tools that cost the most.
// Tokens are estimated at 4 characters per token.
func toolSchemaCosts(tools []map[string]interface{}) []toolSchemaCost {
	rows := make([]toolSchemaCost, 0, len(tools))
	for _, t := range tools {
		b, err := json.Marshal(t)
		if err != nil {
			continue
		}
		name, _ := t["name"].(string)
		rows = append(rows, toolSchemaCost{Name: name, Chars: len(b), EstTokens: (len(b) + 3) / 4, Core: coreToolNames[name]})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Chars != rows[j].Chars {
			return rows[i].Chars > rows[j].Chars
		}
		return rows[i].Name < rows[j].Name
	})
	return rows
}

func toolListChars(tools []map[string]interface{}) int {
	b, _ := json.Marshal(tools)
	return len(b)
}
