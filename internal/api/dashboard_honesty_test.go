// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package api

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestDashboardShowsNoInventedValues guards against placeholders that looked
// like real results: a ledger anchor that was never sealed, a verified trust
// status with no data, a made-up evaluation ID and policy file in Change
// Review, Garuda's own ADRs shown as the workspace's documents, and a scripted
// agent ticker shown as live telemetry.
func TestDashboardShowsNoInventedValues(t *testing.T) {
	js, err := os.ReadFile(filepath.Join("static", "dashboard.js"))
	if err != nil {
		t.Fatalf("read static/dashboard.js: %v", err)
	}
	src := string(js)
	for _, invented := range []string{
		`"Genesis verified"`,
		`trust_status: "Verified"`,
		`latest_block_height || 1`,
		`"eval-52-layer"`,
		`"ANCHORED #52"`,
		`"policies/architecture-layer-guardrails.yaml"`,
		`currentIncomingNodes.length || 8`,
		`currentOutgoingNodes.length || 3`,
		`doc:adr:0001-payment-idempotency`,
		`active_policies) || 4`,
		`ops/min · 0 violations`,
		`[MCP STREAM]`,
		// Canned Data & Logic Audit and Change Review content.
		`CalculateLossRatio`,
		`48.00 Crore`,
		`"store.PostgresStore", "merkle.Anchor", "policy.Evaluator"`,
		`ADR-0001, ADR-0002, Invariant I-11`,
		`"block #52"`,
		`|| 52)`,
		`duration_ms || 18`,
		`active_files_count || 148`,
		`"Primary Stakeholder"`,
		`Talon Guard Active`,
		`final_decision || "ALLOW"`,
	} {
		if strings.Contains(src, invented) {
			t.Errorf("static/dashboard.js still contains the invented value %s", invented)
		}
	}
	if !strings.Contains(src, "/api/v1/dashboard/checks/latest") {
		t.Error("Change Review should load the latest saved check")
	}
}

// TestDashboardMarksPaidFeatures checks that Garuda Teams and Harness are shown
// as clearly labelled cards, not as features of the free engine.
func TestDashboardMarksPaidFeatures(t *testing.T) {
	html, err := os.ReadFile(filepath.Join("templates", "dashboard.html"))
	if err != nil {
		t.Fatalf("read templates/dashboard.html: %v", err)
	}
	page := string(html)
	for _, invented := range []string{"Simulate Agent Swarm Burst", "42 ops/min", "LIVE AGENT",
		"v1.9.9", "~/garuda-validation", `value="https://github.com/myshra777-ai/garuda"`,
		"RFC 6962 Ledger Verified", "runHint('AppendLeafAndSealTx')", "Loss Ratio Calculation",
		"block #52", "4 CRITICAL", "148 active files", "WORKSPACE CLEAN (ALLOW)"} {
		if strings.Contains(page, invented) {
			t.Errorf("templates/dashboard.html still presents an illustration as live data: %s", invented)
		}
	}
	for _, want := range []string{
		`id="rev-latest-check"`,
		`class="card teams-card"`,
		`Not part of the free engine.`,
		`Garuda Harness · in development`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("templates/dashboard.html is missing %s", want)
		}
	}
}

// TestAuditServerHasNoBuiltInExamples guards the Data & Logic Audit server
// code: competing formulas, number checks and rulebook rules must come from the
// indexed code or from a person, never from built-in examples.
func TestAuditServerHasNoBuiltInExamples(t *testing.T) {
	src, err := os.ReadFile("dashboard_audit_rulebook.go")
	if err != nil {
		t.Fatalf("read dashboard_audit_rulebook.go: %v", err)
	}
	for _, invented := range []string{
		"CalculateLossRatio", "Checkout Quote Gate", "Wishlist", "AggregateClaimsPaidCrore",
		"internal/ops/financial_rollup.go", "Primary Stakeholder",
	} {
		if strings.Contains(string(src), invented) {
			t.Errorf("dashboard_audit_rulebook.go still contains the built-in example %q", invented)
		}
	}
	talonSrc, err := os.ReadFile("dashboard_docs_talon.go")
	if err != nil {
		t.Fatalf("read dashboard_docs_talon.go: %v", err)
	}
	for _, invented := range []string{"DurationMs:        18", "hub:AppendLeafAndSealTx", "ActiveFilesCount = 148", "inferGoverningRules",
		// A document with no rules used to get an invented SUPPORTED claim.
		"Object:        title,"} {
		if strings.Contains(string(talonSrc), invented) {
			t.Errorf("dashboard_docs_talon.go still contains %q", invented)
		}
	}
}

func TestRulebookFromTiersUsesOnlyMeasuredCode(t *testing.T) {
	tiers := []SurfaceCriticalityTierDTO{
		{SurfaceName: "chi.handle (method)", SymbolPattern: "handle", CriticalityTier: "MEDIUM", CallersCount: 14, BlastRadiusImpact: "14 direct callers."},
		{SurfaceName: "chi.Get (method)", SymbolPattern: "Get", CriticalityTier: "LOW", CallersCount: 3},
	}
	rb := rulebookFromTiers("ws", tiers)
	if len(rb.Rules) != 1 {
		t.Fatalf("want 1 rule (LOW tiers are skipped), got %d", len(rb.Rules))
	}
	if rb.Rules[0].HumanApproved {
		t.Error("a drafted rule must not be marked approved")
	}
	if !strings.Contains(rb.Rules[0].Statement, "handle") || !strings.Contains(rb.Rules[0].InferredFrom, "14") {
		t.Errorf("rule should name the measured symbol and caller count, got %+v", rb.Rules[0])
	}
	if empty := rulebookFromTiers("ws", nil); len(empty.Rules) != 0 {
		t.Errorf("no tiers must give no rules, got %d", len(empty.Rules))
	}
}

func TestClassifyByCallers(t *testing.T) {
	for _, tc := range []struct {
		callers int
		tier    string
	}{{30, "HIGH_SEVERE"}, {25, "HIGH_SEVERE"}, {5, "MEDIUM"}, {4, "LOW"}} {
		if got, _, _ := classifyByCallers(tc.callers); got != tc.tier {
			t.Errorf("classifyByCallers(%d) = %s, want %s", tc.callers, got, tc.tier)
		}
	}
}

func TestRepoURLHelpers(t *testing.T) {
	same := []string{"https://github.com/Go-Chi/chi.git", "git@github.com:go-chi/chi", "https://user:tok@github.com/go-chi/chi/"}
	for _, u := range same {
		if got := normalizeRepoURL(u); got != "github.com/go-chi/chi" {
			t.Errorf("normalizeRepoURL(%q) = %q", u, got)
		}
	}
	if got := repoSlugFromURL("https://github.com/go-chi/chi.git"); got != "go-chi-chi" {
		t.Errorf("repoSlugFromURL = %q, want go-chi-chi", got)
	}
}
