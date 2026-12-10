// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestHandlePRBrief_RejectsEscapingExplicitFiles(t *testing.T) {
	srv := getTestMCPServer(t)
	tenantID := uuid.MustParse("e1e1e1e1-e1e1-4e1e-8e1e-e1e1e1e1e1e1")
	cleanupTenantFixtures(t, srv, tenantID)
	t.Cleanup(func() { cleanupTenantFixtures(t, srv, tenantID) })

	wsName := "pr-brief-containment-test"
	seedTenantWorkspace(t, srv, tenantID, wsName)
	t.Setenv("GARUDA_TENANT_ID", tenantID.String())
	t.Setenv("GARUDA_WORKSPACE", wsName)

	repo := t.TempDir()
	outside := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, "pkg"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside, "secret.go"), []byte("package secret\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(repo, "escape")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GARUDA_MCP_ALLOWED_ROOTS", repo)

	cases := []string{
		"../etc/passwd",
		"pkg/../../etc/passwd",
		"/etc/passwd",
		filepath.Join(outside, "secret.go"),
		"escape/secret.go",
		"escape/nonexistent.go",
	}
	for _, badFile := range cases {
		res, err := srv.handlePRBrief(map[string]interface{}{
			"tenant_id": tenantID.String(),
			"workspace": wsName,
			"repo_dir":  repo,
			"files":     badFile,
		})
		if err != nil {
			t.Fatalf("handlePRBrief(%q) unexpected error: %v", badFile, err)
		}
		m, ok := res.(map[string]interface{})
		if !ok {
			t.Fatalf("handlePRBrief(%q) returned %T, want map", badFile, res)
		}
		if status, _ := m["status"].(string); status != "rejected" {
			t.Errorf("handlePRBrief(%q) status = %q (map=%v), want \"rejected\"", badFile, status, m)
		}
		if reason, _ := m["reason"].(string); !strings.Contains(reason, "escapes repository root") {
			t.Errorf("handlePRBrief(%q) reason = %q, want escape explanation", badFile, reason)
		}
	}
}
