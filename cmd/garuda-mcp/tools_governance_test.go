// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// TestHandleHandoffAndResume_HappyPath drives the MCP-layer handlers
// end to end against a real database: handleHandoff creates a
// checkpoint and transfers task ownership, handleResume consumes the
// checkpoint and returns the state, and a second handleResume fails.
//
// This is the MCP-layer equivalent of TestHandoffAndResume in
// internal/store. The store test proves the transaction; this test
// proves the argument marshalling and response shape the MCP client
// actually receives.
//
// The second-resume assertion is the important one: it verifies the
// MCP layer preserves the store's Serializable transaction semantics
// — the checkpoint flips from active to restored on the first call,
// and the second call correctly reports not_found.
func TestHandleHandoffAndResume_HappyPath(t *testing.T) {
	srv := getTestMCPServer(t)

	tenantID := uuid.MustParse("d1d1d1d1-d1d1-4d1d-8d1d-d1d1d1d1d1d1")
	sourceID := uuid.MustParse("d2d2d2d2-d2d2-4d2d-8d2d-d2d2d2d2d2d2")
	targetID := uuid.MustParse("d3d3d3d3-d3d3-4d3d-8d3d-d3d3d3d3d3d3")
	taskID := uuid.MustParse("d4d4d4d4-d4d4-4d4d-8d4d-d4d4d4d4d4d4")

	cleanupTenantFixtures(t, srv, tenantID)
	t.Cleanup(func() { cleanupTenantFixtures(t, srv, tenantID) })

	seedTenantWorkspace(t, srv, tenantID, "mcp-happy-path-ws")

	ctx := context.Background()
	if _, err := srv.store.Pool().Exec(ctx, `
		INSERT INTO agents (id, tenant_id, name, model_type, session_id, status)
		VALUES ($1, $2, 'mcp-happy-source', 'test', 'mcp-sess-1', 'idle'),
		       ($3, $2, 'mcp-happy-target', 'test', 'mcp-sess-2', 'idle')
	`, sourceID, tenantID, targetID); err != nil {
		t.Fatalf("seed agents: %v", err)
	}
	if _, err := srv.store.Pool().Exec(ctx, `
		INSERT INTO tasks (id, tenant_id, title, status, owner_agent_id)
		VALUES ($1, $2, 'mcp-happy-task', 'pending', $3)
	`, taskID, tenantID, sourceID); err != nil {
		t.Fatalf("seed task: %v", err)
	}

	// ── handleHandoff ──
	result, err := srv.handleHandoff(map[string]interface{}{
		"tenant_id":       tenantID.String(),
		"workspace":       "mcp-happy-path-ws",
		"task_id":         taskID.String(),
		"source_agent_id": sourceID.String(),
		"target_agent_id": targetID.String(),
		"reason":          "mcp-happy-path",
		"checkpoint_data": map[string]interface{}{"marker": "mcp-happy-path"},
	})
	if err != nil {
		t.Fatalf("handleHandoff: %v", err)
	}
	out, ok := result.(map[string]interface{})
	if !ok {
		t.Fatalf("handleHandoff returned %T, want map[string]interface{}", result)
	}
	if out["status"] != "completed" {
		t.Fatalf("handleHandoff status = %v, want completed (reason: %v)", out["status"], out["reason"])
	}
	handoffID, _ := out["handoff_id"].(string)
	checkpointID, _ := out["checkpoint_id"].(string)
	if handoffID == "" {
		t.Error("handoff_id is empty")
	}
	if checkpointID == "" {
		t.Fatal("checkpoint_id is empty; cannot test resume")
	}
	if _, err := uuid.Parse(checkpointID); err != nil {
		t.Fatalf("checkpoint_id %q is not a UUID: %v", checkpointID, err)
	}

	// ── first handleResume ──
	resumeResult, err := srv.handleResume(map[string]interface{}{
		"tenant_id":     tenantID.String(),
		"workspace":     "mcp-happy-path-ws",
		"agent_id":      targetID.String(),
		"checkpoint_id": checkpointID,
	})
	if err != nil {
		t.Fatalf("handleResume: %v", err)
	}
	rOut, ok := resumeResult.(map[string]interface{})
	if !ok {
		t.Fatalf("handleResume returned %T, want map[string]interface{}", resumeResult)
	}
	if rOut["status"] != "restored" {
		t.Fatalf("first resume status = %v, want restored (reason: %v)", rOut["status"], rOut["reason"])
	}
	state, ok := rOut["state"].(map[string]interface{})
	if !ok {
		t.Fatalf("resume state is %T, want map[string]interface{}", rOut["state"])
	}
	if state["marker"] != "mcp-happy-path" {
		t.Errorf("resume state marker = %v, want mcp-happy-path", state["marker"])
	}

	// ── second handleResume must report not_found ──
	secondResult, err := srv.handleResume(map[string]interface{}{
		"tenant_id":     tenantID.String(),
		"workspace":     "mcp-happy-path-ws",
		"agent_id":      targetID.String(),
		"checkpoint_id": checkpointID,
	})
	if err != nil {
		t.Fatalf("second handleResume: %v", err)
	}
	secondOut, ok := secondResult.(map[string]interface{})
	if !ok {
		t.Fatalf("second handleResume returned %T, want map[string]interface{}", secondResult)
	}
	if secondOut["status"] != "not_found" {
		t.Errorf("second resume status = %v, want not_found", secondOut["status"])
	}
}

