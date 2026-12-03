// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/google/uuid"
	"github.com/myshra777-ai/garuda/internal/briefing"
	"github.com/myshra777-ai/garuda/internal/history"
)

// handleChangeHistory implements `garuda.change_history` (Phase P11).
// Reads a bounded incremental git history window, attributes a specific
// file:line finding via git blame, reports written-rule violation trends,
// and extracts historical decisions from commits and docs.
// Author details are omitted by default unless include_authors=true.
func (s *MCPServer) handleChangeHistory(args map[string]interface{}) (interface{}, error) {
	ctx := context.Background()
	tenantID, workspaceID, err := s.resolveTenantAndWorkspace(args)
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

	includeAuthors, _ := args["include_authors"].(bool)
	limit := history.DefaultMaxCommits
	if v, ok := args["limit"].(float64); ok && v > 0 {
		limit = int(v)
	}
	sinceCommit, _ := args["since_commit"].(string)

	// If file is provided, run git-blame attribution for that specific finding.
	if fileArg, ok := args["file"].(string); ok && strings.TrimSpace(fileArg) != "" {
		if _, ok := confinePath(repoDir, fileArg); !ok {
			return map[string]interface{}{
				"status": "rejected",
				"reason": fmt.Sprintf("file %q escapes repository root", fileArg),
			}, nil
		}
		lineNum := 1
		if lv, ok := args["line"].(float64); ok && lv > 0 {
			lineNum = int(lv)
		}
		origin, bErr := history.AttributeFinding(ctx, repoDir, fileArg, lineNum, includeAuthors)
		if bErr != nil {
			return map[string]interface{}{
				"status":          "unavailable",
				"workspace":       wsName,
				"file":            fileArg,
				"line":            lineNum,
				"include_authors": includeAuthors,
				"reason":          bErr.Error(),
			}, nil
		}
		return map[string]interface{}{
			"status":          "ok",
			"workspace":       wsName,
			"include_authors": includeAuthors,
			"finding_origin":  origin,
		}, nil
	}

	// Load incremental cursor from PostgreSQL if since_commit was not passed explicitly.
	if strings.TrimSpace(sinceCommit) == "" && s.store != nil && s.safePool() != nil && workspaceID != uuid.Nil {
		var savedSHA string
		if qErr := s.safePool().QueryRow(ctx, `
			SELECT last_commit_sha
			FROM workspace_history_cursors
			WHERE tenant_id = $1 AND workspace_id = $2 AND repo_path = $3
		`, tenantID, workspaceID, repoDir).Scan(&savedSHA); qErr == nil && savedSHA != "" {
			sinceCommit = savedSHA
		}
	}

	rep, scanErr := history.ScanWindow(ctx, history.Options{
		RepoDir:        repoDir,
		MaxCommits:     limit,
		SinceCommit:    sinceCommit,
		IncludeAuthors: includeAuthors,
	})
	if scanErr != nil {
		return map[string]interface{}{
			"status":          "unavailable",
			"workspace":       wsName,
			"include_authors": includeAuthors,
			"reason":          scanErr.Error(),
			"commits":         []history.CommitRecord{},
			"rule_trends":     []history.RuleTrend{},
		}, nil
	}

	// Compute written-rule violation trends from PostgreSQL if available.
	var ruleTrends []history.RuleTrend
	if s.store != nil && s.safePool() != nil && workspaceID != uuid.Nil {
		rows, qErr := s.safePool().Query(ctx, `
			SELECT rule_id, rule_title, commit_sha, status, violation_count, recorded_at::text
			FROM rule_violation_history
			WHERE tenant_id = $1 AND workspace_id = $2
			ORDER BY recorded_at ASC
			LIMIT 500
		`, tenantID, workspaceID)
		if qErr == nil {
			var snaps []history.RuleSnapshot
			for rows.Next() {
				var snap history.RuleSnapshot
				if rows.Scan(&snap.RuleID, &snap.RuleTitle, &snap.CommitSHA, &snap.Status, &snap.ViolationCount, &snap.RecordedAt) == nil {
					snaps = append(snaps, snap)
				}
			}
			rows.Close()
			ruleTrends = history.ComputeRuleTrends(snaps)
		}
	}
	if ruleTrends == nil {
		ruleTrends = []history.RuleTrend{}
	}

	return map[string]interface{}{
		"status":              "ok",
		"workspace":           wsName,
		"head_commit":         rep.HeadCommit,
		"since_commit":        rep.SinceCommit,
		"incremental":         rep.Incremental,
		"include_authors":     rep.IncludeAuthors,
		"commit_count":        rep.CommitCount,
		"commits":             rep.Commits,
		"extracted_decisions": rep.ExtractedDecisions,
		"rule_trends":         ruleTrends,
		"scanned_at":          rep.ScannedAt,
	}, nil
}

// handleOnboardingBrief implements `garuda.onboarding_brief` (Phase P12).
// Produces a concise first-connect orientation brief for AI agents covering
// key components, risky code with real 3-hop blast radius, impacted services,
// CODEOWNERS ownership, active rules, and recent decisions.
func (s *MCPServer) handleOnboardingBrief(args map[string]interface{}) (interface{}, error) {
	ctx := context.Background()
	tenantID, workspaceID, err := s.resolveTenantAndWorkspace(args)
	if err != nil {
		return nil, err
	}

	wsName, _ := args["workspace"].(string)
	if strings.TrimSpace(wsName) == "" {
		wsName = defaultWorkspaceName()
	}
	agentID, _ := args["agent_id"].(string)
	if strings.TrimSpace(agentID) == "" {
		agentID = s.clientName
	}

	repoDir := resolveMCPRepoRoot()
	brief, bErr := briefing.LoadWorkspaceOnboardingBrief(ctx, s.store, tenantID, workspaceID, wsName, agentID, !s.oriented, repoDir)
	if bErr != nil {
		return nil, bErr
	}
	s.markOriented()
	return brief, nil
}

// handleDraftADR implements `garuda.draft_adr` (Phase P12).
// Proposes a MADR-compatible Markdown ADR and companion declarative YAML policy
// for human approval. Never writes files or mutates state automatically.
func (s *MCPServer) handleDraftADR(args map[string]interface{}) (interface{}, error) {
	if _, _, err := s.resolveTenantAndWorkspace(args); err != nil {
		return nil, err
	}

	title, _ := args["title"].(string)
	if strings.TrimSpace(title) == "" {
		return nil, fmt.Errorf("title is required")
	}

	num := 1
	if v, ok := args["number"].(float64); ok && v > 0 {
		num = int(v)
	}
	wsName, _ := args["workspace"].(string)
	ctxText, _ := args["context"].(string)
	decText, _ := args["decision"].(string)
	conseq, _ := args["consequences"].(string)
	subj, _ := args["rule_subject"].(string)
	mod, _ := args["rule_modality"].(string)
	pred, _ := args["rule_predicate"].(string)
	obj, _ := args["rule_object"].(string)
	sev, _ := args["severity"].(string)

	return briefing.GenerateDraftADR(briefing.DraftADRRequest{
		Number:        num,
		Title:         title,
		Context:       ctxText,
		Decision:      decText,
		Consequences:  conseq,
		RuleSubject:   subj,
		RuleModality:  mod,
		RulePredicate: pred,
		RuleObject:    obj,
		Severity:      sev,
		Workspace:     wsName,
	})
}

func defaultWorkspaceName() string {
	if v := strings.TrimSpace(os.Getenv("GARUDA_WORKSPACE")); v != "" {
		return v
	}
	return "default"
}
