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
	"github.com/myshra777-ai/garuda/internal/store"
	"github.com/spf13/cobra"
)

var (
	briefJSONFlag       bool
	briefOnboardingFlag bool
	briefRepoFlag       string
	briefWorkspaceFlag  string
	briefMaxTokensFlag  int
)

func init() {
	briefCmd.Flags().BoolVarP(&briefJSONFlag, "json", "j", false, "Output briefing in structured JSON format")
	briefCmd.Flags().BoolVar(&briefOnboardingFlag, "onboarding", false, "Render a P12 AI agent first-connect onboarding brief (components, blast radius, impacted services/owners, rules, decisions)")
	briefCmd.Flags().StringVar(&briefRepoFlag, "repo", ".", "Repository path used to load CODEOWNERS and git-history decisions")
	briefCmd.Flags().StringVarP(&briefWorkspaceFlag, "workspace", "w", "", "Workspace name (default: GARUDA_WORKSPACE)")
	briefCmd.Flags().IntVar(&briefMaxTokensFlag, "max-tokens", 0, "Optional token ceiling for --onboarding context generation")
}

var briefCmd = &cobra.Command{
	Use:   "brief",
	Short: "Session-start briefing: workspace state, trust anchor, scale, hubs, impact, owners, policies, and what changed",
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx := context.Background()

		dbURL := getDBURL()
		st, err := store.NewPostgresStore(dbURL)
		if err != nil {
			return fmt.Errorf("failed to connect to store: %w", err)
		}
		defer st.Close()

		tenantID := getTenantID()
		workspaceName := strings.TrimSpace(briefWorkspaceFlag)
		if workspaceName == "" {
			workspaceName = getWorkspaceName()
		}

		workspaceID, resolvedName, err := st.ResolveWorkspaceTarget(ctx, tenantID, workspaceName)
		if err != nil {
			return err
		}
		workspaceName = resolvedName

		agentID := "cli-operator"
		sessionID := "cli-brief"

		if briefOnboardingFlag {
			ob, err := briefing.LoadWorkspaceOnboardingBrief(
				ctx, st, tenantID, workspaceID, workspaceName, agentID, true, briefRepoFlag,
			)
			if err != nil {
				return fmt.Errorf("build onboarding brief: %w", err)
			}
			if briefMaxTokensFlag > 0 {
				ob = briefing.ApplyTokenBudget(ob, briefMaxTokensFlag)
			}
			if briefJSONFlag {
				enc := json.NewEncoder(os.Stdout)
				enc.SetIndent("", "  ")
				return enc.Encode(ob)
			}
			fmt.Print(ob.Markdown)
			return nil
		}

		briefingDTO, err := st.GetBriefing(ctx, tenantID, workspaceID, workspaceName, agentID, sessionID)
		if err != nil {
			return fmt.Errorf("build briefing: %w", err)
		}

		if briefJSONFlag {
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			return enc.Encode(briefingDTO)
		}

		fmt.Printf("\n🌐 GARUDA BRIEFING: %s\n", briefingDTO.Workspace)
		fmt.Println(strings.Repeat("━", 65))
		fmt.Printf("Session:  %s\n", briefingDTO.SessionID)
		fmt.Printf("Agent:    %s\n\n", briefingDTO.AgentID)

		fmt.Println("🔒 Trust")
		fmt.Printf("   • Status:      %s\n", briefingDTO.Trust.Status)
		fmt.Printf("   • Block:       #%d\n", briefingDTO.Trust.BlockHeight)
		if briefingDTO.Trust.MerkleRoot != "" {
			root := briefingDTO.Trust.MerkleRoot
			if len(root) > 16 {
				root = root[:16] + "..."
			}
			fmt.Printf("   • Merkle root: %s\n", root)
		}

		fmt.Println("\n📊 Scale")
		fmt.Printf("   • Repositories:        %d\n", briefingDTO.Scale.Repositories)
		fmt.Printf("   • Entities:            %d\n", briefingDTO.Scale.Entities)
		fmt.Printf("   • Claims:              %d\n", briefingDTO.Scale.Claims)
		fmt.Printf("   • Cross-repo bridges:  %d\n", briefingDTO.Scale.CrossRepoBridges)

		if len(briefingDTO.Hubs) > 0 {
			fmt.Println("\n🏛️  Architectural hubs")
			for _, h := range briefingDTO.Hubs {
				shortPkg := h.Package
				if parts := strings.Split(h.Package, "/"); len(parts) > 0 {
					shortPkg = parts[len(parts)-1]
				}
				fmt.Printf("   • %s.%s (%s) ── %d inbound edges\n", shortPkg, h.Name, h.Kind, h.Callers)
			}
		}

		fmt.Println("\n🛡️  Policies")
		fmt.Printf("   • Active: %d\n", briefingDTO.Policies.ActiveCount)
		for _, t := range briefingDTO.Policies.Titles {
			fmt.Printf("     - %s\n", t)
		}

		fmt.Println("\n⚠️  Attention")
		fmt.Printf("   • Open contradictions:   %d\n", briefingDTO.Attention.OpenContradictions)
		fmt.Printf("   • Undocumented entities: %d\n", briefingDTO.Attention.UndocumentedExportedEntities)
		fmt.Printf("   • Drift findings:        %d\n", briefingDTO.Attention.DriftFindings)

		fmt.Println("\n🆕 New since last briefing")
		if !briefingDTO.NewSince.HasPriorBriefing {
			fmt.Println("   • No prior briefing on record.")
		} else {
			fmt.Printf("   • Claims added:        %d\n", briefingDTO.NewSince.ClaimsAdded)
			fmt.Printf("   • Verifications since: %d\n", briefingDTO.NewSince.VerificationsSince)
		}
		fmt.Println(strings.Repeat("━", 65))
		return nil
	},
}

func init() {
	rootCmd.AddCommand(briefCmd)
}
