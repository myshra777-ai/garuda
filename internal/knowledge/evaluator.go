// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package knowledge

import (
	"context"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type evaluationQueries interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

// checkedClaimQueries reports mandatory reads even where a legacy matcher
// interprets missing rows as an unverified claim.
type checkedClaimQueries struct {
	evaluationQueries
	err      error
	failures int
}

func (q *checkedClaimQueries) record(err error) {
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		q.failures++
		if q.err == nil {
			q.err = err
		}
	}
}

func (q *checkedClaimQueries) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	return checkedClaimRow{Row: q.evaluationQueries.QueryRow(ctx, sql, args...), owner: q}
}

func (q *checkedClaimQueries) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	rows, err := q.evaluationQueries.Query(ctx, sql, args...)
	q.record(err)
	if err != nil {
		return nil, err
	}
	return checkedClaimRows{Rows: rows, owner: q}, nil
}

func (q *checkedClaimQueries) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	tag, err := q.evaluationQueries.Exec(ctx, sql, args...)
	q.record(err)
	return tag, err
}

type checkedClaimRow struct {
	pgx.Row
	owner *checkedClaimQueries
}

func (r checkedClaimRow) Scan(dest ...any) error {
	err := r.Row.Scan(dest...)
	r.owner.record(err)
	return err
}

type checkedClaimRows struct {
	pgx.Rows
	owner *checkedClaimQueries
}

func (r checkedClaimRows) Scan(dest ...any) error {
	err := r.Rows.Scan(dest...)
	r.owner.record(err)
	return err
}

func (r checkedClaimRows) Close() {
	r.Rows.Close()
	r.owner.record(r.Rows.Err())
}

type Evaluator struct {
	pool                 evaluationQueries
	verificationRevision uuid.UUID
	// diff, when set, narrows which contradicted rules a diff check counts as
	// net-new: only rules the change itself breaks (see DiffScope).
	diff *DiffScope
	// claimTouched is per-claim scratch: whether the claim being evaluated
	// has an offending entity inside the diff.
	claimTouched bool
	// roots caches each workspace's checkout root (see workspaceRoot).
	roots map[uuid.UUID]string
}

// workspaceRoot is the directory every indexed absolute file path of the
// workspace starts with: the checkout root for a single repository. Entity
// paths are stored absolute, while a rule's scope ("server/" for
// server/AGENTS.md) is relative to the repository, so the scope must be
// anchored at this root. "" when paths are relative or none are indexed.
func (e *Evaluator) workspaceRoot(ctx context.Context, tenantID, workspaceID uuid.UUID) string {
	if root, ok := e.roots[workspaceID]; ok {
		return root
	}
	var lo, hi, configured string
	_ = e.pool.QueryRow(ctx, `
		SELECT COALESCE(MIN(file_path), ''), COALESCE(MAX(file_path), ''),
		       COALESCE((SELECT root_path FROM workspaces WHERE tenant_id = $1 AND id = $2), '')
		FROM entities
		WHERE tenant_id = $1 AND workspace_id = $2 AND kind != 'external'
		  AND file_path LIKE '/%'
	`, tenantID, workspaceID).Scan(&lo, &hi, &configured)
	root := commonDirPrefix(lo, hi)
	configured = strings.TrimRight(filepath.ToSlash(configured), "/")
	if filepath.IsAbs(configured) && strings.HasPrefix(lo, configured+"/") && strings.HasPrefix(hi, configured+"/") {
		root = configured
	}
	if e.roots == nil {
		e.roots = map[uuid.UUID]string{}
	}
	e.roots[workspaceID] = root
	return root
}

// commonDirPrefix returns the longest directory both absolute paths start
// with, without a trailing slash. The lexicographically smallest and largest
// paths share exactly the prefix that all paths between them share.
func commonDirPrefix(a, b string) string {
	if a == "" || b == "" {
		return ""
	}
	n := 0
	for n < len(a) && n < len(b) && a[n] == b[n] {
		n++
	}
	prefix := a[:n]
	if n == len(a) && n == len(b) {
		prefix = filepath.Dir(a)
	} else if i := strings.LastIndex(prefix, "/"); i >= 0 {
		prefix = prefix[:i]
	} else {
		prefix = ""
	}
	if prefix == "/" {
		return ""
	}
	return prefix
}

// scopePattern is the POSIX regex a production file path must match to fall
// under a rule written in <scope>/AGENTS.md: the scope directly under the
// workspace root, or under the legacy multi-repository layout
// (.../repos/<name>/<scope>/), or a repository-relative path. When every
// indexed file lives inside the scope (or a parent of it), the root itself
// ends with part of the scope, and that overlap is taken into account.
func scopePattern(root, scope string) string {
	q := regexp.QuoteMeta(scope)
	alts := []string{`^` + q + `/`, `/repos/[^/]+/` + q + `/`}
	if root != "" {
		alts = append(alts, `^`+regexp.QuoteMeta(root)+`/`+q+`/`)
		// The root may already be inside the scope's path: root .../repo/server
		// with scope server/polar means files under root/polar/.
		rootSegs := strings.Split(root, "/")
		scopeSegs := strings.Split(scope, "/")
		for k := 1; k <= len(scopeSegs) && k < len(rootSegs); k++ {
			if strings.Join(rootSegs[len(rootSegs)-k:], "/") == strings.Join(scopeSegs[:k], "/") {
				rest := strings.Join(scopeSegs[k:], "/")
				p := `^` + regexp.QuoteMeta(root) + `/`
				if rest != "" {
					p += regexp.QuoteMeta(rest) + `/`
				}
				alts = append(alts, p)
			}
		}
	}
	return "(" + strings.Join(alts, "|") + ")"
}

