// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/myshra777-ai/garuda/internal/knowledge"
)

type ClaimStore struct {
	pool *pgxpool.Pool
}

func NewClaimStore(pool *pgxpool.Pool) *ClaimStore {
	return &ClaimStore{pool: pool}
}

func normalizeClaimDocPath(p string) string {
	clean := filepath.ToSlash(strings.TrimSpace(p))
	for _, marker := range []string{"/garuda/", "/garuda-validation/"} {
		if idx := strings.Index(clean, marker); idx >= 0 {
			return clean[idx+len(marker):]
		}
	}
	return clean
}

// ResolveWorkspaceID returns the UUID of the named workspace, or the
// most recently updated workspace for the tenant if name is empty.
func ResolveWorkspaceID(ctx context.Context, pool *pgxpool.Pool, tenantID uuid.UUID, name string) (uuid.UUID, error) {
	var id uuid.UUID

	if name == "" {
		err := pool.QueryRow(ctx, `
			SELECT id FROM workspaces
			 WHERE tenant_id = $1
			 ORDER BY updated_at DESC, created_at DESC, id DESC
			 LIMIT 1
		`, tenantID).Scan(&id)
		if err != nil {
			return uuid.Nil, fmt.Errorf("no workspaces exist for tenant %s", tenantID)
		}
		return id, nil
	}

	rows, err := pool.Query(ctx, `
		SELECT id FROM workspaces
		 WHERE tenant_id = $1 AND name = $2
		 ORDER BY created_at ASC, id ASC
		 LIMIT 2
	`, tenantID, name)
	if err != nil {
		return uuid.Nil, fmt.Errorf("lookup workspace %q for tenant %s: %w", name, tenantID, err)
	}
	defer rows.Close()
	var ids []uuid.UUID
	for rows.Next() {
		var wid uuid.UUID
		if scanErr := rows.Scan(&wid); scanErr != nil {
			return uuid.Nil, fmt.Errorf("scan workspace %q for tenant %s: %w", name, tenantID, scanErr)
		}
		ids = append(ids, wid)
	}
	if err := rows.Err(); err != nil {
		return uuid.Nil, fmt.Errorf("iterate workspace %q for tenant %s: %w", name, tenantID, err)
	}
	if len(ids) == 0 {
		return uuid.Nil, fmt.Errorf("workspace %q not found for tenant %s", name, tenantID)
	}
	if len(ids) > 1 {
		return uuid.Nil, fmt.Errorf("ambiguous workspace %q matched %d records in tenant %s", name, len(ids), tenantID)
	}
	return ids[0], nil
}

// ResolveTenantForWorkspace selects the tenant UUID for a CLI operation.
//
// Precedence:
//  1. If GARUDA_TENANT_ID was explicitly set in the environment (tenantEnvSet),
//     explicitTenant is always honored so multi-tenant isolation is never bypassed.
//  2. If GARUDA_TENANT_ID was unset and wsName is non-empty:
//     - If (explicitTenant, wsName) already exists, stay on explicitTenant.
//     - Otherwise, if wsName exists under exactly ONE tenant in workspaces
//     (e.g. a workspace created from the Web Dashboard under the user's own
//     tenant), return that tenant so CLI commands target the real workspace
//     without requiring GARUDA_TENANT_ID to be exported manually.
//     - If 0 or >1 tenants match, fall back safely to explicitTenant.
func ResolveTenantForWorkspace(ctx context.Context, pool *pgxpool.Pool, explicitTenant uuid.UUID, tenantEnvSet bool, wsName string) uuid.UUID {
	wsName = strings.TrimSpace(wsName)
	if tenantEnvSet || pool == nil || wsName == "" {
		return explicitTenant
	}
	var existingID uuid.UUID
	if err := pool.QueryRow(ctx, `
		SELECT id FROM workspaces WHERE tenant_id = $1 AND name = $2 LIMIT 1
	`, explicitTenant, wsName).Scan(&existingID); err == nil && existingID != uuid.Nil {
		return explicitTenant
	}
	rows, err := pool.Query(ctx, `
		SELECT DISTINCT tenant_id FROM workspaces WHERE name = $1 LIMIT 2
	`, wsName)
	if err != nil {
		return explicitTenant
	}
	defer rows.Close()
	var matched []uuid.UUID
	for rows.Next() {
		var tid uuid.UUID
		if rows.Scan(&tid) == nil && tid != uuid.Nil {
			matched = append(matched, tid)
		}
	}
	if len(matched) == 1 {
		return matched[0]
	}
	return explicitTenant
}

