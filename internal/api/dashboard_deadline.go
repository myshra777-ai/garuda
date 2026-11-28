// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package api

import (
	"net/http"
	"strings"
	"time"
)

// dashboardReadDeadline is how long a dashboard API response may take to
// write. The server-wide WriteTimeout (10s) suits small JSON calls, but on
// a large workspace, or while another repository is being indexed into the
// same database, a dashboard read can pass 10s. The browser then sees the
// connection drop ("Failed to fetch") instead of the data or an error.
const dashboardReadDeadline = 60 * time.Second

// dashboardWriteDeadline extends the write deadline for dashboard API calls.
// Handlers that need longer (repository indexing) set their own deadline,
// which replaces this one.
func dashboardWriteDeadline(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/v1/dashboard/") || r.URL.Path == "/api/v1/graph" {
			_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(dashboardReadDeadline))
		}
		next.ServeHTTP(w, r)
	})
}
