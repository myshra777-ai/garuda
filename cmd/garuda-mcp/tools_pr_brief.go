// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/myshra777-ai/garuda/internal/analyzer"
	"github.com/myshra777-ai/garuda/internal/briefing"
	"github.com/myshra777-ai/garuda/internal/diff"
	"github.com/myshra777-ai/garuda/internal/impact"
	"github.com/myshra777-ai/garuda/internal/talon"
)

// sanitizePRBriefDiff validates a git revision or range string so user-provided
// MCP arguments cannot inject git flags.
func sanitizePRBriefDiff(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", true
	}
	if len(s) > 128 || strings.HasPrefix(s, "-") {
		return "", false
	}
	const allowed = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789._/~^:-@"
	buf := make([]byte, len(s))
	for i := 0; i < len(s); i++ {
		idx := strings.IndexByte(allowed, s[i])
		if idx < 0 {
			return "", false
		}
		buf[i] = allowed[idx]
	}
	return string(buf), true
}

// handlePRBrief implements `garuda.pr_brief` (P0.4).
// Traces incoming AST edges backwards from a target symbol or git diff up to
// service boundaries and entrypoints (HTTP routes, gRPC handlers, CLI commands,
// services.yaml entrypoints), resolves CODEOWNERS / services.yaml owners, and
// returns both the structured PRChangeBrief JSON and Markdown summary.
func (s *MCPServer) handlePRBrief(args map[string]interface{}) (interface{}, error) {
	ctx := context.Background()
	_, workspaceID, err := s.resolveTenantAndWorkspace(args)
	if err != nil {
		return nil, err
	}

	wsName, _ := args["workspace"].(string)
	if strings.TrimSpace(wsName) == "" {
		wsName = defaultWorkspaceName()
	}

	repoDir, _ := args["repo_dir"].(string)
	if strings.TrimSpace(repoDir) == "" || strings.TrimSpace(repoDir) == "." {
		repoDir = resolveMCPRepoRoot()
	} else {
		confined, ok := confineToAny(mcpAllowedRoots(), repoDir)
		if !ok {
			return map[string]interface{}{
				"status": "rejected",
				"reason": fmt.Sprintf("repo_dir %q is outside allowed MCP roots", repoDir),
			}, nil
		}
		repoDir = confined
	}

	servicesPath, _ := args["services"].(string)
	if strings.TrimSpace(servicesPath) != "" {
		confinedSvc, ok := confinePath(repoDir, servicesPath)
		if !ok {
			return map[string]interface{}{
				"status": "rejected",
				"reason": fmt.Sprintf("services path %q escapes repository root", servicesPath),
			}, nil
		}
		servicesPath = confinedSvc
	}

	diffRangeRaw, _ := args["diff"].(string)
	diffRange, ok := sanitizePRBriefDiff(diffRangeRaw)
	if !ok {
		return map[string]interface{}{
			"status": "rejected",
			"reason": fmt.Sprintf("invalid git diff revision %q", diffRangeRaw),
		}, nil
	}

	catalog, catErr := impact.LoadServiceCatalog(repoDir, servicesPath)
	if catErr != nil {
		return map[string]interface{}{
			"status": "error",
			"reason": fmt.Sprintf("load services catalog: %v", catErr),
		}, nil
	}
	co := briefing.LoadCodeowners(repoDir)

	if s.store == nil || s.safePool() == nil {
		emptyBrief := impact.BuildPRChangeBrief(impact.PRChangeBriefInput{
			Workspace:        wsName,
			DiffScope:        "unavailable",
			Outcome:          "REVIEW",
			CoverageVerdict:  talon.CoverageInconclusive,
			CoverageGaps:     []string{"PostgreSQL workspace store is not connected; run garuda init and garuda analyze --save first"},
			ReproduceCommand: fmt.Sprintf("garuda pr-brief --workspace %s", wsName),
		})
		return map[string]interface{}{
			"status":    "unavailable",
			"workspace": wsName,
			"brief":     emptyBrief,
			"markdown":  emptyBrief.RenderMarkdown(),
		}, nil
	}

	idx, err := s.store.BuildImpactIndex(ctx, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("build impact index: %w", err)
	}

	symbolArg, _ := args["symbol"].(string)
	if strings.TrimSpace(symbolArg) == "" {
		if targetArg, ok := args["target"].(string); ok {
			symbolArg = targetArg
		}
	}
	symbolArg = strings.TrimSpace(symbolArg)
	staged, _ := args["staged"].(bool)

	var explicitFiles []string
	if rawFiles, ok := args["files"].(string); ok && strings.TrimSpace(rawFiles) != "" {
		for _, f := range strings.Split(rawFiles, ",") {
			t := strings.TrimSpace(f)
			if t == "" {
				continue
			}
			safe, ok := confinePath(repoDir, t)
			if !ok {
				return map[string]interface{}{
					"status": "rejected",
					"reason": fmt.Sprintf("file %q escapes repository root", t),
				}, nil
			}
			realRoot := repoDir
			if r, rErr := filepath.EvalSymlinks(repoDir); rErr == nil {
				realRoot = r
			}
			rel, relErr := filepath.Rel(realRoot, safe)
			if relErr != nil || !filepath.IsLocal(rel) || strings.Contains(rel, "..") {
				return map[string]interface{}{
					"status": "rejected",
					"reason": fmt.Sprintf("file %q escapes repository root", t),
				}, nil
			}
			explicitFiles = append(explicitFiles, filepath.ToSlash(rel))
		}
	}

	var targetIDs []string
	var touchedFiles []string
	var touchedSymbols []string
	diffScope := symbolArg
	var cov *talon.EvidenceCoverage

	if symbolArg != "" {
		var entityIDStr string
		_ = s.safePool().QueryRow(ctx, `
			SELECT id::text FROM entities
			WHERE workspace_id = $1 AND (name = $2 OR name ILIKE $3) AND kind != 'external'
			ORDER BY (name = $2) DESC, is_exported DESC LIMIT 1
		`, workspaceID, symbolArg, "%"+symbolArg+"%").Scan(&entityIDStr)
		if entityIDStr != "" {
			targetIDs = append(targetIDs, entityIDStr)
			touchedSymbols = append(touchedSymbols, symbolArg)
		}
	} else {
		mode, deltas, dErr := diff.CollectGitDeltas(repoDir, staged, diffRange, explicitFiles)
		covIn := talon.CoverageInputs{
			DiffError:      dErr,
			GraphAvailable: true,
		}
		for _, d := range deltas {
			covIn.ChangedFiles = append(covIn.ChangedFiles, d.FilePath)
		}
		diffScope = mode
		if dErr == nil {
			diffRes, rErr := diff.ResolveTouchedEntities(ctx, s.safePool(), workspaceID, repoDir, mode, diffRange, deltas)
			if rErr != nil {
				if errors.Is(rErr, diff.ErrInvalidPath) {
					return map[string]interface{}{
						"status": "rejected",
						"reason": rErr.Error(),
					}, nil
				}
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
		cov.TestEvidence = talon.CollectTestEvidence(repoDir, covIn.ChangedFiles, analyzer.ResolveBuildContext(repoDir, "", wsName, nil))
	}

	cfg := impact.DefaultServiceTraceConfig()
	if v, ok := args["max_depth"].(float64); ok && v > 0 && v <= 12 {
		cfg.MaxDepth = int(v)
	}
	if v, ok := args["include_inferred"].(bool); ok {
		cfg.IncludeInferred = v
	}

	trace := impact.TraceServiceImpact(idx, targetIDs, catalog, co.Match, repoDir, cfg)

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

	repro := fmt.Sprintf("garuda pr-brief --workspace %s", wsName)
	if symbolArg != "" {
		repro = fmt.Sprintf("garuda pr-brief --workspace %s --symbol %s", wsName, symbolArg)
	} else if diffRange != "" {
		repro = fmt.Sprintf("garuda pr-brief --workspace %s --diff %s", wsName, diffRange)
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
		ReproduceCommand: repro,
	})
	if cov != nil && cov.TestEvidence != nil {
		brief.TestEvidence = cov.TestEvidence
	}

	format, _ := args["format"].(string)
	format = strings.ToLower(strings.TrimSpace(format))
	resp := map[string]interface{}{
		"status":            "ok",
		"workspace":         wsName,
		"services_count":    len(brief.ImpactedServices),
		"entrypoints_count": len(brief.ReachedEntrypoints),
		"owners_to_notify":  brief.ImpactedOwners,
		"affected_entities": brief.AffectedEntities,
		"reproduce_command": brief.ReproduceCommand,
	}
	if format != "markdown" {
		resp["brief"] = brief
	}
	if format != "json" {
		resp["markdown"] = brief.RenderMarkdown()
	}
	return resp, nil
}
