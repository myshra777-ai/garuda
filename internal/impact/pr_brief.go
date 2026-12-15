// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package impact

import (
	"fmt"
	"strings"
	"time"
)

// PRChangeBrief is the structured PR review artifact combining governance verdict,
// evidence coverage, impacted services, reached AST entrypoints, reverse call paths,
// and CODEOWNERS / services.yaml team notifications.
type PRChangeBrief struct {
	Version            string               `json:"version"`
	Workspace          string               `json:"workspace"`
	DiffScope          string               `json:"diff_scope,omitempty"`
	Outcome            string               `json:"outcome"`
	PolicyOutcome      string               `json:"policy_outcome,omitempty"`
	CoverageVerdict    string               `json:"coverage_verdict,omitempty"`
	CoverageGaps       []string             `json:"coverage_gaps,omitempty"`
	TouchedFiles       []string             `json:"touched_files,omitempty"`
	TouchedSymbols     []string             `json:"touched_symbols,omitempty"`
	AffectedEntities   int                  `json:"affected_entities"`
	BySeverity         map[string]int       `json:"by_severity,omitempty"`
	ImpactedServices   []ServiceImpact      `json:"impacted_services,omitempty"`
	ReachedEntrypoints []ImpactedEntrypoint `json:"reached_entrypoints,omitempty"`
	ImpactedOwners     []string             `json:"impacted_owners,omitempty"`
	Violations         []string             `json:"violations,omitempty"`
	SelfRepair         []string             `json:"self_repair,omitempty"`
	MerkleBlockHeight  *int64               `json:"merkle_block_height,omitempty"`
	ReproduceCommand   string               `json:"reproduce_command,omitempty"`
	GeneratedAt        string               `json:"generated_at"`
	// TestEvidence is Talon's static, report-only evidence for changed Go test
	// files (talon.TestEvidence; untyped here because talon imports impact).
	TestEvidence any `json:"test_evidence,omitempty"`
}

// PRChangeBriefInput collects the inputs needed to build a PRChangeBrief.
type PRChangeBriefInput struct {
	Workspace         string
	DiffScope         string
	Outcome           string
	PolicyOutcome     string
	CoverageVerdict   string
	CoverageGaps      []string
	TouchedFiles      []string
	TouchedSymbols    []string
	AffectedEntities  int
	BySeverity        map[string]int
	ServiceTrace      *ServiceTraceResult
	Violations        []string
	SelfRepair        []string
	MerkleBlockHeight *int64
	ReproduceCommand  string
	GeneratedAt       time.Time
}

// BuildPRChangeBrief constructs a normalized PRChangeBrief from check/trace outputs.
func BuildPRChangeBrief(in PRChangeBriefInput) *PRChangeBrief {
	ts := in.GeneratedAt
	if ts.IsZero() {
		ts = time.Now().UTC()
	}
	outcome := strings.ToUpper(strings.TrimSpace(in.Outcome))
	if outcome == "" {
		outcome = "ALLOW"
	}

	b := &PRChangeBrief{
		Version:           "1.0",
		Workspace:         in.Workspace,
		DiffScope:         in.DiffScope,
		Outcome:           outcome,
		PolicyOutcome:     strings.ToUpper(strings.TrimSpace(in.PolicyOutcome)),
		CoverageVerdict:   strings.ToUpper(strings.TrimSpace(in.CoverageVerdict)),
		CoverageGaps:      in.CoverageGaps,
		TouchedFiles:      in.TouchedFiles,
		TouchedSymbols:    in.TouchedSymbols,
		AffectedEntities:  in.AffectedEntities,
		BySeverity:        in.BySeverity,
		Violations:        in.Violations,
		SelfRepair:        in.SelfRepair,
		MerkleBlockHeight: in.MerkleBlockHeight,
		ReproduceCommand:  in.ReproduceCommand,
		GeneratedAt:       ts.UTC().Format(time.RFC3339),
	}

	if in.ServiceTrace != nil {
		b.ImpactedServices = in.ServiceTrace.Services
		b.ReachedEntrypoints = in.ServiceTrace.Entrypoints
		b.ImpactedOwners = in.ServiceTrace.ImpactedOwners
		if b.AffectedEntities == 0 && in.ServiceTrace.TotalAffectedEntities > 0 {
			b.AffectedEntities = in.ServiceTrace.TotalAffectedEntities
		}
	}
	return b
}

