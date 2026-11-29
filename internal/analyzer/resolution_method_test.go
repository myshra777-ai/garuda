// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package analyzer

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// Every ResolutionMethod the analyzer emits must be allowed by the claims
// table's check constraint, or saving a graph fails with SQLSTATE 23514
// (as "DECLARED_METHODS" did on openmeterio/openmeter). The constraint is
// defined by the newest migration that recreates it.
func TestResolutionMethodsAllowedBySchema(t *testing.T) {
	migs, err := filepath.Glob("../../migrations/*.sql")
	if err != nil || len(migs) == 0 {
		t.Skip("migrations not found")
	}
	sort.Strings(migs)
	var constraint string
	for _, m := range migs {
		b, err := os.ReadFile(m)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "claims_resolution_method_check") && strings.Contains(string(b), "resolution_method IN") {
			constraint = string(b)
		}
	}
	if constraint == "" {
		t.Skip("no claims_resolution_method_check migration found")
	}
	start := strings.Index(constraint, "resolution_method IN")
	allowed := map[string]bool{}
	for _, m := range regexp.MustCompile(`'([A-Z_]+)'`).FindAllStringSubmatch(constraint[start:], -1) {
		allowed[m[1]] = true
	}

	srcs, _ := filepath.Glob("*.go")
	used := regexp.MustCompile(`(?:ResolutionMethod:\s*|method\s*=\s*|method\s*:=\s*)"([A-Z_]+)"`)
	for _, f := range srcs {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range used.FindAllStringSubmatch(string(b), -1) {
			if !allowed[m[1]] {
				t.Errorf("%s emits ResolutionMethod %q, which the claims check constraint does not allow", f, m[1])
			}
		}
	}
}
