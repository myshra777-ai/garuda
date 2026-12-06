// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package analyzer

import (
	"encoding/json"
	"testing"
)

// Two runs that produce the same edges in a different order must serialize
// identically. Before CanonicalOrder, edges sharing From kept their input
// order, and three runs over dlt (Python) gave three different reports.
func TestCanonicalOrderIsTotal(t *testing.T) {
	edge := func(to string, line int) Relationship {
		return Relationship{From: "mod.a", To: to, Type: "IMPORTS", Confidence: 1,
			Evidence: Evidence{File: "tests/test_x.py", Line: line, LineStart: line, LineEnd: line, Analyzer: "python/ast-type-resolver"}}
	}
	a := &Result{
		Entities:      []Entity{{ID: "b"}, {ID: "a"}},
		Relationships: []Relationship{edge("mod.b", 4), edge("mod.b", 2), edge("mod.c", 1)},
	}
	b := &Result{
		Entities:      []Entity{{ID: "a"}, {ID: "b"}},
		Relationships: []Relationship{edge("mod.c", 1), edge("mod.b", 2), edge("mod.b", 4)},
	}
	CanonicalOrder(a)
	CanonicalOrder(b)
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	if string(ja) != string(jb) {
		t.Fatalf("same edges, different bytes:\n%s\n%s", ja, jb)
	}
	if a.Relationships[0].Evidence.Line != 2 || a.Relationships[1].Evidence.Line != 4 {
		t.Fatalf("twin edges not ordered by evidence line: %+v", a.Relationships)
	}
	if generateFingerprint(a) != generateFingerprint(b) {
		t.Fatal("fingerprints differ")
	}
}
