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

// Each init()'s non-call uses (REFERENCES) must come from that init's own
// entity, not from a "<pkg>.init" key that no longer names an entity.
func TestMultipleInitReferencesAttached(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"go.mod": "module example.com/initrefs\n\ngo 1.21\n",
		"t.go":   "package initrefs\n\ntype Plugin struct{ Name string }\n\nvar registry []Plugin\n",
		"a.go":   "package initrefs\n\nfunc init() { registry = append(registry, Plugin{Name: \"a\"}) }\n",
		"b.go":   "package initrefs\n\nfunc init() { registry = append(registry, Plugin{Name: \"b\"}) }\n",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	wsCtx, err := DiscoverWorkspace(dir)
	if err != nil {
		t.Fatalf("DiscoverWorkspace failed: %v", err)
	}
	res, err := AnalyzeWorkspace(context.Background(), wsCtx)
	if err != nil {
		t.Fatalf("AnalyzeWorkspace failed: %v", err)
	}
	fromInit := map[string]bool{}
	for _, r := range res.Relationships {
		if r.From == "example.com/initrefs.init" {
			t.Fatalf("relationship %s %s -> %s comes from the undisambiguated init key", r.Type, r.From, r.To)
		}
		if strings.HasPrefix(r.From, "example.com/initrefs.init@") && r.Type == string(RelReferences) && strings.HasSuffix(r.To, ".Plugin") {
			fromInit[r.From] = true
		}
	}
	if len(fromInit) != 2 {
		t.Fatalf("expected a Plugin REFERENCES edge from each of the 2 init() functions, got %d: %v", len(fromInit), fromInit)
	}
}

// TestInitNamesStableAcrossLineShifts verifies that init() entity names use
// file-local ordinal numbering (init@a.go#1, init@a.go#2) so inserting lines
// above an init() does not change its canonical name or UUID.
func TestInitNamesStableAcrossLineShifts(t *testing.T) {
	analyzeWith := func(aBody string) map[string]string {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/initstable\n\ngo 1.21\n"), 0644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "a.go"), []byte(aBody), 0644); err != nil {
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
		out := map[string]string{}
		for _, e := range res.Entities {
			if e.Kind == KindFunction && strings.HasPrefix(e.Name, "init@") {
				out[e.Name] = e.ID
			}
		}
		return out
	}

	v1 := analyzeWith("package initstable\n\nfunc init() { println(1) }\nfunc init() { println(2) }\n")
	v2 := analyzeWith("package initstable\n\n// comment line 1\n// comment line 2\n// comment line 3\n\nfunc init() { println(1) }\n\n// gap\nfunc init() { println(2) }\n")

	for _, want := range []string{"init@a.go#1", "init@a.go#2"} {
		if v1[want] == "" {
			t.Fatalf("v1 missing expected ordinal init entity %q; got %v", want, v1)
		}
		if v1[want] != v2[want] {
			t.Fatalf("init entity %q ID changed after line shift: v1=%s v2=%s", want, v1[want], v2[want])
		}
	}
}
