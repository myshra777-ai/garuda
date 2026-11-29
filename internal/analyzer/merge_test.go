// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package analyzer

import "testing"

func TestMergeResults(t *testing.T) {
	ts := &Result{
		Entities:      []Entity{{ID: "a", Name: "useApi"}},
		Relationships: []Relationship{{From: "a", To: "b", Type: string(RelCalls)}},
		Fingerprint:   "ts",
		Stats:         Stats{Files: 10, Functions: 3, AnalysisComplete: true},
	}
	py := &Result{
		Entities:      []Entity{{ID: "p", Name: "client_stream"}, {ID: "a", Name: "dup"}},
		Relationships: []Relationship{{From: "p", To: "session.commit", Type: string(RelCalls)}},
		Fingerprint:   "py",
		Stats:         Stats{Files: 20, Functions: 5, AnalysisComplete: true},
	}
	got := MergeResults(ts, py)
	if len(got.Entities) != 2 || len(got.Relationships) != 2 {
		t.Fatalf("want 2 entities and 2 relationships, got %d and %d", len(got.Entities), len(got.Relationships))
	}
	if got.Stats.Files != 30 || got.Stats.Functions != 8 || !got.Stats.AnalysisComplete {
		t.Errorf("stats not summed: %+v", got.Stats)
	}
	if got.Fingerprint == "ts" || got.Fingerprint == "" {
		t.Errorf("fingerprint should cover both languages, got %q", got.Fingerprint)
	}
	if MergeResults(ts, &Result{}) != ts {
		t.Errorf("an empty second result should leave the first unchanged")
	}
}