// DiffScope is the change a diff check is judging. A rule that is already
// contradicted on the base commit is baseline, not net-new: it counts as
// net-new only when one of its offending entities is code the diff touches
// (exact hunk match), or, for a layering rule on a Go package node, when the
// diff adds the forbidden import.
type DiffScope struct {
	TouchedEntityIDs []uuid.UUID
	AddedImports     []string
	// ChangedLines maps a repository-relative file to the line ranges the
	// diff writes (new-file numbering, the numbering the re-indexed graph
	// uses). When set, a code rule is net-new only if one of its offending
	// calls sits on a changed line: editing an unrelated line of a function
	// that already broke the rule does not make the change a new violation.
	ChangedLines map[string][]LineSpan
}

// LineSpan is an inclusive range of lines.
type LineSpan struct{ Start, End int }

// lineChanged reports whether file:line falls on a line the diff writes.
// file may be absolute; it is matched against the repository-relative keys
// by suffix on a path boundary.
func (s *DiffScope) lineChanged(file string, line int) bool {
	if s == nil || line <= 0 {
		return false
	}
	for rel, spans := range s.ChangedLines {
		if file != rel && !strings.HasSuffix(file, "/"+rel) {
			continue
		}
		for _, sp := range spans {
			if line >= sp.Start && line <= sp.End {
				return true
			}
		}
	}
	return false
}

// WithDiffScope returns the evaluator narrowed to a diff. A nil scope keeps
// the whole-workspace behaviour: every contradicted rule counts as net-new.
func (e *Evaluator) WithDiffScope(s *DiffScope) *Evaluator {
	e.diff = s
	return e
}

func (e *Evaluator) touchedSet() map[uuid.UUID]bool {
	set := map[uuid.UUID]bool{}
	if e.diff != nil {
		for _, id := range e.diff.TouchedEntityIDs {
			set[id] = true
		}
	}
	return set
}

func NewEvaluator(pool *pgxpool.Pool) *Evaluator {
	if pool == nil {
		return &Evaluator{}
	}
	return &Evaluator{pool: pool}
}

// NewTransactionalEvaluator keeps claim updates and reads in the supplied transaction.
func NewTransactionalEvaluator(tx pgx.Tx) *Evaluator {
	return &Evaluator{pool: tx}
}

type HealthStats struct {
	TotalClaims  int `json:"total_claims"`
	Supported    int `json:"supported"`
	Unverified   int `json:"unverified"`
	Contradicted int `json:"contradicted"`
	// NetNewContradicted counts the contradicted rules a diff check should
	// treat as net-new. Without a DiffScope it equals Contradicted.
	NetNewContradicted int `json:"net_new_contradicted"`
	// NetNewClaimIDs are the claims counted in NetNewContradicted.
	NetNewClaimIDs map[uuid.UUID]bool `json:"-"`
	// ChangeRules are rules about what a change may touch ("never edit
	// sdk/"). They are checked on each diff, not against the code, and are
	// not counted as unverified.
	ChangeRules                  int `json:"change_rules"`
	TotalEntities                int `json:"total_entities"`
	ExportedEntities             int `json:"exported_entities"`
	ASTRelationships             int `json:"ast_relationships"`
	UndocumentedCode             int `json:"undocumented_code"`
	UndocumentedExportedEntities int `json:"undocumented_exported_entities"`
	UndocumentedDriftFindings    int `json:"undocumented_drift_findings"`
}

type CodeDriftFinding struct {
	SymbolName string `json:"symbol_name"`
	Kind       string `json:"kind"`
	Path       string `json:"path"`
}

// nonTestCodeSQL drops test, fixture, mock and example code for the entities
// alias e. It must equal store.NonTestCodeSQL("e"), which this package cannot
// import (store imports knowledge); TestNonTestFilterMatchesStore keeps them
// in step. A symbol defined only in a test file must never make a repository
// rule hold or break: lightdash/lightdash had a rule "hold" because its
// subject matched a function in a *.test.ts file.
const nonTestCodeSQL = ` AND NOT (COALESCE(e.file_path, '') ~* '(^|/)(tests?|testdata|testutils?|testhelpers?|testing|test-utils?|__tests__|__fixtures__|__mocks__|mocks?|fixtures?|integration-tests?|e2e|examples?)/'` +
	` OR COALESCE(e.file_path, '') ~* '(_test\.go|_test\.py|\.(test|spec)\.([cm]?[jt]sx?|py))$'` +
	` OR COALESCE(e.file_path, '') ~* '(^|/)(test_[^/]*\.py|conftest\.py)$'` +
	` OR COALESCE(e.package, '') ~* '^tests?(\.|$)')`

// relativeFilter applies existing path predicates to repository paths, leaving
// package predicates unchanged. A literal prefix comparison also handles
// checkout names containing SQL pattern characters.
func relativeFilter(filter, alias, rootArg string) string {
	file := "COALESCE(" + alias + ".file_path, '')"
	relative := "(CASE WHEN " + rootArg + " <> '' AND starts_with(" + file + ", " + rootArg +
		" || '/') THEN substr(" + file + ", length(" + rootArg + ") + 2) ELSE " + file + " END)"
	// Keep slash-delimited directory predicates compatible with relative
	// files, including ones directly under a top-level test directory.
	return strings.ReplaceAll(filter, file, "('/' || ltrim("+relative+", '/'))")
}

