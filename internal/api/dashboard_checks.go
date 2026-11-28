// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/myshra777-ai/garuda/internal/store"
)

// LatestCheckResponse is the most recent saved diff-mode `garuda check` for a
// workspace. Decision is the JSON `check --json` printed, passed through as is.
type LatestCheckResponse struct {
	Workspace string          `json:"workspace"`
	Available bool            `json:"available"`
	CreatedAt *time.Time      `json:"created_at,omitempty"`
	Outcome   string          `json:"outcome,omitempty"`
	Coverage  string          `json:"coverage,omitempty"`
	Decision  json.RawMessage `json:"decision,omitempty"`
}

// HandleDashboardLatestCheck serves GET /api/v1/dashboard/checks/latest.
// With no saved check it answers available:false rather than an error, so the
// dashboard can say "no check saved yet" instead of showing sample data.
func (s *Server) HandleDashboardLatestCheck(w http.ResponseWriter, r *http.Request) {
	applySecurityHeaders(w)
	ctx := r.Context()

	pgStore, ok := s.store.(*store.PostgresStore)
	if !ok || pgStore == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "store unavailable", nil)
		return
	}
	scope, err := workspaceScopeFromRequest(ctx, r, pgStore)
	if err != nil {
		writeWorkspaceNotFound(w, r, strings.TrimSpace(r.URL.Query().Get("workspace")))
		return
	}

	resp := LatestCheckResponse{Workspace: scope.WorkspaceName}
	var (
		createdAt time.Time
		raw       []byte
	)
	err = pgStore.Pool().QueryRow(ctx, `
		SELECT created_at, outcome, coverage, decision::text
		FROM check_decisions
		WHERE tenant_id = $1 AND workspace_id = $2
		ORDER BY created_at DESC
		LIMIT 1
	`, scope.TenantID, scope.WorkspaceID).Scan(&createdAt, &resp.Outcome, &resp.Coverage, &raw)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		// Nothing saved yet: available stays false.
	case err != nil:
		// The table may not exist on a database that has not been migrated yet.
		writeJSONError(w, http.StatusServiceUnavailable, "latest check unavailable", nil)
		return
	default:
		resp.Available = true
		resp.CreatedAt = &createdAt
		resp.Decision = json.RawMessage(raw)
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(resp)
}
