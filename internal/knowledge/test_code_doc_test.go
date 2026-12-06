// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package knowledge

import "testing"

func TestIsTestCodeDoc(t *testing.T) {
	cases := map[string]bool{
		"tests/antithesis/README.md":                  true,
		"docs/technical/contributing/testing.md":      true,
		"packages/core/__tests__/AGENTS.md":           true,
		"docs/test-guidelines.md":                     true,
		"AGENTS.md":                                   false,
		"server/AGENTS.md":                            false,
		"docs/adr/0004-latest-tests-of-the-system.md": false,
		"docs/contributing/testimonials.md":           false,
		"":                                            false,
	}
	for p, want := range cases {
		if got := isTestCodeDoc(p); got != want {
			t.Errorf("isTestCodeDoc(%q) = %v, want %v", p, got, want)
		}
	}
}
