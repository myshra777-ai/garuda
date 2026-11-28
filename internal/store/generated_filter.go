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
	return ` AND NOT EXISTS (SELECT 1 FROM entities gen WHERE gen.id = ` + claimAlias +
		`.from_entity_id AND gen.workspace_id = ` + claimAlias + `.workspace_id AND (` +
		generatedSQL("gen") + ` OR ` + testSQL("gen") + `))`
}

func testSQL(alias string) string {
	return `(COALESCE(` + alias + `.file_path, '') ~* '(^|/)(tests?|testdata|__tests__|fixtures?)/'` +
		` OR COALESCE(` + alias + `.file_path, '') ~* '(_test\.go|_test\.py|\.(test|spec)\.[cm]?[jt]sx?)$'` +
		` OR COALESCE(` + alias + `.file_path, '') ~* '(^|/)(test_[^/]*\.py|conftest\.py)$'` +
		` OR COALESCE(` + alias + `.package, '') ~* '^tests?(\.|$)')`
}

func generatedSQL(alias string) string {
	return `(COALESCE(` + alias + `.is_generated, false)` +
		` OR COALESCE(` + alias + `.file_path, '') ~* '(\.pb\.go|\.pb\.gw\.go|_gen\.go|\.gen\.go|_pb2(_grpc)?\.pyi?|\.pb\.ts|_pb\.ts|\.pb\.js|_pb\.js|\.generated\.tsx?)$'` +
		` OR COALESCE(` + alias + `.file_path, '') ~* '(^|/)(zz_generated[^/]*|__generated__/.*)$')`
}
