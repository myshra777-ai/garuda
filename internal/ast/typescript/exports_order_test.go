// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package typescript

import (
	"encoding/json"
	"reflect"
	"testing"
)

// Wildcard "exports" keys are tried in Node's order — the longest text
// before the "*" first — and the same order on every run. @medusajs/medusa
// maps both "./loaders/*" and "./*", and "./loaders/x" matches both.
func TestMatchingExportPatternsOrder(t *testing.T) {
	exports := map[string]string{
		".":                    "./dist/index.js",
		"./api/*":              "./dist/api/*.js",
		"./loaders/*":          "./dist/loaders/*.js",
		"./loaders/*.js":       "./dist/loaders/*.js",
		"./*":                  "./dist/modules/*.js",
		"./loaders/internal/*": "./dist/loaders/internal/*.js",
	}
	want := []string{"./loaders/*", "./*"}
	for i := 0; i < 50; i++ {
		if got := matchingExportPatterns(exports, "./loaders/x"); !reflect.DeepEqual(got, want) {
			t.Fatalf("run %d: %v, want %v", i, got, want)
		}
	}
	want = []string{"./loaders/internal/*", "./loaders/*", "./*"}
	for i := 0; i < 50; i++ {
		if got := matchingExportPatterns(exports, "./loaders/internal/y"); !reflect.DeepEqual(got, want) {
			t.Fatalf("run %d: %v, want %v", i, got, want)
		}
	}
}

// A conditional export with none of the known conditions picks the same
// file on every run.
func TestPickConditionFallbackIsStable(t *testing.T) {
	raw := json.RawMessage(`{"zeta": "./z.js", "alpha": "./a.js", "mid": "./m.js"}`)
	for i := 0; i < 50; i++ {
		if got := pickCondition(raw); got != "./a.js" {
			t.Fatalf("run %d: %q, want ./a.js", i, got)
		}
	}
}
