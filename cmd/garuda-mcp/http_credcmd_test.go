// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestCredentialCommands(t *testing.T) {
	t.Setenv("GARUDA_MCP_HTTP_SECRET", "0123456789abcdef0123456789abcdef-cmd-secret")
	var out, errb bytes.Buffer
	if code := runCredentialCommand([]string{"keys", "create", "--workspace", "acme", "--days", "7"}, &out, &errb); code != 0 {
		t.Fatalf("keys create: %d %s", code, errb.String())
	}
	secret, _ := loadMCPSecret()
	if id, ok := newMCPAuth(secret).identityFor(strings.TrimSpace(out.String())); !ok || id.Workspace != "acme" {
		t.Fatalf("printed key does not verify: %q", out.String())
	}
	out.Reset()
	if code := runCredentialCommand([]string{"oauth-client", "create", "--redirect-uri", "https://gemini.example/cb", "--name", "Gemini"}, &out, &errb); code != 0 {
		t.Fatalf("oauth-client create: %d %s", code, errb.String())
	}
	if !strings.Contains(out.String(), "Client ID:") || !strings.Contains(out.String(), "Client secret:") {
		t.Fatalf("output %q", out.String())
	}
	if code := runCredentialCommand([]string{"keys", "create"}, &out, &errb); code == 0 {
		t.Error("missing --workspace accepted")
	}
	if code := runCredentialCommand([]string{"oauth-client", "create", "--redirect-uri", "http://evil.example/cb"}, &out, &errb); code == 0 {
		t.Error("non-https redirect accepted")
	}
}
