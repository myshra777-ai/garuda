// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/myshra777-ai/garuda/internal/knowledge"
)

// SaveDocumentKnowledge replaces and stores non-normative structural documentation
// facts for a single document inside the workspace (GA52-GAP-01).
func (s *ClaimStore) SaveDocumentKnowledge(
	ctx context.Context,
	tenantID uuid.UUID,
	workspace string,
	docPath string,
	items []knowledge.DocKnowledgeItem,
) error {
	workspaceID, err := ResolveWorkspaceID(ctx, s.pool, tenantID, workspace)
	if err != nil {
		return fmt.Errorf("resolve workspace %q: %w", workspace, err)
	}
	if err := rejectUnboundDocumentWrite(ctx, s.pool, tenantID, workspaceID); err != nil {
		return err
	}
	cleanPath := normalizeClaimDocPath(docPath)
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin doc knowledge tx: %w", err)
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `
		DELETE FROM document_knowledge
		WHERE tenant_id = $1 AND workspace_id = $2
		  AND document_version_id IS NULL
		  AND `+knowledge.SameDocumentSQL("document_path", "$3")+`
	`, tenantID, workspaceID, cleanPath); err != nil {
		return fmt.Errorf("clear old document_knowledge: %w", err)
	}

	for _, it := range items {
		itPath := cleanPath
		if it.DocumentPath != "" {
			itPath = normalizeClaimDocPath(it.DocumentPath)
		}
		refsJSON, err := json.Marshal(it.CodeRefs)
		if err != nil || len(refsJSON) == 0 {
			refsJSON = []byte("[]")
		}
		itemID := uuid.NewSHA1(uuid.NameSpaceURL, []byte(fmt.Sprintf(
			"docknow|%s|%s|%s|%s|%s|%s|%d",
			tenantID.String(), workspaceID.String(), itPath, it.SectionHeading, it.FactKind, it.Subject, it.LineStart,
		)))
		_, err = tx.Exec(ctx, `
			INSERT INTO document_knowledge (
				id, tenant_id, workspace_id, document_path, document_title, doc_format,
				section_heading, fact_kind, subject, summary, code_refs,
				line_start, line_end, normative, repo_revision, content_sha256
			) VALUES (
				$1, $2, $3, $4, $5, $6,
				$7, $8, $9, $10, $11,
				$12, $13, FALSE, $14, $15
			)
			ON CONFLICT (tenant_id, workspace_id, document_path, section_heading, fact_kind, subject, line_start)
			DO UPDATE SET
				document_title = EXCLUDED.document_title,
				summary        = EXCLUDED.summary,
				code_refs      = EXCLUDED.code_refs,
				line_end       = EXCLUDED.line_end,
				repo_revision  = EXCLUDED.repo_revision,
				content_sha256 = EXCLUDED.content_sha256
			WHERE document_knowledge.document_version_id IS NULL
		`, itemID, tenantID, workspaceID, itPath, it.DocumentTitle, it.DocFormat,
			it.SectionHeading, it.FactKind, it.Subject, it.Summary, refsJSON,
			it.LineStart, it.LineEnd, it.RepoRevision, it.ContentSHA256)
		if err != nil {
			return fmt.Errorf("upsert document_knowledge %q: %w", it.Subject, err)
		}
	}
	return tx.Commit(ctx)
}

// SearchDocumentKnowledge retrieves matching non-normative structural doc facts
// preserving exact file:line, code_refs, and repository revision provenance.
func (s *ClaimStore) SearchDocumentKnowledge(
	ctx context.Context,
	tenantID, workspaceID uuid.UUID,
	query, pathFilter string,
	limit int,
) ([]knowledge.DocKnowledgeItem, error) {
	return SearchDocumentKnowledge(ctx, s.pool, tenantID, workspaceID, query, pathFilter, limit)
}

// SearchDocumentKnowledge reads facts using the supplied snapshot when called
// with a transaction.
func SearchDocumentKnowledge(ctx context.Context, q interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}, tenantID, workspaceID uuid.UUID, query, pathFilter string, limit int) ([]knowledge.DocKnowledgeItem, error) {
	if limit <= 0 || limit > 100 {
		limit = 25
	}
	term := strings.TrimSpace(query)
	pf := strings.TrimSpace(pathFilter)
	rows, err := q.Query(ctx, `
		SELECT document_path, document_title, doc_format, section_heading,
		       fact_kind, subject, summary, code_refs,
		       line_start, line_end, normative, repo_revision, content_sha256
		FROM document_knowledge
		WHERE tenant_id = $1 AND workspace_id = $2
		  AND ($3 = '' OR document_path ILIKE '%' || $3 || '%')
		  AND ($4 = '' OR section_heading ILIKE '%' || $4 || '%'
		       OR subject ILIKE '%' || $4 || '%'
		       OR summary ILIKE '%' || $4 || '%'
		       OR code_refs::text ILIKE '%' || $4 || '%'
		       OR document_title ILIKE '%' || $4 || '%')
		ORDER BY
		  CASE WHEN $4 <> '' AND (section_heading ILIKE '%' || $4 || '%' OR code_refs::text ILIKE '%' || $4 || '%') THEN 0 ELSE 1 END,
		  document_path ASC, line_start ASC
		LIMIT $5
	`, tenantID, workspaceID, pf, term, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []knowledge.DocKnowledgeItem
	for rows.Next() {
		var it knowledge.DocKnowledgeItem
		var refsRaw []byte
		if scanErr := rows.Scan(
			&it.DocumentPath, &it.DocumentTitle, &it.DocFormat, &it.SectionHeading,
			&it.FactKind, &it.Subject, &it.Summary, &refsRaw,
			&it.LineStart, &it.LineEnd, &it.Normative, &it.RepoRevision, &it.ContentSHA256,
		); scanErr != nil {
			return nil, fmt.Errorf("decode document fact: %w", scanErr)
		}
		if len(refsRaw) > 0 {
			if err := json.Unmarshal(refsRaw, &it.CodeRefs); err != nil {
				return nil, fmt.Errorf("decode document references: %w", err)
			}
		}
		out = append(out, it)
	}
	return out, rows.Err()
}
