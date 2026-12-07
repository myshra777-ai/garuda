// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package knowledge

import "testing"

func TestExtractApprovedHelpers(t *testing.T) {
	got := extractApprovedHelpers("Never call `ui.box` or `ui.heading` directly; use `renderBox()` or `ui_helpers.py` instead.")
	wantSet := map[string]bool{"renderbox": true, "ui_helpers": true}
	for _, h := range got {
		delete(wantSet, h)
	}
	if len(wantSet) != 0 {
		t.Fatalf("missing expected helpers %v in %v", wantSet, got)
	}
	if none := extractApprovedHelpers("Never call panic in production code."); len(none) != 0 {
		t.Fatalf("expected no helpers for plain prohibition, got %v", none)
	}
}

func TestExtractApprovedHelpers_PrecedingSentence(t *testing.T) {
	stmt := "Use `section` for CLI layout. Keep styling consistent. Never call `ui.box` or `ui.heading` directly."
	got := extractApprovedHelpers(stmt)
	foundSection := false
	for _, h := range got {
		if h == "section" {
			foundSection = true
		}
		if h == "box" || h == "heading" {
			t.Fatalf("forbidden target %q must not be treated as approved helper: %v", h, got)
		}
	}
	if !foundSection {
		t.Fatalf("expected 'section' helper from preceding sentence, got %v", got)
	}
}
