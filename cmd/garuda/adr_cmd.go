// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/myshra777-ai/garuda/internal/briefing"
	"github.com/spf13/cobra"
)

var (
	adrDraftNumber       int
	adrDraftTitle        string
	adrDraftContext      string
	adrDraftDecision     string
	adrDraftConsequences string
	adrDraftSubject      string
	adrDraftModality     string
	adrDraftPredicate    string
	adrDraftObject       string
	adrDraftSeverity     string
	adrDraftFormat       string
	adrDraftJSON         bool
)

var adrCmd = &cobra.Command{
	Use:   "adr",
	Short: "Architecture Decision Record tools (draft proposals for human approval)",
}

var adrDraftCmd = &cobra.Command{
	Use:   "draft",
	Short: "P12 Draft ADR: propose Markdown and YAML policy for human approval (never applied automatically)",
	RunE: func(cmd *cobra.Command, args []string) error {
		res, err := briefing.GenerateDraftADR(briefing.DraftADRRequest{
			Number:        adrDraftNumber,
			Title:         adrDraftTitle,
			Context:       adrDraftContext,
			Decision:      adrDraftDecision,
			Consequences:  adrDraftConsequences,
			RuleSubject:   adrDraftSubject,
			RuleModality:  adrDraftModality,
			RulePredicate: adrDraftPredicate,
			RuleObject:    adrDraftObject,
			Severity:      adrDraftSeverity,
			Workspace:     getWorkspaceName(),
		})
		if err != nil {
			return err
		}

		if adrDraftJSON {
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			return enc.Encode(res)
		}

		format := strings.ToLower(strings.TrimSpace(adrDraftFormat))
		if format == "" {
			format = "both"
		}
		fmt.Printf("Status: %s (applied_automatically=%v)\n", res.Status, res.AppliedAutomatically)
		if format == "both" || format == "markdown" || format == "md" {
			fmt.Printf("\n--- %s ---\n%s", res.SuggestedMarkdownPath, res.Markdown)
		}
		if format == "both" || format == "yaml" || format == "yml" {
			fmt.Printf("\n--- %s ---\n%s", res.SuggestedYAMLPath, res.PolicyYAML)
		}
		fmt.Printf("\nNext step: %s\n", res.ApprovalInstructions)
		return nil
	},
}

func init() {
	adrDraftCmd.Flags().IntVar(&adrDraftNumber, "number", 1, "ADR sequence number (e.g. 4 for ADR-0004)")
	adrDraftCmd.Flags().StringVar(&adrDraftTitle, "title", "", "Short ADR title (required)")
	adrDraftCmd.Flags().StringVar(&adrDraftContext, "context", "", "Problem context motivating the decision")
	adrDraftCmd.Flags().StringVar(&adrDraftDecision, "decision", "", "Architectural decision statement")
	adrDraftCmd.Flags().StringVar(&adrDraftConsequences, "consequences", "", "Expected trade-offs and consequences")
	adrDraftCmd.Flags().StringVar(&adrDraftSubject, "subject", "internal/api", "Rule subject package or symbol")
	adrDraftCmd.Flags().StringVar(&adrDraftModality, "modality", "MUST_NOT", "Rule modality: MUST or MUST_NOT")
	adrDraftCmd.Flags().StringVar(&adrDraftPredicate, "predicate", "IMPORTS", "Rule predicate: CALLS or IMPORTS")
	adrDraftCmd.Flags().StringVar(&adrDraftObject, "object", "database/sql", "Rule target package or symbol")
	adrDraftCmd.Flags().StringVar(&adrDraftSeverity, "severity", "REVIEW", "Policy severity: BLOCK, REVIEW, or WARN")
	adrDraftCmd.Flags().StringVar(&adrDraftFormat, "format", "both", "Output format: both, markdown, or yaml")
	adrDraftCmd.Flags().BoolVarP(&adrDraftJSON, "json", "j", false, "Output structured JSON")
	adrCmd.AddCommand(adrDraftCmd)
	rootCmd.AddCommand(adrCmd)
}
