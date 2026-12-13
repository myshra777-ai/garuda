// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/myshra777-ai/garuda/internal/analyzer"
)

// TalonCheckout identifies the locally enrolled Git checkout.
type TalonCheckout struct {
	Root              string
	GitDir            string
	CommonDir         string
	DirectoryIdentity string
}

// TalonGraphPublication identifies a completed graph in the authorized scope.
type TalonGraphPublication struct {
	RepositoryID uuid.UUID
	RevisionID   uuid.UUID
	Checkout     TalonCheckout
	SourceDigest string
	BuildContext *analyzer.BuildContext
}

// LockTalonGraph serializes publication and authorization within a workspace.
// The lock connection is separate from the pool used for graph and policy queries.
func (s *PostgresStore) LockTalonGraph(ctx context.Context, tenantID, workspaceID uuid.UUID, writer bool) (func(), error) {
	lockCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	conn, err := pgx.ConnectConfig(lockCtx, s.pool.Config().ConnConfig)
	if err != nil {
		return nil, fmt.Errorf("connect for graph publication lock: %w", err)
	}
	release := func() { _ = conn.Close(context.WithoutCancel(ctx)) }
	query := "SELECT pg_advisory_lock_shared(hashtextextended($1, 0))"
	if writer {
		query = "SELECT pg_advisory_lock(hashtextextended($1, 0))"
	}
	_, err = conn.Exec(lockCtx, query, "garuda-talon-graph:"+tenantID.String()+":"+workspaceID.String())
	if err != nil {
		release()
		return nil, fmt.Errorf("lock graph publication: %w", err)
	}
	return release, nil
}

// ReadTalonGraph returns the sole enabled repository's checkout and publication.
// Workspace-wide policy predicates require a single evidence owner.
func (s *PostgresStore) ReadTalonGraph(ctx context.Context, tenantID, workspaceID uuid.UUID) (TalonGraphPublication, error) {
	var p TalonGraphPublication
	var canonical []byte
	err := s.pool.QueryRow(ctx, `
		SELECT r.id, COALESCE(p.checkout_root,''), COALESCE(p.git_dir,''),
		       COALESCE(p.git_common_dir,''), COALESCE(p.directory_identity,''), COALESCE(p.revision_id, '00000000-0000-0000-0000-000000000000'),
		       COALESCE(p.source_digest,''), d.canonical_json
		FROM repositories r
		JOIN workspaces w ON w.id=r.workspace_id AND w.tenant_id=r.tenant_id
		LEFT JOIN talon_graph_publications p
		  ON p.repository_id=r.id AND p.tenant_id=r.tenant_id AND p.workspace_id=r.workspace_id
		LEFT JOIN decision_revisions d ON d.id=p.revision_id AND d.tenant_id=r.tenant_id
		WHERE w.tenant_id=$1 AND w.id=$2 AND r.enabled
		  AND NOT EXISTS (SELECT 1 FROM repositories other WHERE other.workspace_id=w.id AND other.id<>r.id)
	`, tenantID, workspaceID).Scan(&p.RepositoryID, &p.Checkout.Root, &p.Checkout.GitDir,
		&p.Checkout.CommonDir, &p.Checkout.DirectoryIdentity, &p.RevisionID, &p.SourceDigest, &canonical)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, nil
	}
	if err != nil {
		return p, fmt.Errorf("read graph publication: %w", err)
	}
	if p.RevisionID != uuid.Nil {
		var summary analyzer.RevisionSummary
		if err := json.Unmarshal(canonical, &summary); err != nil {
			return p, fmt.Errorf("decode scoped analysis revision: %w", err)
		}
		if summary.Source != p.Checkout.Root || summary.BuildContext == nil ||
			summary.BuildContext.GraphFingerprint == "" || summary.Fingerprint != summary.BuildContext.GraphFingerprint ||
			summary.BuildContext.ReceiptHash != summary.BuildContext.ComputeReceiptHash() {
			return p, fmt.Errorf("analysis revision has no valid scoped build receipt")
		}
		p.BuildContext = summary.BuildContext
	}
	return p, nil
}

