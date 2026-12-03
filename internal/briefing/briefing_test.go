// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package briefing

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildOnboardingBrief_DeterministicAndCapped(t *testing.T) {
	brief := BuildOnboardingBrief(OnboardingInput{
		Workspace:        "payments-prod",
		AgentID:          "claude-code",
		FirstConnect:     true,
		CodeownersSource: ".github/CODEOWNERS",
		Scale: ScaleSummary{
			Repositories:  1,
			Packages:      4,
			Entities:      120,
			Relationships: 450,
		},
		Components: []ComponentSummary{
			{Name: "internal/api", Service: "internal/api", EntityCount: 15, FileCount: 4, Owners: []string{"@api-team"}},
			{Name: "internal/store", Service: "internal/store", EntityCount: 40, FileCount: 8, Owners: []string{"@platform-data"}},
		},
		RiskyCode: []RiskySymbol{
			{
				Name:               "AppendLeaf",
				Package:            "internal/store",
				Service:            "internal/store",
				Kind:               "method",
				File:               "internal/store/merkle.go",
				Callers:            30,
				BlastRadiusTotal:   84,
				AffectedFilesCount: 19,
				SeverityBreakdown:  SeverityCounts{Critical: 12, High: 28, Medium: 30, Low: 14},
				ImpactedServices:   []string{"cmd/garuda-api", "cmd/garuda-mcp", "internal/policy"},
				ImpactedOwners:     []string{"@platform-data", "@api-team"},
				SampleCallers:      []string{"HandleCheck (internal/api)", "RunGuard (internal/talon)"},
			},
			{
				Name:             "HandleCheckout",
				Package:          "internal/api",
				Service:          "internal/api",
				Kind:             "func",
				Callers:          12,
				BlastRadiusTotal: 22,
			},
		},
		ImpactedServices: []ServiceImpactSummary{
			{Service: "cmd/garuda-api", AffectedEntities: 42, ExposedByHubs: []string{"AppendLeaf"}, Owners: []string{"@api-team"}},
		},
		ImpactedOwners: []string{"@api-team", "@platform-data"},
		ActiveRules: []RuleSummary{
			{ID: "POL-001", Title: "API must not import database/sql", Status: "SUPPORTED"},
		},
		RecentDecisions: []DecisionSummary{
			{ID: "ADR-0001", Title: "Payment Idempotency", SourceRef: "docs/adr/0001.md"},
		},
	})

	if brief.Components[0].Name != "internal/store" {
		t.Fatalf("expected components sorted by entity count desc, got %s first", brief.Components[0].Name)
	}
	if brief.RiskyCode[0].Criticality != "CRITICAL" || brief.RiskyCode[1].Criticality != "HIGH" {
		t.Fatalf("unexpected criticality tiers: %+v", brief.RiskyCode)
	}
	for _, want := range []string{
		"Garuda Onboarding Brief",
		"AppendLeaf",
		"84 total affected within 3 hops",
		"cmd/garuda-api",
		"@platform-data",
		"Impacted Services & Ownership Summary",
		"ADR-0001",
		"garuda.draft_adr",
	} {
		if !strings.Contains(brief.Markdown, want) {
			t.Errorf("expected markdown to contain %q, got:\n%s", want, brief.Markdown)
		}
	}
}

func TestLoadCodeownersAndMatch(t *testing.T) {
	dir := t.TempDir()
	ghDir := filepath.Join(dir, ".github")
	if err := os.MkdirAll(ghDir, 0755); err != nil {
		t.Fatal(err)
	}
	content := strings.Join([]string{
		"# Global default",
		"* @core-maintainers",
		"/internal/store/ @platform-data @db-reviewers",
		"/cmd/garuda-api/ @api-team",
		"*.sql @db-reviewers",
	}, "\n")
	if err := os.WriteFile(filepath.Join(ghDir, "CODEOWNERS"), []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	co := LoadCodeowners(dir)
	if co.SourcePath == "" || len(co.Rules) != 4 {
		t.Fatalf("expected 4 parsed CODEOWNERS rules, got %d (%q)", len(co.Rules), co.SourcePath)
	}
	if got := strings.Join(co.Match("internal/store/merkle.go"), ","); got != "@platform-data,@db-reviewers" {
		t.Errorf("unexpected owners for internal/store/merkle.go: %q", got)
	}
	if got := strings.Join(co.Match("cmd/garuda-api/main.go"), ","); got != "@api-team" {
		t.Errorf("unexpected owners for cmd/garuda-api/main.go: %q", got)
	}
	if got := strings.Join(co.Match("migrations/105.sql"), ","); got != "@db-reviewers" {
		t.Errorf("unexpected owners for migrations/105.sql: %q", got)
	}
	if got := strings.Join(co.Match("README.md"), ","); got != "@core-maintainers" {
		t.Errorf("unexpected fallback owners for README.md: %q", got)
	}
}

func TestNormalizeServiceName(t *testing.T) {
	cases := []struct {
		pkg  string
		file string
		want string
	}{
		{"github.com/myshra777-ai/garuda/cmd/garuda-mcp", "", "cmd/garuda-mcp"},
		{"github.com/myshra777-ai/garuda/internal/store/subpkg", "", "internal/store"},
		{"", "services/payments/refund.py", "services/payments"},
		{"", "main.go", "(root)"},
	}
	for _, tc := range cases {
		if got := NormalizeServiceName(tc.pkg, tc.file); got != tc.want {
			t.Errorf("NormalizeServiceName(%q, %q) = %q, want %q", tc.pkg, tc.file, got, tc.want)
		}
	}
}

func TestGenerateDraftADR_NeverAppliedAutomatically(t *testing.T) {
	draft, err := GenerateDraftADR(DraftADRRequest{
		Number:        4,
		Title:         "Isolate Billing Database Access",
		Context:       "API handlers began importing database/sql directly during rapid feature work.",
		Decision:      "All billing persistence must flow through internal/store.",
		RuleSubject:   "internal/api/billing",
		RuleObject:    "database/sql",
		RuleModality:  "MUST_NOT",
		RulePredicate: "IMPORTS",
		Severity:      "BLOCK",
	})
	if err != nil {
		t.Fatalf("BuildDraftADR failed: %v", err)
	}
	if draft.AppliedAutomatically {
		t.Fatalf("expected Applied=false: draft ADRs must never be applied automatically")
	}
	if draft.Status != "PROPOSED_AWAITING_HUMAN_APPROVAL" {
		t.Errorf("unexpected draft status %q", draft.Status)
	}
	if !strings.Contains(draft.Markdown, "Proposed (awaiting human approval)") {
		t.Errorf("expected Proposed status in ADR markdown:\n%s", draft.Markdown)
	}
	if !strings.Contains(draft.PolicyYAML, "action: BLOCK") || !strings.Contains(draft.PolicyYAML, "internal/api/billing") {
		t.Errorf("expected declarative YAML policy with BLOCK action:\n%s", draft.PolicyYAML)
	}
}