// prodScopeFilter keeps rule evaluation on production code: fixtures,
// benchmarks and test files never satisfy or contradict a repository rule.
var prodScopeFilter = `
	AND COALESCE(e.file_path, '') !~* '/(fixtures?|__fixtures__|testdata|active_contradictions|garuda-bench|docs_src)/'
	AND COALESCE(e.file_path, '') !~* '/[^/]*\.(fixture|fixtures)\.[^/]+$'
	AND COALESCE(e.file_path, '') !~* '/conftest\.py$'
	AND COALESCE(e.package, '') NOT ILIKE '%conftest%'
` + nonTestCodeSQL

func (e *Evaluator) EvaluateWorkspace(ctx context.Context, tenantID, workspaceID uuid.UUID) (*HealthStats, []CodeDriftFinding, error) {
	if e.pool == nil || workspaceID == uuid.Nil {
		return &HealthStats{}, []CodeDriftFinding{}, nil
	}

	original := e.pool
	checked := &checkedClaimQueries{evaluationQueries: original}
	e.pool = checked
	defer func() { e.pool = original }()

	root := e.workspaceRoot(ctx, tenantID, workspaceID)
	if checked.err != nil {
		return nil, nil, fmt.Errorf("resolve ADR scope: %w", checked.err)
	}

	rows, err := e.pool.Query(ctx, `
		SELECT id, subject, modality, predicate, object, COALESCE(document_path, ''), COALESCE(raw_statement, '')
		FROM document_claims 
		WHERE tenant_id = $1 AND workspace_id = $2
		ORDER BY line_start ASC, subject ASC
	`, tenantID, workspaceID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	var claims []ClaimIR
	for rows.Next() {
		var c ClaimIR
		var mod, pred string
		if err := rows.Scan(&c.ID, &c.Subject, &mod, &pred, &c.Object, &c.DocumentPath, &c.RawStatement); err != nil {
			continue
		}
		c.Modality, c.Predicate = Modality(mod), Predicate(pred)
		claims = append(claims, c)
	}
	rows.Close()

	stats := &HealthStats{TotalClaims: len(claims), NetNewClaimIDs: map[uuid.UUID]bool{}}
	touched := e.touchedSet()
	var current uuid.UUID
	countNetNew := func() {
		if e.diff == nil || e.claimTouched {
			stats.NetNewContradicted++
			stats.NetNewClaimIDs[current] = true
		}
	}

	for _, c := range claims {
		failuresBeforeClaim := checked.failures
		e.claimTouched = false
		current = c.ID
		if c.Predicate == PredicateModifies {
			stats.ChangeRules++
			e.updateClaim(ctx, c.ID, nil, StatusUnverified,
				fmt.Sprintf("CHANGE_RULE: no change may modify '%s'; checked on every diff Garuda judges (garuda check --diff, --staged or --files, and talon_verify_edit)", c.Object))
			continue
		}
		if c.Subject == SubjectAnyCode {
			status, reason, offender := e.evaluateAnyCodeRule(ctx, tenantID, workspaceID, c)
			if checked.failures != failuresBeforeClaim {
				continue
			}
			switch status {
			case StatusSupported:
				stats.Supported++
			case StatusContradicted:
				stats.Contradicted++
				countNetNew()
			default:
				stats.Unverified++
			}
			e.updateClaim(ctx, c.ID, offender, status, reason)
			continue
		}

		status := StatusUnverified
		var reason string

		// Resolve Subject in production scope (excluding test/fixtures so fixture symbols never satisfy or contradict production ADR claims)
		var subjectID uuid.UUID
		var subjectPkg, subjectFile string
		err := e.pool.QueryRow(ctx, `
			SELECT e.id, COALESCE(e.package, ''), COALESCE(e.file_path, '')
			FROM entities e
			WHERE e.tenant_id = $1 AND e.workspace_id = $2
			  AND e.kind != 'external'
			  AND (e.name = $3 OR e.name ILIKE $3 OR e.name ILIKE '%.' || $3)
		`+relativeFilter(prodScopeFilter, "e", "$4")+`
			ORDER BY e.is_exported DESC
			LIMIT 1
		`, tenantID, workspaceID, c.Subject, root).Scan(&subjectID, &subjectPkg, &subjectFile)

		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			predUp := strings.ToUpper(strings.TrimSpace(string(c.Predicate)))
			if predUp == "IMPORTS" || predUp == "CALLS" || predUp == "DEPENDS_ON" || predUp == "USES" {
				if lStatus, lReason, lOffender, handled := e.evaluateLayerRule(ctx, tenantID, workspaceID, c); handled {
					if checked.failures != failuresBeforeClaim {
						continue
					}
					switch lStatus {
					case StatusSupported:
						stats.Supported++
					case StatusContradicted:
						stats.Contradicted++
						countNetNew()
					default:
						stats.Unverified++
					}
					e.updateClaim(ctx, c.ID, lOffender, lStatus, lReason)
					continue
				}
			}
			status = StatusUnverified
			reason = fmt.Sprintf("STATIC_AST_UNRESOLVED: Subject '%s' not found in workspace production AST", c.Subject)
			stats.Unverified++
			e.updateClaim(ctx, c.ID, nil, status, reason)
			continue
		}

		// Resolve Object in production scope (optional for MUST_NOT CALLS if the forbidden target does not exist in production code!)
		var objectID uuid.UUID
		objErr := e.pool.QueryRow(ctx, `
			SELECT e.id
			FROM entities e
			WHERE e.tenant_id = $1 AND e.workspace_id = $2
			  AND (e.name = $3 OR e.name ILIKE $3 OR e.name ILIKE '%.' || $3)
		`+relativeFilter(prodScopeFilter, "e", "$4")+`
			ORDER BY (e.kind != 'external') DESC, e.is_exported DESC
			LIMIT 1
		`, tenantID, workspaceID, c.Object, root).Scan(&objectID)

		if objErr != nil && !errors.Is(objErr, pgx.ErrNoRows) {
			continue
		}
		predUpper := strings.ToUpper(strings.TrimSpace(string(c.Predicate)))

		// B-09: Static structural predicates (CALLS, IMPORTS, USES, IS_A, ENFORCES, SCOPES) verify 100% statically against the AST!
		if c.Predicate == PredicateCalls || predUpper == "CALLS" || predUpper == "IMPORTS" || predUpper == "DEPENDS_ON" || predUpper == "USE" || predUpper == "USES" {
			if c.Modality == ModalityMustNot {
				if objErr != nil {
					// A forbidden target missing from the graph is not proof the
					// rule holds: it may be a library or built-in call the graph
					// does not record, or live in a language that was not
					// indexed (polarsource/polar: a TypeScript CLI rule was
					// "verified" against the Python graph).
					status = StatusUnverified
					reason = fmt.Sprintf("NOT_IN_CALL_GRAPH: '%s' is not in the indexed call graph (library and built-in calls, calls through interfaces or variables, and code in languages that were not indexed may not be recorded), so this rule could not be checked", c.Object)
					stats.Unverified++
					e.updateClaim(ctx, c.ID, &subjectID, status, reason)
					continue
				}
			} else if objErr != nil {
				status = StatusUnverified
				reason = fmt.Sprintf("STATIC_AST_UNRESOLVED: Target '%s' not found in workspace production AST", c.Object)
				stats.Unverified++
				e.updateClaim(ctx, c.ID, &subjectID, status, reason)
				continue
			}

			// Check direct edges AND struct-method / same-file edges (e.g. RefundHandler.ProcessRefund -> IdempotencyStore.Record)
			var exists bool
			err := e.pool.QueryRow(ctx, `
				SELECT EXISTS(
					SELECT 1
					FROM claims cl
					JOIN entities ef ON ef.id = cl.from_entity_id
					JOIN entities et ON et.id = cl.to_entity_id
					WHERE cl.workspace_id = $1
					  AND (
					      ef.id = $2
					      OR COALESCE(ef.receiver_type, '') ILIKE '%' || $4 || '%'
					      OR ($6 != '' AND COALESCE(ef.file_path, '') = $6)
					  )
					  AND (
					      et.id = $3
					      OR COALESCE(et.receiver_type, '') ILIKE '%' || $5 || '%'
					      OR et.name ILIKE '%' || $5 || '%'
					  )
				)
			`, workspaceID, subjectID, objectID, c.Subject, c.Object, subjectFile).Scan(&exists)
			if err != nil {
				continue
			}

			if c.Modality == ModalityMust || c.Modality == ModalityShould {
				if exists {
					status = StatusSupported
					reason = "VERIFIED_STATIC_AST: Required relationship verified in compiler AST (no runtime trace required)"
					stats.Supported++
				} else {
					status = StatusUnverified
					reason = fmt.Sprintf("STATIC_AST_DRIFT: Required static relationship %s -> %s not found in compiler AST", c.Subject, c.Object)
					stats.Unverified++
				}
			} else if c.Modality == ModalityMustNot {
				if exists {
					status = StatusContradicted
					reason = fmt.Sprintf("ARCHITECTURE CONTRADICTION: Forbidden relationship %s -> %s found in compiler AST", c.Subject, c.Object)
					stats.Contradicted++
					e.claimTouched = touched[subjectID] || touched[objectID]
					countNetNew()
				} else {
					status = StatusSupported
					reason = "VERIFIED_STATIC_AST: Forbidden relationship is absent from compiler AST"
					stats.Supported++
				}
			}
		} else if c.Predicate == PredicateIdempotent || predUpper == "IDEMPOTENT" {
			// Runtime behavioral predicate: check if runtime telemetry exists in claim_verifications
			var rtSupported bool
			err := e.pool.QueryRow(ctx, `
				SELECT EXISTS(
					SELECT 1 FROM claim_verifications
					WHERE workspace_id = $1 AND status = 'SUPPORTED'
					  AND (source_entity_id = $2 OR COALESCE(reason, '') ILIKE '%' || $3 || '%')
				)
			`, workspaceID, subjectID, c.Subject).Scan(&rtSupported)
			if err != nil {
				continue
			}
			if rtSupported {
				status = StatusSupported
				reason = "VERIFIED_BY_RUNTIME_EVIDENCE: Idempotency confirmed by runtime execution trace"
				stats.Supported++
			} else {
				status = StatusUnverified
				reason = "AWAITING_RUNTIME_EVIDENCE: Predicate IDEMPOTENT is a runtime behavioral invariant requiring execution trace"
				stats.Unverified++
			}
		} else {
			// Any other predicate ("own", "preserve", "remain", "versioned",
			// ...) describes behaviour the call graph cannot show. Finding a
			// symbol with the subject's name proves nothing about the rule,
			// so the rule stays unverified and says why.
			status = StatusUnverified
			reason = fmt.Sprintf("NOT_CHECKABLE: '%s' is not a relationship Garuda can check in the call graph; '%s' was found in %s, but the rule itself is not verified", strings.ToLower(predUpper), c.Subject, subjectPkg)
			stats.Unverified++
		}

		e.updateClaim(ctx, c.ID, &subjectID, status, reason)
	}

	e.pool = original
	if checked.err != nil {
		return stats, nil, fmt.Errorf("retrieve mandatory ADR evidence: %w", checked.err)
	}

	// Count total undocumented exported production symbols and return top 10 sample
	var totalUndocumented int
	_ = e.pool.QueryRow(ctx, `
		SELECT COUNT(*)::int
		FROM entities e
		LEFT JOIN document_claims dc 
		  ON (e.name = dc.subject OR e.name LIKE '%.' || dc.subject) 
		  AND dc.tenant_id = e.tenant_id
		  AND dc.workspace_id = $2
		WHERE e.tenant_id = $1 
		  AND e.workspace_id = $2
		  AND e.is_exported = true
		  AND e.kind IN ('function', 'method', 'struct')
		  AND dc.id IS NULL
	`+relativeFilter(prodScopeFilter, "e", "$3"), tenantID, workspaceID, root).Scan(&totalUndocumented)

	codeRows, err := e.pool.Query(ctx, `
		SELECT e.name, e.kind, e.file_path
		FROM entities e
		LEFT JOIN document_claims dc 
		  ON (e.name = dc.subject OR e.name LIKE '%.' || dc.subject) 
		  AND dc.tenant_id = e.tenant_id
		  AND dc.workspace_id = $2
		WHERE e.tenant_id = $1 
		  AND e.workspace_id = $2
		  AND e.is_exported = true
		  AND e.kind IN ('function', 'method', 'struct')
		  AND dc.id IS NULL
	`+relativeFilter(prodScopeFilter, "e", "$3")+`
		ORDER BY e.file_path, e.name ASC
		LIMIT 10
	`, tenantID, workspaceID, root)

	var undocumented []CodeDriftFinding
	if err == nil {
		defer codeRows.Close()
		for codeRows.Next() {
			var f CodeDriftFinding
			if err := codeRows.Scan(&f.SymbolName, &f.Kind, &f.Path); err == nil {
				undocumented = append(undocumented, f)
			}
		}
	}

	_ = e.pool.QueryRow(ctx, `SELECT COUNT(*)::int FROM entities e WHERE e.tenant_id = $1 AND e.workspace_id = $2 AND e.kind != 'external'`+relativeFilter(prodScopeFilter, "e", "$3"), tenantID, workspaceID, root).Scan(&stats.TotalEntities)
	_ = e.pool.QueryRow(ctx, `SELECT COUNT(*)::int FROM entities e WHERE e.tenant_id = $1 AND e.workspace_id = $2 AND e.is_exported = true AND e.kind != 'external'`+relativeFilter(prodScopeFilter, "e", "$3"), tenantID, workspaceID, root).Scan(&stats.ExportedEntities)
	_ = e.pool.QueryRow(ctx, `SELECT COUNT(*)::int FROM claims WHERE tenant_id = $1 AND workspace_id = $2`, tenantID, workspaceID).Scan(&stats.ASTRelationships)
	stats.UndocumentedCode = len(undocumented)
	stats.UndocumentedExportedEntities = totalUndocumented
	stats.UndocumentedDriftFindings = stats.Unverified + stats.Contradicted + len(undocumented)

	return stats, undocumented, nil
}

