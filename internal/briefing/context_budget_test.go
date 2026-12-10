// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package briefing

import (
	"strings"
	"testing"

	"github.com/myshra777-ai/garuda/internal/knowledge"
)

func TestApplyTokenBudgetAndDocKnowledgeRendering(t *testing.T) {
	in := OnboardingInput{
		Workspace: "wave3-test",
		Components: []ComponentSummary{
			{Name: "pkg/a", EntityCount: 25, FileCount: 4},
			{Name: "pkg/b", EntityCount: 20, FileCount: 3},
			{Name: "pkg/c", EntityCount: 18, FileCount: 3},
			{Name: "pkg/d", EntityCount: 15, FileCount: 2},
			{Name: "pkg/e", EntityCount: 10, FileCount: 2},
			{Name: "pkg/f", EntityCount: 8, FileCount: 1},
		},
		RiskyCode: []RiskySymbol{
			{Name: "CriticalHub", Package: "pkg/a", Kind: "struct", File: "pkg/a/hub.go", Callers: 30},
			{Name: "SecondHub", Package: "pkg/b", Kind: "function", File: "pkg/b/fn.go", Callers: 15},
			{Name: "ThirdHub", Package: "pkg/c", Kind: "function", File: "pkg/c/fn.go", Callers: 12},
			{Name: "FourthHub", Package: "pkg/d", Kind: "function", File: "pkg/d/fn.go", Callers: 10},
		},
		DocKnowledge: []knowledge.DocKnowledgeItem{
			{DocumentPath: "docs/api/ctx.md", LineStart: 10, LineEnd: 24, SectionHeading: "ctx.cookies.set", Summary: strings.Repeat("Long API doc summary. ", 25)},
			{DocumentPath: "docs/adr/0002.md", LineStart: 5, LineEnd: 15, SectionHeading: "Genesis", Summary: strings.Repeat("GARUDA_CHAIN_GENESIS_V1 constant. ", 25)},
			{DocumentPath: "docs/extra.md", LineStart: 1, LineEnd: 30, SectionHeading: "Extra", Summary: strings.Repeat("Additional detail. ", 40)},
		},
		Entrypoints: []string{"cmd/main.main (cmd/main.go:10)"},
	}

	ob := BuildOnboardingBrief(in)
	if !strings.Contains(ob.Markdown, "Non-Normative Documentation Provenance") || !strings.Contains(ob.Markdown, "`docs/api/ctx.md` L10-24") {
		t.Fatalf("expected doc knowledge provenance in onboarding markdown")
	}

	budget := 350
	trimmed := ApplyTokenBudget(ob, budget)
	if trimmed.TokenBudget != budget || !trimmed.Truncated {
		t.Fatalf("expected truncation within budget=%d, got truncated=%v est=%d", budget, trimmed.Truncated, trimmed.EstimatedTokens)
	}
	if trimmed.EstimatedTokens > budget {
		t.Fatalf("expected estimated_tokens <= %d, got %d", budget, trimmed.EstimatedTokens)
	}
}
