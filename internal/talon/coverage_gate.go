// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package talon

import (
	"os"
	"strings"
)

// Coverage gate modes, set with GARUDA_COVERAGE_GATE (or --coverage-gate).
const (
	// CoverageGateStandard (default): changed code Garuda could not analyze
	// needs a person. INCONCLUSIVE, or PARTIAL because changed code was not
	// analyzed, raises ALLOW or WARN to REVIEW. PARTIAL only because some
	// policies had no evidence leaves the outcome alone.
	CoverageGateStandard = "standard"
	// CoverageGateStrict: any PARTIAL raises the outcome to REVIEW and
	// INCONCLUSIVE to BLOCK.
	CoverageGateStrict = "strict"
	// CoverageGateReport: coverage is reported but never changes the outcome
	// (the behaviour before v1.9.14).
	CoverageGateReport = "report"
)

// CoverageGate records how coverage changed the decision.
type CoverageGate struct {
	Mode             string `json:"mode"`
	PolicyOutcome    string `json:"policy_outcome"`
	EffectiveOutcome string `json:"effective_outcome"`
	Raised           bool   `json:"raised"`
	Reason           string `json:"reason,omitempty"`
}

// CoverageGateMode returns the configured mode, defaulting to standard.
func CoverageGateMode(flag string) string {
	m := strings.ToLower(strings.TrimSpace(flag))
	if m == "" {
		m = strings.ToLower(strings.TrimSpace(os.Getenv("GARUDA_COVERAGE_GATE")))
	}
	switch m {
	case CoverageGateStrict, CoverageGateReport:
		return m
	default:
		return CoverageGateStandard
	}
}

var outcomeRank = map[string]int{"ALLOW": 0, "INCONCLUSIVE": 1, "WARN": 1, "REVIEW": 2, "BLOCK": 3}

func atLeast(outcome, floor string) string {
	if outcomeRank[strings.ToUpper(outcome)] >= outcomeRank[floor] {
		return outcome
	}
	return floor
}

// codeGap reports whether coverage is incomplete because changed code was
// not analyzed (as opposed to policies lacking evidence).
func (c *EvidenceCoverage) codeGap() bool {
	return len(c.UnresolvedFiles) > 0 || len(c.UnsupportedCodeFiles) > 0 ||
		(!c.GraphAvailable && c.ChangedFilesTotal > c.NonCodeFiles)
}

// ApplyCoverageGate combines the policy outcome with evidence coverage into
// the effective outcome. Every surface (CLI check, Talon guard and hooks,
// MCP, the GitHub Action) uses the effective outcome, so a change Garuda
// could not see is never passed as ALLOW.
func ApplyCoverageGate(policyOutcome string, cov *EvidenceCoverage, mode string) (string, *CoverageGate) {
	gate := &CoverageGate{Mode: mode, PolicyOutcome: policyOutcome, EffectiveOutcome: policyOutcome}
	if cov == nil || mode == CoverageGateReport {
		return policyOutcome, gate
	}
	effective := policyOutcome
	switch cov.Verdict {
	case CoverageInconclusive:
		if mode == CoverageGateStrict {
			effective = atLeast(policyOutcome, "BLOCK")
		} else {
			effective = atLeast(policyOutcome, "REVIEW")
		}
		gate.Reason = "evidence coverage is INCONCLUSIVE: Garuda could not establish what the change affects"
	case CoveragePartial:
		if mode == CoverageGateStrict || cov.codeGap() {
			effective = atLeast(policyOutcome, "REVIEW")
			gate.Reason = "evidence coverage is PARTIAL: some changed code was not analyzed"
			if !cov.codeGap() {
				gate.Reason = "evidence coverage is PARTIAL: some policies had no evidence (strict mode)"
			}
		}
	}
	if effective != policyOutcome {
		gate.Raised = true
		gate.EffectiveOutcome = effective
	} else {
		gate.Reason = ""
	}
	return effective, gate
}