// WithDocumentVerificationRevision associates recorded outcomes with the
// graph that the caller independently proved applicable.
func (e *Evaluator) WithDocumentVerificationRevision(revision uuid.UUID) *Evaluator {
	e.verificationRevision = revision
	return e
}

// updateClaim records a verification result only when it differs from the stored
// one. Re-verifying with an identical result writes nothing, so it neither takes a
// row lock nor changes the evidence that concurrent evaluations fingerprint.
func (e *Evaluator) updateClaim(ctx context.Context, id uuid.UUID, entityID *uuid.UUID, status VerificationStatus, reason string) {
	_, _ = e.pool.Exec(ctx, `
		UPDATE document_claims
		SET status = $1, contradiction_reason = $2, matched_entity_id = $3, updated_at = NOW(),
		    verification_graph_revision = CASE WHEN document_version_id IS NOT NULL THEN NULLIF($5, '00000000-0000-0000-0000-000000000000'::uuid) END
		WHERE id = $4
		  AND (status IS DISTINCT FROM $1
		       OR contradiction_reason IS DISTINCT FROM $2
		       OR matched_entity_id IS DISTINCT FROM $3
		       OR verification_graph_revision IS DISTINCT FROM
		          CASE WHEN document_version_id IS NOT NULL THEN NULLIF($5, '00000000-0000-0000-0000-000000000000'::uuid) END)
	`, string(status), reason, entityID, id, e.verificationRevision)
}