// RenderMarkdown renders the PR Change Brief as a concise, scannable GitHub PR comment.
func (b *PRChangeBrief) RenderMarkdown() string {
	if b == nil {
		return ""
	}

	badge := "✅ **ALLOW**"
	switch b.Outcome {
	case "BLOCK":
		badge = "🚫 **BLOCK**"
	case "REVIEW":
		badge = "⚠️ **REVIEW REQUIRED**"
	case "WARN":
		badge = "⚠️ **WARN**"
	}

	var sb strings.Builder
	sb.WriteString("## 🦅 Garuda PR Change Brief\n\n")

	// Top-line summary table
	sb.WriteString("| Signal | Value |\n| :--- | :--- |\n")
	if b.PolicyOutcome != "" && b.PolicyOutcome != b.Outcome {
		fmt.Fprintf(&sb, "| **Verdict** | %s *(raised from `%s` by coverage gate)* |\n", badge, b.PolicyOutcome)
	} else {
		fmt.Fprintf(&sb, "| **Verdict** | %s |\n", badge)
	}
	scopeLabel := b.DiffScope
	if scopeLabel == "" {
		scopeLabel = "workspace"
	}
	fmt.Fprintf(&sb, "| **Workspace / Scope** | `%s` (`%s`) |\n", b.Workspace, scopeLabel)

	crit := 0
	high := 0
	if b.BySeverity != nil {
		crit = b.BySeverity["CRITICAL"]
		high = b.BySeverity["HIGH"]
	}
	fmt.Fprintf(&sb, "| **Blast Radius** | `%d` impacted entities (`CRITICAL=%d`, `HIGH=%d`) across `%d` service(s) |\n",
		b.AffectedEntities, crit, high, len(b.ImpactedServices))
	fmt.Fprintf(&sb, "| **Reached Entrypoints** | `%d` entrypoint(s) |\n", len(b.ReachedEntrypoints))

	if b.CoverageVerdict != "" {
		fmt.Fprintf(&sb, "| **Evidence Coverage** | `%s` |\n", b.CoverageVerdict)
	}
	if len(b.ImpactedOwners) > 0 {
		fmt.Fprintf(&sb, "| **Owners to Notify** | %s |\n", strings.Join(b.ImpactedOwners, ", "))
	} else {
		sb.WriteString("| **Owners to Notify** | _None mapped (add `.garuda/services.yaml` or `.github/CODEOWNERS`)_ |\n")
	}
	if b.MerkleBlockHeight != nil {
		fmt.Fprintf(&sb, "| **Merkle Anchor** | RFC 6962 Block `#%d` |\n", *b.MerkleBlockHeight)
	}
	sb.WriteString("\n")

	// Impacted Services & Owners table
	if len(b.ImpactedServices) > 0 {
		sb.WriteString("### Impacted Services & Owners\n\n")
		sb.WriteString("| Service | Tier | Owners | Shallowest Hop | Entrypoints Reached | Affected Symbols |\n")
		sb.WriteString("| :--- | :--- | :--- | :---: | :---: | :---: |\n")
		for _, svc := range b.ImpactedServices {
			name := svc.ServiceName
			if svc.DisplayName != "" && svc.DisplayName != svc.ServiceName {
				name = fmt.Sprintf("**%s** (`%s`)", svc.DisplayName, svc.ServiceName)
			} else {
				name = fmt.Sprintf("`%s`", svc.ServiceName)
			}
			owners := "_unmapped_"
			if len(svc.Owners) > 0 {
				owners = strings.Join(svc.Owners, ", ")
			}
			fmt.Fprintf(&sb, "| %s | `%s` | %s | `%d` | `%d` | `%d` |\n",
				name, svc.Tier, owners, svc.MinDepth, len(svc.Entrypoints), svc.AffectedCount)
		}
		sb.WriteString("\n")
	}

	// Reverse AST Call Paths to Entrypoints (collapsible to keep PR comments calm)
	if len(b.ReachedEntrypoints) > 0 {
		sb.WriteString("<details>\n")
		fmt.Fprintf(&sb, "<summary><strong>Reverse Call Paths to Reached Entrypoints (%d)</strong></summary>\n\n", len(b.ReachedEntrypoints))
		limit := len(b.ReachedEntrypoints)
		if limit > 15 {
			limit = 15
		}
		for _, ep := range b.ReachedEntrypoints[:limit] {
			chain := strings.Join(ep.CallPath, " → ")
			fileLoc := ""
			if ep.File != "" {
				fileLoc = fmt.Sprintf(" (`%s`)", ep.File)
			}
			fmt.Fprintf(&sb, "- **[%s] `%s`**%s — `%s` (%s, depth `%d`, conf `%.2f`, `%s`)\n  - Path: `%s`\n",
				ep.ServiceName, ep.Name, fileLoc, ep.Reason, ep.Severity, ep.Depth, ep.Confidence, ep.EpistemicClass, chain)
		}
		if len(b.ReachedEntrypoints) > limit {
			fmt.Fprintf(&sb, "\n_…and %d more reached entrypoint(s)._\n", len(b.ReachedEntrypoints)-limit)
		}
		sb.WriteString("\n</details>\n\n")
	}

	// Coverage gaps (honest reporting whenever analysis is partial/inconclusive)
	if len(b.CoverageGaps) > 0 {
		sb.WriteString("### Evidence Coverage Gaps\n\n")
		for _, g := range b.CoverageGaps {
			fmt.Fprintf(&sb, "- %s\n", g)
		}
		sb.WriteString("\n")
	}

	// Policy violations & self-repair instructions
	if len(b.Violations) > 0 {
		sb.WriteString("### Policy & Architecture Violations\n\n")
		for _, v := range b.Violations {
			fmt.Fprintf(&sb, "- `%s`\n", v)
		}
		sb.WriteString("\n")
	}
	if len(b.SelfRepair) > 0 {
		sb.WriteString("### Next Steps / Self-Repair\n\n")
		for _, r := range b.SelfRepair {
			fmt.Fprintf(&sb, "- %s\n", r)
		}
		sb.WriteString("\n")
	}

	if b.ReproduceCommand != "" {
		fmt.Fprintf(&sb, "**Reproduce locally:**\n```bash\n%s\n```\n", b.ReproduceCommand)
	}
	return sb.String()
}
