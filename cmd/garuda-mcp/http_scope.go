// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"os"
	"strings"
)

// mcpScope pins an MCP server (HTTP or stdio) to one tenant and a set of
// workspaces so tool arguments can never expand authenticated scope.
//
// Precedence & defaults (GAR56-SEC-001 fail-closed):
//   - Tenant: GARUDA_MCP_HTTP_TENANT_ID -> GARUDA_MCP_TENANT_SCOPE ->
//     GARUDA_TENANT_ID (enforced by default unless GARUDA_MCP_ALLOW_UNSCOPED_STDIO
//     or GARUDA_MCP_ALLOW_MULTI_TENANT is explicitly truthy).
//   - Workspaces: GARUDA_MCP_HTTP_WORKSPACES -> GARUDA_MCP_WORKSPACES ->
//     GARUDA_WORKSPACE (enforced by default unless
//     GARUDA_MCP_ALLOW_UNSCOPED_STDIO or GARUDA_MCP_ALLOW_MULTI_WORKSPACE is
//     truthy, or workspaces allowlist is "*").
type mcpScope struct {
	tenantID   string
	workspaces []string
}

func envFlagTrue(name string) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(name))) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

func scopeFromEnv() *mcpScope {
	allowUnscoped := envFlagTrue("GARUDA_MCP_ALLOW_UNSCOPED_STDIO")
	tid := strings.TrimSpace(os.Getenv("GARUDA_MCP_HTTP_TENANT_ID"))
	if tid == "" {
		tid = strings.TrimSpace(os.Getenv("GARUDA_MCP_TENANT_SCOPE"))
	}
	if tid == "" && !allowUnscoped && !envFlagTrue("GARUDA_MCP_ALLOW_MULTI_TENANT") {
		tid = strings.TrimSpace(os.Getenv("GARUDA_TENANT_ID"))
	}
	sc := &mcpScope{tenantID: tid}
	rawWs := os.Getenv("GARUDA_MCP_HTTP_WORKSPACES")
	if strings.TrimSpace(rawWs) == "" {
		rawWs = os.Getenv("GARUDA_MCP_WORKSPACES")
	}
	if strings.TrimSpace(rawWs) == "" && !allowUnscoped && !envFlagTrue("GARUDA_MCP_ALLOW_MULTI_WORKSPACE") {
		rawWs = os.Getenv("GARUDA_WORKSPACE")
	}
	if strings.TrimSpace(rawWs) != "*" {
		for _, w := range strings.Split(rawWs, ",") {
			if w = strings.TrimSpace(w); w != "" {
				sc.workspaces = append(sc.workspaces, w)
			}
		}
	}
	if sc.tenantID == "" && len(sc.workspaces) == 0 {
		return nil
	}
	return sc
}

// apply fills in the pinned tenant and workspace when the caller gave none,
// and refuses a different one.
func (sc *mcpScope) apply(args map[string]interface{}) error {
	if sc == nil {
		return nil
	}
	if sc.tenantID != "" {
		got, _ := args["tenant_id"].(string)
		got = strings.TrimSpace(got)
		if got != "" && !strings.EqualFold(got, sc.tenantID) {
			return fmt.Errorf("tenant_id %q is not allowed on this server", got)
		}
		args["tenant_id"] = sc.tenantID
	}
	if len(sc.workspaces) > 0 {
		got, _ := args["workspace"].(string)
		got = strings.TrimSpace(got)
		if got == "" {
			args["workspace"] = sc.workspaces[0]
			return nil
		}
		for _, w := range sc.workspaces {
			if got == w {
				return nil
			}
		}
		return fmt.Errorf("workspace %q is not allowed on this server", got)
	}
	return nil
}
