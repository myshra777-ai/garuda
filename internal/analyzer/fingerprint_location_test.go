// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package analyzer

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The same commit analyzed from two checkout directories must report the same
// graph fingerprint, while a shared package cache must still hand each checkout
// entities that point at its own files.
func TestGraphFingerprintIndependentOfCheckoutRoot(t *testing.T) {
	files := map[string]string{
		"go.mod":       "module example.com/fp\n\ngo 1.22\n",
		"a/a.go":       "package a\n\nfunc A() int { return 1 }\n",
		"main/main.go": "package main\n\nimport \"example.com/fp/a\"\n\nfunc main() { _ = a.A() }\n",
	}
	write := func(root string) {
		for name, body := range files {
			p := filepath.Join(root, name)
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	rootA := filepath.Join(t.TempDir(), "checkout-one")
	rootB := filepath.Join(t.TempDir(), "elsewhere", "checkout-two")
	write(rootA)
	write(rootB)

	cache := NewMemoryPackageCache()
	analyze := func(root string) *Result {
		ws, err := DiscoverWorkspace(root)
		if err != nil {
			t.Fatalf("DiscoverWorkspace(%s): %v", root, err)
		}
		res, err := AnalyzeWorkspaceWithOptions(context.Background(), ws, WorkspaceAnalysisOptions{Cache: cache})
		if err != nil {
			t.Fatalf("AnalyzeWorkspace(%s): %v", root, err)
		}
		return res
	}

	resA := analyze(rootA)
	resB := analyze(rootB)
	if resA.Fingerprint != resB.Fingerprint {
		t.Fatalf("fingerprint depends on checkout root: %s vs %s", resA.Fingerprint, resB.Fingerprint)
	}
	for _, e := range resB.Entities {
		if strings.HasPrefix(e.File, rootA) {
			t.Fatalf("checkout two received cached entity from checkout one: %s %s", e.Name, e.File)
		}
	}
}
