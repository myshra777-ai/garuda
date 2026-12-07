// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package api

import (
	"encoding/json"
	"fmt"
	"net/http"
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

	// Resolve repository root on disk via workspaceRepoRoot (repositories stores
	// file:// or remote URLs rather than a root_path column) so services.yaml
	// and CODEOWNERS load reliably.
	repoRoot := workspaceRepoRoot(ctx, pgStore, scope.WorkspaceID)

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
	briefOutcome := "ALLOW"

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
		// Prefer the latest saved diff check's touched symbols/files so the
		// Teams & Change Review brief reflects the actual latest change instead
		// of an unrelated high-centrality symbol.
		var latestRaw []byte
		var latestOutcome string
		if qErr := pgStore.Pool().QueryRow(ctx, `
			SELECT COALESCE(outcome, ''), decision::text
			FROM check_decisions
			WHERE tenant_id = $1 AND workspace_id = $2
			ORDER BY created_at DESC
			LIMIT 1
		`, scope.TenantID, scope.WorkspaceID).Scan(&latestOutcome, &latestRaw); qErr == nil && len(latestRaw) > 0 {
			var saved struct {
				TargetSymbol      string   `json:"target_symbol"`
				GovernanceOutcome string   `json:"governance_outcome"`
				TouchedSymbols    []string `json:"touched_symbols"`
				TouchedFiles      []string `json:"touched_files"`
			}
			if json.Unmarshal(latestRaw, &saved) == nil {
				if strings.TrimSpace(saved.GovernanceOutcome) != "" {
					latestOutcome = strings.TrimSpace(saved.GovernanceOutcome)
				}
				seenTarget := make(map[string]bool)
				for _, ts := range saved.TouchedSymbols {
					// Format from check_cmd: "<pkg>.<name> (<base>:<line>)"
					symPart := strings.TrimSpace(ts)
					if idxParen := strings.Index(symPart, " ("); idxParen > 0 {
						symPart = strings.TrimSpace(symPart[:idxParen])
					}
					shortName := symPart
					pkgName := ""
					if dot := strings.LastIndex(symPart, "."); dot > 0 && dot < len(symPart)-1 {
						pkgName = symPart[:dot]
						shortName = symPart[dot+1:]
					}
					if shortName == "" {
						continue
					}
					var entityIDStr, entityName, entityPkg, entityFile string
					_ = pgStore.Pool().QueryRow(ctx, `
						SELECT id::text, name, COALESCE(package, ''), COALESCE(file_path, '')
						FROM entities
						WHERE workspace_id = $1 AND name = $2 AND kind != 'external'
						ORDER BY (COALESCE(package, '') = $3) DESC, is_exported DESC
						LIMIT 1
					`, scope.WorkspaceID, shortName, pkgName).Scan(&entityIDStr, &entityName, &entityPkg, &entityFile)
					if entityIDStr != "" && !seenTarget[entityIDStr] {
						seenTarget[entityIDStr] = true
						targetIDs = append(targetIDs, entityIDStr)
						touchedSymbols = append(touchedSymbols, fmt.Sprintf("%s.%s (%s)", entityPkg, entityName, filepath.Base(entityFile)))
					}
				}
				if len(targetIDs) == 0 && len(saved.TouchedFiles) > 0 {
					for _, tf := range saved.TouchedFiles {
						cleanTF := filepath.ToSlash(strings.TrimSpace(tf))
						if cleanTF == "" {
							continue
						}
						rows, rErr := pgStore.Pool().Query(ctx, `
							SELECT id::text, name, COALESCE(package, ''), COALESCE(file_path, '')
							FROM entities
							WHERE workspace_id = $1
							  AND kind NOT IN ('external', 'package', 'file')
							  AND (file_path = $2 OR file_path LIKE $3)
							LIMIT 12
						`, scope.WorkspaceID, cleanTF, "%/"+cleanTF)
						if rErr == nil {
							for rows.Next() {
								var entityIDStr, entityName, entityPkg, entityFile string
								if rows.Scan(&entityIDStr, &entityName, &entityPkg, &entityFile) == nil && entityIDStr != "" && !seenTarget[entityIDStr] {
									seenTarget[entityIDStr] = true
									targetIDs = append(targetIDs, entityIDStr)
									touchedSymbols = append(touchedSymbols, fmt.Sprintf("%s.%s (%s)", entityPkg, entityName, filepath.Base(entityFile)))
								}
							}
							rows.Close()
						}
					}
				}
				if len(targetIDs) > 0 {
					if strings.TrimSpace(saved.TargetSymbol) != "" {
						resolvedName = strings.TrimSpace(saved.TargetSymbol)
					} else {
						resolvedName = fmt.Sprintf("latest diff (%d symbols)", len(targetIDs))
					}
					if latestOutcome != "" {
						briefOutcome = latestOutcome
					}
				}
			}
		}

		// Fallback to the highest-centrality production symbol when no saved diff
		// check resolves to indexed entities.
		if len(targetIDs) == 0 {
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
		Outcome:          briefOutcome,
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