// testPathFilter excludes test code: rules such as "never use panic in
// non-test code" are about production code.
const testPathFilter = `
	AND COALESCE(ef.file_path, '') NOT ILIKE '%_test.go'
	AND COALESCE(ef.file_path, '') NOT ILIKE '%/tests/%'
	AND COALESCE(ef.file_path, '') NOT ILIKE '%/test/%'
	AND COALESCE(ef.file_path, '') NOT ILIKE '%/test\_%'
	AND COALESCE(ef.file_path, '') NOT ILIKE '%.test.%'
	AND COALESCE(ef.file_path, '') NOT ILIKE '%.spec.%'
	AND COALESCE(ef.file_path, '') !~* '/(fixtures?|__fixtures__)/'
	AND COALESCE(ef.file_path, '') NOT ILIKE '%/testdata/%'
	AND COALESCE(ef.file_path, '') !~* '/(testutils?|testhelpers?|testing|testsupport|test-utils?|__mocks__|mocks?|integration-tests?|e2e|examples?)/'
`

// ruleScopeDir is the directory a rule applies to: an instruction file in a
// subdirectory (polar's clients/AGENTS.md) governs the code under it, not the
// whole repository. Its "Never call watch()" is about react-hook-form, and
// matched a Redis pipeline.watch() in the Python server. Files in docs, ADR
// and agent-config folders (.agents/skills/..., docs/adr/...) describe the
// whole repository.
func ruleScopeDir(docPath string) string {
	p := strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(docPath)), "./")
	if p == "" || filepath.IsAbs(p) || strings.Contains(p, "..") {
		return ""
	}
	dir := path.Dir(p)
	if dir == "." || dir == "/" {
		return ""
	}
	segs := strings.Split(dir, "/")
	for i, seg := range segs {
		low := strings.ToLower(seg)
		if strings.HasPrefix(seg, ".") {
			if i == 0 {
				return ""
			}
			return strings.Join(segs[:i], "/")
		}
		switch low {
		case "docs", "doc", "documentation", "adr", "adrs", "decisions", "architecture", "rfcs", "rfc", "design":
			if i == 0 {
				return ""
			}
			return strings.Join(segs[:i], "/")
		}
	}
	return dir
}

