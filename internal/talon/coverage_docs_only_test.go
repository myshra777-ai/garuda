// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package talon

import (
	"strings"
	"testing"
)

func TestSummaryLines_DocsConfigOnlyClarification(t *testing.T) {
	c := &EvidenceCoverage{
		Verdict:              CoverageComplete,
		ChangedFilesTotal:    4,
		ChangedFilesAnalyzed: 0,
	}
	lines := c.SummaryLines()
	if len(lines) != 1 || !strings.Contains(lines[0], "docs/config only") {
		t.Fatalf("expected docs/config only clarification, got %v", lines)
	}
}
