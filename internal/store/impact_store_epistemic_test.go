// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package store

import "testing"

func TestEdgeEpistemicClass(t *testing.T) {
	cases := []struct{ class, method, want string }{
		{"OBSERVATION", "GO_TYPES", "OBSERVATION"},
		{"OBSERVED_CODE", "AST_EXACT", "OBSERVATION"},
		{"", "IMPORT_RESOLUTION", "OBSERVATION"},
		{"OBSERVATION", "HEURISTIC", "INFERENCE"},
		{"OBSERVATION", "graph_derived", "INFERENCE"},
		{"INFERRED", "AST_EXACT", "INFERENCE"},
		{"", "", "OBSERVATION"},
	}
	for _, c := range cases {
		if got := EdgeEpistemicClass(c.class, c.method); got != c.want {
			t.Errorf("EdgeEpistemicClass(%q, %q) = %s, want %s", c.class, c.method, got, c.want)
		}
	}
}
