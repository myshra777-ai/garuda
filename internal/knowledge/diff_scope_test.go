// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package knowledge

import "testing"

func TestDiffScopeLineChanged(t *testing.T) {
	s := &DiffScope{ChangedLines: map[string][]LineSpan{
		"app/config/telemetry.go": {{Start: 140, End: 142}},
		"pkg/new.go":              {{Start: 1, End: 1_000_000}},
	}}
	cases := []struct {
		file string
		line int
		want bool
	}{
		{"/home/u/code/openmeter/app/config/telemetry.go", 141, true},   // absolute path, changed line
		{"app/config/telemetry.go", 138, false},                         // same file, untouched line (legacy call)
		{"/home/u/code/openmeter/xapp/config/telemetry.go", 141, false}, // suffix must sit on a path boundary
		{"/repo/pkg/new.go", 7, true},                                   // a new file: every line is new
		{"/repo/pkg/new.go", 0, false},                                  // no line recorded
		{"/repo/other.go", 141, false},
	}
	for _, c := range cases {
		if got := s.lineChanged(c.file, c.line); got != c.want {
			t.Errorf("lineChanged(%q, %d) = %v, want %v", c.file, c.line, got, c.want)
		}
	}
	var nilScope *DiffScope
	if nilScope.lineChanged("a.go", 1) {
		t.Errorf("nil scope must report no changed line")
	}
}