// anyCodeTargetSQL matches the entity a "no code may call X" rule names
// ($3 the name, $4 the qualifier before the last dot, or ”). An
// unqualified X also matches calls made on X (`post_save.connect(...)` is a
// use of Django's post_save signal, which saleor's AGENTS.md forbids): the
// library-call stub for X.connect has package X.
const anyCodeTargetSQL = `(
		(et.name = $3
		 AND ($4 = '' OR et.package = $4 OR et.package ILIKE '%/' || $4
		      OR COALESCE(et.package_path, '') ILIKE '%' || $4
		      OR COALESCE(et.receiver_type, '') ILIKE '%' || $4))
		OR ($4 = '' AND et.kind = 'external' AND et.package = $3))`

// evaluateAnyCodeRule checks a rule that applies to all production code, such
// as "Do not call `slog.Default()`" (subject "*", MUST_NOT CALLS slog.Default).
//
// The object may be qualified ("slog.Default", "session.commit"); the part
// before the last dot is matched against the target's package path suffix or
// receiver type, so "slog.Default" matches log/slog.Default and
// "session.commit" matches AsyncSession.commit.
//
// A target that is not in the call graph at all is UNVERIFIED, not SUPPORTED:
// built-ins such as panic, and calls through interfaces or variables, may not
// be recorded, so absence proves nothing.
func (e *Evaluator) evaluateAnyCodeRule(ctx context.Context, tenantID, workspaceID uuid.UUID, c ClaimIR) (VerificationStatus, string, *uuid.UUID) {
	predUpper := strings.ToUpper(strings.TrimSpace(string(c.Predicate)))
	if c.Modality != ModalityMustNot || (predUpper != "CALLS" && predUpper != "IMPORTS") {
		return StatusUnverified, "UNSUPPORTED_RULE_SHAPE: only 'no code may call/import X' rules are checked for all code", nil
	}
	name, qualifier := c.Object, ""
	if dot := strings.LastIndex(c.Object, "."); dot > 0 {
		qualifier, name = c.Object[:dot], c.Object[dot+1:]
	}

	var targets int
	_ = e.pool.QueryRow(ctx, `
		SELECT COUNT(*)::int FROM entities et
		WHERE et.tenant_id = $1 AND et.workspace_id = $2
		  AND `+anyCodeTargetSQL+`
	`, tenantID, workspaceID, name, qualifier).Scan(&targets)
	if targets == 0 {
		// A qualified library function (context.TODO) with no stub, while
		// other functions of the same package are recorded, has no direct
		// calls: the indexer records every resolved call into that package.
		// That is still not proof the rule holds: with no entity for the
		// target, a reference to it as a value (f := context.TODO) cannot
		// be recorded either. Report it as unverified, with what was seen.
		if qualifier != "" {
			var siblings int
			_ = e.pool.QueryRow(ctx, `
				SELECT COUNT(*)::int FROM entities et
				WHERE et.tenant_id = $1 AND et.workspace_id = $2
				  AND et.kind = 'external' AND et.package = $3
			`, tenantID, workspaceID, qualifier).Scan(&siblings)
			if siblings > 0 {
				return StatusUnverified, fmt.Sprintf("NO_DIRECT_CALLS_SEEN: no production code calls '%s' directly (calls into package '%s' are recorded), but uses of it as a function value cannot be seen, so the rule is not counted as holding", c.Object, qualifier), nil
			}
		}
		return StatusUnverified, fmt.Sprintf("NOT_IN_CALL_GRAPH: '%s' is not in the indexed call graph (built-ins and calls through interfaces or variables may not be recorded), so this rule could not be checked", c.Object), nil
	}

	// Each production function is counted once, however many calls or
	// references to the target it makes.
	usersFrom := `
		FROM claims cl
		JOIN entities ef ON ef.id = cl.from_entity_id
		JOIN entities et ON et.id = cl.to_entity_id
		WHERE cl.workspace_id = $2 AND ef.tenant_id = $1
		  AND cl.claim_type IN ('CALLS', 'IMPORTS', 'REFERENCES')
		  AND ef.kind != 'external'
		  AND NOT COALESCE(ef.is_generated, false)
		  AND ` + anyCodeTargetSQL + relativeFilter(testPathFilter, "ef", "$6") + `
		  AND ($5 = '' OR ef.file_path ~ $5)`
	// A rule written for test code (a testing guide, a README under
	// tests/) cannot be checked by a check that reads production code
	// only; counting it against production code reported net.Listen in a
	// server as a breach of formance's "don't use a test bubble for
	// network I/O".
	if isTestCodeDoc(c.DocumentPath) {
		return StatusUnverified, fmt.Sprintf("TEST_CODE_RULE: %s is about test code, and Garuda checks this rule against production code only", c.DocumentPath), nil
	}
	root := e.workspaceRoot(ctx, tenantID, workspaceID)
	scope := ruleScopeDir(c.DocumentPath)
	scopeRe := ""
	if scope != "" {
		scopeRe = scopePattern(root, scope)
		var inScope int
		_ = e.pool.QueryRow(ctx, `
			SELECT COUNT(*)::int FROM entities ef
			WHERE ef.tenant_id = $1 AND ef.workspace_id = $2 AND ef.kind != 'external'
			  AND ef.file_path ~ $3
		`, tenantID, workspaceID, scopeRe).Scan(&inScope)
		if inScope == 0 {
			return StatusUnverified, fmt.Sprintf("OUT_OF_SCOPE: the rule comes from %s and applies to %s/, which has no indexed code", c.DocumentPath, scope), nil
		}
	}
	approvedHelpers := extractApprovedHelpers(c.RawStatement)
	if len(approvedHelpers) > 0 {
		usersFrom += `
		  AND LOWER(ef.name) <> ALL($7::text[])
		  AND NOT EXISTS (
		        SELECT 1 FROM unnest($7::text[]) AS h
		        WHERE LOWER(COALESCE(ef.file_path, '')) LIKE '%/' || h || '.%'
		           OR LOWER(COALESCE(ef.file_path, '')) LIKE '%/' || h || '/%'
		      )`
	}
	var count int
	var countErr error
	if len(approvedHelpers) > 0 {
		countErr = e.pool.QueryRow(ctx, `SELECT COUNT(DISTINCT ef.id)::int `+usersFrom, tenantID, workspaceID, name, qualifier, scopeRe, root, approvedHelpers).Scan(&count)
	} else {
		countErr = e.pool.QueryRow(ctx, `SELECT COUNT(DISTINCT ef.id)::int `+usersFrom, tenantID, workspaceID, name, qualifier, scopeRe, root).Scan(&count)
	}
	if countErr != nil {
		return StatusUnverified, "QUERY_FAILED: " + countErr.Error(), nil
	}
	if count == 0 {
		if scope != "" {
			return StatusSupported, fmt.Sprintf("VERIFIED_STATIC_AST: no production code under %s/ calls '%s'", scope, c.Object), nil
		}
		return StatusSupported, fmt.Sprintf("VERIFIED_STATIC_AST: no production code calls '%s'", c.Object), nil
	}

	if e.diff != nil && len(e.diff.ChangedLines) > 0 {
		// Net-new only when an offending call sits on a line this diff writes.
		// A call site recorded without a line falls back to "its function is
		// touched".
		var siteRows pgx.Rows
		var sErr error
		if len(approvedHelpers) > 0 {
			siteRows, sErr = e.pool.Query(ctx, `SELECT DISTINCT ef.id, COALESCE(NULLIF(cl.file_path, ''), ef.file_path, ''), COALESCE(cl.line_start, 0) `+usersFrom,
				tenantID, workspaceID, name, qualifier, scopeRe, root, approvedHelpers)
		} else {
			siteRows, sErr = e.pool.Query(ctx, `SELECT DISTINCT ef.id, COALESCE(NULLIF(cl.file_path, ''), ef.file_path, ''), COALESCE(cl.line_start, 0) `+usersFrom,
				tenantID, workspaceID, name, qualifier, scopeRe, root)
		}
		if sErr == nil {
			touched := e.touchedSet()
			for siteRows.Next() {
				var id uuid.UUID
				var file string
				var line int
				if siteRows.Scan(&id, &file, &line) != nil {
					continue
				}
				if e.diff.lineChanged(file, line) || (line <= 0 && touched[id]) {
					e.claimTouched = true
					break
				}
			}
			siteRows.Close()
		}
	} else if e.diff != nil && len(e.diff.TouchedEntityIDs) > 0 {
		// Does the diff touch one of the offending functions?
		var touchedCount int
		if len(approvedHelpers) > 0 {
			_ = e.pool.QueryRow(ctx, `SELECT COUNT(DISTINCT ef.id)::int `+usersFrom+` AND ef.id = ANY($8::uuid[])`,
				tenantID, workspaceID, name, qualifier, scopeRe, root, approvedHelpers, e.diff.TouchedEntityIDs).Scan(&touchedCount)
		} else {
			_ = e.pool.QueryRow(ctx, `SELECT COUNT(DISTINCT ef.id)::int `+usersFrom+` AND ef.id = ANY($7::uuid[])`,
				tenantID, workspaceID, name, qualifier, scopeRe, root, e.diff.TouchedEntityIDs).Scan(&touchedCount)
		}
		e.claimTouched = touchedCount > 0
	}

	querySQL := `
		SELECT DISTINCT ON (ef.file_path, ef.line_start, ef.id) ef.id, ef.name,
		       COALESCE(NULLIF(cl.file_path, ''), ef.file_path, ''),
		       COALESCE(NULLIF(cl.line_start, 0), ef.line_start, 0)
		` + usersFrom + `
		ORDER BY ef.file_path, ef.line_start, ef.id, cl.line_start
		LIMIT 3
	`
	var rows pgx.Rows
	var err error
	if len(approvedHelpers) > 0 {
		rows, err = e.pool.Query(ctx, querySQL, tenantID, workspaceID, name, qualifier, scopeRe, root, approvedHelpers)
	} else {
		rows, err = e.pool.Query(ctx, querySQL, tenantID, workspaceID, name, qualifier, scopeRe, root)
	}
	if err != nil {
		return StatusUnverified, "QUERY_FAILED: " + err.Error(), nil
	}
	defer rows.Close()

	var first *uuid.UUID
	var examples []string
	for rows.Next() {
		var id uuid.UUID
		var fn, file string
		var line int
		if rows.Scan(&id, &fn, &file, &line) != nil {
			continue
		}
		if first == nil {
			idCopy := id
			first = &idCopy
		}
		examples = append(examples, fmt.Sprintf("%s (%s:%d)", fn, repoRelativePath(file), line))
	}
	return StatusContradicted, fmt.Sprintf("ARCHITECTURE CONTRADICTION: %d production function(s) call '%s', for example %s",
		count, c.Object, strings.Join(examples, "; ")), first
}

