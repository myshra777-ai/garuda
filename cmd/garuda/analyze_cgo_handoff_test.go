// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package main

import "testing"

// check and talon re-index the workspace through handleAnalyze. An explicit
// --cgo=false must reach that analysis; it used to be dropped, so the graph
// was rebuilt with CGO on and the verdict reported CGO environment drift.
func TestSetAnalyzeBuildFlagsKeepsExplicitCGOFalse(t *testing.T) {
	t.Setenv("CGO_ENABLED", "")
	prevTarget, prevTags, prevCGO, prevExplicit := analyzeTargetFlag, analyzeTagsFlag, analyzeCGOFlag, analyzeCGOExplicit
	t.Cleanup(func() {
		analyzeTargetFlag, analyzeTagsFlag, analyzeCGOFlag, analyzeCGOExplicit = prevTarget, prevTags, prevCGO, prevExplicit
	})

	setAnalyzeBuildFlags("linux/amd64", "", true, false)
	spec := analyzeTargetSpec()
	if spec == nil || spec.CGOEnabled == nil {
		t.Fatalf("explicit --cgo=false was dropped: spec = %+v", spec)
	}
	if *spec.CGOEnabled {
		t.Fatalf("CGOEnabled = true, want false")
	}

	setAnalyzeBuildFlags("linux/amd64", "", false, false)
	if spec := analyzeTargetSpec(); spec == nil || spec.CGOEnabled != nil {
		t.Fatalf("unset --cgo should leave CGO to the default: spec = %+v", spec)
	}
}
