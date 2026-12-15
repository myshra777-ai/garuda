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

	"github.com/myshra777-ai/garuda/internal/analyzer"
	"github.com/myshra777-ai/garuda/internal/briefing"
	"github.com/myshra777-ai/garuda/internal/diff"
	"github.com/myshra777-ai/garuda/internal/impact"
	"github.com/myshra777-ai/garuda/internal/store"
	"github.com/myshra777-ai/garuda/internal/talon"
	"github.com/spf13/cobra"
)

var (
	prBriefWorkspaceFlag string
	prBriefDiffFlag      string
	prBriefStagedFlag    bool
	prBriefFilesFlag     string
	prBriefSymbolFlag    string
	prBriefServicesFlag  string
	prBriefMaxDepthFlag  int
	prBriefJSONFlag      bool
	prBriefOutputFlag    string
)

var prBriefCmd = &cobra.Command{
	Use:   "pr-brief [dir]",
	Short: "Generate a PR Change Brief with reverse AST entrypoint tracing, impacted services, and CODEOWNERS/services.yaml owners",
	Long: `Traces incoming AST edges backwards from modified symbols (or --symbol) up to
service boundaries and entrypoints (HTTP routes, gRPC handlers, CLI commands, workers,
and services.yaml entrypoints), maps impacted services to CODEOWNERS and services.yaml
owners, and renders a concise Markdown or JSON PR Change Brief.`,
	Args: cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx := context.Background()
		dir := "."
		if len(args) > 0 {
			dir = args[0]
		}
		absDir, err := filepath.Abs(dir)
		if err != nil {
			return err
		}

		catalog, err := impact.LoadServiceCatalog(absDir, prBriefServicesFlag)
		if err != nil {
			return err
		}
		co := briefing.LoadCodeowners(absDir)

		st, err := store.NewPostgresStore(getDBURL())
		if err != nil {
			return fmt.Errorf("connect to store: %w", err)
		}
		defer st.Close()

		tenantID := getTenantID()
		wsName := prBriefWorkspaceFlag
		if wsName == "" {
			wsName = getWorkspaceName()
		}
		wsID, resolvedName, err := st.ResolveWorkspaceTarget(ctx, tenantID, wsName)
		if err != nil {
			return err
		}
		wsName = resolvedName

		idx, err := st.BuildImpactIndex(ctx, wsID)
		if err != nil {
			return fmt.Errorf("build impact index: %w", err)
		}

		var targetIDs []string
		var touchedFiles []string
		var touchedSymbols []string
		diffScope := prBriefSymbolFlag
		var cov *talon.EvidenceCoverage

		if prBriefSymbolFlag != "" {
			var entityIDStr string
			_ = st.Pool().QueryRow(ctx, `
				SELECT id::text FROM entities
				WHERE workspace_id = $1 AND name = $2 AND kind != 'external'
				ORDER BY is_exported DESC LIMIT 1
			`, wsID, prBriefSymbolFlag).Scan(&entityIDStr)
			if entityIDStr != "" {
				targetIDs = append(targetIDs, entityIDStr)
				touchedSymbols = append(touchedSymbols, prBriefSymbolFlag)
			}
		} else {
			var explicitFiles []string
			if prBriefFilesFlag != "" {
				for _, f := range strings.Split(prBriefFilesFlag, ",") {
					if t := strings.TrimSpace(f); t != "" {
						explicitFiles = append(explicitFiles, t)
					}
				}
			}
			mode, deltas, dErr := diff.CollectGitDeltas(absDir, prBriefStagedFlag, prBriefDiffFlag, explicitFiles)
			covIn := talon.CoverageInputs{
				DiffError:      dErr,
				GraphAvailable: true,
			}
			for _, d := range deltas {
				covIn.ChangedFiles = append(covIn.ChangedFiles, d.FilePath)
			}
			diffScope = mode
			if dErr == nil {
				diffRes, rErr := diff.ResolveTouchedEntities(ctx, st.Pool(), wsID, absDir, mode, prBriefDiffFlag, deltas)
				if rErr != nil {
					covIn.DiffError = rErr
					covIn.GraphAvailable = false
					diffRes = nil
				}
				if diffRes != nil {
					diffScope = diffRes.Mode
					touchedFiles = diffRes.TouchedFiles
					covIn.ResolvedFiles = diffRes.ResolvedFiles
					covIn.TouchedEntities = len(diffRes.TouchedEntities)
					for _, te := range diffRes.TouchedEntities {
						targetIDs = append(targetIDs, te.ID.String())
						touchedSymbols = append(touchedSymbols, fmt.Sprintf("%s.%s (%s:%d)", te.Package, te.Name, filepath.Base(te.FilePath), te.LineStart))
					}
				}
			}
			cov = talon.ComputeEvidenceCoverage(covIn)
			cov.TestEvidence = talon.CollectTestEvidence(absDir, covIn.ChangedFiles, analyzer.ResolveBuildContext(absDir, "", wsName, nil))
		}

		cfg := impact.DefaultServiceTraceConfig()
		if prBriefMaxDepthFlag > 0 {
			cfg.MaxDepth = prBriefMaxDepthFlag
		}
		trace := impact.TraceServiceImpact(idx, targetIDs, catalog, co.Match, absDir, cfg)

		sevMap := map[string]int{"CRITICAL": 0, "HIGH": 0, "MEDIUM": 0, "LOW": 0}
		for _, svc := range trace.Services {
			sevMap[string(svc.Severity)] += svc.AffectedCount
		}

		outcome := "ALLOW"
		var covVerdict string
		var covGaps []string
		if cov != nil {
			covVerdict = cov.Verdict
			covGaps = cov.Gaps
			if cov.Verdict == talon.CoverageInconclusive || cov.Verdict == talon.CoveragePartial {
				outcome = "REVIEW"
			}
		}

		brief := impact.BuildPRChangeBrief(impact.PRChangeBriefInput{
			Workspace:        wsName,
			DiffScope:        diffScope,
			Outcome:          outcome,
			CoverageVerdict:  covVerdict,
			CoverageGaps:     covGaps,
			TouchedFiles:     touchedFiles,
			TouchedSymbols:   touchedSymbols,
			AffectedEntities: trace.TotalAffectedEntities,
			BySeverity:       sevMap,
			ServiceTrace:     trace,
			ReproduceCommand: fmt.Sprintf("garuda pr-brief --workspace %s", wsName),
		})
		if cov != nil && cov.TestEvidence != nil {
			brief.TestEvidence = cov.TestEvidence
		}

		var outBytes []byte
		if prBriefJSONFlag {
			outBytes, err = json.MarshalIndent(brief, "", "  ")
			if err != nil {
				return err
			}
			outBytes = append(outBytes, '\n')
		} else {
			outBytes = []byte(brief.RenderMarkdown())
		}

		if prBriefOutputFlag != "" && prBriefOutputFlag != "-" {
			if err := os.WriteFile(prBriefOutputFlag, outBytes, 0o644); err != nil {
				return fmt.Errorf("write pr-brief output: %w", err)
			}
			fmt.Printf("Wrote PR Change Brief to %s\n", prBriefOutputFlag)
			return nil
		}
		_, err = os.Stdout.Write(outBytes)
		return err
	},
}

