// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"os"
	"strings"
)

// mcpScope pins an HTTP server to one tenant and a set of workspaces. A
// bearer token is one credential for the whole server; without a scope, a
// token holder can name any tenant_id or workspace in tool arguments. Set
// GARUDA_MCP_HTTP_TENANT_ID and/or GARUDA_MCP_HTTP_WORKSPACES (comma
// separated) to refuse anything else.
type mcpScope struct {
	tenantID   string
	workspaces []string
}

func scopeFromEnv() *mcpScope {
	sc := &mcpScope{tenantID: strings.TrimSpace(os.Getenv("GARUDA_MCP_HTTP_TENANT_ID"))}
	for _, w := range strings.Split(os.Getenv("GARUDA_MCP_HTTP_WORKSPACES"), ",") {
		if w = strings.TrimSpace(w); w != "" {
			sc.workspaces = append(sc.workspaces, w)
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
