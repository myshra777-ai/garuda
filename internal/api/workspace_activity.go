// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/myshra777-ai/garuda/internal/store"
)

// workspaceActivity lists what Garuda recorded for a workspace, newest
// first: repositories indexed, documents ingested, and change checks saved.
// Every row comes from a stored record; nothing is inferred.
func workspaceActivity(ctx context.Context, pgStore *store.PostgresStore, workspaceID uuid.UUID) []EvidenceItem {
	if pgStore == nil || pgStore.Pool() == nil || workspaceID == uuid.Nil {
		return nil
	}
	rows, err := pgStore.Pool().Query(ctx, `
		SELECT id, kind, summary, source, at FROM (
			SELECT r.id::text AS id, 'Static analysis' AS kind,
			       'Indexed ' || r.name || ' at commit ' || left(COALESCE(NULLIF(r.current_commit, ''), 'unknown'), 12) AS summary,
			       COALESCE(NULLIF(r.module_path, ''), r.name) AS source,
			       COALESCE(r.last_analyzed_at, r.updated_at) AS at
			  FROM repositories r
			 WHERE r.workspace_id = $1
			UNION ALL
			SELECT d.id::text, 'Document',
			       'Ingested ' || d.title || ' (' || COALESCE(NULLIF(d.doc_type, ''), 'doc') || '): ' ||
			       (SELECT COUNT(*) FROM document_claims dc WHERE dc.workspace_id = d.workspace_id AND dc.document_path = d.path)::text || ' rule(s)',
			       COALESCE(NULLIF(d.path, ''), d.title),
			       d.created_at
			  FROM workspace_documents d
			 WHERE d.workspace_id = $1
			UNION ALL
			SELECT c.id::text, 'Change check',
			       'Change check: ' || COALESCE(NULLIF(c.outcome, ''), 'recorded') ||
			       CASE WHEN COALESCE(c.coverage, '') <> '' THEN ' (coverage ' || c.coverage || ')' ELSE '' END,
			       COALESCE(NULLIF(c.diff_mode, ''), 'diff'),
			       c.created_at
			  FROM check_decisions c
			 WHERE c.workspace_id = $1
		) a
		ORDER BY at DESC NULLS LAST
		LIMIT 15
	`, workspaceID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []EvidenceItem
	for rows.Next() {
		var ev EvidenceItem
		var at *time.Time
		if rows.Scan(&ev.ID, &ev.Kind, &ev.Summary, &ev.Source, &at) != nil {
			continue
		}
		if at != nil {
			ev.Timestamp = at.UTC().Format(time.RFC3339)
		}
		out = append(out, ev)
	}
	if rows.Err() != nil {
		return out
	}
	return out
}
