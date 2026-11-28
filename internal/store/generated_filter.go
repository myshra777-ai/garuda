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

// FromHandWrittenCodeSQL returns a SQL condition that keeps only claims
// whose source entity is hand-written, for the claims table aliased as
// claimAlias. Use it when counting a symbol's callers for a ranking: a
// hand-written interface that thousands of generated types implement (for
// example a protobuf marshaler interface) otherwise ranks as the most
// depended-on code in the repository.
func FromHandWrittenCodeSQL(claimAlias string) string {
	return ` AND NOT EXISTS (SELECT 1 FROM entities gen WHERE gen.id = ` + claimAlias +
		`.from_entity_id AND ` + generatedSQL("gen") + `)`
}

func generatedSQL(alias string) string {
	return `(COALESCE(` + alias + `.is_generated, false)` +
		` OR COALESCE(` + alias + `.file_path, '') ~* '(\.pb\.go|\.pb\.gw\.go|_gen\.go|\.gen\.go|_pb2(_grpc)?\.pyi?|\.pb\.ts|_pb\.ts|\.pb\.js|_pb\.js|\.generated\.tsx?)$'` +
		` OR COALESCE(` + alias + `.file_path, '') ~* '(^|/)(zz_generated[^/]*|__generated__/.*)$')`
}
