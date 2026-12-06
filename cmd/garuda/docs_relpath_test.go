// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRepoRelativeDocPath(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	doc := filepath.Join(root, "server", "AGENTS.md")
	if err := os.MkdirAll(filepath.Dir(doc), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(doc, []byte("# x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := repoRelativeDocPath(doc); got != "server/AGENTS.md" {
		t.Fatalf("got %q, want server/AGENTS.md", got)
	}
	outside := filepath.Join(t.TempDir(), "notes.md")
	if got := repoRelativeDocPath(outside); got != outside {
		t.Fatalf("a file outside a repository keeps its path: got %q", got)
	}
}
