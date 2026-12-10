// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/myshra777-ai/garuda/internal/diff"
	"github.com/myshra777-ai/garuda/internal/policy"
	"github.com/myshra777-ai/garuda/internal/store"
	"github.com/myshra777-ai/garuda/internal/talon"
	"github.com/spf13/cobra"
)

var (
	talonWorkspaceFlag     string
	talonPoliciesDirFlag   string
	talonTargetFlag        string
	talonRepoDirFlag       string
	talonStagedFlag        bool
	talonDiffFlag          string
	talonFilesFlag         string
	talonHookFlag          bool
	talonFailOnBlockFlag   bool
	talonFailOnReviewFlag  bool
	talonCoverageGateFlag  string
	talonJSONFlag          bool
	talonMaxRetriesFlag    int
	talonAutoIndexFlag     bool
	talonTagsFlag          string
	talonPlatformFlag      string
	talonCGOFlag           bool
	talonMatrixFlag        bool
	talonCommitFlag        string
	talonWorktreeDirtyFlag bool
	talonDirtyTreeHashFlag string
)

var talonCmd = &cobra.Command{
	Use:   "talon",
	Short: "Garuda Talon — Active AI Agent Execution Harness & Enforcement Gate",
	Long: `Garuda Talon transforms Garuda from a passive graph into an active, fail-closed
execution harness for AI coding agents (Cursor, Claude Code, Codex, Devin, Aider, Windsurf).

Subcommands:
  init      Compile .garuda/TALON_CONTRACT.md and install active IDE & Git hooks
  contract  Print or regenerate the active workspace architectural & ADR contract
  brief     Generate deterministic pre-edit briefing for a file or symbol
  guard     Run incremental AST sync + diff-scoped policy & ADR check + build receipt + self-repair output
  run       Supervisor loop: run an agent command and auto-loop self-repair until ALLOW`,
}

var talonInitCmd = &cobra.Command{
	Use:   "init [repo_dir]",
	Short: "Compile active ADR/policy contract and install Cursor, Claude Code, Codex, Windsurf & Git hooks",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		repoDir := "."
		if len(args) > 0 {
			repoDir = args[0]
		}
		absRepo, err := filepath.Abs(repoDir)
		if err != nil {
			return err
		}

		ctx := context.Background()
		dbURL := getDBURL()
		if err := store.Migrate(dbURL, "migrations"); err != nil {
			fmt.Fprintf(os.Stderr, "warning: database migration failed: %v\n", err)
		}
		st, err := store.NewPostgresStore(dbURL)
		if err != nil {
			return fmt.Errorf("connect store: %w", err)
		}
		defer st.Close()

		tenantID := getTenantID()
		wsName := talonWorkspaceFlag
		if wsName == "" {
			wsName = getWorkspaceName()
		}
		wsID, err := store.ResolveWorkspaceID(ctx, st.Pool(), tenantID, wsName)
		if err != nil {
			ws, cErr := st.CreateWorkspace(ctx, tenantID.String(), wsName, "Initialized via garuda talon init")
			if cErr == nil && ws != nil {
				wsID = ws.ID
			}
		}
		if wsName == "" {
			wsName = filepath.Base(absRepo)
		}

		policyDir := talonPoliciesDirFlag
		if policyDir == "" {
			policyDir = filepath.Join(absRepo, "policies")
		}

		contract, err := talon.CompileContract(ctx, st.Pool(), tenantID, wsID, wsName, policyDir)
		if err != nil {
			return fmt.Errorf("compile contract: %w", err)
		}

		selfPath, err := os.Executable()
		if err != nil {
			selfPath = filepath.Join(absRepo, "bin", "garuda"+exeSuffix())
		}
		binDir := filepath.Dir(selfPath)
		mcpPath := filepath.Join(binDir, "garuda-mcp"+exeSuffix())

		summary, err := talon.InstallHooks(absRepo, selfPath, mcpPath, dbURL, wsName, contract)
		if err != nil {
			return fmt.Errorf("install talon hooks: %w", err)
		}

		if talonJSONFlag {
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			return enc.Encode(summary)
		}

		fmt.Println("🦅 Garuda Talon Active Enforcement Installed:")
		fmt.Printf("  • Contract:        %s\n", summary.ContractPath)
		fmt.Printf("  • Cursor Rule:     %s (alwaysApply: true)\n", summary.CursorRulePath)
		fmt.Printf("  • Cursor MCP:      %s (GARUDA_TALON_ENFORCE=true)\n", summary.CursorMCPPath)
		fmt.Printf("  • Claude Contract: %s\n", summary.ClaudeMDPath)
		fmt.Printf("  • Claude Hooks:    %s (PostToolUse -> garuda talon guard --hook)\n", summary.ClaudeSettings)
		fmt.Printf("  • Agents Contract: %s & %s\n", summary.AgentsMDPath, summary.WindsurfRulesPath)
		if summary.GitPreCommitPath != "" {
			fmt.Printf("  • Git Pre-Commit:  %s\n", summary.GitPreCommitPath)
		}
		if summary.GitCommitMsgPath != "" {
			fmt.Printf("  • Git Commit-Msg:  %s\n", summary.GitCommitMsgPath)
		}
		return nil
	},
}

