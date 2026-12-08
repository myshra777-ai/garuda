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
	root := e.workspaceRoot(ctx, tenantID, workspaceID)
	subjRe := `(^|/)` + regexp.QuoteMeta(subj) + `(/|$)`
	objRe := `(^|/)` + regexp.QuoteMeta(obj) + `(/|$)`

	// Verify the subject layer actually has indexed production entities.
	var subjCount int
	var hasGoSource bool
	_ = e.pool.QueryRow(ctx, `
		SELECT COUNT(*)::int, COALESCE(bool_or(e.file_path LIKE '%.go'), false) FROM entities e
		WHERE e.tenant_id = $1 AND e.workspace_id = $2
		  AND e.kind != 'external'
		  AND NOT COALESCE(e.is_generated, false)
		  AND (COALESCE(e.package, '') ~* $3 OR COALESCE(e.file_path, '') ~* $3)
	`+relativeFilter(prodScopeFilter, "e", "$4"), tenantID, workspaceID, subjRe, root).Scan(&subjCount, &hasGoSource)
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
		  AND (COALESCE(et.package, '') ~* $4 OR COALESCE(et.file_path, '') ~* $4 OR LOWER(et.name) = LOWER($5))` + relativeFilter(testPathFilter, "ef", "$6")

	var edgeCount int
	if err := e.pool.QueryRow(ctx, `SELECT COUNT(DISTINCT ef.id)::int `+edgeFrom, tenantID, workspaceID, subjRe, objRe, obj, root).Scan(&edgeCount); err != nil {
		return StatusUnverified, "QUERY_FAILED: " + err.Error(), nil, true
	}

	// A Go package's imports hang off its package node, stored as an external
	// entity named after the package, so a file that only imports (no
	// functions or types) leaves no edge above. Count IMPORTS from the subject
	// layer's own package nodes: a package node is ours when some indexed
	// function or type lives in it. Kept as its own query, filtered by the
	// subject package first, so the main query's plan is untouched.
	pkgFrom := `
		FROM claims cl
		JOIN entities ef ON ef.id = cl.from_entity_id
		JOIN entities et ON et.id = cl.to_entity_id
		WHERE cl.workspace_id = $2 AND ef.tenant_id = $1
		  AND cl.claim_type = 'IMPORTS'
		  AND ef.kind = 'external'
		  AND COALESCE(ef.package, '') ~* $3
		  AND (COALESCE(et.package, '') ~* $4 OR COALESCE(et.file_path, '') ~* $4 OR LOWER(et.name) = LOWER($5))
		  AND EXISTS (SELECT 1 FROM entities el
		              WHERE el.workspace_id = $2 AND el.tenant_id = $1 AND el.kind != 'external'
			                AND el.file_path LIKE '%.go' AND el.package = ef.package)` +
		relativeFilter(strings.ReplaceAll(testPathFilter, "ef.file_path", "cl.file_path"), "cl", "$6")
	var pkgCount int
	if hasGoSource {
		if err := e.pool.QueryRow(ctx, `SELECT COUNT(DISTINCT ef.id)::int `+pkgFrom, tenantID, workspaceID, subjRe, objRe, obj, root).Scan(&pkgCount); err != nil {
			return StatusUnverified, "QUERY_FAILED: " + err.Error(), nil, true
		}
	}
	edgeCount += pkgCount

	if e.diff != nil && edgeCount > 0 && len(e.diff.ChangedLines) > 0 {
		// Net-new when an offending import or call sits on a line the diff
		// writes. This also covers code the diff resolution cannot name as a
		// touched entity: a module-level import in a new Python file, or a
		// function that did not exist before the change.
		sources := []string{edgeFrom}
		if pkgCount > 0 {
			sources = append(sources, pkgFrom)
		}
		for _, from := range sources {
			rows, qErr := e.pool.Query(ctx, `SELECT DISTINCT COALESCE(NULLIF(cl.file_path, ''), ef.file_path, ''), COALESCE(cl.line_start, 0) `+from,
				tenantID, workspaceID, subjRe, objRe, obj, root)
			if qErr != nil {
				continue
			}
			for rows.Next() {
				var file string
				var line int
				if rows.Scan(&file, &line) == nil && e.diff.lineChanged(file, line) {
					e.claimTouched = true
					break
				}
			}
			rows.Close()
			if e.claimTouched {
				break
			}
		}
	}
	if e.diff != nil && edgeCount > 0 && !e.claimTouched {
		if len(e.diff.TouchedEntityIDs) > 0 {
			var touchedCount int
			_ = e.pool.QueryRow(ctx, `SELECT COUNT(DISTINCT ef.id)::int `+edgeFrom+` AND ef.id = ANY($7::uuid[])`,
				tenantID, workspaceID, subjRe, objRe, obj, root, e.diff.TouchedEntityIDs).Scan(&touchedCount)
			e.claimTouched = touchedCount > 0
		}
		// An import-only file adds no entity the diff can touch; the
		// forbidden import itself is what the diff adds.
		if !e.claimTouched && pkgCount > 0 {
			if re, err := regexp.Compile("(?i)" + objRe); err == nil {
				for _, imp := range e.diff.AddedImports {
					if re.MatchString(imp) {
						e.claimTouched = true
						break
					}
				}
			}
		}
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
		`, tenantID, workspaceID, subjRe, objRe, obj, root)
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
		if len(examples) < 3 && pkgCount > 0 {
			if pRows, pErr := e.pool.Query(ctx, `
				SELECT DISTINCT ON (cl.file_path, cl.line_start, ef.id) ef.id, ef.name,
				       COALESCE(cl.file_path, ''), COALESCE(cl.line_start, 0)
				`+pkgFrom+`
				ORDER BY cl.file_path, cl.line_start, ef.id
				LIMIT 3
			`, tenantID, workspaceID, subjRe, objRe, obj, root); pErr == nil {
				for pRows.Next() && len(examples) < 3 {
					var id uuid.UUID
					var fn, file string
					var line int
					if pRows.Scan(&id, &fn, &file, &line) == nil {
						if first == nil {
							idCopy := id
							first = &idCopy
						}
						examples = append(examples, fmt.Sprintf("package %s (%s:%d)", fn, repoRelativePath(file), line))
					}
				}
				pRows.Close()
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
