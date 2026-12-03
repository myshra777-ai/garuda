// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package impact

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestBuildAndRenderPRChangeBrief_FullMarkdownAndJSON(t *testing.T) {
	blockHeight := int64(42)
	trace := &ServiceTraceResult{
		CatalogLoaded:           true,
		CatalogSource:           ".garuda/services.yaml",
		TotalAffectedEntities:   5,
		TotalAffectedServices:   2,
		TotalReachedEntrypoints: 1,
		ImpactedOwners:          []string{"@billing-team", "@payments-team"},
		Services: []ServiceImpact{
			{
				ServiceName:   "checkout-api",
				DisplayName:   "Checkout API",
				Tier:          ServiceTierCritical,
				Source:        "services.yaml",
				Owners:        []string{"@payments-team"},
				Severity:      SeverityCritical,
				MinDepth:      1,
				AffectedCount: 3,
				Entrypoints: []ImpactedEntrypoint{
					{
						EntityID:       "checkout.HandleCheckout",
						Name:           "HandleCheckout",
						File:           "internal/checkout/handler.go",
						ServiceName:    "checkout-api",
						Reason:         "http_route",
						Depth:          3,
						Confidence:     1.0,
						EpistemicClass: "OBSERVATION",
						Severity:       SeverityCritical,
						CallPath:       []string{"HandleCheckout", "ChargeCard", "CalcTax", "RoundAmount"},
					},
				},
			},
			{
				ServiceName:   "billing-worker",
				DisplayName:   "Billing Worker",
				Tier:          ServiceTierHigh,
				Source:        "services.yaml",
				Owners:        []string{"@billing-team"},
				Severity:      SeverityHigh,
				MinDepth:      2,
				AffectedCount: 2,
			},
		},
		Entrypoints: []ImpactedEntrypoint{
			{
				EntityID:       "checkout.HandleCheckout",
				Name:           "HandleCheckout",
				File:           "internal/checkout/handler.go",
				ServiceName:    "checkout-api",
				Reason:         "http_route",
				Depth:          3,
				Confidence:     1.0,
				EpistemicClass: "OBSERVATION",
				Severity:       SeverityCritical,
				CallPath:       []string{"HandleCheckout", "ChargeCard", "CalcTax", "RoundAmount"},
			},
		},
	}

	brief := BuildPRChangeBrief(PRChangeBriefInput{
		Workspace:         "payments-prod",
		DiffScope:         "main...HEAD",
		Outcome:           "REVIEW",
		PolicyOutcome:     "ALLOW",
		CoverageVerdict:   "PARTIAL",
		CoverageGaps:      []string{"1 changed file is in an unsupported language (scripts/migrate.sql)"},
		TouchedFiles:      []string{"internal/money/round.go"},
		TouchedSymbols:    []string{"money.RoundAmount"},
		AffectedEntities:  5,
		BySeverity:        map[string]int{"CRITICAL": 1, "HIGH": 2, "MEDIUM": 2, "LOW": 0},
		ServiceTrace:      trace,
		Violations:        []string{"[payment-no-direct-db:BLOCK] direct sql import"},
		SelfRepair:        []string{"Route queries through internal/store"},
		MerkleBlockHeight: &blockHeight,
		ReproduceCommand:  "garuda check --diff main...HEAD --workspace payments-prod",
		GeneratedAt:       time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC),
	})

	md := brief.RenderMarkdown()

	requiredSnippets := []string{
		"## 🦅 Garuda PR Change Brief",
		"⚠️ **REVIEW REQUIRED** *(raised from `ALLOW` by coverage gate)*",
		"`payments-prod` (`main...HEAD`)",
		"`5` impacted entities (`CRITICAL=1`, `HIGH=2`) across `2` service(s)",
		"@billing-team, @payments-team",
		"RFC 6962 Block `#42`",
		"### Impacted Services & Owners",
		"**Checkout API** (`checkout-api`)",
		"Reverse Call Paths to Reached Entrypoints (1)",
		"HandleCheckout → ChargeCard → CalcTax → RoundAmount",
		"### Evidence Coverage Gaps",
		"### Policy & Architecture Violations",
		"### Next Steps / Self-Repair",
		"garuda check --diff main...HEAD --workspace payments-prod",
	}
	for _, want := range requiredSnippets {
		if !strings.Contains(md, want) {
			t.Errorf("RenderMarkdown missing expected snippet %q\n--- rendered ---\n%s", want, md)
		}
	}

	// Verify clean JSON round-trip
	raw, err := json.Marshal(brief)
	if err != nil {
		t.Fatalf("json.Marshal failed: %v", err)
	}
	var decoded PRChangeBrief
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("json.Unmarshal failed: %v", err)
	}
	if decoded.Outcome != "REVIEW" || len(decoded.ImpactedServices) != 2 || len(decoded.ReachedEntrypoints) != 1 {
		t.Fatalf("unexpected decoded brief: %+v", decoded)
	}
}
