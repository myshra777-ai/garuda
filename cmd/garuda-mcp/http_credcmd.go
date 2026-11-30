// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"flag"
	"fmt"
	"io"
	"strings"
)

// runCredentialCommand implements `garuda-mcp keys create` and
// `garuda-mcp oauth-client create`. Both sign with the same secret as the
// HTTP server (GARUDA_MCP_HTTP_SECRET or ~/.garuda/mcp-http-secret).
func runCredentialCommand(args []string, stdout, stderr io.Writer) int {
	if len(args) < 2 || args[1] != "create" {
		fmt.Fprintln(stderr, "usage: garuda-mcp keys create --workspace <name> [--days N] [--name label]")
		fmt.Fprintln(stderr, "       garuda-mcp oauth-client create --redirect-uri <url> [--redirect-uri <url>] [--name label] [--public]")
		return 2
	}
	secret, err := loadMCPSecret()
	if err != nil {
		fmt.Fprintln(stderr, "garuda-mcp:", err)
		return 1
	}
	auth := newMCPAuth(secret)
	fs := flag.NewFlagSet(args[0]+" create", flag.ContinueOnError)
	fs.SetOutput(stderr)
	switch args[0] {
	case "keys":
		ws := fs.String("workspace", "", "workspace the key may use (required)")
		tenant := fs.String("tenant", "", "tenant id the key is limited to (optional)")
		days := fs.Int("days", 90, "days until the key expires (0: never)")
		name := fs.String("name", "", "label to recognise the key")
		if err := fs.Parse(args[2:]); err != nil {
			return 2
		}
		if strings.TrimSpace(*ws) == "" {
			fmt.Fprintln(stderr, "garuda-mcp: --workspace is required")
			return 2
		}
		key := auth.newWorkspaceKey(strings.TrimSpace(*ws), strings.TrimSpace(*tenant), *name, *days)
		fmt.Fprintln(stdout, key)
		fmt.Fprintf(stderr, "Workspace key for %q. Send it as \"Authorization: Bearer <key>\". It is shown once; anyone with it can use that workspace's tools.\n", *ws)
		return 0
	case "oauth-client":
		var redirects multiFlag
		fs.Var(&redirects, "redirect-uri", "redirect URI the app gave you (repeatable)")
		name := fs.String("name", "", "the app's name, shown on the consent page")
		public := fs.Bool("public", false, "a public client with no secret (PKCE only)")
		if err := fs.Parse(args[2:]); err != nil {
			return 2
		}
		if len(redirects) == 0 {
			fmt.Fprintln(stderr, "garuda-mcp: at least one --redirect-uri is required")
			return 2
		}
		for _, u := range redirects {
			if !validRedirectURI(u) {
				fmt.Fprintf(stderr, "garuda-mcp: %q must be https, or http on localhost\n", u)
				return 2
			}
		}
		t := &mcpHTTPTransport{auth: auth}
		id, sec := t.registerClient(*name, redirects, *public)
		fmt.Fprintf(stdout, "Client ID:     %s\n", id)
		if sec != "" {
			fmt.Fprintf(stdout, "Client secret: %s\n", sec)
		}
		return 0
	}
	return 2
}

type multiFlag []string

func (m *multiFlag) String() string     { return strings.Join(*m, ",") }
func (m *multiFlag) Set(v string) error { *m = append(*m, v); return nil }
