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

// The real wording of a rule often names the approved helper descriptively,
// with call arguments and the module it lives in, in a sentence before the
// ban (polar clients/packages/cli/AGENTS.md).
func TestExtractApprovedHelpers_DescriptiveBullet(t *testing.T) {
	stmt := "A boxed block of output is a `section(title, body)` from `@/utils/sections`, or `progress.open(title)` for a box that fills in while the command works. " +
		"Sections number themselves in the order they are printed (`01 / Summary`), so pass the title alone. " +
		"Don't call `ui.box` or `ui.heading` directly; the `polar-cli/section-helpers` lint rule rejects it. " +
		"A heading without a box is `heading(title)`."
	got := map[string]bool{}
	for _, h := range extractApprovedHelpers(stmt) {
		got[h] = true
	}
	for _, want := range []string{"section", "utils/sections", "heading"} {
		if !got[want] {
			t.Fatalf("expected helper %q, got %v", want, got)
		}
	}
	for _, banned := range []string{"box", "ui", "polar-cli/section-helpers", "section-helpers"} {
		if got[banned] {
			t.Fatalf("forbidden target or lint rule %q taken as a helper: %v", banned, got)
		}
	}
}

// A plain ban with no recommendation exempts nothing.
func TestExtractApprovedHelpers_PlainBan(t *testing.T) {
	for _, stmt := range []string{
		"Never call `session.commit()`; sessions commit automatically at the end of the request.",
		"Do not introduce `context.Background()` or `context.TODO()` to bypass context propagation.",
		"Never use `panic` in non-test code.",
	} {
		if got := extractApprovedHelpers(stmt); len(got) != 0 {
			t.Fatalf("%q: expected no helpers, got %v", stmt, got)
		}
	}
}