// repoRelativePath trims the indexer's clone location (".../.garuda/repos/<owner>-<repo>/")
// so findings name the file as it appears in the repository.
func repoRelativePath(p string) string {
	const marker = ".garuda/repos/"
	if i := strings.Index(p, marker); i >= 0 {
		rest := p[i+len(marker):]
		if j := strings.Index(rest, "/"); j >= 0 {
			return rest[j+1:]
		}
	}
	return p
}

// isTestCodeDoc reports whether a rule document is about test code: it
// lives under a test directory, or it is a testing guide (testing.md,
// test-guidelines.md).
func isTestCodeDoc(docPath string) bool {
	p := strings.ToLower(filepath.ToSlash(strings.TrimSpace(docPath)))
	if p == "" {
		return false
	}
	segs := strings.Split(p, "/")
	for _, seg := range segs[:len(segs)-1] {
		switch seg {
		case "test", "tests", "testing", "__tests__", "e2e", "integration-tests", "testdata":
			return true
		}
	}
	base := strings.TrimSuffix(segs[len(segs)-1], path.Ext(segs[len(segs)-1]))
	return base == "testing" || base == "tests" || base == "test" ||
		strings.HasPrefix(base, "testing-") || strings.HasPrefix(base, "testing_") ||
		strings.HasPrefix(base, "test-") || strings.HasPrefix(base, "test_")
}

