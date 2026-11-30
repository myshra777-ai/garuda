// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package talon

import (
	"errors"
	"testing"
)

func TestApplyCoverageGate(t *testing.T) {
	complete := ComputeEvidenceCoverage(CoverageInputs{ChangedFiles: []string{"a.go"}, ResolvedFiles: []string{"a.go"}, GraphAvailable: true, PolicyDecisions: []string{"ALLOW"}})
	unreadable := ComputeEvidenceCoverage(CoverageInputs{DiffError: errors.New("bad revision")})
	newUnsupported := ComputeEvidenceCoverage(CoverageInputs{ChangedFiles: []string{"a.go", "Main.kt"}, ResolvedFiles: []string{"a.go"}, GraphAvailable: true})
	noGraph := ComputeEvidenceCoverage(CoverageInputs{ChangedFiles: []string{"a.go"}, GraphAvailable: false})
	policyOnly := ComputeEvidenceCoverage(CoverageInputs{ChangedFiles: []string{"a.go"}, ResolvedFiles: []string{"a.go"}, GraphAvailable: true, PolicyDecisions: []string{"ALLOW", "INCONCLUSIVE"}})

	for _, c := range []struct {
		name    string
		outcome string
		cov     *EvidenceCoverage
		mode    string
		want    string
	}{
		{"block stays block", "BLOCK", unreadable, CoverageGateStandard, "BLOCK"},
		{"allow complete", "ALLOW", complete, CoverageGateStandard, "ALLOW"},
		{"allow unreadable diff", "ALLOW", unreadable, CoverageGateStandard, "REVIEW"},
		{"allow unreadable diff strict", "ALLOW", unreadable, CoverageGateStrict, "BLOCK"},
		{"allow new unsupported file", "ALLOW", newUnsupported, CoverageGateStandard, "REVIEW"},
		{"allow no graph", "ALLOW", noGraph, CoverageGateStandard, "REVIEW"},
		{"warn partial code gap", "WARN", newUnsupported, CoverageGateStandard, "REVIEW"},
		{"allow partial policies only", "ALLOW", policyOnly, CoverageGateStandard, "ALLOW"},
		{"allow partial policies only strict", "ALLOW", policyOnly, CoverageGateStrict, "REVIEW"},
		{"report mode never changes", "ALLOW", unreadable, CoverageGateReport, "ALLOW"},
		{"nil coverage", "ALLOW", nil, CoverageGateStandard, "ALLOW"},
	} {
		got, gate := ApplyCoverageGate(c.outcome, c.cov, c.mode)
		if got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
		if gate.Raised != (got != c.outcome) || (gate.Raised && gate.Reason == "") {
			t.Errorf("%s: gate %+v inconsistent", c.name, gate)
		}
	}
	if unreadable.Verdict != CoverageInconclusive || newUnsupported.Verdict != CoveragePartial || policyOnly.Verdict != CoveragePartial {
		t.Fatalf("fixtures: %s %s %s", unreadable.Verdict, newUnsupported.Verdict, policyOnly.Verdict)
	}
}

func TestCoverageGateMode(t *testing.T) {
	t.Setenv("GARUDA_COVERAGE_GATE", "")
	if CoverageGateMode("") != CoverageGateStandard || CoverageGateMode("STRICT") != CoverageGateStrict || CoverageGateMode("nonsense") != CoverageGateStandard {
		t.Fatal("flag parsing")
	}
	t.Setenv("GARUDA_COVERAGE_GATE", "report")
	if CoverageGateMode("") != CoverageGateReport || CoverageGateMode("strict") != CoverageGateStrict {
		t.Fatal("env parsing / flag precedence")
	}
}
