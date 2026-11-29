// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package api

import (
	"regexp"
	"testing"
)

// TestDashboardJS_GraphGlobalsDefined guards the shared names the
// Architecture Map and Docs & Rules graph depend on. When the colour
// palette was removed by mistake, getCommunityColor threw a
// ReferenceError, the graph loader caught it and both views rendered
// "No architecture data available" even though the API returned data.
func TestDashboardJS_GraphGlobalsDefined(t *testing.T) {
	src, err := staticFS.ReadFile("static/dashboard.js")
	if err != nil {
		t.Fatalf("read embedded dashboard.js: %v", err)
	}
	for _, name := range []string{"communityPalette", "getCommunityColor", "buildCommunitiesList", "loadArchitecture"} {
		decl := regexp.MustCompile(`(?m)^\s*(var|let|const|function|async function)\s+` + name + `\b`)
		if !decl.Match(src) {
			t.Errorf("dashboard.js uses %s but no longer declares it", name)
		}
	}
}
