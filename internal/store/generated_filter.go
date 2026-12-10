// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package store

// NotGeneratedSQL returns a SQL condition that excludes entities declared in
// generated code, for the entities table aliased as alias. It checks the
// is_generated flag set at analysis time and, for rows indexed before that
// flag existed, the same generator file names as analyzer.IsGeneratedPath.
//
// Use it in hub and criticality rankings: generated protobuf or client code
// otherwise dominates them (one scanned ledger had 13,008 entities in a single
// generated package). Explicit lookups by name should not use it.
func NotGeneratedSQL(alias string) string {
	return ` AND NOT ` + generatedSQL(alias)
}

// ProductionCodeSQL returns a SQL condition that keeps only production
// entities for the entities table aliased as alias: neither generated code
// nor tests. Use it in hub and criticality rankings, where a test helper
// called from hundreds of tests (setup_pipeline, assert_load_info) or a
// generated marshaler otherwise ranks as the most important code.
func ProductionCodeSQL(alias string) string {
	return ` AND NOT ` + generatedSQL(alias) + ` AND NOT ` + testSQL(alias)
}

// NonTestCodeSQL returns a SQL condition that drops test, fixture, mock and
// example code for the entities table aliased as alias. The rule evaluator
// in internal/knowledge keeps a copy for alias "e" (it cannot import this
// package); a test there checks the two stay equal.
func NonTestCodeSQL(alias string) string {
	return ` AND NOT ` + testSQL(alias)
}

// TestCodeSQL returns the condition NonTestCodeSQL negates: true for an
// entity declared in test, fixture, mock or example code.
func TestCodeSQL(alias string) string {
	return testSQL(alias)
}

// FromProductionCodeSQL returns a SQL condition that keeps only claims whose
// source entity is production code (not generated, not a test), for the
// claims table aliased as claimAlias. Use it when counting a symbol's
// callers for a ranking: a hand-written interface that thousands of
// generated types implement, or a helper every test calls, otherwise ranks
// as the most depended-on code in the repository.
func FromProductionCodeSQL(claimAlias string) string {
	// gen.workspace_id ties the lookup to the claim's workspace, so the
	// planner never evaluates the path patterns over every workspace's
	// entities (a hash anti-join over the whole table took more than 15s on
	// a database holding a dozen scanned repositories).
	// A DEFINES edge runs from a type to its own method: the owner, not a
	// user, so it never counts as a caller.
	return ` AND ` + claimAlias + `.claim_type <> 'DEFINES'` +
		` AND NOT EXISTS (SELECT 1 FROM entities gen WHERE gen.id = ` + claimAlias +
		`.from_entity_id AND gen.workspace_id = ` + claimAlias + `.workspace_id AND (` +
		generatedSQL("gen") + ` OR ` + testSQL("gen") + ` OR gen.kind IN ('external', 'package', 'file', 'module')))`
}

// ProductionCallersCTE returns two WITH-clause entries, to be placed after
// WITH, for a query whose $1 is a workspace id:
//
//	prod_entities(id)                    production entities of the workspace
//	prod_callers(to_entity_id, callers, edges)
//	                                     per target: distinct production callers
//	                                     and the number of edges from them
//
// Ranking queries join prod_callers instead of filtering each claim with a
// correlated lookup. The patterns are evaluated once per entity of the
// workspace and both steps are materialized, so the plan stays linear in the
// workspace size (the correlated form took minutes on polarsource/polar).
func ProductionCallersCTE() string {
	return `prod_entities AS MATERIALIZED (
			SELECT pe.id FROM entities pe
			 WHERE pe.workspace_id = $1
			   AND pe.kind NOT IN ('external', 'package', 'file', 'module')` + ProductionCodeSQL("pe") + `
		),
		prod_callers AS MATERIALIZED (
			SELECT c.to_entity_id,
			       COUNT(DISTINCT c.from_entity_id)::int AS callers,
			       COUNT(*)::int AS edges
			  FROM claims c
			  JOIN prod_entities p ON p.id = c.from_entity_id
			 WHERE c.workspace_id = $1
			   AND c.claim_type <> 'DEFINES'
			 GROUP BY c.to_entity_id
		)`
}