var talonContractCmd = &cobra.Command{
	Use:   "contract [repo_dir]",
	Short: "Compile and print the active workspace ADR + policy architectural contract",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		repoDir := "."
		if len(args) > 0 {
			repoDir = args[0]
		}
		absRepo, _ := filepath.Abs(repoDir)

		ctx := context.Background()
		st, err := store.NewPostgresStore(getDBURL())
		if err != nil {
			return err
		}
		defer st.Close()

		tenantID := getTenantID()
		wsName := talonWorkspaceFlag
		if wsName == "" {
			wsName = getWorkspaceName()
		}
		wsID, resolvedWsName, err := store.EnsureWorkspaceID(ctx, st.Pool(), tenantID, wsName)
		if err != nil {
			return err
		}
		wsName = resolvedWsName

		policyDir := talonPoliciesDirFlag
		if policyDir == "" {
			policyDir = filepath.Join(absRepo, "policies")
		}

		contract, err := talon.CompileContract(ctx, st.Pool(), tenantID, wsID, wsName, policyDir)
		if err != nil {
			return err
		}

		if talonJSONFlag {
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			return enc.Encode(contract)
		}
		fmt.Print(contract.Markdown)
		return nil
	},
}

var talonBriefCmd = &cobra.Command{
	Use:     "brief [target_symbol_or_file]",
	Aliases: []string{"pre-edit", "pre_edit"},
	Short:   "Emit deterministic pre-flight context, blast radius, and ADR rules before editing",
	Args:    cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		target := talonTargetFlag
		if len(args) > 0 && target == "" {
			target = args[0]
		}

		ctx := context.Background()
		st, err := store.NewPostgresStore(getDBURL())
		if err != nil {
			return err
		}
		defer st.Close()

		tenantID := getTenantID()
		wsName := talonWorkspaceFlag
		if wsName == "" {
			wsName = getWorkspaceName()
		}
		wsID, resolvedWsName, err := store.EnsureWorkspaceID(ctx, st.Pool(), tenantID, wsName)
		if err != nil {
			return err
		}
		wsName = resolvedWsName

		brief, err := talon.BuildPreEditBriefing(ctx, st, tenantID, wsID, wsName, target, talonPoliciesDirFlag)
		if err != nil {
			return err
		}

		if talonJSONFlag {
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			return enc.Encode(brief)
		}

		fmt.Printf("🦅 GARUDA TALON PRE-EDIT BRIEFING (workspace: %s, target: %s)\n", brief.Workspace, brief.Target)
		if brief.BuildContext != nil {
			fmt.Printf("  • Build Receipt:   %s\n", brief.BuildContext.SummaryLine())
		}
		fmt.Printf("  • Transitive Blast Radius: %d entities (CRITICAL=%d, HIGH=%d)\n",
			brief.BlastRadiusTotal, brief.BySeverity["CRITICAL"], brief.BySeverity["HIGH"])
		for _, me := range brief.MatchedEntities {
			fmt.Printf("  • Symbol: %s.%s (%s, %d inbound edges) at %s\n",
				me.Package, me.Name, me.Kind, me.InboundEdges, me.FilePath)
		}
		for _, adr := range brief.ApplicableADRs {
			fmt.Printf("  • ADR Rule [%s]: %s %s %s %s (%s)\n",
				adr.Modality, adr.Subject, adr.Modality, adr.Predicate, adr.Object, adr.Document)
		}
		for _, pol := range brief.ActivePolicies {
			fmt.Printf("  • Policy [%s] %s (%s): %s\n",
				pol.Decision, pol.Title, pol.ID, pol.Reason)
		}
		return nil
	},
}