func init() {
	prBriefCmd.Flags().StringVarP(&prBriefWorkspaceFlag, "workspace", "w", "", "Workspace name")
	prBriefCmd.Flags().StringVar(&prBriefDiffFlag, "diff", "", "Git revision or range (e.g. main...HEAD)")
	prBriefCmd.Flags().BoolVar(&prBriefStagedFlag, "staged", false, "Trace staged git index changes")
	prBriefCmd.Flags().StringVar(&prBriefFilesFlag, "files", "", "Comma-separated list of modified files")
	prBriefCmd.Flags().StringVar(&prBriefSymbolFlag, "symbol", "", "Single target symbol to trace backwards to entrypoints")
	prBriefCmd.Flags().StringVar(&prBriefServicesFlag, "services", "", "Path to services.yaml (auto-detects .garuda/services.yaml or services.yaml)")
	prBriefCmd.Flags().IntVar(&prBriefMaxDepthFlag, "max-depth", 6, "Maximum reverse AST hop depth to trace entrypoints")
	prBriefCmd.Flags().BoolVar(&prBriefJSONFlag, "json", false, "Emit structured PR Change Brief as JSON")
	prBriefCmd.Flags().StringVarP(&prBriefOutputFlag, "output", "o", "", "Write PR Change Brief to file path (default: stdout)")
	rootCmd.AddCommand(prBriefCmd)
}
