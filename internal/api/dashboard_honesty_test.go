// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package api

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestDashboardShowsNoInventedValues guards against placeholders that looked
// like real results: a ledger anchor that was never sealed, a verified trust
// status with no data, a made-up evaluation ID and policy file in Change
// Review, Garuda's own ADRs shown as the workspace's documents, and a scripted
// agent ticker shown as live telemetry.
func TestDashboardShowsNoInventedValues(t *testing.T) {
	js, err := os.ReadFile(filepath.Join("static", "dashboard.js"))
	if err != nil {
		t.Fatalf("read static/dashboard.js: %v", err)
	}
	src := string(js)
	for _, invented := range []string{
		`"Genesis verified"`,
		`trust_status: "Verified"`,
		`latest_block_height || 1`,
		`"eval-52-layer"`,
		`"ANCHORED #52"`,
		`"policies/architecture-layer-guardrails.yaml"`,
		`currentIncomingNodes.length || 8`,
		`currentOutgoingNodes.length || 3`,
		`doc:adr:0001-payment-idempotency`,
		`active_policies) || 4`,
		`ops/min · 0 violations`,
		`[MCP STREAM]`,
	} {
		if strings.Contains(src, invented) {
			t.Errorf("static/dashboard.js still contains the invented value %s", invented)
		}
	}
	if !strings.Contains(src, "/api/v1/dashboard/checks/latest") {
		t.Error("Change Review should load the latest saved check")
	}
}

// TestDashboardMarksPaidFeatures checks that Garuda Teams and Harness are shown
// as clearly labelled cards, not as features of the free engine.
func TestDashboardMarksPaidFeatures(t *testing.T) {
	html, err := os.ReadFile(filepath.Join("templates", "dashboard.html"))
	if err != nil {
		t.Fatalf("read templates/dashboard.html: %v", err)
	}
	page := string(html)
	for _, invented := range []string{"Simulate Agent Swarm Burst", "42 ops/min", "LIVE AGENT"} {
		if strings.Contains(page, invented) {
			t.Errorf("templates/dashboard.html still presents an illustration as live data: %s", invented)
		}
	}
	for _, want := range []string{
		`id="rev-latest-check"`,
		`class="card teams-card"`,
		`Not part of the free engine.`,
		`Garuda Harness · in development`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("templates/dashboard.html is missing %s", want)
		}
	}
}
