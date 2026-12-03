// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package briefing

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

// DraftADRRequest specifies the parameters for a proposed ADR and optional
// companion declarative YAML policy. Drafts are NEVER applied automatically.
type DraftADRRequest struct {
	Number        int      `json:"number,omitempty"`
	Title         string   `json:"title"`
	Context       string   `json:"context"`
	Decision      string   `json:"decision"`
	Consequences  string   `json:"consequences,omitempty"`
	RuleSubject   string   `json:"rule_subject,omitempty"`
	RuleModality  string   `json:"rule_modality,omitempty"`  // MUST or MUST_NOT
	RulePredicate string   `json:"rule_predicate,omitempty"` // CALLS or IMPORTS
	RuleObject    string   `json:"rule_object,omitempty"`
	Severity      string   `json:"severity,omitempty"` // BLOCK, REVIEW, WARN
	Workspace     string   `json:"workspace,omitempty"`
	ScopePackages []string `json:"scope_packages,omitempty"`
}

// DraftADRResult contains the proposed MADR Markdown and companion Garuda YAML
// policy for human review. AppliedAutomatically is always false.
type DraftADRResult struct {
	Status                string `json:"status"` // "PROPOSED_AWAITING_HUMAN_APPROVAL"
	AppliedAutomatically  bool   `json:"applied_automatically"`
	ADRNumber             string `json:"adr_number"`
	Slug                  string `json:"slug"`
	SuggestedMarkdownPath string `json:"suggested_markdown_path"`
	SuggestedYAMLPath     string `json:"suggested_yaml_path"`
	Markdown              string `json:"markdown"`
	PolicyYAML            string `json:"policy_yaml"`
	ApprovalInstructions  string `json:"approval_instructions"`
	GeneratedAt           string `json:"generated_at"`
}

var reNonSlug = regexp.MustCompile(`[^a-z0-9]+`)

// GenerateDraftADR produces a MADR-compatible Markdown ADR and a companion
// Garuda declarative YAML policy strictly as an in-memory proposal for human
// approval. It never writes to disk or mutates workspace state.
func GenerateDraftADR(req DraftADRRequest) (*DraftADRResult, error) {
	title := strings.TrimSpace(req.Title)
	if title == "" {
		return nil, fmt.Errorf("title is required to draft an ADR")
	}
	ctxText := strings.TrimSpace(req.Context)
	if ctxText == "" {
		ctxText = "Architectural boundary or cross-team invariant identified during codebase review."
	}
	decText := strings.TrimSpace(req.Decision)
	if decText == "" {
		decText = "Enforce this architectural constraint via Garuda Talon and declarative policy checks."
	}
	conseq := strings.TrimSpace(req.Consequences)
	if conseq == "" {
		conseq = "Changes violating this rule will be flagged during pre-merge and post-edit checks; exceptions require explicit human review."
	}

	num := req.Number
	if num <= 0 {
		num = 1
	}
	adrNum := fmt.Sprintf("ADR-%04d", num)
	numPrefix := fmt.Sprintf("%04d", num)

	slug := strings.ToLower(title)
	slug = reNonSlug.ReplaceAllString(slug, "-")
	slug = strings.Trim(slug, "-")
	if slug == "" {
		slug = "architecture-decision"
	}
	if len(slug) > 48 {
		slug = strings.TrimRight(slug[:48], "-")
	}

	modality := strings.ToUpper(strings.TrimSpace(req.RuleModality))
	if modality != "MUST" && modality != "MUST_NOT" {
		modality = "MUST_NOT"
	}
	predicate := strings.ToUpper(strings.TrimSpace(req.RulePredicate))
	if predicate != "CALLS" && predicate != "IMPORTS" {
		predicate = "IMPORTS"
	}
	severity := strings.ToUpper(strings.TrimSpace(req.Severity))
	switch severity {
	case "BLOCK", "REVIEW", "WARN":
	default:
		severity = "REVIEW"
	}

	subject := strings.TrimSpace(req.RuleSubject)
	if subject == "" {
		subject = "internal/api"
	}
	object := strings.TrimSpace(req.RuleObject)
	if object == "" {
		object = "database/sql"
	}

	today := time.Now().UTC().Format("2006-01-02")
	mdPath := fmt.Sprintf("docs/adr/%s-%s.md", numPrefix, slug)
	yamlPath := fmt.Sprintf("policies/adr-%s-%s.yaml", numPrefix, slug)

	var md strings.Builder
	fmt.Fprintf(&md, "# %s: %s\n\n", adrNum, title)
	fmt.Fprintf(&md, "- **Status:** Proposed (awaiting human approval)\n")
	fmt.Fprintf(&md, "- **Date:** %s\n", today)
	if req.Workspace != "" {
		fmt.Fprintf(&md, "- **Workspace:** `%s`\n", req.Workspace)
	}
	md.WriteString("\n## Context\n\n")
	md.WriteString(ctxText + "\n\n")
	md.WriteString("## Decision\n\n")
	md.WriteString(decText + "\n\n")
	fmt.Fprintf(&md, "- `%s` %s %s `%s`.\n\n", subject, strings.ReplaceAll(modality, "_", " "), strings.ToLower(predicate), object)
	md.WriteString("## Consequences\n\n")
	md.WriteString(conseq + "\n")

	policyID := fmt.Sprintf("adr-%s-%s", numPrefix, slug)
	var ym strings.Builder
	fmt.Fprintf(&ym, "# Proposed by Garuda P12 Draft ADR Generator — DO NOT APPLY WITHOUT HUMAN APPROVAL\n")
	fmt.Fprintf(&ym, "id: %s\n", policyID)
	fmt.Fprintf(&ym, "title: %q\n", fmt.Sprintf("%s: %s", adrNum, title))
	fmt.Fprintf(&ym, "status: proposed\n")
	fmt.Fprintf(&ym, "severity: %s\n", severity)
	fmt.Fprintf(&ym, "action: %s\n", severity)
	fmt.Fprintf(&ym, "source_adr: %s\n", mdPath)
	fmt.Fprintf(&ym, "rule:\n")
	fmt.Fprintf(&ym, "  predicate: %s\n", strings.ToLower(predicate))
	fmt.Fprintf(&ym, "  modality: %s\n", modality)
	fmt.Fprintf(&ym, "  from: %q\n", subject)
	fmt.Fprintf(&ym, "  to: %q\n", object)
	if len(req.ScopePackages) > 0 {
		ym.WriteString("  scope_packages:\n")
		for _, pkg := range req.ScopePackages {
			if trimmed := strings.TrimSpace(pkg); trimmed != "" {
				fmt.Fprintf(&ym, "    - %q\n", trimmed)
			}
		}
	}

	ws := strings.TrimSpace(req.Workspace)
	if ws == "" {
		ws = "default"
	}

	return &DraftADRResult{
		Status:                "PROPOSED_AWAITING_HUMAN_APPROVAL",
		AppliedAutomatically:  false,
		ADRNumber:             adrNum,
		Slug:                  slug,
		SuggestedMarkdownPath: mdPath,
		SuggestedYAMLPath:     yamlPath,
		Markdown:              md.String(),
		PolicyYAML:            ym.String(),
		ApprovalInstructions:  fmt.Sprintf("Review and edit the proposed Markdown and YAML. Once approved by a human maintainer, save to %s and %s, then run `garuda docs ingest %s --workspace %s`.", mdPath, yamlPath, mdPath, ws),
		GeneratedAt:           time.Now().UTC().Format(time.RFC3339),
	}, nil
}