var talonGuardCmd = &cobra.Command{
	Use:     "guard [repo_dir]",
	Aliases: []string{"verify-edit", "verify_edit"},
	Short:   "Run incremental AST re-indexing + diff-scoped policy & ADR verification + build receipt + self-repair output",
	Args:    cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		repoDir := strings.TrimSpace(talonRepoDirFlag)
		if repoDir == "" {
			repoDir = "."
		}
		if len(args) > 0 {
			repoDir = args[0]
		}
		absRepo, err := filepath.Abs(repoDir)
		if err != nil {
			return err
		}

		cgoChanged := cmd.Flags().Changed("cgo") || os.Getenv("CGO_ENABLED") != ""
		cgoVal := talonCGOFlag
		if !cmd.Flags().Changed("cgo") && os.Getenv("CGO_ENABLED") != "" {
			cgoVal = os.Getenv("CGO_ENABLED") == "1" || strings.EqualFold(os.Getenv("CGO_ENABLED"), "true")
		}
		targetSpec := buildTargetFromFlags(talonPlatformFlag, talonTagsFlag, cgoChanged, cgoVal)

		ctx := context.Background()
		dbURL := getDBURL()
		if err := store.Migrate(dbURL, "migrations"); err != nil {
			fmt.Fprintf(os.Stderr, "warning: database migration failed: %v\n", err)
		}
		st, err := store.NewPostgresStore(dbURL)
		if err != nil {
			return err
		}
		defer st.Close()

		tenantID := getTenantID()
		wsName := talonWorkspaceFlag
		if wsName == "" {
			wsName = getWorkspaceName()
		}
		wsID, resolvedWsName, err := store.EnsureWorkspaceID(ctx, st.Pool(), tenantID, wsName)
		if err != nil {
			return err
		}
		wsName = resolvedWsName

		var explicit []string
		if talonFilesFlag != "" {
			for _, f := range strings.Split(talonFilesFlag, ",") {
				if trimmed := strings.TrimSpace(f); trimmed != "" {
					explicit = append(explicit, trimmed)
				}
			}
		}

		// Auto-index full repo if workspace has 0 entities, or incrementally sync dirty files
		if talonAutoIndexFlag {
			var entCount int
			_ = st.Pool().QueryRow(ctx, `SELECT COUNT(*)::int FROM entities WHERE workspace_id = $1 AND kind != 'external'`, wsID).Scan(&entCount)
			_, deltas, dErr := diff.CollectGitDeltas(absRepo, talonStagedFlag, talonDiffFlag, explicit)
			if entCount == 0 {
				workspaceFlag = wsName
				incrementalFlag = false
				saveFlag = true
				analyzeTargetFlag = talonPlatformFlag
				analyzeTagsFlag = talonTagsFlag
				analyzeCGOFlag = cgoVal
				origStdout := os.Stdout
				if talonJSONFlag || talonHookFlag {
					os.Stdout = os.Stderr
				}
				handleAnalyze(absRepo)
				os.Stdout = origStdout
			} else if dErr == nil && diff.HasSourceFileDeltas(deltas) {
				workspaceFlag = wsName
				incrementalFlag = true
				saveFlag = true
				analyzeTargetFlag = talonPlatformFlag
				analyzeTagsFlag = talonTagsFlag
				analyzeCGOFlag = cgoVal
				origStdout := os.Stdout
				if talonJSONFlag || talonHookFlag {
					os.Stdout = os.Stderr
				}
				handleAnalyze(absRepo)
				os.Stdout = origStdout
				incrementalFlag = false
			}
		}

		verdict, err := talon.RunGuard(ctx, st, tenantID, wsID, talon.GuardOptions{
			RepoDir:       absRepo,
			WorkspaceName: wsName,
			PolicyDir:     talonPoliciesDirFlag,
			Staged:        talonStagedFlag,
			DiffRev:       talonDiffFlag,
			ExplicitFiles: explicit,
			NetNewOnly:    true,
			SaveLedger:    true,
			HookMode:      talonHookFlag,
			BuildTarget:   targetSpec,
			Matrix:        talonMatrixFlag,
			CoverageGate:  talonCoverageGateFlag,
		})
		if err != nil {
			return err
		}

		if talonJSONFlag {
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			_ = enc.Encode(verdict)
		} else if talonHookFlag {
			if verdict.Outcome == string(policy.DecisionBlock) {
				fmt.Fprint(os.Stderr, verdict.SelfRepairPrompt)
				os.Exit(2)
			}
			fmt.Printf("✓ Garuda Talon Guard: %s (Net-New Violations: %d, Baseline: %d)\n",
				verdict.Outcome, verdict.NetNewViolationsCount, verdict.BaselineViolationsCount)
		} else {
			fmt.Println("╔═══════════════════════════════════════════════════════════════════╗")
			fmt.Println("║                  GARUDA TALON ACTIVE GUARD                        ║")
			fmt.Println("╚═══════════════════════════════════════════════════════════════════╝")
			fmt.Printf("  Workspace:   %s\n", verdict.Workspace)
			if verdict.BuildContext != nil {
				fmt.Printf("  Build Env:   %s\n", verdict.BuildContext.SummaryLine())
				fmt.Printf("  Reproduce:   %s\n", verdict.BuildContext.ReproduceCommand)
			}
			if verdict.EnvironmentDrift != nil && verdict.EnvironmentDrift.DriftDetected {
				fmt.Printf("  Env Drift:   ⚠️  %s\n", verdict.EnvironmentDrift.Summary)
			}
			fmt.Printf("  Diff Scope:  %d file(s), %d touched symbol(s)\n",
				len(verdict.TouchedFiles), len(verdict.TouchedSymbols))
			fmt.Printf("  Blast Radius:%d affected entities (CRITICAL=%d, HIGH=%d)\n",
				verdict.BlastRadiusAffected, verdict.BySeverity["CRITICAL"], verdict.BySeverity["HIGH"])
			for i, line := range verdict.EvidenceCoverage.SummaryLines() {
				if i == 0 {
					fmt.Printf("  Coverage:    %s\n", line)
				} else {
					fmt.Printf("               • %s\n", line)
				}
			}
			fmt.Printf("  Violations:  Net-New=%d  |  Baseline=%d  |  ADR Contradictions=%d\n",
				verdict.NetNewViolationsCount, verdict.BaselineViolationsCount, verdict.ADRContradictionsCount)
			if verdict.MerkleBlockHeight != nil {
				fmt.Printf("  Merkle Seal: RFC 6962 block #%d\n", *verdict.MerkleBlockHeight)
			}
			if len(verdict.MatrixResults) > 0 {
				fmt.Println("  Build Matrix:")
				for _, mr := range verdict.MatrixResults {
					fpShort := mr.GraphFingerprint
					if len(fpShort) > 10 {
						fpShort = fpShort[:10]
					}
					fmt.Printf("    • %-14s cgo=%-5t tags=%-8v files=%d (skipped=%d) edges=%d fp=%s [%s]\n",
						mr.TargetPlatform, mr.CGOEnabled, mr.BuildTags, mr.ActiveFilesCount, mr.SkippedByBuildTagsCount, mr.EdgesCount, fpShort, mr.Outcome)
				}
			}
			fmt.Printf("  OUTCOME:     %s\n", verdict.Outcome)
			if verdict.CoverageGate != nil && verdict.CoverageGate.Raised {
				fmt.Printf("  Raised from: %s (%s)\n", verdict.CoverageGate.PolicyOutcome, verdict.CoverageGate.Reason)
			}
			if verdict.SelfRepairPrompt != "" {
				fmt.Println("\n" + verdict.SelfRepairPrompt)
			}
		}

		if (talonFailOnBlockFlag || talonHookFlag) && verdict.Outcome == string(policy.DecisionBlock) {
			os.Exit(2)
		}
		if talonFailOnReviewFlag && (verdict.Outcome == string(policy.DecisionBlock) || verdict.Outcome == string(policy.DecisionReview)) {
			os.Exit(2)
		}
		return nil
	},
}

