// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/myshra777-ai/garuda/internal/store"
	"github.com/myshra777-ai/garuda/internal/testsafety"
	"github.com/myshra777-ai/garuda/internal/types"
)

func TestWave5ContinuityPrimitives_InspectNonConsumingAndDriftCannotBypassSecurity(t *testing.T) {
	dbURL := os.Getenv("GARUDA_TEST_DATABASE_URL")
	if dbURL == "" {
		dbURL = os.Getenv("DATABASE_URL")
	}
	if dbURL == "" {
		t.Skip("skipping DB-backed Wave 5 MCP continuity test: DATABASE_URL unset")
	}
	if err := testsafety.RequireDisposableDatabase(dbURL); err != nil {
		t.Fatal(err)
	}
	st, err := store.NewPostgresStore(dbURL)
	if err != nil {
		t.Fatalf("connect store: %v", err)
	}
	defer st.Close()

	ctx := context.Background()
	tenantID := uuid.New()
	wsName := "w5-prim-ws-" + uuid.NewString()[:8]
	_, err = st.Pool().Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, $2)`, tenantID, "tenant-"+wsName)
	if err != nil {
		t.Fatalf("insert tenant: %v", err)
	}
	t.Cleanup(func() {
		_, _ = st.Pool().Exec(context.Background(), `DELETE FROM tenants WHERE id = $1`, tenantID)
	})
	wsID, err := st.RegisterWorkspace(ctx, tenantID, wsName, "/tmp/"+wsName, false)
	if err != nil {
		t.Fatalf("register ws: %v", err)
	}

	srv := &MCPServer{
		store:      st,
		clientName: "w5-continuity-test",
	}

	t.Setenv("GARUDA_MCP_READ_ONLY", "false")
	t.Setenv("GARUDA_WORKSPACE", wsName)
	t.Setenv("GARUDA_TENANT_ID", tenantID.String())

	taskRes, err := srv.handleCreateTask(map[string]interface{}{
		"workspace":      wsName,
		"title":          "Wave 5 Continuity Primitive Test",
		"owner_agent_id": "agent-src",
	})
	if err != nil {
		t.Fatalf("create task: %v", err)
	}
	taskMap := taskRes.(map[string]interface{})
	taskID := taskMap["task_id"].(string)

	// 1. Secret rejection in handoff
	secRes, err := srv.handleHandoff(map[string]interface{}{
		"workspace":       wsName,
		"task_id":         taskID,
		"source_agent_id": "agent-src",
		"target_agent_id": "agent-dst",
		"checkpoint_data": map[string]interface{}{
			"secret": "sk-proj-abcdefghijklmnopqrstuvwxyz123456",
		},
	})
	if err != nil {
		t.Fatalf("secret handoff err: %v", err)
	}
	if secRes.(map[string]interface{})["error"] != "secret_detected" {
		t.Fatalf("expected secret_detected error, got %+v", secRes)
	}

	// 2. Valid signed r7.v1 envelope handoff
	env := map[string]interface{}{
		"schema_version":      "r7.v1",
		"envelope_id":         "env-" + uuid.NewString()[:8],
		"task_id":             taskID,
		"tenant_id":           tenantID.String(),
		"workspace":           wsName,
		"workspace_id":        wsID.String(),
		"owner_agent_id":      "agent-src",
		"repo_revision":       "rev-001",
		"graph_fingerprint":   "gfp-001",
		"policy_digest":       "pol-001",
		"completed_work":      []interface{}{"indexed"},
		"pending_work":        []interface{}{"implement"},
		"acceptance_criteria": []interface{}{"go test passes"},
		"expires_at":          time.Now().UTC().Add(time.Hour).Format(time.RFC3339),
	}
	dig, _ := types.ComputeContinuityEnvelopeDigest(env)
	env["envelope_sha256"] = dig

	hoRes, err := srv.handleHandoff(map[string]interface{}{
		"workspace":       wsName,
		"task_id":         taskID,
		"source_agent_id": "agent-src",
		"target_agent_id": "agent-dst",
		"reason":          "Wave 5 unit verification",
		"checkpoint_data": env,
	})
	if err != nil {
		t.Fatalf("handoff: %v", err)
	}
	hoMap := hoRes.(map[string]interface{})
	cpID := hoMap["checkpoint_id"].(string)
	if cpID == "" {
		t.Fatalf("expected checkpoint_id, got %+v", hoMap)
	}

	// 3. inspect_only returns inspected state WITHOUT consuming active checkpoint
	inspRes, err := srv.handleResume(map[string]interface{}{
		"workspace":     wsName,
		"agent_id":      "agent-dst",
		"checkpoint_id": cpID,
		"inspect_only":  true,
	})
	if err != nil {
		t.Fatalf("inspect_only: %v", err)
	}
	inspMap := inspRes.(map[string]interface{})
	if inspMap["status"] != "inspected" || inspMap["valid"] != true {
		t.Fatalf("expected status=inspected valid=true, got %+v", inspMap)
	}

	// 4. acknowledge_drift=true CANNOT bypass policy_drift or wrong owner
	polRes, err := srv.handleResume(map[string]interface{}{
		"workspace":             wsName,
		"agent_id":              "agent-dst",
		"checkpoint_id":         cpID,
		"acknowledge_drift":     true,
		"current_policy_digest": "pol-CHANGED",
	})
	if err != nil || polRes.(map[string]interface{})["status"] != "policy_drift" {
		t.Fatalf("expected policy_drift rejection even with acknowledge_drift=true, got err=%v res=%+v", err, polRes)
	}

	wrongRes, err := srv.handleResume(map[string]interface{}{
		"workspace":         wsName,
		"agent_id":          "intruder",
		"checkpoint_id":     cpID,
		"acknowledge_drift": true,
	})
	if err != nil || wrongRes.(map[string]interface{})["status"] != "unauthorized" {
		t.Fatalf("expected unauthorized even with acknowledge_drift=true, got err=%v res=%+v", err, wrongRes)
	}

	// 5. Legitimate resume succeeds once and rejects replay
	okRes, err := srv.handleResume(map[string]interface{}{
		"workspace":             wsName,
		"agent_id":              "agent-dst",
		"checkpoint_id":         cpID,
		"current_revision":      "rev-001",
		"current_policy_digest": "pol-001",
	})
	if err != nil || okRes.(map[string]interface{})["status"] != "restored" {
		t.Fatalf("expected restored, got err=%v res=%+v", err, okRes)
	}
	replayRes, err := srv.handleResume(map[string]interface{}{
		"workspace":     wsName,
		"agent_id":      "agent-dst",
		"checkpoint_id": cpID,
	})
	if err != nil || replayRes.(map[string]interface{})["status"] != "not_found" {
		t.Fatalf("expected consumed checkpoint replay rejection, got err=%v res=%+v", err, replayRes)
	}
	_ = json.Marshal
}
