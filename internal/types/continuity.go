// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package types

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"strings"
	"time"
)

// ContinuityContractVersion identifies the provider-neutral Wave 5 continuity contract.
const ContinuityContractVersion = "r7.v1"

// ContinuityValidationResult captures deterministic Engine pre-handoff / pre-resume validation.
type ContinuityValidationResult struct {
	Valid             bool     `json:"valid"`
	Status            string   `json:"status,omitempty"` // "", "unsupported_schema", "incomplete_checkpoint", "integrity_failed", "expired", "revoked", "malformed_artifact", "secret_detected"
	Reason            string   `json:"reason,omitempty"`
	MissingFields     []string `json:"missing_fields,omitempty"`
	SchemaVersion     string   `json:"schema_version,omitempty"`
	RepoRevision      string   `json:"repo_revision,omitempty"`
	GraphFingerprint  string   `json:"graph_fingerprint,omitempty"`
	PolicyDigest      string   `json:"policy_digest,omitempty"`
	TenantID          string   `json:"tenant_id,omitempty"`
	Workspace         string   `json:"workspace,omitempty"`
	WorkspaceID       string   `json:"workspace_id,omitempty"`
	OwnerAgentID      string   `json:"owner_agent_id,omitempty"`
	AuthorizedDelegates []string `json:"authorized_delegates,omitempty"`
}

var (
	hexSHA256Re = regexp.MustCompile(`^[0-9a-fA-F]{64}$`)
	secretRes   = []*regexp.Regexp{
		regexp.MustCompile(`-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----`),
		regexp.MustCompile(`\bsk-(?:proj-|ant-)?[A-Za-z0-9_-]{20,}`),
		regexp.MustCompile(`\b(?:ghp|gho|ghu|ghs|ghr)_[A-Za-z0-9]{20,}`),
		regexp.MustCompile(`\bgithub_pat_[A-Za-z0-9_]{20,}`),
		regexp.MustCompile(`\bAKIA[0-9A-Z]{16}\b`),
		regexp.MustCompile(`(?i)\bBearer\s+[A-Za-z0-9._-]{24,}`),
	}
)

// ContainsSensitiveSecret returns true if serialized continuity state embeds recognizable raw credentials.
func ContainsSensitiveSecret(raw interface{}) bool {
	if raw == nil {
		return false
	}
	b, err := json.Marshal(raw)
	if err != nil {
		return false
	}
	s := string(b)
	for _, re := range secretRes {
		if re.MatchString(s) {
			return true
		}
	}
	return false
}

// ComputeContinuityEnvelopeDigest computes canonical SHA-256 over the envelope map excluding `envelope_sha256`.
func ComputeContinuityEnvelopeDigest(m map[string]interface{}) (string, error) {
	clone := make(map[string]interface{}, len(m))
	for k, v := range m {
		if k == "envelope_sha256" {
			continue
		}
		clone[k] = v
	}
	b, err := json.Marshal(clone) // Go encoding/json sorts map keys lexicographically
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}

