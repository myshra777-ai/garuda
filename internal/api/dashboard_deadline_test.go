// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package api

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

// A dashboard read slower than the server-wide write timeout must still
// reach the browser.
func TestDashboardWriteDeadlineOutlastsServerTimeout(t *testing.T) {
	// Wrapped in the same response-writer middleware SetupRouter uses: a
	// wrapper without Unwrap hides the deadline from the handler.
	h := WithLogging(WithErrorRateTracking(&rateCounter{})(
		dashboardWriteDeadline(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(300 * time.Millisecond)
			_, _ = w.Write([]byte("ok"))
		})),
	))
	srv := httptest.NewUnstartedServer(h)
	srv.Config.WriteTimeout = 100 * time.Millisecond
	srv.Start()
	defer srv.Close()

	res, err := http.Get(srv.URL + "/api/v1/dashboard/stats")
	if err != nil {
		t.Fatalf("dashboard read was cut off: %v", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", res.StatusCode)
	}

	// Other paths keep the server-wide timeout.
	if res, err := http.Get(srv.URL + "/api/v1/other"); err == nil {
		res.Body.Close()
		t.Fatalf("non-dashboard path should still hit the server write timeout")
	}
}

// The drift counts and the hub ranking must stay cheap on large
// workspaces: no ILIKE per (symbol, claim) pair, and claim joins scoped
// to the workspace.
func TestDashboardStatsQueriesStayScoped(t *testing.T) {
	src, err := os.ReadFile("dashboard_handlers.go")
	if err != nil {
		t.Fatal(err)
	}
	s := string(src)
	if strings.Contains(s, "ILIKE '%' || e.name || '%'") {
		t.Error("computeDrift runs an ILIKE per symbol and claim; use the joined-subjects check")
	}
	if strings.Contains(s, "JOIN claims c ON c.to_entity_id = e.id\n") {
		t.Error("claims join in the stats handler is not scoped to the workspace")
	}
}
