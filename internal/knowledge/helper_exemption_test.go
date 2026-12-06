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