// EnsureWorkspaceID resolves the named workspace (or the most recently updated
// workspace if name is empty), and automatically provisions the tenant and
// a "default" workspace if none exist yet (preventing cold-CI PR gate failures).
func EnsureWorkspaceID(ctx context.Context, pool *pgxpool.Pool, tenantID uuid.UUID, name string) (uuid.UUID, string, error) {
	wsName := strings.TrimSpace(name)
	if id, err := ResolveWorkspaceID(ctx, pool, tenantID, wsName); err == nil && id != uuid.Nil {
		if wsName == "" {
			_ = pool.QueryRow(ctx, `SELECT name FROM workspaces WHERE id = $1`, id).Scan(&wsName)
		}
		if wsName == "" {
			wsName = "default"
		}
		return id, wsName, nil
	}

	if wsName == "" {
		wsName = "default"
	}
	if pool == nil {
		return uuid.Nil, wsName, fmt.Errorf("database pool is nil")
	}

	_, _ = pool.Exec(ctx, `
		INSERT INTO tenants (id, name) VALUES ($1, $2)
		ON CONFLICT (id) DO NOTHING
	`, tenantID, "default-tenant")

	newID := uuid.New()
	var resolvedID uuid.UUID
	err := pool.QueryRow(ctx, `
		INSERT INTO workspaces (id, tenant_id, name, description)
		VALUES ($1, $2, $3, 'Auto-provisioned workspace')
		ON CONFLICT (tenant_id, name) DO UPDATE SET updated_at = NOW()
		RETURNING id
	`, newID, tenantID, wsName).Scan(&resolvedID)
	if err != nil {
		return uuid.Nil, wsName, fmt.Errorf("auto-provision workspace %q for tenant %s: %w", wsName, tenantID, err)
	}
	return resolvedID, wsName, nil
}

// ClearDocument removes the claims stored for one document (any spelling
// of its path), for a document that no longer yields any: without it a
// rule deleted from AGENTS.md stayed in force after re-ingesting.
func (s *ClaimStore) ClearDocument(ctx context.Context, tenantID uuid.UUID, workspace, docPath string) error {
	workspaceID, err := ResolveWorkspaceID(ctx, s.pool, tenantID, workspace)
	if err != nil {
		return err
	}
	docPath = normalizeClaimDocPath(docPath)
	if err := rejectUnboundDocumentWrite(ctx, s.pool, tenantID, workspaceID); err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `
		DELETE FROM document_claims
		WHERE tenant_id = $1 AND workspace_id = $2
		  AND document_version_id IS NULL
		  AND `+knowledge.SameDocumentSQL("document_path", "$3")+`
	`, tenantID, workspaceID, docPath)
	return err
}

