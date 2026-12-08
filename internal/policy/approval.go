// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package policy

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// EffectivePolicyFingerprint binds outcomes and predicates, independently of source paths.
func EffectivePolicyFingerprint(ctx context.Context, pool *pgxpool.Pool, tenantID, workspaceID uuid.UUID, dir string) (string, []string, []string, error) {
	active, ids, retired, err := LoadActivePolicies(ctx, pool, tenantID, workspaceID, dir)
	if err != nil {
		return "", nil, nil, err
	}
	type entry struct {
		Definition *Policy
		Revision   time.Time
	}
	definitions := make([]entry, 0, len(active))
	for _, parsed := range active {
		definitions = append(definitions, entry{parsed.Policy, parsed.registryRevision})
	}
	data, err := json.Marshal(struct {
		Active  []entry
		Retired []string
	}{definitions, retired})
	if err != nil {
		return "", nil, nil, err
	}
	sum := sha256.Sum256(data)
	return "polset-" + hex.EncodeToString(sum[:]), ids, retired, nil
}

// RulebookApproval is an immutable approval of a particular policy set.
type RulebookApproval struct {
	Title, Content, Approver, Digest, Fingerprint string
	ApprovedAt                                    time.Time
}

func SaveRulebookApproval(ctx context.Context, pool *pgxpool.Pool, tenantID, workspaceID uuid.UUID, a RulebookApproval) error {
	if pool == nil || a.Fingerprint == "" || a.Approver == "" {
		return fmt.Errorf("approval requires a database, policy fingerprint and approver")
	}
	tag, err := pool.Exec(ctx, `
  INSERT INTO synthesized_rulebooks (tenant_id, workspace_id, version_tag, status, title,
      markdown_content, approved_by, approved_at, merkle_hash, policy_set_fingerprint)
  SELECT tenant_id, id, 'approved', 'APPROVED_BASE_RULEBOOK', $3, $4, $5, $6, $7, $8
  FROM workspaces WHERE tenant_id=$1 AND id=$2
 `, tenantID, workspaceID, a.Title, a.Content, a.Approver, a.ApprovedAt, a.Digest, a.Fingerprint)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return fmt.Errorf("approval workspace missing")
	}
	return nil
}

// CurrentRulebookApproval returns only the latest decision if its evidence still matches.
func CurrentRulebookApproval(ctx context.Context, pool *pgxpool.Pool, tenantID, workspaceID uuid.UUID, dir string) (*RulebookApproval, bool, error) {
	var a RulebookApproval
	err := pool.QueryRow(ctx, `
  SELECT title, markdown_content, COALESCE(approved_by,''), COALESCE(merkle_hash,''),
         COALESCE(policy_set_fingerprint,''), COALESCE(approved_at, created_at, updated_at, NOW())
  FROM synthesized_rulebooks
  WHERE tenant_id=$1 AND workspace_id=$2 AND status='APPROVED_BASE_RULEBOOK'
  ORDER BY approved_at DESC NULLS LAST, created_at DESC NULLS LAST, id DESC LIMIT 1
 `, tenantID, workspaceID).Scan(&a.Title, &a.Content, &a.Approver, &a.Digest, &a.Fingerprint, &a.ApprovedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	current, _, _, err := EffectivePolicyFingerprint(ctx, pool, tenantID, workspaceID, dir)
	if err != nil {
		return nil, false, err
	}
	if a.Fingerprint == "" || a.Fingerprint != current {
		return nil, true, nil
	}
	return &a, false, nil
}
