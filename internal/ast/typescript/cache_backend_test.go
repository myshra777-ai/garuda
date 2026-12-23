// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package typescript

import (
	"bytes"
	"encoding/gob"
	"os"
	"path/filepath"
	"testing"
)

// An entry written by the other parser backend must never be served: the two
// backends disagree on some sources, and they share one cache directory.
func TestModuleCacheIsKeyedByParserBackend(t *testing.T) {
	cacheRoot := t.TempDir()
	t.Setenv("GARUDA_CACHE_DIR", cacheRoot)
	t.Setenv("GARUDA_DISABLE_CACHE", "")

	root := t.TempDir()
	file := filepath.Join(root, "demo.test.cjs")
	src := []byte("const scratch = t => {\n  return t;\n};\nfunction tour() {}\n")
	if err := os.WriteFile(file, src, 0o644); err != nil {
		t.Fatal(err)
	}

	other := "tree-sitter"
	if tsParserBackend == other {
		other = "fallback"
	}
	stale := Module{Path: file, Module: "demo.test", Functions: []Function{{Name: "tour"}}}
	var buf bytes.Buffer
	if err := gob.NewEncoder(&buf).Encode(stale); err != nil {
		t.Fatal(err)
	}
	foreign := moduleCachePathFor(other, astCacheDir(), root, "demo.test.cjs", "demo.test", src)
	if err := os.MkdirAll(filepath.Dir(foreign), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(foreign, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	if foreign == moduleCachePath(astCacheDir(), root, "demo.test.cjs", "demo.test", src) {
		t.Fatalf("both parser backends map %s to the same cache entry", file)
	}
	if _, hit, _ := ReadCachedModule(root, file, "demo.test", src); hit {
		t.Fatalf("served a module cached by the %s backend to the %s backend", other, tsParserBackend)
	}
}