// DeclarationFileSQL identifies ambient TypeScript declaration files (*.d.ts, *.d.mts, *.d.cts).
func DeclarationFileSQL(alias string) string {
	return "(replace(COALESCE(" + alias + `.file_path, ''), '\', '/') ~* '\.d\.(ts|mts|cts)$')`
}

// AnchoredProductionSQL filters entities to repository-relative production code by
// stripping workspaces.root_path before matching fixture/test segments, and also
// excludes generated code and TypeScript declaration files (GA54-DEF-002).
func AnchoredProductionSQL(alias, wsCol string) string {
	fileCol := alias + ".file_path"
	pkgCol := alias + ".package"
	file := "replace(COALESCE(" + fileCol + ", ''), '\\', '/')"
	rootSubq := "(SELECT NULLIF(NULLIF(BTRIM(rtrim(replace(COALESCE(w.root_path, ''), '\\', '/'), '/')), ''), '.') FROM workspaces w WHERE w.id = " + wsCol + " LIMIT 1)"
	rel := "('/' || ltrim(CASE WHEN " + rootSubq + " IS NOT NULL AND starts_with(" + file + ", " + rootSubq + " || '/') THEN substr(" + file + ", length(" + rootSubq + ") + 2) ELSE " + file + " END, '/'))"
	return ` AND NOT ` + generatedSQL(alias) +
		` AND NOT ` + DeclarationFileSQL(alias) +
		` AND NOT (` + rel + ` ~* '/(tests?|testdata|testutils?|testhelpers?|testing|test-utils?|__tests__|__fixtures__|__mocks__|mocks?|fixtures?|active_contradictions|garuda-bench|docs_src|integration-tests?|e2e|examples?)/'` +
		` OR ` + rel + ` ~* '(_test\.go|_test\.py|\.(test|spec)\.([cm]?[jt]sx?|py)|[^/]*\.(fixture|fixtures)\.[^/]+)$'` +
		` OR ` + rel + ` ~* '/(test_[^/]*\.py|conftest\.py)$'` +
		` OR COALESCE(` + pkgCol + `, '') ~* '^tests?(\.|$)'` +
		` OR COALESCE(` + pkgCol + `, '') ILIKE '%conftest%')`
}

func testSQL(alias string) string {
	return `(COALESCE(` + alias + `.file_path, '') ~* '(^|/)(tests?|testdata|testutils?|testhelpers?|testing|test-utils?|__tests__|__fixtures__|__mocks__|mocks?|fixtures?|integration-tests?|e2e|examples?)/'` +
		` OR COALESCE(` + alias + `.file_path, '') ~* '(_test\.go|_test\.py|\.(test|spec)\.([cm]?[jt]sx?|py))$'` +
		` OR COALESCE(` + alias + `.file_path, '') ~* '(^|/)(test_[^/]*\.py|conftest\.py)$'` +
		` OR COALESCE(` + alias + `.package, '') ~* '^tests?(\.|$)')`
}

func generatedSQL(alias string) string {
	return `(COALESCE(` + alias + `.is_generated, false)` +
		` OR COALESCE(` + alias + `.file_path, '') ~* '(\.pb\.go|\.pb\.gw\.go|_gen\.go|\.gen\.go|_pb2(_grpc)?\.pyi?|\.pb\.ts|_pb\.ts|\.pb\.js|_pb\.js|\.generated\.tsx?)$'` +
		` OR COALESCE(` + alias + `.file_path, '') ~* '(^|/)(zz_generated[^/]*|__generated__/.*)$'` +
		// ANTLR output (TSQLParser.ts, TSQLLexer.ts, ...) under a grammar folder.
		` OR COALESCE(` + alias + `.file_path, '') ~* '(^|/)grammar/[^/]*(Parser|Lexer|Listener|Visitor)\.[cm]?[jt]s$')`
}