// SaveClaims clears existing claims for the target document path (both relative and absolute forms)
// and persists the fresh deduplicated batch atomically.
func (s *ClaimStore) SaveClaims(ctx context.Context, claims []knowledge.ClaimIR) error {
	if len(claims) == 0 {
		return nil
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	docPaths := make(map[string]bool)
	var tenantID uuid.UUID
	var workspace string

	for i := range claims {
		claims[i].DocumentPath = normalizeClaimDocPath(claims[i].DocumentPath)
		docPaths[claims[i].DocumentPath] = true
		tenantID = claims[i].TenantID
		workspace = claims[i].Workspace
	}

	workspaceID, err := ResolveWorkspaceID(ctx, s.pool, tenantID, workspace)
	if err != nil {
		return fmt.Errorf("resolve workspace %q: %w", workspace, err)
	}

	if err := rejectUnboundDocumentWrite(ctx, tx, tenantID, workspaceID); err != nil {
		return err
	}

	// Replace this document's earlier claims, stored under this path or
	// another spelling of the same file (absolute vs repository-relative).
	// Matching on the base name alone made every AGENTS.md replace every
	// other AGENTS.md: ingesting api/spec/AGENTS.md erased the rules of the
	// root AGENTS.md, so which rules survived depended on walk order.
	for path := range docPaths {
		_, err := tx.Exec(ctx, `
			DELETE FROM document_claims
			WHERE tenant_id = $1
			  AND workspace_id = $2
			  AND document_version_id IS NULL
		  AND `+knowledge.SameDocumentSQL("document_path", "$3")+`
		`, tenantID, workspaceID, path)
		if err != nil {
			return fmt.Errorf("failed to clear old claims for %s: %w", path, err)
		}
	}

	stmt := `
		INSERT INTO document_claims (
			id, workspace, workspace_id, tenant_id, document_path, document_title, document_type,
			section_title, line_start, line_end, raw_statement, subject,
			modality, predicate, object, provenance_class, confidence, status
		) VALUES (
			$1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18
		)
	`

	seenKey := make(map[string]bool)
	for _, c := range claims {
		dedupKey := strings.ToLower(fmt.Sprintf("%s|%s|%s|%s", c.Subject, c.Modality, c.Predicate, c.Object))
		if seenKey[dedupKey] {
			continue
		}
		seenKey[dedupKey] = true

		_, err := tx.Exec(ctx, stmt,
			c.ID,
			c.Workspace,
			workspaceID,
			c.TenantID,
			c.DocumentPath,
			c.DocumentTitle,
			c.DocumentType,
			c.SectionTitle,
			c.LineStart,
			c.LineEnd,
			c.RawStatement,
			c.Subject,
			string(c.Modality),
			string(c.Predicate),
			c.Object,
			string(c.Provenance),
			c.Confidence,
			string(c.Status),
		)
		if err != nil {
			return fmt.Errorf("failed to insert claim %s: %w", c.ID, err)
		}
	}

	return tx.Commit(ctx)
}

func (s *ClaimStore) GetClaimsByWorkspace(ctx context.Context, tenantID uuid.UUID, workspace string) ([]knowledge.ClaimIR, error) {
	workspaceID, err := ResolveWorkspaceID(ctx, s.pool, tenantID, workspace)
	if err != nil {
		return nil, fmt.Errorf("resolve workspace %q: %w", workspace, err)
	}

	query := `
		SELECT 
			id, tenant_id, document_path, document_title, document_type,
			section_title, line_start, line_end, raw_statement, subject,
			modality, predicate, object, provenance_class, confidence, status,
			matched_entity_id, contradiction_reason, created_at
		FROM document_claims
		WHERE tenant_id = $1 AND workspace_id = $2
		ORDER BY document_path, line_start ASC
	`

	rows, err := s.pool.Query(ctx, query, tenantID, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("failed to query document claims: %w", err)
	}
	defer rows.Close()

	var results []knowledge.ClaimIR
	for rows.Next() {
		var c knowledge.ClaimIR
		var mod, pred, prov, stat string
		err := rows.Scan(
			&c.ID, &c.TenantID, &c.DocumentPath, &c.DocumentTitle, &c.DocumentType,
			&c.SectionTitle, &c.LineStart, &c.LineEnd, &c.RawStatement, &c.Subject,
			&mod, &pred, &c.Object, &prov, &c.Confidence, &stat,
			&c.MatchedEntityID, &c.ContradictionMsg, &c.CreatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan claim row: %w", err)
		}
		c.Modality = knowledge.Modality(mod)
		c.Predicate = knowledge.Predicate(pred)
		c.Provenance = knowledge.ProvenanceClass(prov)
		c.Status = knowledge.VerificationStatus(stat)
		results = append(results, c)
	}

	return results, rows.Err()
}

func rejectUnboundDocumentWrite(ctx context.Context, q RowQuerier, tenantID, workspaceID uuid.UUID) error {
	var enrolled bool
	err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM talon_graph_publications WHERE tenant_id=$1 AND workspace_id=$2)`,
		tenantID, workspaceID).Scan(&enrolled)
	if err != nil {
		return err
	}
	if enrolled {
		return fmt.Errorf("repository-bound document ingestion is required for this workspace")
	}
	return nil
}
