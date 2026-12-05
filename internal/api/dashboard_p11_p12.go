// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package api

import (
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/myshra777-ai/garuda/internal/briefing"
	"github.com/myshra777-ai/garuda/internal/history"
	"github.com/myshra777-ai/garuda/internal/store"
)

// HandleDashboardChangeHistory serves GET /api/v1/dashboard/change-history (P11).
// Returns a bounded git history window, commit/doc historical decisions, and
// written-rule violation trends for the authenticated user's active workspace.
// Author details are omitted by default.
func (s *Server) HandleDashboardChangeHistory(w http.ResponseWriter, r *http.Request) {
	applySecurityHeaders(w)
	pgStore, ok := s.store.(*store.PostgresStore)
	if !ok || pgStore == nil || pgStore.Pool() == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "workspace store unavailable", nil)
		return
	}

	ctx := r.Context()
	scope, err := workspaceScopeFromRequest(ctx, r, pgStore)
	if err != nil {
		writeJSONError(w, http.StatusForbidden, "no access to requested workspace", nil)
		return
	}

	limit := 25
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		if parsed, pErr := strconv.Atoi(raw); pErr == nil && parsed >= 1 && parsed <= 200 {
			limit = parsed
		}
	}

	var repoRoot string
	_ = pgStore.Pool().QueryRow(ctx, `
		SELECT COALESCE(root_path, '')
		FROM repositories
		WHERE workspace_id = $1 AND root_path IS NOT NULL AND root_path != ''
		ORDER BY updated_at DESC NULLS LAST, created_at DESC
		LIMIT 1
	`, scope.WorkspaceID).Scan(&repoRoot)

	if repoRoot != "" {
		if st, sErr := os.Stat(repoRoot); sErr != nil || !st.IsDir() {
			repoRoot = ""
		}
	}
	if repoRoot == "" {
		repoRoot = workspaceRepoRoot(ctx, pgStore, scope.WorkspaceID)
	}
	if repoRoot == "" {
		if home, hErr := os.UserHomeDir(); hErr == nil && home != "" {
			for _, cand := range []string{
				filepath.Join(home, ".garuda", "repos", scope.WorkspaceName),
				filepath.Join(home, "garuda-benchmark", "repos", scope.WorkspaceName),
			} {
				if st, sErr := os.Stat(filepath.Join(cand, ".git")); sErr == nil && (st.IsDir() || st.Mode().IsRegular()) {
					repoRoot = cand
					break
				}
			}
		}
	}
	if repoRoot != "" && strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("rescan")), "true") {
		_ = exec.CommandContext(ctx, "git", "-C", repoRoot, "fetch", "--depth", "200", "origin").Run()
	}

	// Load persisted rule violation history snapshots for this workspace.
	var snapshots []history.RuleSnapshot
	rows, qErr := pgStore.Pool().Query(ctx, `
		SELECT rule_id, COALESCE(rule_title, ''), COALESCE(commit_sha, ''), observed_at, status, violation_count
		FROM rule_violation_history
		WHERE workspace_id = $1
		ORDER BY observed_at ASC
		LIMIT 500
	`, scope.WorkspaceID)
	if qErr == nil {
		defer rows.Close()
		for rows.Next() {
			var snap history.RuleSnapshot
			var obsAt time.Time
			if scanErr := rows.Scan(&snap.RuleID, &snap.RuleTitle, &snap.CommitSHA, &obsAt, &snap.Status, &snap.ViolationCount); scanErr == nil {
				snap.RecordedAt = obsAt.UTC().Format(time.RFC3339)
				snapshots = append(snapshots, snap)
			}
		}
	}
	trends := history.ComputeRuleTrends(snapshots)

	if repoRoot == "" {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status":              "no_local_repo",
			"workspace":           scope.WorkspaceName,
			"message":             "Repository directory is not available on this host; showing recorded rule trends only.",
			"commits":             []history.CommitRecord{},
			"extracted_decisions": []history.HistoricalDecision{},
			"rule_trends":         trends,
		})
		return
	}

	includeAuthors := strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("include_authors")), "true")
	rep, scanErr := history.ScanWindow(ctx, history.Options{
		RepoDir:        repoRoot,
		MaxCommits:     limit,
		IncludeAuthors: includeAuthors,
	})
	if scanErr != nil {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status":              "unavailable",
			"workspace":           scope.WorkspaceName,
			"message":             scanErr.Error(),
			"commits":             []history.CommitRecord{},
			"extracted_decisions": []history.HistoricalDecision{},
			"rule_trends":         trends,
		})
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":              "ok",
		"workspace":           scope.WorkspaceName,
		"head_commit":         rep.HeadCommit,
		"commits_scanned":     rep.CommitCount,
		"commits":             rep.Commits,
		"extracted_decisions": rep.ExtractedDecisions,
		"rule_trends":         trends,
	})
}

// HandleDashboardDraftADR serves POST /api/v1/dashboard/draft-adr (P12).
// Generates a MADR-compatible Markdown ADR and companion YAML policy proposal
// strictly in memory for human review. Never writes to disk automatically.
func (s *Server) HandleDashboardDraftADR(w http.ResponseWriter, r *http.Request) {
	applySecurityHeaders(w)
	pgStore, ok := s.store.(*store.PostgresStore)
	if !ok || pgStore == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "workspace store unavailable", nil)
		return
	}

	scope, err := workspaceScopeFromRequest(r.Context(), r, pgStore)
	if err != nil {
		writeJSONError(w, http.StatusForbidden, "no access to requested workspace", nil)
		return
	}

	var req briefing.DraftADRRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid draft ADR JSON: "+err.Error(), nil)
		return
	}
	if strings.TrimSpace(req.Workspace) == "" {
		req.Workspace = scope.WorkspaceName
	}

	res, genErr := briefing.GenerateDraftADR(req)
	if genErr != nil {
		writeJSONError(w, http.StatusBadRequest, genErr.Error(), nil)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(res)
}
