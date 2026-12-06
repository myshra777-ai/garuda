// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package knowledge

import "testing"

func TestNormalizeLayerToken(t *testing.T) {
	cases := map[string]string{
		"`internal/store/`":  "internal/store",
		"./controllers":      "controllers",
		"repository":         "repository",
		"Its warehouse type": "",
		"":                   "",
	}
	for in, want := range cases {
		if got := normalizeLayerToken(in); got != want {
			t.Errorf("normalizeLayerToken(%q) = %q, want %q", in, got, want)
		}
	}
}
