// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package analyzer

import "testing"

// The name-only fallback pairs a struct with an interface only when the
// struct's package is the interface's or imports it. On openmeter an
// unexported one-method Validate interface had 1,070 "implementers" across
// packages that never import it.
func TestStructuralImplementsNeedsImport(t *testing.T) {
	ents := []Entity{
		{Name: "validator", Kind: KindInterface, Package: "m/filters", Methods: []Method{{Name: "Validate"}}},
		{Name: "Same", Kind: KindStruct, Package: "m/filters"},
		{Name: "Validate", Kind: KindMethod, Package: "m/filters", ReceiverType: "Same"},
		{Name: "Importer", Kind: KindStruct, Package: "m/a"},
		{Name: "Validate", Kind: KindMethod, Package: "m/a", ReceiverType: "*Importer"},
		{Name: "Stranger", Kind: KindStruct, Package: "m/b"},
		{Name: "Validate", Kind: KindMethod, Package: "m/b", ReceiverType: "Stranger"},
		{Name: "Cached", Kind: KindStruct, Package: "m/c"},
		{Name: "Validate", Kind: KindMethod, Package: "m/c", ReceiverType: "Cached"},
	}
	imports := map[string]map[string]bool{
		"m/filters": {},
		"m/a":       {"m/filters": true},
		"m/b":       {"fmt": true},
	}
	got := map[string]bool{}
	for _, r := range deriveWorkspaceInterfaceImplementations(ents, nil, imports) {
		got[r.From] = true
		if r.ResolutionMethod != "HEURISTIC" {
			t.Errorf("%s: a method-name match is labelled %s", r.From, r.ResolutionMethod)
		}
	}
	for _, want := range []string{"m/filters.Same", "m/a.Importer", "m/c.Cached"} {
		if !got[want] {
			t.Errorf("missing implementer %s (got %v)", want, got)
		}
	}
	if got["m/b.Stranger"] {
		t.Errorf("a struct in a package that does not import the interface's package was counted as an implementer")
	}
}