var talonRunCmd = &cobra.Command{
	Use:   "run -- <agent-command> [args...]",
	Short: "Supervisor harness: run a coding agent command and auto-loop self-repair until ALLOW",
	Args:  cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		absRepo, _ := filepath.Abs(".")
		ctx := context.Background()
		dbURL := getDBURL()
		if err := store.Migrate(dbURL, "migrations"); err != nil {
			fmt.Fprintf(os.Stderr, "warning: database migration failed: %v\n", err)
		}
		st, err := store.NewPostgresStore(dbURL)
		if err != nil {
			return err
		}
		defer st.Close()

		tenantID := getTenantID()
		wsName := talonWorkspaceFlag
		if wsName == "" {
			wsName = getWorkspaceName()
		}
		wsID, resolvedWsName, err := store.EnsureWorkspaceID(ctx, st.Pool(), tenantID, wsName)
		if err != nil {
			return err
		}
		wsName = resolvedWsName

		reIndex := func(dir string) {
			workspaceFlag = wsName
			incrementalFlag = true
			saveFlag = true
			handleAnalyze(dir)
			incrementalFlag = false
		}

		verdict, attempts, err := talon.RunHarnessLoop(
			ctx,
			st,
			tenantID,
			wsID,
			talon.GuardOptions{
				RepoDir:       absRepo,
				WorkspaceName: wsName,
				PolicyDir:     talonPoliciesDirFlag,
				NetNewOnly:    true,
				SaveLedger:    true,
			},
			args,
			talonMaxRetriesFlag,
			reIndex,
		)
		if err != nil {
			return err
		}

		fmt.Printf("\n🦅 Garuda Talon Supervisor finished after %d attempt(s): OUTCOME = %s\n",
			attempts, verdict.Outcome)
		if verdict.Outcome == string(policy.DecisionBlock) {
			fmt.Fprintln(os.Stderr, verdict.SelfRepairPrompt)
			os.Exit(2)
		}
		return nil
	},
}

