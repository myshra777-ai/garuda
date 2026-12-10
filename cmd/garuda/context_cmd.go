// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/myshra777-ai/garuda/internal/briefing"
	"github.com/myshra777-ai/garuda/internal/knowledge"
	"github.com/myshra777-ai/garuda/internal/overview"
	"github.com/myshra777-ai/garuda/internal/store"
	"github.com/spf13/cobra"
)

var (
	contextWorkspaceFlag string
	contextRepoFlag      string
	contextQueryFlag     string
	contextMaxTokensFlag int
	contextJSONFlag      bool
)

var contextCmd = &cobra.Command{
	Use:   "context",
	Short: "Emit token-bounded, provenance-aware AI context pack (overview, hubs, entrypoints, docs, and onboarding)",
	RunE: func(cmd *cobra.Command, args []string) error {
		cmd.SilenceUsage = true
		ctx := context.Background()
		st, err := store.NewPostgresStore(getDBURL())
		if err != nil {
			return fmt.Errorf("connect to store: %w", err)
		}
		defer st.Close()

		tenantID := getTenantID()
		wsName := strings.TrimSpace(contextWorkspaceFlag)
		if wsName == "" {
			wsName = getWorkspaceName()
		}
		wsID, resolvedName, err := st.ResolveWorkspaceTarget(ctx, tenantID, wsName)
		if err != nil {
			return err
		}
		wsName = resolvedName

		ob, err := briefing.LoadWorkspaceOnboardingBrief(ctx, st, tenantID, wsID, wsName, "cli-context", true, contextRepoFlag)
		if err != nil {
			return fmt.Errorf("build onboarding brief: %w", err)
		}
		ov, _ := overview.BuildWithStore(ctx, st, tenantID, wsID, wsName, contextRepoFlag)

		cs := store.NewClaimStore(st.Pool())
		docHits, _ := cs.SearchDocumentKnowledge(ctx, tenantID, wsID, contextQueryFlag, "", 15)
		if len(docHits) > 0 {
			ob.DocKnowledge = docHits
			ob.Markdown = briefing.RenderOnboardingMarkdown(ob)
		}
		if contextMaxTokensFlag > 0 {
			ob = briefing.ApplyTokenBudget(ob, contextMaxTokensFlag)
		}

		if contextJSONFlag {
			payload := map[string]any{
				"workspace":        wsName,
				"workspace_id":     wsID.String(),
				"query":            contextQueryFlag,
				"token_budget":     contextMaxTokensFlag,
				"estimated_tokens": ob.EstimatedTokens,
				"truncated":        ob.Truncated,
				"overview":         ov,
				"onboarding":       ob,
				"doc_knowledge":    docHits,
			}
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			return enc.Encode(payload)
		}

		if ov != nil {
			fmt.Print(overview.FormatMarkdown(ov, false))
			fmt.Println()
		}
		fmt.Print(ob.Markdown)
		return nil
	},
}

func init() {
	_ = knowledge.DocKnowledgeItem{}
	contextCmd.Flags().StringVarP(&contextWorkspaceFlag, "workspace", "w", "", "Workspace name (default: GARUDA_WORKSPACE)")
	contextCmd.Flags().StringVar(&contextRepoFlag, "repo", ".", "Repository path for CODEOWNERS, services.yaml, and git history")
	contextCmd.Flags().StringVarP(&contextQueryFlag, "query", "q", "", "Optional search focus across ingested documentation knowledge")
	contextCmd.Flags().IntVar(&contextMaxTokensFlag, "max-tokens", 4000, "Maximum estimated output tokens for the context markdown bundle")
	contextCmd.Flags().BoolVarP(&contextJSONFlag, "json", "j", false, "Emit structured JSON context bundle")
	rootCmd.AddCommand(contextCmd)
}