func TestWave1Continuity_SelfAssign_Envelope_Stale_WrongOwner_UnstrippedPath(t *testing.T) {
	srv := getTestMCPServer(t)
	_ = os.Unsetenv("GARUDA_MCP_READ_ONLY")

	tenantID := uuid.MustParse("e5e5e5e5-e5e5-4e5e-8e5e-e5e5e5e5e5e5")
	cleanupTenantFixtures(t, srv, tenantID)
	t.Cleanup(func() { cleanupTenantFixtures(t, srv, tenantID) })
	seedTenantWorkspace(t, srv, tenantID, "wave1-cont-ws")

	// 1. GAR57-BUG-001: self-assignment (owner == target) persists agent row cleanly
	selfRes, err := srv.handleCreateTask(map[string]interface{}{
		"tenant_id":       tenantID.String(),
		"workspace":       "wave1-cont-ws",
		"title":           "Self Assign Task",
		"owner_agent_id":  "self-ag",
		"target_agent_id": "self-ag",
	})
	if err != nil {
		t.Fatalf("handleCreateTask self-assign: %v", err)
	}
	selfOut := selfRes.(map[string]interface{})
	var agCount int
	if qErr := srv.store.Pool().QueryRow(context.Background(), `SELECT COUNT(*)::int FROM agents WHERE tenant_id = $1 AND name = 'self-ag'`, tenantID).Scan(&agCount); qErr != nil || agCount != 1 {
		t.Fatalf("expected 1 persisted self-ag row, got count=%d err=%v", agCount, qErr)
	}
	_ = selfOut

	// Provision victim task for continuity tests
	tRes, err := srv.handleCreateTask(map[string]interface{}{
		"tenant_id":       tenantID.String(),
		"workspace":       "wave1-cont-ws",
		"title":           "Victim Envelope Task",
		"owner_agent_id":  "owner-alpha",
		"target_agent_id": "target-beta",
	})
	if err != nil {
		t.Fatalf("handleCreateTask victim: %v", err)
	}
	taskID := tRes.(map[string]interface{})["task_id"].(string)

	// 2. GAR57-GAP-02: omitted & incomplete continuity_envelope_v1 rejected cleanly
	omitRes, err := srv.handleHandoff(map[string]interface{}{
		"tenant_id":       tenantID.String(),
		"workspace":       "wave1-cont-ws",
		"task_id":         taskID,
		"source_agent_id": "owner-alpha",
		"target_agent_id": "target-beta",
	})
	if err != nil || omitRes.(map[string]interface{})["status"] != "failed" || omitRes.(map[string]interface{})["error"] != "incomplete_checkpoint" {
		t.Fatalf("omitted checkpoint_data = (%v, %v), want status=failed error=incomplete_checkpoint", omitRes, err)
	}
	incRes, err := srv.handleHandoff(map[string]interface{}{
		"tenant_id":       tenantID.String(),
		"workspace":       "wave1-cont-ws",
		"task_id":         taskID,
		"source_agent_id": "owner-alpha",
		"target_agent_id": "target-beta",
		"checkpoint_data": map[string]interface{}{
			"schema_version": "continuity_envelope_v1",
			"completed_work": []string{"step 1"},
		},
	})
	if err != nil || incRes.(map[string]interface{})["status"] != "failed" || incRes.(map[string]interface{})["error"] != "incomplete_checkpoint" {
		t.Fatalf("incomplete continuity envelope = (%v, %v), want status=failed error=incomplete_checkpoint", incRes, err)
	}

	// Build two-commit temporary git repo for stale revision check
	repoDir := t.TempDir()
	runGit := func(args ...string) string {
		cmd := exec.Command("git", append([]string{"-C", repoDir}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v (%s)", args, err, string(out))
		}
		return strings.TrimSpace(string(out))
	}
	runGit("init", "-b", "main")
	runGit("config", "user.email", "w1@test.invalid")
	runGit("config", "user.name", "W1 Test")
	if err := os.WriteFile(filepath.Join(repoDir, "README.md"), []byte("v1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit("add", ".")
	runGit("commit", "-m", "v1")
	rev1 := runGit("rev-parse", "HEAD")

	// Valid complete envelope with /home/<user>/... path preserved
	wantPath := "/home/rohit/garuda-benchmark/synth/ev.json"
	hoRes, err := srv.handleHandoff(map[string]interface{}{
		"tenant_id":       tenantID.String(),
		"workspace":       "wave1-cont-ws",
		"task_id":         taskID,
		"source_agent_id": "owner-alpha",
		"target_agent_id": "target-beta",
		"checkpoint_data": map[string]interface{}{
			"schema_version":             "continuity_envelope_v1",
			"authenticated_owner":        map[string]interface{}{"source_agent_id": "owner-alpha", "target_agent_id": "target-beta"},
			"tenant_and_workspace_scope": map[string]interface{}{"tenant_id": tenantID.String(), "workspace": "wave1-cont-ws"},
			"exact_repository_revision":  map[string]interface{}{"git_commit_sha": rev1, "branch": "main"},
			"completed_work":             []string{"v1 index"},
			"pending_work":               []string{"refactor"},
			"verified_evidence_references": map[string]interface{}{"raw_path": wantPath},
			"acceptance_criteria":        []string{"PASS"},
		},
	})
	if err != nil || hoRes.(map[string]interface{})["status"] != "completed" {
		t.Fatalf("valid handoff = (%v, %v), want completed", hoRes, err)
	}
	cpID := hoRes.(map[string]interface{})["checkpoint_id"].(string)

	// 3. GAR57-SEC-001: wrong owner rejected at store/handler boundary
	wrongRes, err := srv.handleResume(map[string]interface{}{
		"tenant_id":     tenantID.String(),
		"workspace":     "wave1-cont-ws",
		"agent_id":      "intruder-agent",
		"checkpoint_id": cpID,
	})
	if err != nil || wrongRes.(map[string]interface{})["status"] != "unauthorized" {
		t.Fatalf("wrong owner resume = (%v, %v), want status=unauthorized", wrongRes, err)
	}

	// 4. Advance git repo to rev2 -> stale revision rejected without consuming checkpoint
	if err := os.WriteFile(filepath.Join(repoDir, "README.md"), []byte("v2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit("add", ".")
	runGit("commit", "-m", "v2")

	staleRes, err := srv.handleResume(map[string]interface{}{
		"tenant_id":     tenantID.String(),
		"workspace":     "wave1-cont-ws",
		"agent_id":      "target-beta",
		"checkpoint_id": cpID,
		"repo_dir":      repoDir,
	})
	if err != nil || staleRes.(map[string]interface{})["status"] != "stale_revision" {
		t.Fatalf("stale revision resume = (%v, %v), want status=stale_revision", staleRes, err)
	}

	// 5. Explicit acknowledge_drift=true succeeds and GAR57-GAP-01 serializeToolResult preserves full path
	ackRes, err := srv.handleResume(map[string]interface{}{
		"tenant_id":         tenantID.String(),
		"workspace":         "wave1-cont-ws",
		"agent_id":          "target-beta",
		"checkpoint_id":     cpID,
		"repo_dir":          repoDir,
		"acknowledge_drift": true,
	})
	if err != nil || ackRes.(map[string]interface{})["status"] != "restored" {
		t.Fatalf("acknowledged drift resume = (%v, %v), want status=restored", ackRes, err)
	}
	rawJSON := serializeToolResult("garuda.resume", ackRes)
	var decoded map[string]interface{}
	if err := json.Unmarshal([]byte(rawJSON), &decoded); err != nil {
		t.Fatalf("unmarshal serializeToolResult: %v", err)
	}
	refs := decoded["state"].(map[string]interface{})["verified_evidence_references"].(map[string]interface{})
	if refs["raw_path"] != wantPath {
		t.Fatalf("GAR57-GAP-01 path corrupted: got %q, want %q", refs["raw_path"], wantPath)
	}
}
