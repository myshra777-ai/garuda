// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package overview

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestFormatMarkdown_IncludesHubsEntrypointsAndBridges(t *testing.T) {
	rep := &Report{
		Repository:     "demo-repo",
		Workspace:      "demo-ws",
		Languages:      map[string]int{"go": 4},
		TotalCodeFiles: 4,
		TopModules:     []ModuleStat{{Path: "internal/api", FileCount: 2}},
		TopHubs: []OverviewHub{
			{Name: "PostgresStore", Kind: "struct", Package: "internal/store", FilePath: "internal/store/postgres.go", InboundEdges: 42},
		},
		Entrypoints: []OverviewEntrypoint{
			{Name: "HandleDashboard", Kind: "method", Category: "http", Package: "internal/api", FilePath: "internal/api/dashboard_handlers.go", Line: 25},
		},
		ImportBridges: []OverviewBridge{
			{From: "cmd/garuda", To: "internal/store", Type: "CALLS", Count: 9},
		},
	}

	md := FormatMarkdown(rep, false)
	for _, want := range []string{
		"Architectural Hubs (Production-Scoped)",
		"PostgresStore",
		"Entrypoints (CLI / HTTP / MCP / API)",
		"HandleDashboard",
		"Top Module Bridges",
	} {
		if !strings.Contains(md, want) {
			t.Fatalf("FormatMarkdown missing %q in:\n%s", want, md)
		}
	}

	fallback, err := BuildWithStore(context.Background(), nil, uuid.Nil, uuid.Nil, "demo-ws", t.TempDir())
	if err != nil {
		t.Fatalf("BuildWithStore nil store failed: %v", err)
	}
	if fallback.Workspace != "demo-ws" {
		t.Fatalf("expected Workspace=demo-ws, got %q", fallback.Workspace)
	}
}
