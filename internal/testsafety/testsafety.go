// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

// Package testsafety guards integration tests against silently targeting a real,
// persistent database when a developer (or CI) runs `go test` directly instead of
// going through scripts/run_tests_isolated.sh or `make test`. Several integration
// tests across this repo read DATABASE_URL / GARUDA_TEST_DATABASE_URL directly and
// connect to whatever that is, with no isolation of their own — in at least one real
// deployment that env var defaults to a real persistent database (confirmed
// 2026-12-11/12, see docs/benchmarks/V2_VALIDATION_LEDGER.md). RequireDisposableDatabase
// is the one check every such test should call before connecting.
package testsafety

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// disposablePattern mirrors scripts/lib/db_safety.sh's
// GARUDA_DB_SAFETY_DISPOSABLE_PATTERN exactly. Keep the two in sync — this is the Go
// side of the same naming contract, not an independent decision about what's safe.
var disposablePattern = regexp.MustCompile(`^garuda_(validation|candidate|migcheck|restore_verify|inttest)_[0-9]{8}T[0-9]{6}Z_[0-9]+$`)

// RequireDisposableDatabase returns a non-nil error unless dbURL's database name
// matches the disposable naming convention scripts/lib/db_safety.sh enforces for
// shell tooling. Call this before any integration test connects to dbURL, so a bare
// `go test` run against an arbitrary (possibly real, possibly persistent) DATABASE_URL
// fails fast and loud instead of silently reading from or writing to it.
func RequireDisposableDatabase(dbURL string) error {
	u, err := url.Parse(dbURL)
	if err != nil {
		return fmt.Errorf("could not parse database URL to verify it is disposable: %w", err)
	}
	name := strings.TrimPrefix(u.Path, "/")
	if !disposablePattern.MatchString(name) {
		return fmt.Errorf("refusing to run against database %q: does not match the disposable test-database naming convention (%s) — run tests via scripts/run_tests_isolated.sh or `make test`, not a bare `go test` against an arbitrary DATABASE_URL", name, disposablePattern.String())
	}
	return nil
}
