// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package contract_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/myshra777-ai/garuda/internal/contract"
)

func write(t *testing.T, dir, name, body string) {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// A spec with a duplicate path key used to be dropped silently, and the
// report claimed the repository had no spec at all.
func TestBrokenSpecIsReportedNotDropped(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "api/openapi.yaml", `openapi: 3.0.3
info: {title: x, version: "1"}
paths:
  /decisions:
    post:
      responses: {'200': {description: ok}}
  /decisions:
    get:
      responses: {'200': {description: ok}}
`)
	// A YAML file that merely mentions openapi in its name is not a spec.
	write(t, dir, "openapi-notes.yaml", "notes: [a, b]\n")

	rep, err := contract.AnalyzeRepository(dir)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Summary.SpecParseErrors != 1 || len(rep.SpecErrors) != 1 || rep.SpecErrors[0].File != "api/openapi.yaml" {
		t.Fatalf("spec errors = %+v", rep.SpecErrors)
	}
	md := contract.FormatReportMarkdown(rep)
	if !strings.Contains(md, "Spec not readable") || !strings.Contains(md, "api/openapi.yaml") {
		t.Fatalf("markdown does not mention the unreadable spec:\n%s", md)
	}
}

func TestGoRoutesSkipCommentsAndReadMuxMethods(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "server/routes.go", `package server

// Example only: HandleFunc("GET /api/...", h)
func routes(r *Router) {
	r.HandleFunc("/api/v1/items", h).Methods(http.MethodGet, "POST")
	r.HandleFunc("/api/v1/health", h)
	r.HandleFunc("DELETE /api/v1/items/{id}", h)
}
`)
	rep, err := contract.AnalyzeRepository(dir)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, r := range rep.CodeRoutes {
		got[r.Method+" "+r.Path] = true
		if strings.Contains(r.Path, "...") {
			t.Fatalf("route taken from a comment: %+v", r)
		}
	}
	for _, want := range []string{"GET /api/v1/items", "POST /api/v1/items", "ANY /api/v1/health", "DELETE /api/v1/items/{id}"} {
		if !got[want] {
			t.Errorf("missing route %q; got %v", want, got)
		}
	}
	if len(rep.CodeRoutes) != 4 {
		t.Errorf("want 4 routes, got %d: %v", len(rep.CodeRoutes), got)
	}
}