// ValidateContinuityEnvelope performs deterministic Engine validation of schema,
// completeness, scope metadata, artifact refs, expiry, revocation, secrets, and digest integrity.
func ValidateContinuityEnvelope(raw interface{}, now time.Time) ContinuityValidationResult {
	if raw == nil {
		return ContinuityValidationResult{
			Status:        "incomplete_checkpoint",
			Reason:        "checkpoint_data is required (omitted payload rejected)",
			MissingFields: []string{"checkpoint_data"},
		}
	}
	m, ok := raw.(map[string]interface{})
	if !ok {
		return ContinuityValidationResult{
			Status:        "incomplete_checkpoint",
			Reason:        "checkpoint_data must be a JSON object",
			MissingFields: []string{"checkpoint_data"},
		}
	}
	if len(m) == 0 {
		return ContinuityValidationResult{
			Status:        "incomplete_checkpoint",
			Reason:        "checkpoint_data must not be empty",
			MissingFields: []string{"checkpoint_data"},
		}
	}
	if ContainsSensitiveSecret(m) {
		return ContinuityValidationResult{
			Status: "secret_detected",
			Reason: "checkpoint_data contains a raw secret/API key or private key marker; strip secrets before persisting",
		}
	}

	res := ContinuityValidationResult{Valid: true}
	schemaVer := strings.TrimSpace(strField(m, "schema_version"))
	res.SchemaVersion = schemaVer

	// Extract common scope/revision/policy metadata regardless of structured vs legacy mode.
	extractScopeAndRefs(m, &res)

	if err := validateArtifactRefs(m); err != nil {
		return ContinuityValidationResult{
			Status:        "malformed_artifact",
			Reason:        err.Error(),
			SchemaVersion: schemaVer,
		}
	}

	if expStr := strings.TrimSpace(strField(m, "expires_at")); expStr != "" {
		expT, err := time.Parse(time.RFC3339, expStr)
		if err != nil {
			return ContinuityValidationResult{
				Status:        "expired",
				Reason:        fmt.Sprintf("invalid expires_at timestamp %q: %v", expStr, err),
				SchemaVersion: schemaVer,
			}
		}
		if !now.Before(expT) {
			return ContinuityValidationResult{
				Status:        "expired",
				Reason:        fmt.Sprintf("checkpoint authorization expired at %s", expStr),
				SchemaVersion: schemaVer,
			}
		}
	}

	if cs := strings.ToLower(strings.TrimSpace(strField(m, "consume_state"))); cs == "revoked" || cs == "consumed" {
		return ContinuityValidationResult{
			Status:        "revoked",
			Reason:        fmt.Sprintf("checkpoint consume_state is %q", cs),
			SchemaVersion: schemaVer,
		}
	}

	if wantDigest := strings.TrimSpace(strField(m, "envelope_sha256")); wantDigest != "" {
		if !hexSHA256Re.MatchString(wantDigest) {
			return ContinuityValidationResult{
				Status:        "integrity_failed",
				Reason:        "malformed envelope_sha256 format (expected 64-hex SHA-256)",
				SchemaVersion: schemaVer,
			}
		}
		gotDigest, err := ComputeContinuityEnvelopeDigest(m)
		if err != nil || !strings.EqualFold(gotDigest, wantDigest) {
			return ContinuityValidationResult{
				Status:        "integrity_failed",
				Reason:        fmt.Sprintf("envelope integrity digest mismatch: expected %s, got %s", wantDigest, gotDigest),
				SchemaVersion: schemaVer,
			}
		}
	}

	switch strings.ToLower(schemaVer) {
	case "":
		// Legacy opaque JSON checkpoints pass schema check while still subject to secret, expiry, artifact & digest guards.
		return res
	case "continuity_envelope_v1":
		missing := checkRequiredKeys(m, []string{
			"authenticated_owner",
			"tenant_and_workspace_scope",
			"exact_repository_revision",
			"completed_work",
			"pending_work",
			"acceptance_criteria",
		})
		if revMap, ok := m["exact_repository_revision"].(map[string]interface{}); ok {
			if strings.TrimSpace(strField(revMap, "git_commit_sha")) == "" {
				missing = append(missing, "exact_repository_revision.git_commit_sha")
			}
		}
		if len(missing) > 0 {
			res.Valid = false
			res.Status = "incomplete_checkpoint"
			res.MissingFields = missing
			res.Reason = fmt.Sprintf("incomplete continuity_envelope_v1 checkpoint; missing required field(s): %s", strings.Join(missing, ", "))
		}
		return res
	case "r7.v1", "garuda.continuity/v1":
		missing := checkRequiredKeys(m, []string{
			"envelope_id",
			"task_id",
			"tenant_id",
			"owner_agent_id",
			"repo_revision",
			"graph_fingerprint",
			"policy_digest",
			"completed_work",
			"pending_work",
			"acceptance_criteria",
		})
		if res.Workspace == "" && res.WorkspaceID == "" {
			missing = append(missing, "workspace_id")
		}
		if len(missing) > 0 {
			res.Valid = false
			res.Status = "incomplete_checkpoint"
			res.MissingFields = missing
			res.Reason = fmt.Sprintf("incomplete %s continuity envelope; missing required field(s): %s", schemaVer, strings.Join(missing, ", "))
		}
		return res
	default:
		return ContinuityValidationResult{
			Status:        "unsupported_schema",
			Reason:        fmt.Sprintf("unsupported continuity schema_version %q (supported: continuity_envelope_v1, r7.v1, garuda.continuity/v1)", schemaVer),
			SchemaVersion: schemaVer,
		}
	}
}

func strField(m map[string]interface{}, key string) string {
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	s, ok := v.(string)
	if !ok {
		return ""
	}
	return s
}

func checkRequiredKeys(m map[string]interface{}, keys []string) []string {
	var missing []string
	for _, key := range keys {
		val, exists := m[key]
		if !exists || val == nil {
			missing = append(missing, key)
			continue
		}
		switch typed := val.(type) {
		case string:
			if strings.TrimSpace(typed) == "" {
				missing = append(missing, key)
			}
		case []interface{}:
			if len(typed) == 0 {
				missing = append(missing, key)
			}
		case []string:
			if len(typed) == 0 {
				missing = append(missing, key)
			}
		case map[string]interface{}:
			if len(typed) == 0 {
				missing = append(missing, key)
			}
		}
	}
	return missing
}

