// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package knowledge

import (
	"context"
	"fmt"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PathViolation is a changed file that a protected-path rule forbids
// changing.
type PathViolation struct {
	ClaimID      uuid.UUID `json:"claim_id"`
	File         string    `json:"file"`
	Pattern      string    `json:"pattern"`
	DocumentPath string    `json:"document_path"`
	DocumentLine int       `json:"document_line"`
	Statement    string    `json:"statement"`
	// Advisory is set for a rule written in a skill (SKILL.md): it binds an
	// agent running that task, not every change, so it is reported for
	// review rather than blocking.
	Advisory bool `json:"advisory,omitempty"`
}

// IsTaskScopedDoc reports whether a rule document is a skill: instructions
// for one task, such as a bug-fix skill's "never touch package.json".
func IsTaskScopedDoc(docPath string) bool {
	return strings.EqualFold(path.Base(filepath.ToSlash(docPath)), "SKILL.md")
}

// Message is the violation as one line, naming the file, the rule and
// where the rule is written.
func (v PathViolation) Message() string {
	kind := "RULE"
	if v.Advisory {
		kind = "SKILL"
	}
	return fmt.Sprintf("[%s:%s:%d] %s is protected by `%s` (\"%s\")",
		kind, v.DocumentPath, v.DocumentLine, v.File, v.Pattern, strings.TrimSpace(v.Statement))
}

// MatchesProtectedPath reports whether a repository-relative file is
// covered by a protected-path pattern written in docPath. A pattern that
// ends in "/" or names no file extension is a directory and covers
// everything below it; a pattern with "*" is a glob ("**" spans
// directories); anything else is one file. A rule in a subdirectory's
// instruction file (server/AGENTS.md) may name paths from the repository
// root or from its own directory, so both readings are tried.
func MatchesProtectedPath(docPath, pattern, file string) bool {
	file = strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(file)), "./")
	pattern = strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(pattern)), "./")
	if file == "" || pattern == "" {
		return false
	}
	// A one-directory pattern in a nested file (`generated/` in
	// www/apps/api-reference/CLAUDE.md) is that file's own directory; a
	// longer one (`src/theme/**`) may be written from either place.
	bases := []string{""}
	if scope := ruleScopeDir(docPath); scope != "" {
		bases = []string{scope + "/"}
		if strings.Contains(strings.TrimSuffix(pattern, "/"), "/") {
			bases = append(bases, "")
		}
	}
	for _, b := range bases {
		if matchPattern(b+pattern, file) {
			return true
		}
	}
	return false
}

func matchPattern(pattern, file string) bool {
	if strings.ContainsAny(pattern, "*{") {
		return globMatch(strings.Split(strings.TrimSuffix(pattern, "/"), "/"), strings.Split(file, "/"))
	}
	if strings.HasSuffix(pattern, "/") {
		return strings.HasPrefix(file, pattern)
	}
	if path.Ext(pattern) == "" {
		return file == pattern || strings.HasPrefix(file, pattern+"/")
	}
	return file == pattern
}

// globMatch matches path segments, with "**" standing for any number of
// directories. A pattern that ends on a directory covers what is below it.
func globMatch(pat, segs []string) bool {
	if len(pat) == 0 {
		return true // the pattern named a directory; everything below it matches
	}
	if pat[0] == "**" {
		for i := 0; i <= len(segs); i++ {
			if globMatch(pat[1:], segs[i:]) {
				return true
			}
		}
		return false
	}
	if len(segs) == 0 {
		return false
	}
	if ok, err := path.Match(pat[0], segs[0]); err != nil || !ok {
		return false
	}
	return globMatch(pat[1:], segs[1:])
}

// ProtectedPathViolations returns the changed files (repository-relative)
// that the workspace's protected-path rules forbid changing, in file
// order. The rules come from the team's own instruction files and ADRs.
func ProtectedPathViolations(ctx context.Context, pool *pgxpool.Pool, tenantID, workspaceID uuid.UUID, changed []string) ([]PathViolation, error) {
	if pool == nil || workspaceID == uuid.Nil || len(changed) == 0 {
		return nil, nil
	}
	rows, err := pool.Query(ctx, `
		SELECT id, object, COALESCE(document_path, ''), COALESCE(line_start, 0), COALESCE(raw_statement, '')
		FROM document_claims
		WHERE tenant_id = $1 AND workspace_id = $2
		  AND subject = $3 AND modality = $4 AND predicate = $5
		ORDER BY document_path, line_start, object
	`, tenantID, workspaceID, SubjectAnyCode, string(ModalityMustNot), string(PredicateModifies))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type rule struct {
		id                uuid.UUID
		pattern, doc, raw string
		line              int
	}
	var rules []rule
	var readErr error
	for rows.Next() {
		var r rule
		if err := rows.Scan(&r.id, &r.pattern, &r.doc, &r.line, &r.raw); err != nil {
			readErr = fmt.Errorf("decode protected-path rule: %w", err)
			break
		}
		rules = append(rules, r)
	}
	rows.Close()
	if readErr == nil && rows.Err() != nil {
		readErr = fmt.Errorf("iterate protected-path rules: %w", rows.Err())
	}
	files := append([]string(nil), changed...)
	sort.Strings(files)
	var out []PathViolation
	for _, f := range files {
		// One violation per file: a binding rule if any covers it,
		// otherwise the first skill rule.
		var hit *PathViolation
		for _, r := range rules {
			if !MatchesProtectedPath(r.doc, r.pattern, f) {
				continue
			}
			v := PathViolation{ClaimID: r.id, File: f, Pattern: r.pattern, DocumentPath: r.doc,
				DocumentLine: r.line, Statement: r.raw, Advisory: IsTaskScopedDoc(r.doc)}
			if !v.Advisory {
				hit = &v
				break
			}
			if hit == nil {
				hit = &v
			}
		}
		if hit != nil {
			out = append(out, *hit)
		}
	}
	return out, readErr
}
