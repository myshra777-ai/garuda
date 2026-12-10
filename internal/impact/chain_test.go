// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package impact

import (
	"math"
	"testing"
)

func TestNextChainCap_Boundary(t *testing.T) {
	cases := []struct {
		n       int
		wantCap int
		wantOK  bool
	}{
		{0, 1, true},
		{5, 6, true},
		{math.MaxInt - 2, math.MaxInt - 1, true},
		{math.MaxInt - 1, math.MaxInt, true},
		{math.MaxInt, 0, false},
		{-1, 0, false},
	}
	for _, tc := range cases {
		gotCap, gotOK := nextChainCap(tc.n)
		if gotOK != tc.wantOK || (tc.wantOK && gotCap != tc.wantCap) {
			t.Errorf("nextChainCap(%d) = (%d, %v), want (%d, %v)", tc.n, gotCap, gotOK, tc.wantCap, tc.wantOK)
		}
	}
}

func TestGrowChain_AppendsAndRejectsAtBoundary(t *testing.T) {
	chain, ok := growChain([]string{"a", "b"}, "c")
	if !ok {
		t.Fatal("growChain on a small chain should succeed")
	}
	if len(chain) != 3 || chain[2] != "c" {
		t.Errorf("growChain result = %v, want [a b c]", chain)
	}
	if cap(chain) != 3 {
		t.Errorf("growChain capacity = %d, want 3 (exact growth, no over-allocation)", cap(chain))
	}

	// Mutating the returned chain must not alias the input slice.
	original := []string{"x"}
	grown, ok := growChain(original, "y")
	if !ok {
		t.Fatal("growChain should succeed")
	}
	grown[0] = "mutated"
	if original[0] != "x" {
		t.Errorf("growChain aliased the input slice; original = %v", original)
	}
}