func init() {
	for _, sub := range []*cobra.Command{talonInitCmd, talonContractCmd, talonBriefCmd, talonGuardCmd, talonRunCmd} {
		sub.Flags().StringVarP(&talonWorkspaceFlag, "workspace", "w", "", "Workspace name")
		sub.Flags().StringVar(&talonPoliciesDirFlag, "policies", "./policies", "Directory containing policy YAML files")
		sub.Flags().BoolVar(&talonJSONFlag, "json", false, "Emit JSON output")
	}

	talonBriefCmd.Flags().StringVar(&talonTargetFlag, "target", "", "Target symbol or file path")

	talonGuardCmd.Flags().BoolVar(&talonStagedFlag, "staged", false, "Check staged git index changes")
	talonGuardCmd.Flags().StringVar(&talonRepoDirFlag, "repo-dir", "", "Target repository directory (MCP parity with verify_edit)")
	talonGuardCmd.Flags().StringVar(&talonDiffFlag, "diff", "", "Git revision or range to check")
	talonGuardCmd.Flags().StringVar(&talonFilesFlag, "files", "", "Comma-separated list of modified files")
	talonGuardCmd.Flags().StringVar(&talonTagsFlag, "tags", "", "Comma-separated build tags / environment markers")
	talonGuardCmd.Flags().StringVar(&talonPlatformFlag, "platform", "", "Target platform (os/arch, e.g. linux/amd64)")
	talonGuardCmd.Flags().BoolVar(&talonCGOFlag, "cgo", false, "Enable CGO when evaluating Go //go:build constraints")
	talonGuardCmd.Flags().BoolVar(&talonMatrixFlag, "matrix", false, "Run cross-platform build matrix verification")
	talonGuardCmd.Flags().StringVar(&talonCommitFlag, "commit", "", "Exact git commit SHA for build receipt")
	talonGuardCmd.Flags().BoolVar(&talonWorktreeDirtyFlag, "worktree-dirty", false, "Assert working tree dirty state")
	talonGuardCmd.Flags().StringVar(&talonDirtyTreeHashFlag, "dirty-tree-hash", "", "Dirty working tree files hash")
	talonGuardCmd.Flags().BoolVar(&talonHookFlag, "hook", false, "Run in IDE/Claude hook mode (exits 2 with self-repair prompt on BLOCK)")
	talonGuardCmd.Flags().BoolVar(&talonFailOnBlockFlag, "fail-on-block", false, "Exit with code 2 when outcome is BLOCK")
	talonGuardCmd.Flags().BoolVar(&talonFailOnReviewFlag, "fail-on-review", false, "Exit with code 2 when outcome is REVIEW or BLOCK")
	talonGuardCmd.Flags().StringVar(&talonCoverageGateFlag, "coverage-gate", "", "How evidence coverage affects the outcome: standard (default), strict or report (or set GARUDA_COVERAGE_GATE)")
	talonGuardCmd.Flags().BoolVar(&talonAutoIndexFlag, "auto-index", true, "Incrementally re-index dirty files before evaluating")

	talonRunCmd.Flags().IntVar(&talonMaxRetriesFlag, "max-retries", 3, "Maximum self-repair attempts before aborting")

	talonCmd.AddCommand(talonInitCmd, talonContractCmd, talonBriefCmd, talonGuardCmd, talonRunCmd)
	rootCmd.AddCommand(talonCmd)
}
