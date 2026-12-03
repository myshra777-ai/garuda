// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package api

import (
	"encoding/json"
	"net/http"

	"github.com/myshra777-ai/garuda/internal/briefing"
	"github.com/myshra777-ai/garuda/internal/store"
)

// HandleDashboardOnboardingBrief serves GET /api/v1/dashboard/onboarding-brief.
// Returns the full P12 onboarding brief with components, 3-hop blast radius,
// impacted services, CODEOWNERS ownership, active rules, and recent decisions
// for the authenticated user's active workspace (ready for both Free and Paid
// dashboard surfaces).
func (s *Server) HandleDashboardOnboardingBrief(w http.ResponseWriter, r *http.Request) {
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

	brief, err := briefing.LoadWorkspaceOnboardingBrief(
		r.Context(),
		pgStore,
		scope.TenantID,
		scope.WorkspaceID,
		scope.WorkspaceName,
		scope.UserEmail,
		false,
		"",
	)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "could not build onboarding brief: "+err.Error(), nil)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(brief)
}
