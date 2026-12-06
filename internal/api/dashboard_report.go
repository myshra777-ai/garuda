// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"time"

	"github.com/myshra777-ai/garuda/internal/report"
	"github.com/myshra777-ai/garuda/internal/version"
)

var reportFileNameRe = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// HandleDashboardReportPDF serves GET /api/v1/dashboard/report.pdf: the
// workspace report (size, riskiest code, rules from the team's documents
// and their results, documents not read) as a PDF.
//
// It is built from the same responses the dashboard shows, by calling those
// handlers with the caller's own request, so the PDF never contains data the
// caller could not already see.
func (s *Server) HandleDashboardReportPDF(w http.ResponseWriter, r *http.Request) {
	fetchWithStatus := func(h http.HandlerFunc, path string) ([]byte, int) {
		req := r.Clone(r.Context())
		u := *r.URL
		u.Path = path
		req.URL = &u
		req.Method = http.MethodGet
		req.Body = http.NoBody
		rec := httptest.NewRecorder()
		h(rec, req)
		if rec.Code != http.StatusOK {
			return nil, rec.Code
		}
		return rec.Body.Bytes(), rec.Code
	}
	fetch := func(h http.HandlerFunc, path string) []byte {
		b, _ := fetchWithStatus(h, path)
		return b
	}
	stats, statsCode := fetchWithStatus(s.HandleDashboardStats, "/api/v1/dashboard/stats")
	if stats == nil {
		if statsCode == http.StatusUnauthorized || statsCode == http.StatusForbidden || statsCode == http.StatusNotFound {
			writeJSONError(w, statsCode, "workspace not accessible for report generation", nil)
			return
		}
		writeJSONError(w, http.StatusBadGateway, "could not load this workspace's statistics for the report", nil)
		return
	}
	pdf, err := report.RenderWorkspace(report.WorkspaceInputs{
		Stats:     stats,
		TalonHub:  fetch(s.HandleDashboardTalonHub, "/api/v1/dashboard/talon-hub"),
		DocsGraph: fetch(s.HandleDashboardDocsGraph, "/api/v1/dashboard/docs-graph"),
		Check:     fetch(s.HandleDashboardLatestCheck, "/api/v1/dashboard/checks/latest"),
		Version:   version.Version,
		Generated: time.Now().UTC(),
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "could not render the report", nil)
		return
	}
	ws := reportFileNameRe.ReplaceAllString(r.URL.Query().Get("workspace"), "-")
	if ws == "" {
		ws = "workspace"
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="garuda-report-%s-%s.pdf"`, ws, time.Now().UTC().Format("2006-01-02")))
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(pdf)
}