func extractScopeAndRefs(m map[string]interface{}, res *ContinuityValidationResult) {
	if s := strings.TrimSpace(strField(m, "tenant_id")); s != "" {
		res.TenantID = s
	}
	if s := strings.TrimSpace(strField(m, "workspace")); s != "" {
		res.Workspace = s
	}
	if s := strings.TrimSpace(strField(m, "workspace_id")); s != "" {
		res.WorkspaceID = s
	}
	if s := strings.TrimSpace(strField(m, "owner_agent_id")); s != "" {
		res.OwnerAgentID = s
	} else if s := strings.TrimSpace(strField(m, "authenticated_owner")); s != "" {
		res.OwnerAgentID = s
	}
	if dels, ok := m["authorized_delegates"].([]interface{}); ok {
		for _, d := range dels {
			if ds, ok := d.(string); ok && strings.TrimSpace(ds) != "" {
				res.AuthorizedDelegates = append(res.AuthorizedDelegates, strings.TrimSpace(ds))
			}
		}
	} else if dels, ok := m["authorized_delegate_ids"].([]interface{}); ok {
		for _, d := range dels {
			if ds, ok := d.(string); ok && strings.TrimSpace(ds) != "" {
				res.AuthorizedDelegates = append(res.AuthorizedDelegates, strings.TrimSpace(ds))
			}
		}
	}
	if s := strings.TrimSpace(strField(m, "graph_fingerprint")); s != "" {
		res.GraphFingerprint = s
	}
	if s := strings.TrimSpace(strField(m, "policy_digest")); s != "" {
		res.PolicyDigest = s
	}
	if gfpMap, ok := m["graph_and_policy_fingerprints"].(map[string]interface{}); ok {
		if res.GraphFingerprint == "" {
			res.GraphFingerprint = strings.TrimSpace(strField(gfpMap, "graph_fingerprint"))
		}
		if res.PolicyDigest == "" {
			res.PolicyDigest = strings.TrimSpace(strField(gfpMap, "policy_set_version"))
		}
	}
	if revMap, ok := m["exact_repository_revision"].(map[string]interface{}); ok {
		res.RepoRevision = strings.TrimSpace(strField(revMap, "git_commit_sha"))
	}
	if res.RepoRevision == "" {
		for _, k := range []string{"repo_revision", "git_commit_sha", "commit_sha"} {
			if s := strings.TrimSpace(strField(m, k)); s != "" {
				res.RepoRevision = s
				break
			}
		}
	}
	if scopeMap, ok := m["tenant_and_workspace_scope"].(map[string]interface{}); ok {
		if s := strings.TrimSpace(strField(scopeMap, "tenant_id")); s != "" && res.TenantID == "" {
			res.TenantID = s
		}
		if s := strings.TrimSpace(strField(scopeMap, "workspace")); s != "" && res.Workspace == "" {
			res.Workspace = s
		}
		if s := strings.TrimSpace(strField(scopeMap, "workspace_id")); s != "" && res.WorkspaceID == "" {
			res.WorkspaceID = s
		}
	}
}

func validateArtifactRefs(m map[string]interface{}) error {
	rawRefs, ok := m["artifact_refs"]
	if !ok || rawRefs == nil {
		return nil
	}
	list, ok := rawRefs.([]interface{})
	if !ok {
		return fmt.Errorf("artifact_refs must be an array")
	}
	for i, item := range list {
		refMap, ok := item.(map[string]interface{})
		if !ok {
			return fmt.Errorf("artifact_refs[%d] must be an object", i)
		}
		p := strings.TrimSpace(strField(refMap, "path"))
		sha := strings.TrimSpace(strField(refMap, "sha256"))
		if p == "" {
			return fmt.Errorf("artifact_refs[%d].path is required", i)
		}
		clean := path.Clean(strings.ReplaceAll(p, "\\", "/"))
		if strings.HasPrefix(clean, "/") || strings.HasPrefix(clean, "../") || clean == ".." {
			return fmt.Errorf("artifact_refs[%d].path %q escapes relative containment", i, p)
		}
		if !hexSHA256Re.MatchString(sha) {
			return fmt.Errorf("artifact_refs[%d].sha256 %q must be a valid 64-hex digest", i, sha)
		}
	}
	return nil
}
