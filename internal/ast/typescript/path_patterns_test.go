// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package typescript

import (
	"reflect"
	"testing"
)

// tsconfig "paths" patterns are tried longest first, and patterns of equal
// length in a fixed order, so an import that matches two of them resolves
// the same way on every run.
func TestSortedPathPatternsIsStable(t *testing.T) {
	paths := map[string][]string{
		"@/*":        {"./src/*"},
		"@ui/*":      {"./ui/*"},
		"@db/*":      {"./db/*"},
		"@/lib/*":    {"./src/lib/*"},
		"@app/core":  {"./core"},
		"@app/types": {"./types"},
	}
	want := []string{"@app/types", "@app/core", "@/lib/*", "@db/*", "@ui/*", "@/*"}
	for i := 0; i < 50; i++ {
		if got := SortedPathPatterns(paths); !reflect.DeepEqual(got, want) {
			t.Fatalf("run %d: %v, want %v", i, got, want)
		}
	}
}