// SameDocumentSQL is a condition true when two stored document paths name
// the same file: equal, or an absolute path ending in the other, relative
// one ("/home/me/repo/server/AGENTS.md" and "server/AGENTS.md"). Two
// relative paths match only when equal: "AGENTS.md" and
// "api/spec/AGENTS.md" are different files of one repository.
func SameDocumentSQL(a, b string) string {
	return "(" + a + " = " + b +
		" OR (left(" + a + ", 1) = '/' AND left(" + b + ", 1) <> '/' AND right(" + a + ", length(" + b + ") + 1) = ('/' || " + b + "))" +
		" OR (left(" + b + ", 1) = '/' AND left(" + a + ", 1) <> '/' AND right(" + b + ", length(" + a + ") + 1) = ('/' || " + a + ")))"
}

var (
	positiveCueRe = regexp.MustCompile(`(?i)(?:^|;|—|–|,|\.)\s*(?:always\s+)?(?:use|prefer|call|go\s+through|route\s+through)\b|\b(?:prefer|instead\s+use|use\s+the\s+helper)\b`)
	// describesHelperRe matches a sentence that names the approved way by
	// description rather than command: "A boxed block of output is a
	// `section(title, body)`", "A heading without a box is `heading(title)`".
	describesHelperRe = regexp.MustCompile("(?i)\\b(?:is|are)\\s+(?:a|an|the)?\\s*`")
	// prohibitionRe marks the sentence that states the ban itself; its
	// identifiers are the forbidden targets, never helpers.
	prohibitionRe = regexp.MustCompile(`(?i)\b(?:never|do\s+not|don't|must\s+not|avoid|no\s+longer)\b`)
	// backtickIDRe takes an identifier, a dotted name or a module path, with
	// optional call arguments: `renderBox()`, `section(title, body)`,
	// `@/utils/sections`.
	backtickIDRe  = regexp.MustCompile("`([@A-Za-z0-9_./-]+)(?:\\([^`]*\\))?`")
	sentenceEndRe = regexp.MustCompile(`[.;]\s+|\n+`)
)

// extractApprovedHelpers parses wrapper/helper identifiers a prohibition
// rule recommends (e.g. "Never call `ui.box`; use `renderBox()` instead", or
// "A boxed block is a `section(title, body)` from `@/utils/sections`. Don't
// call `ui.box` directly.") so calls inside the approved helper itself are
// not flagged as contradictions. Only sentences that recommend (a command
// such as "use", or "is a `x`") are read; the sentence stating the ban is
// skipped, so the forbidden targets are never taken as helpers. A module path
// is kept whole ("utils/sections") and exempts that module's files.
func extractApprovedHelpers(statement string) []string {
	seen := make(map[string]bool)
	var out []string
	add := func(h string) {
		h = strings.ToLower(strings.TrimSpace(h))
		if len(h) < 3 || h == "py" || h == "ts" || h == "go" || h == "js" || h == "src" || h == "pkg" || seen[h] {
			return
		}
		seen[h] = true
		out = append(out, h)
	}
	for _, sentence := range sentenceEndRe.Split(statement, -1) {
		if prohibitionRe.MatchString(sentence) {
			continue
		}
		if !positiveCueRe.MatchString(sentence) && !describesHelperRe.MatchString(sentence) {
			continue
		}
		for _, m := range backtickIDRe.FindAllStringSubmatch(sentence, -1) {
			tok := strings.TrimSpace(m[1])
			if tok == "" {
				continue
			}
			if strings.Contains(tok, "/") {
				// A module path: keep it whole so only that module is exempt.
				tok = strings.TrimPrefix(strings.TrimPrefix(tok, "@/"), "./")
				tok = strings.TrimSuffix(tok, "/")
				if ext := filepath.Ext(tok); ext != "" && len(ext) <= 4 {
					tok = strings.TrimSuffix(tok, ext)
				}
				add(tok)
				continue
			}
			for _, part := range strings.Split(tok, ".") {
				add(part)
			}
		}
	}
	return out
}
