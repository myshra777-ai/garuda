// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"os"
	"regexp"
	"strings"
)

type toolNamingProfile string

const (
	namingProfileCanonical toolNamingProfile = "canonical"
	namingProfilePortable  toolNamingProfile = "portable"

	// Antigravity/Gemini/OpenAI validators require ^[a-zA-Z0-9_-]{1,64}$ on
	// client-prefixed names such as mcp_<server>_<tool>. Keeping portable
	// tool names <= 48 chars reserves headroom for up to 16-char client prefixes.
	maxPortableToolNameLen = 48
)

var portableToolNameRe = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)

type toolNamingRegistry struct {
	canonicalTools      []map[string]interface{}
	portableTools       []map[string]interface{}
	canonicalSet        map[string]bool
	portableToCanonical map[string]string
	canonicalToPortable map[string]string
}

var defaultToolRegistry = mustBuildToolNamingRegistry(allTools)

func parseToolNamingProfile(raw string) (toolNamingProfile, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "canonical", "dotted":
		return namingProfileCanonical, nil
	case "portable", "underscore", "antigravity":
		return namingProfilePortable, nil
	default:
		return "", fmt.Errorf("unsupported tool naming profile %q (expected canonical or portable)", raw)
	}
}

func resolveToolNamingProfile(args []string) (toolNamingProfile, error) {
	profile, err := parseToolNamingProfile(os.Getenv("GARUDA_MCP_TOOL_NAMING"))
	if err != nil {
		return "", err
	}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--tool-naming" {
			if i+1 >= len(args) {
				return "", fmt.Errorf("--tool-naming requires a value (canonical or portable)")
			}
			i++
			return parseToolNamingProfile(args[i])
		}
		if strings.HasPrefix(arg, "--tool-naming=") {
			return parseToolNamingProfile(strings.TrimPrefix(arg, "--tool-naming="))
		}
	}
	return profile, nil
}

func toPortableToolName(canonical string) string {
	return strings.ReplaceAll(canonical, ".", "_")
}

func cloneToolSchemaEntry(src map[string]interface{}, newName string) map[string]interface{} {
	cloned := make(map[string]interface{}, len(src))
	for k, v := range src {
		cloned[k] = v
	}
	cloned["name"] = newName
	return cloned
}

func buildToolNamingRegistry(tools []map[string]interface{}) (*toolNamingRegistry, error) {
	reg := &toolNamingRegistry{
		canonicalTools:      tools,
		portableTools:       make([]map[string]interface{}, 0, len(tools)),
		canonicalSet:        make(map[string]bool, len(tools)),
		portableToCanonical: make(map[string]string, len(tools)),
		canonicalToPortable: make(map[string]string, len(tools)),
	}
	for i, tool := range tools {
		canon, _ := tool["name"].(string)
		canon = strings.TrimSpace(canon)
		if canon == "" {
			return nil, fmt.Errorf("tool entry %d has empty canonical name", i)
		}
		if reg.canonicalSet[canon] {
			return nil, fmt.Errorf("duplicate canonical tool name %q", canon)
		}
		reg.canonicalSet[canon] = true

		portable := toPortableToolName(canon)
		if !portableToolNameRe.MatchString(portable) {
			return nil, fmt.Errorf("portable tool name %q (from %q) violates ^[a-zA-Z0-9_-]{1,64}$", portable, canon)
		}
		if len(portable) > maxPortableToolNameLen {
			return nil, fmt.Errorf("portable tool name %q (len=%d) exceeds %d-char client-prefix safety budget", portable, len(portable), maxPortableToolNameLen)
		}
		if prev, exists := reg.portableToCanonical[portable]; exists {
			return nil, fmt.Errorf("portable tool name collision: %q and %q both map to %q", prev, canon, portable)
		}

		reg.portableToCanonical[portable] = canon
		reg.canonicalToPortable[canon] = portable
		reg.portableTools = append(reg.portableTools, cloneToolSchemaEntry(tool, portable))
	}
	return reg, nil
}

func mustBuildToolNamingRegistry(tools []map[string]interface{}) *toolNamingRegistry {
	reg, err := buildToolNamingRegistry(tools)
	if err != nil {
		panic(fmt.Sprintf("invalid MCP tool naming registry: %v", err))
	}
	return reg
}

func (s *MCPServer) activeNamingProfile() toolNamingProfile {
	if s != nil && s.namingProfile != "" {
		return s.namingProfile
	}
	if prof, err := parseToolNamingProfile(os.Getenv("GARUDA_MCP_TOOL_NAMING")); err == nil {
		return prof
	}
	return namingProfileCanonical
}

func (s *MCPServer) toolsForClient() []map[string]interface{} {
	if s.activeNamingProfile() == namingProfilePortable {
		if s.activeToolset() == toolsetFull {
			return defaultToolRegistry.portableTools
		}
		return filterToolset(defaultToolRegistry.portableTools, func(name string) bool {
			return s.toolAdvertised(defaultToolRegistry.portableToCanonical[name])
		})
	}
	if s.activeToolset() == toolsetFull {
		return defaultToolRegistry.canonicalTools
	}
	return filterToolset(defaultToolRegistry.canonicalTools, s.toolAdvertised)
}

func (s *MCPServer) resolveToolName(requested string) (string, bool) {
	if s.activeNamingProfile() == namingProfilePortable {
		canon, ok := defaultToolRegistry.portableToCanonical[requested]
		return canon, ok
	}
	if defaultToolRegistry.canonicalSet[requested] {
		return requested, true
	}
	return "", false
}

func (s *MCPServer) formatToolName(canonical string) string {
	if s.activeNamingProfile() == namingProfilePortable {
		if portable, ok := defaultToolRegistry.canonicalToPortable[canonical]; ok {
			return portable
		}
		return toPortableToolName(canonical)
	}
	return canonical
}

func (s *MCPServer) promptName() string {
	if s.activeNamingProfile() == namingProfilePortable {
		return "garuda_architectural_contract"
	}
	return "garuda.architectural_contract"
}
