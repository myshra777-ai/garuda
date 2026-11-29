// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"
)

// verify_claim and explain_claim join two entities (e1, e2). An unqualified
// package column there is ambiguous, the query fails, and every claim read
// as NOT_IN_GRAPH.
func TestExcludeFixturesSQLQualifiesPackageColumn(t *testing.T) {
	for col, wantPkg := range map[string]string{
		"e.file_path":  "e.package",
		"e1.file_path": "e1.package",
		"ef.file_path": "ef.package",
		"file_path":    "package",
	} {
		got := ExcludeFixturesSQL(col, false)
		if !strings.Contains(got, "COALESCE("+wantPkg+", '')") {
			t.Errorf("ExcludeFixturesSQL(%q) does not filter %s: %s", col, wantPkg, got)
		}
		if strings.Contains(col, ".") && strings.Contains(got, "COALESCE(package,") {
			t.Errorf("ExcludeFixturesSQL(%q) uses an unqualified package column: %s", col, got)
		}
	}
	if ExcludeFixturesSQL("e.file_path", true) != "" {
		t.Error("includeFixtures=true must add no filter")
	}
}
