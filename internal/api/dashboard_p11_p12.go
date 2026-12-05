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

	limit := 100
	fullHistory := false
	rawLimit := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("limit")))
	if rawLimit == "all" || rawLimit == "0" {
		fullHistory = true
		limit = 0
	} else if rawLimit != "" {
		if parsed, pErr := strconv.Atoi(rawLimit); pErr == nil && parsed >= 1 {
			if parsed > history.HardMaxCommits {
				parsed = history.HardMaxCommits
			}
			limit = parsed
		}
	}

	offset := 0
	if rawOff := strings.TrimSpace(r.URL.Query().Get("offset")); rawOff != "" {
		if parsed, pErr := strconv.Atoi(rawOff); pErr == nil && parsed >= 0 {
			offset = parsed
		}
	}

	sinceCommit := strings.TrimSpace(r.URL.Query().Get("since"))
	includeAuthors := strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("include_authors")), "true")
	wantRescan := strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("rescan")), "true")
	wantUnshallow := wantRescan || strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("unshallow")), "true")

	repoRoot := workspaceRepoRoot(ctx, pgStore, scope.WorkspaceID)
	if repoRoot == "" {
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
	}

	// If the local clone was previously shallow (--depth 1), unshallow on request
	// using blobless fetch so full 0 -> HEAD commit history is available immediately
	// without re-ingesting the workspace.
	if repoRoot != "" && wantUnshallow {
		if _, shErr := os.Stat(filepath.Join(repoRoot, ".git", "shallow")); shErr == nil {
			unsh := exec.CommandContext(ctx, "git", "-C", repoRoot, "fetch", "--unshallow", "--filter=blob:none")
			if unsh.Run() != nil {
				if exec.CommandContext(ctx, "git", "-C", repoRoot, "fetch", "--unshallow").Run() != nil {
					_ = exec.CommandContext(ctx, "git", "-C", repoRoot, "fetch", "origin").Run()
				}
			}
		} else if wantRescan {
			_ = exec.CommandContext(ctx, "git", "-C", repoRoot, "fetch", "--quiet").Run()
		}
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
			"total_commits":       0,
			"commits_scanned":     0,
			"offset":              0,
			"has_more":            false,
			"is_shallow":          false,
			"commits":             []history.CommitRecord{},
			"extracted_decisions": []history.HistoricalDecision{},
			"rule_trends":         trends,
		})
		return
	}

	rep, scanErr := history.ScanWindow(ctx, history.Options{
		RepoDir:        repoRoot,
		MaxCommits:     limit,
		Skip:           offset,
		FullHistory:    fullHistory,
		SinceCommit:    sinceCommit,
		IncludeAuthors: includeAuthors,
	})
	if scanErr != nil {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status":              "unavailable",
			"workspace":           scope.WorkspaceName,
			"message":             scanErr.Error(),
			"total_commits":       0,
			"commits_scanned":     0,
			"offset":              offset,
			"has_more":            false,
			"is_shallow":          false,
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
		"total_commits":       rep.TotalCommits,
		"commits_scanned":     rep.CommitCount,
		"offset":              rep.Offset,
		"has_more":            rep.HasMore,
		"is_shallow":          rep.IsShallow,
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
