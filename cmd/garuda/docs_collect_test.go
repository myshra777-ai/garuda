// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"path/filepath"
	"testing"
)

// `garuda docs ingest .` used to find nothing: the walk skipped every
// directory whose name starts with ".", including "." itself.
func TestCollectFilesFromDotAndHiddenRoot(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, ".hidden-root")
	for _, p := range []string{"README.md", "docs/adr/0001.md", ".git/notes.md", "node_modules/x/README.md"} {
		full := filepath.Join(root, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("- The API MUST validate input.\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	files, err := collectFiles(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 {
		t.Fatalf("hidden root: want README.md and docs/adr/0001.md, got %v", files)
	}

	wd, _ := os.Getwd()
	t.Cleanup(func() { _ = os.Chdir(wd) })
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}
	files, err = collectFiles(".")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 {
		t.Fatalf(`"." : want 2 documents, got %v`, files)
	}
}
