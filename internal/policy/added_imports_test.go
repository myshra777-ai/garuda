// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package policy

import "testing"

func TestImportAdded(t *testing.T) {
	f := &DiffScopeFilter{OnlyNetNew: true, AddedImports: map[string]bool{
		"github.com/acme/app/internal/api": true, "polar.models": true, "../routers/apiV1Router": true,
	}}
	for target, want := range map[string]bool{
		"api": true, "uuid": false, "polar.models": true, "models": true, "src/routers": true, "controllers": false,
	} {
		if got := f.ImportAdded(target); got != want {
			t.Errorf("ImportAdded(%q) = %v, want %v", target, got, want)
		}
	}
	if !(&DiffScopeFilter{OnlyNetNew: true}).ImportAdded("uuid") {
		t.Errorf("untracked imports (nil set) must count every target as added")
	}
	if (&DiffScopeFilter{OnlyNetNew: true, AddedImports: map[string]bool{}}).ImportAdded("uuid") {
		t.Errorf("a diff that adds no import adds no import violation")
	}
}