// BeginTalonGraphRefresh enrolls a checkout or clears its old publication.
// Callers must hold the exclusive workspace graph lock through publication.
func (s *PostgresStore) BeginTalonGraphRefresh(ctx context.Context, tenantID, workspaceID, repositoryID uuid.UUID, checkout TalonCheckout) error {
	if checkout.Root == "" || checkout.GitDir == "" || checkout.CommonDir == "" || checkout.DirectoryIdentity == "" {
		return fmt.Errorf("cannot enroll a checkout without filesystem and Git identity")
	}
	tag, err := s.pool.Exec(ctx, `
		INSERT INTO talon_graph_publications (repository_id, tenant_id, workspace_id, checkout_root, git_dir, git_common_dir, directory_identity)
		SELECT r.id, r.tenant_id, r.workspace_id, $4, $5, $6, $7 FROM repositories r
		WHERE r.id=$3 AND r.workspace_id=$2 AND r.tenant_id=$1 AND r.enabled
		ON CONFLICT (repository_id) DO UPDATE SET revision_id=NULL, source_digest=''
		WHERE talon_graph_publications.tenant_id=EXCLUDED.tenant_id
		  AND talon_graph_publications.workspace_id=EXCLUDED.workspace_id
		  AND talon_graph_publications.checkout_root=EXCLUDED.checkout_root
		  AND talon_graph_publications.git_dir=EXCLUDED.git_dir
		  AND talon_graph_publications.git_common_dir=EXCLUDED.git_common_dir
		  AND talon_graph_publications.directory_identity=EXCLUDED.directory_identity
	`, tenantID, workspaceID, repositoryID, checkout.Root, checkout.GitDir, checkout.CommonDir, checkout.DirectoryIdentity)
	if err == nil && tag.RowsAffected() != 1 {
		err = fmt.Errorf("repository is not enrolled for this checkout")
	}
	return err
}

// PublishTalonGraph makes the scoped revision eligible for guard verification.
func (s *PostgresStore) PublishTalonGraph(ctx context.Context, tenantID, workspaceID, repositoryID, revisionID uuid.UUID, digest string) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE talon_graph_publications p SET revision_id=$4, source_digest=$5
		FROM repositories r, decision_revisions d
		WHERE p.repository_id=r.id AND r.id=$3 AND r.workspace_id=$2 AND r.tenant_id=$1
		  AND p.workspace_id=$2 AND p.tenant_id=$1
		  AND d.id=$4 AND d.tenant_id=$1 AND r.enabled AND p.revision_id IS NULL
	`, tenantID, workspaceID, repositoryID, revisionID, digest)
	if err == nil && tag.RowsAffected() != 1 {
		err = fmt.Errorf("no pending graph publication in the requested scope")
	}
	return err
}

// TalonGraphOwned verifies the workspace-wide inputs that policies can read.
// External library stubs are scoped separately and do not represent source files.
func (s *PostgresStore) TalonGraphOwned(ctx context.Context, tenantID, workspaceID, repositoryID, revisionID uuid.UUID) (bool, error) {
	var owned bool
	err := s.pool.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM entities WHERE tenant_id=$1 AND workspace_id=$2 AND repository_id=$3 AND kind<>'external')
		AND NOT EXISTS (SELECT 1 FROM entities WHERE workspace_id=$2 AND kind<>'external'
		                 AND (tenant_id IS DISTINCT FROM $1 OR repository_id IS DISTINCT FROM $3
		                      OR analysis_id IS DISTINCT FROM $4))
		AND NOT EXISTS (
		  SELECT 1 FROM claims c
		  LEFT JOIN entities src ON src.id=c.from_entity_id AND src.tenant_id=$1 AND src.workspace_id=$2
		  LEFT JOIN entities dst ON dst.id=c.to_entity_id AND dst.tenant_id=$1 AND dst.workspace_id=$2
		  WHERE c.workspace_id=$2 AND
		    (c.tenant_id IS DISTINCT FROM $1 OR c.repository_id IS DISTINCT FROM $3
		     OR c.snapshot_id IS DISTINCT FROM $4 OR src.id IS NULL OR dst.id IS NULL)
		)
	`, tenantID, workspaceID, repositoryID, revisionID).Scan(&owned)
	return owned, err
}
