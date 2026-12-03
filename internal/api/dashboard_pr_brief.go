// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/myshra777-ai/garuda/internal/briefing"
	"github.com/myshra777-ai/garuda/internal/impact"
	"github.com/myshra777-ai/garuda/internal/store"
)

// HandleDashboardPRBrief serves GET /api/v1/dashboard/pr-brief.
// Runs reverse AST service & entrypoint tracing for a selected symbol (or the
// workspace's highest-centrality production symbol if none is specified) and
// returns both the structured PRChangeBrief JSON and rendered Markdown so the
// Change Review workbench can display impacted services, entrypoints, call
// paths, and CODEOWNERS / services.yaml owners.
func (s *Server) HandleDashboardPRBrief(w http.ResponseWriter, r *http.Request) {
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

	symbol := strings.TrimSpace(r.URL.Query().Get("symbol"))
	maxDepth := 6
	if raw := strings.TrimSpace(r.URL.Query().Get("max_depth")); raw != "" {
		if parsed, pErr := strconv.Atoi(raw); pErr == nil && parsed >= 1 && parsed <= 12 {
			maxDepth = parsed
		}
	}

	// Resolve repository root on disk (if available) to load services.yaml and CODEOWNERS.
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

	var catalog *impact.ServiceCatalog
	var codeowners *briefing.Codeowners
	if repoRoot != "" {
		catalog, _ = impact.LoadServiceCatalog(repoRoot, "")
		codeowners = briefing.LoadCodeowners(repoRoot)
	}

	idx, err := pgStore.BuildImpactIndex(ctx, scope.WorkspaceID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "build impact index: "+err.Error(), nil)
		return
	}

	var targetIDs []string
	var touchedSymbols []string
	var resolvedName string

	if symbol != "" {
		var entityIDStr, entityName, entityPkg, entityFile string
		_ = pgStore.Pool().QueryRow(ctx, `
			SELECT id::text, name, COALESCE(package, ''), COALESCE(file_path, '')
			FROM entities
			WHERE workspace_id = $1 AND (name = $2 OR name ILIKE $3) AND kind != 'external'
			ORDER BY (name = $2) DESC, is_exported DESC
			LIMIT 1
		`, scope.WorkspaceID, symbol, "%"+symbol+"%").Scan(&entityIDStr, &entityName, &entityPkg, &entityFile)
		if entityIDStr != "" {
			targetIDs = append(targetIDs, entityIDStr)
			resolvedName = entityName
			touchedSymbols = append(touchedSymbols, fmt.Sprintf("%s.%s (%s)", entityPkg, entityName, filepath.Base(entityFile)))
		}
	} else {
		// Default to the highest-centrality production symbol in the workspace.
		var entityIDStr, entityName, entityPkg, entityFile string
		_ = pgStore.Pool().QueryRow(ctx, `
			SELECT e.id::text, e.name, COALESCE(e.package, ''), COALESCE(e.file_path, '')
			FROM entities e
			JOIN claims c ON c.to_entity_id = e.id AND c.workspace_id = e.workspace_id
			WHERE e.workspace_id = $1
			  AND e.kind NOT IN ('external', 'package', 'file')
			  AND COALESCE(e.is_generated, false) = false
			GROUP BY e.id, e.name, e.package, e.file_path
			ORDER BY COUNT(DISTINCT c.from_entity_id) DESC, e.name ASC
			LIMIT 1
		`, scope.WorkspaceID).Scan(&entityIDStr, &entityName, &entityPkg, &entityFile)
		if entityIDStr != "" {
			targetIDs = append(targetIDs, entityIDStr)
			resolvedName = entityName
			touchedSymbols = append(touchedSymbols, fmt.Sprintf("%s.%s (%s)", entityPkg, entityName, filepath.Base(entityFile)))
		}
	}

	var ownerMatcher func(string) []string
	if codeowners != nil {
		ownerMatcher = codeowners.Match
	}

	cfg := impact.DefaultServiceTraceConfig()
	cfg.MaxDepth = maxDepth
	trace := impact.TraceServiceImpact(idx, targetIDs, catalog, ownerMatcher, repoRoot, cfg)

	sevMap := map[string]int{"CRITICAL": 0, "HIGH": 0, "MEDIUM": 0, "LOW": 0}
	for _, svc := range trace.Services {
		sevMap[string(svc.Severity)] += svc.AffectedCount
	}

	repro := fmt.Sprintf("garuda pr-brief --workspace %s", scope.WorkspaceName)
	if resolvedName != "" {
		repro = fmt.Sprintf("garuda pr-brief --workspace %s --symbol %s", scope.WorkspaceName, resolvedName)
	}

	brief := impact.BuildPRChangeBrief(impact.PRChangeBriefInput{
		Workspace:        scope.WorkspaceName,
		DiffScope:        resolvedName,
		Outcome:          "ALLOW",
		TouchedSymbols:   touchedSymbols,
		AffectedEntities: trace.TotalAffectedEntities,
		BySeverity:       sevMap,
		ServiceTrace:     trace,
		ReproduceCommand: repro,
	})

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"workspace": scope.WorkspaceName,
		"target":    resolvedName,
		"brief":     brief,
		"markdown":  brief.RenderMarkdown(),
	})
}
