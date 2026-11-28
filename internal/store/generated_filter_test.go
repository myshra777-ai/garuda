// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package store

import (
	"strings"
	"testing"
)

func TestGeneratedFilters(t *testing.T) {
	ng := NotGeneratedSQL("e")
	if !strings.HasPrefix(ng, " AND NOT (") || !strings.Contains(ng, "e.is_generated") || !strings.Contains(ng, `\.pb\.go`) {
		t.Errorf("NotGeneratedSQL(e) = %s", ng)
	}
	hw := FromHandWrittenCodeSQL("c")
	for _, want := range []string{" AND NOT EXISTS (", "gen.id = c.from_entity_id", "gen.is_generated", `\.pb\.go`, "zz_generated"} {
		if !strings.Contains(hw, want) {
			t.Errorf("FromHandWrittenCodeSQL(c) lacks %q: %s", want, hw)
		}
	}
	if strings.Count(hw, "(") != strings.Count(hw, ")") {
		t.Errorf("unbalanced parentheses: %s", hw)
	}
}
