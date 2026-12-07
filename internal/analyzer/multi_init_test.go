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

func TestMultipleInitFunctionsPreserved(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/multiinit\n\ngo 1.21\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a.go"), []byte("package multiinit\n\nfunc init() { panic(\"a\") }\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "b.go"), []byte("package multiinit\n\nfunc init() { panic(\"b\") }\n"), 0644); err != nil {
		t.Fatal(err)
	}
	wsCtx, err := DiscoverWorkspace(dir)
	if err != nil {
		t.Fatalf("DiscoverWorkspace failed: %v", err)
	}
	res, err := AnalyzeWorkspace(context.Background(), wsCtx)
	if err != nil {
		t.Fatalf("AnalyzeWorkspace failed: %v", err)
	}
	initCount := 0
	seenIDs := map[string]bool{}
	for _, e := range res.Entities {
		if e.Kind == KindFunction && strings.HasPrefix(e.Name, "init@") {
			initCount++
			seenIDs[e.ID] = true
		}
	}
	if initCount != 2 || len(seenIDs) != 2 {
		t.Fatalf("expected 2 distinct init() entities, got count=%d uniqueIDs=%d", initCount, len(seenIDs))
	}
}
