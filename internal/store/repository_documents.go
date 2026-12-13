// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/myshra777-ai/garuda/internal/knowledge"
)

// RepositoryDocument describes the bytes consumed by the document extractor.
type RepositoryDocument struct {
	ID           uuid.UUID `json:"id"`
	RepositoryID uuid.UUID `json:"repository_id"`
	Path         string    `json:"path"`
	Revision     string    `json:"source_revision"`
	SHA256       string    `json:"content_sha256"`
	Extractor    string    `json:"extractor_version"`
}

// SaveRepositoryDocument publishes both evidence layers in one transaction.
// The caller holds the exclusive workspace graph lock and has validated the checkout.
func (s *PostgresStore) SaveRepositoryDocument(ctx context.Context, tenantID, workspaceID uuid.UUID, workspace string,
	doc RepositoryDocument, claims []knowledge.ClaimIR, facts []knowledge.DocKnowledgeItem,
) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))

	var old uuid.UUID
	err = tx.QueryRow(ctx, `
		SELECT id FROM governance_document_versions
		WHERE tenant_id=$1 AND workspace_id=$2 AND repository_id=$3 AND document_path=$4 AND superseded_at IS NULL
		FOR UPDATE`, tenantID, workspaceID, doc.RepositoryID, doc.Path).Scan(&old)
	if err != nil && err != pgx.ErrNoRows {
		return err
	}
	if old != uuid.Nil {
		if _, err := tx.Exec(ctx, `
			UPDATE governance_document_versions SET superseded_at=now(), archived_claims=(
				SELECT COALESCE(jsonb_agg(to_jsonb(c) ORDER BY c.id),'[]'::jsonb)
				FROM document_claims c WHERE c.document_version_id=$1),
				archived_facts=(SELECT COALESCE(jsonb_agg(to_jsonb(f) ORDER BY f.id),'[]'::jsonb)
				FROM document_knowledge f WHERE f.document_version_id=$1)
			WHERE id=$1`, old); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "DELETE FROM document_claims WHERE document_version_id=$1", old); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "DELETE FROM document_knowledge WHERE document_version_id=$1", old); err != nil {
			return err
		}
	}
	if err := tx.QueryRow(ctx, `
		INSERT INTO governance_document_versions
			(tenant_id,workspace_id,repository_id,document_path,source_revision,content_sha256,extractor_version,unresolved_prior_facts)
		VALUES ($1,$2,$3,$4,$5,$6,$7,(SELECT jsonb_agg(to_jsonb(f) ORDER BY f.id)
			FROM document_knowledge f WHERE f.tenant_id=$1 AND f.workspace_id=$2
			AND f.document_path=$4 AND f.document_version_id IS NULL)) RETURNING id`,
		tenantID, workspaceID, doc.RepositoryID, doc.Path, doc.Revision, doc.SHA256, doc.Extractor).Scan(&doc.ID); err != nil {
		return err
	}
	// Archive legacy informational rows at this exact path without assigning
	// them repository provenance. Legacy normative rows remain unresolved.
	if _, err := tx.Exec(ctx, `DELETE FROM document_knowledge
		WHERE tenant_id=$1 AND workspace_id=$2 AND document_path=$3 AND document_version_id IS NULL`,
		tenantID, workspaceID, doc.Path); err != nil {
		return err
	}
	for _, claim := range claims {
		// The parser ID describes a claim within a file. Include the evidence
		// version so identical claims in different repositories cannot collide.
		id := uuid.NewSHA1(doc.ID, []byte(claim.ID.String()))
		_, err := tx.Exec(ctx, `
			INSERT INTO document_claims
				(id,workspace,workspace_id,tenant_id,document_path,document_title,document_type,
				 section_title,line_start,line_end,raw_statement,subject,modality,predicate,object,
				 provenance_class,confidence,status,document_version_id)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,'UNVERIFIED',$18)
			ON CONFLICT (id) DO NOTHING`,
			id, workspace, workspaceID, tenantID, doc.Path, claim.DocumentTitle, claim.DocumentType,
			claim.SectionTitle, claim.LineStart, claim.LineEnd, claim.RawStatement, claim.Subject, string(claim.Modality),
			string(claim.Predicate), claim.Object, string(claim.Provenance), claim.Confidence, doc.ID)
		if err != nil {
			return fmt.Errorf("persist normative claim: %w", err)
		}
	}
	for _, fact := range facts {
		refs, err := json.Marshal(fact.CodeRefs)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO document_knowledge
				(tenant_id,workspace_id,document_path,document_title,doc_format,section_heading,fact_kind,
				 subject,summary,code_refs,line_start,line_end,normative,repo_revision,content_sha256,document_version_id,id)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,FALSE,$13,$14,$15,gen_random_uuid())`,
			tenantID, workspaceID, doc.Path, fact.DocumentTitle, fact.DocFormat, fact.SectionHeading, fact.FactKind,
			fact.Subject, fact.Summary, refs, fact.LineStart, fact.LineEnd, doc.Revision, doc.SHA256, doc.ID)
		if err != nil {
			return fmt.Errorf("persist document fact: %w", err)
		}
	}
	return tx.Commit(ctx)
}

// RepositoryDocuments returns the current published document versions and
// identifies legacy mandatory evidence whose ownership cannot be inferred.
func (s *PostgresStore) RepositoryDocuments(ctx context.Context, tenantID, workspaceID uuid.UUID) ([]RepositoryDocument, bool, error) {
	var unresolved bool
	if err := s.pool.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM document_claims
		WHERE tenant_id=$1 AND workspace_id=$2 AND document_version_id IS NULL
		AND modality IN ('MUST','MUST_NOT'))`, tenantID, workspaceID).Scan(&unresolved); err != nil {
		return nil, false, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id,repository_id,document_path,source_revision,content_sha256,extractor_version
		FROM governance_document_versions WHERE tenant_id=$1 AND workspace_id=$2 AND superseded_at IS NULL
		ORDER BY repository_id,document_path`, tenantID, workspaceID)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	docs, err := pgx.CollectRows(rows, pgx.RowToStructByPos[RepositoryDocument])
	return docs, unresolved, err
}
