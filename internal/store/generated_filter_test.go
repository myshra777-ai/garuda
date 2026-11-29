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
	hw := FromProductionCodeSQL("c")
	for _, want := range []string{" AND NOT EXISTS (", "gen.id = c.from_entity_id", "gen.workspace_id = c.workspace_id", "gen.is_generated", `\.pb\.go`, "zz_generated"} {
		if !strings.Contains(hw, want) {
			t.Errorf("FromProductionCodeSQL(c) lacks %q: %s", want, hw)
		}
	}
	if !strings.Contains(hw, "c.claim_type <> 'DEFINES'") || !strings.Contains(ProductionCallersCTE(), "claim_type <> 'DEFINES'") {
		t.Errorf("a type's DEFINES edge to its own method must not count as a caller: %s", hw)
	}
	if !strings.Contains(hw, "gen.kind IN ('external'") || !strings.Contains(ProductionCallersCTE(), "pe.kind NOT IN ('external'") {
		t.Errorf("library stubs and packages must not count as callers: %s", hw)
	}
	pc := ProductionCodeSQL("e")
	for _, want := range []string{"e.is_generated", "e.package", "tests?|testdata", "_test\\.go"} {
		if !strings.Contains(pc, want) {
			t.Errorf("ProductionCodeSQL(e) lacks %q: %s", want, pc)
		}
	}
	if strings.Count(hw, "(") != strings.Count(hw, ")") || strings.Count(pc, "(") != strings.Count(pc, ")") {
		t.Errorf("unbalanced parentheses: %s / %s", hw, pc)
	}
}
