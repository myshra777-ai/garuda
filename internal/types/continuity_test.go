// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package types

import (
	"testing"
	"time"
)

func TestValidateContinuityEnvelope(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)

	validEnv := map[string]interface{}{
		"schema_version":     "r7.v1",
		"envelope_id":        "env-001",
		"task_id":            "task-001",
		"tenant_id":          "00000000-0000-0000-0000-000000000001",
		"workspace_id":       "ws-1",
		"owner_agent_id":     "agent-a",
		"repo_revision":      "abc123",
		"graph_fingerprint":  "deadbeef",
		"policy_digest":      "cafebabe",
		"completed_work":     []interface{}{"step 1"},
		"pending_work":       []interface{}{"step 2"},
		"acceptance_criteria": []interface{}{"tests pass"},
		"artifact_refs": []interface{}{
			map[string]interface{}{
				"path":   "artifacts/diff.patch",
				"sha256": "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
			},
		},
		"expires_at": now.Add(time.Hour).Format(time.RFC3339),
	}
	digest, err := ComputeContinuityEnvelopeDigest(validEnv)
	if err != nil {
		t.Fatalf("compute digest: %v", err)
	}
	validEnv["envelope_sha256"] = digest

	if r := ValidateContinuityEnvelope(validEnv, now); !r.Valid || r.Status != "" {
		t.Fatalf("expected valid r7.v1 envelope, got %+v", r)
	}

	// Tampered payload must fail integrity_failed
	validEnv["repo_revision"] = "tampered"
	if r := ValidateContinuityEnvelope(validEnv, now); r.Valid || r.Status != "integrity_failed" {
		t.Fatalf("expected integrity_failed on tampered envelope, got %+v", r)
	}
	validEnv["repo_revision"] = "abc123"

	// Unsupported schema rejected fail-closed
	badSchema := map[string]interface{}{"schema_version": "r99.v9"}
	if r := ValidateContinuityEnvelope(badSchema, now); r.Valid || r.Status != "unsupported_schema" {
		t.Fatalf("expected unsupported_schema, got %+v", r)
	}

	// Secret leakage rejected
	secretEnv := map[string]interface{}{"notes": "leak sk-proj-abcdefghijklmnopqrstuvwxyz123456"}
	if r := ValidateContinuityEnvelope(secretEnv, now); r.Valid || r.Status != "secret_detected" {
		t.Fatalf("expected secret_detected, got %+v", r)
	}

	// Malformed artifact path traversal rejected
	badArt := map[string]interface{}{
		"artifact_refs": []interface{}{
			map[string]interface{}{
				"path":   "../../etc/passwd",
				"sha256": "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
			},
		},
	}
	if r := ValidateContinuityEnvelope(badArt, now); r.Valid || r.Status != "malformed_artifact" {
		t.Fatalf("expected malformed_artifact, got %+v", r)
	}

	// Expired checkpoint rejected
	expEnv := map[string]interface{}{"expires_at": now.Add(-time.Minute).Format(time.RFC3339)}
	if r := ValidateContinuityEnvelope(expEnv, now); r.Valid || r.Status != "expired" {
		t.Fatalf("expected expired, got %+v", r)
	}
}
