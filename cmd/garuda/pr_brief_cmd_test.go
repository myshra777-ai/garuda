// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"

	"github.com/myshra777-ai/garuda/internal/impact"
)

func TestBuildPRCommentMarkdown_IncludesServicesEntrypointsAndOwners(t *testing.T) {
	block := int64(19)
	d := ChangeControlDecision{
		Workspace:         "default",
		TargetSymbol:      "diff:main...HEAD",
		AffectedEntities:  4,
		BySeverity:        map[string]int{"CRITICAL": 1, "HIGH": 2, "MEDIUM": 1, "LOW": 0},
		PoliciesEvaluated: 3,
		GovernanceOutcome: "REVIEW",
		PolicyOutcome:     "ALLOW",
		MerkleBlockHeight: &block,
		ImpactedOwners:    []string{"@payments-team"},
		ImpactedServices: []impact.ServiceImpact{
			{
				ServiceName:   "checkout-api",
				DisplayName:   "Checkout API",
				Tier:          impact.ServiceTierCritical,
				Owners:        []string{"@payments-team"},
				Severity:      impact.SeverityCritical,
				MinDepth:      1,
				AffectedCount: 4,
			},
		},
		ReachedEntrypoints: []impact.ImpactedEntrypoint{
			{
				EntityID:       "checkout.HandleCheckout",
				Name:           "HandleCheckout",
				ServiceName:    "checkout-api",
				Reason:         "http_route",
				Depth:          2,
				Confidence:     1.0,
				EpistemicClass: "OBSERVATION",
				Severity:       impact.SeverityCritical,
				CallPath:       []string{"HandleCheckout", "ChargeCard", "RoundAmount"},
			},
		},
		ReproduceCommand: "garuda check --diff main...HEAD --workspace default",
	}

	md := buildPRCommentMarkdown(d)
	for _, want := range []string{
		"Garuda PR Change Brief",
		"Checkout API",
		"@payments-team",
		"HandleCheckout → ChargeCard → RoundAmount",
		"RFC 6962 Block `#19`",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("buildPRCommentMarkdown missing %q\n--- got ---\n%s", want, md)
		}
	}
}
