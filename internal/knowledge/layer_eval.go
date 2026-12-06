// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package knowledge

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/google/uuid"
)

// normalizeLayerToken cleans a package/directory layer name from a written
// architecture rule (e.g. "`internal/store/`" -> "internal/store").
// Returns "" for multi-word English prose phrases that are not code paths.
func normalizeLayerToken(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.Trim(s, "`'\"()[]")
	s = strings.TrimPrefix(s, "./")
	s = strings.TrimSuffix(s, "/")
	if s == "" || len(s) < 2 || strings.ContainsAny(s, " \t\n") {
		return ""
	}
	return s
}

// evaluateLayerRule deterministically evaluates package/directory layering
// rules (e.g. "store MUST_NOT IMPORTS api", "controllers MUST_NOT DEPENDS_ON
// repository") when the subject is a package/folder layer rather than a single
// function or struct symbol.
func (e *Evaluator) evaluateLayerRule(ctx context.Context, tenantID, workspaceID uuid.UUID, c ClaimIR) (VerificationStatus, string, *uuid.UUID, bool) {
	subj := normalizeLayerToken(c.Subject)
	obj := normalizeLayerToken(c.Object)
	if subj == "" || obj == "" {
		return StatusUnverified, "", nil, false
	}
	subjRe := `(^|/)` + regexp.QuoteMeta(subj) + `(/|$)`
	objRe := `(^|/)` + regexp.QuoteMeta(obj) + `(/|$)`

	// Verify the subject layer actually has indexed production entities.
	var subjCount int
	_ = e.pool.QueryRow(ctx, `
		SELECT COUNT(*)::int FROM entities e
		WHERE e.tenant_id = $1 AND e.workspace_id = $2
		  AND e.kind != 'external'
		  AND NOT COALESCE(e.is_generated, false)
		  AND (COALESCE(e.package, '') ~* $3 OR COALESCE(e.file_path, '') ~* $3)
	`+prodScopeFilter, tenantID, workspaceID, subjRe).Scan(&subjCount)
	if subjCount == 0 {
		return StatusUnverified, "", nil, false
	}

	// Verify the target layer/package exists in the workspace (internal or external).
	var objCount int
	_ = e.pool.QueryRow(ctx, `
		SELECT COUNT(*)::int FROM entities e
		WHERE e.tenant_id = $1 AND e.workspace_id = $2
		  AND (COALESCE(e.package, '') ~* $3 OR COALESCE(e.file_path, '') ~* $3 OR LOWER(e.name) = LOWER($4))
	`, tenantID, workspaceID, objRe, obj).Scan(&objCount)
	if objCount == 0 {
		return StatusUnverified, fmt.Sprintf("NOT_IN_CALL_GRAPH: layer target '%s' not found in indexed workspace graph", c.Object), nil, true
	}

	edgeFrom := `
		FROM claims cl
		JOIN entities ef ON ef.id = cl.from_entity_id
		JOIN entities et ON et.id = cl.to_entity_id
		WHERE cl.workspace_id = $2 AND ef.tenant_id = $1
		  AND cl.claim_type IN ('IMPORTS', 'CALLS', 'REFERENCES')
		  AND ef.kind != 'external'
		  AND NOT COALESCE(ef.is_generated, false)
		  AND (COALESCE(ef.package, '') ~* $3 OR COALESCE(ef.file_path, '') ~* $3)
		  AND (COALESCE(et.package, '') ~* $4 OR COALESCE(et.file_path, '') ~* $4 OR LOWER(et.name) = LOWER($5))` + testPathFilter

	var edgeCount int
	if err := e.pool.QueryRow(ctx, `SELECT COUNT(DISTINCT ef.id)::int `+edgeFrom, tenantID, workspaceID, subjRe, objRe, obj).Scan(&edgeCount); err != nil {
		return StatusUnverified, "QUERY_FAILED: " + err.Error(), nil, true
	}

	if c.Modality == ModalityMustNot {
		if edgeCount == 0 {
			return StatusSupported, fmt.Sprintf("VERIFIED_STATIC_AST: no production code in layer '%s' (%d entities) imports or calls '%s'", subj, subjCount, obj), nil, true
		}
		rows, qErr := e.pool.Query(ctx, `
			SELECT DISTINCT ON (ef.file_path, ef.line_start, ef.id) ef.id, ef.name,
			       COALESCE(NULLIF(cl.file_path, ''), ef.file_path, ''),
			       COALESCE(NULLIF(cl.line_start, 0), ef.line_start, 0)
			`+edgeFrom+`
			ORDER BY ef.file_path, ef.line_start, ef.id, cl.line_start
			LIMIT 3
		`, tenantID, workspaceID, subjRe, objRe, obj)
		var first *uuid.UUID
		var examples []string
		if qErr == nil {
			defer rows.Close()
			for rows.Next() {
				var id uuid.UUID
				var fn, file string
				var line int
				if rows.Scan(&id, &fn, &file, &line) == nil {
					if first == nil {
						idCopy := id
						first = &idCopy
					}
					examples = append(examples, fmt.Sprintf("%s (%s:%d)", fn, repoRelativePath(file), line))
				}
			}
		}
		return StatusContradicted, fmt.Sprintf("ARCHITECTURE CONTRADICTION: %d production symbol(s) in layer '%s' import/call forbidden layer '%s', for example %s",
			edgeCount, subj, obj, strings.Join(examples, "; ")), first, true
	}

	if edgeCount > 0 {
		return StatusSupported, fmt.Sprintf("VERIFIED_STATIC_AST: layer '%s' references '%s' across %d production symbol(s)", subj, obj, edgeCount), nil, true
	}
	return StatusUnverified, fmt.Sprintf("STATIC_AST_DRIFT: required layer dependency %s -> %s not found in compiler AST", subj, obj), nil, true
}
