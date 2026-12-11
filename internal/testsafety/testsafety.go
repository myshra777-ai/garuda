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
	"os"
	"regexp"
	"strings"
)

// disposablePattern mirrors scripts/lib/db_safety.sh's
// GARUDA_DB_SAFETY_DISPOSABLE_PATTERN exactly. Keep the two in sync — this is the Go
// side of the same naming contract, not an independent decision about what's safe.
var disposablePattern = regexp.MustCompile(`^garuda_(validation|candidate|migcheck|restore_verify|inttest)_[0-9]{8}T[0-9]{6}Z_[0-9]+$`)

// RequireDisposableDatabase returns a non-nil error unless dbURL's database name
// matches the disposable naming convention scripts/lib/db_safety.sh enforces for
// shell tooling, OR the process is running inside GitHub Actions (see runningInCI).
// Call this before any integration test connects to dbURL, so a bare `go test` run
// against an arbitrary (possibly real, possibly persistent) DATABASE_URL fails fast
// and loud instead of silently reading from or writing to it.
func RequireDisposableDatabase(dbURL string) error {
	if runningInCI() {
		return nil
	}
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

// runningInCI reports whether this process is executing inside a GitHub Actions job.
//
// Found 2026-12-12: .github/workflows/ci-hygiene.yml and garuda-ci.yml each run their
// own `go test` directly (not through scripts/run_tests_isolated.sh) against a
// Postgres *service container* that GitHub Actions provisions fresh for that one job
// and destroys when it ends — there is no real, persistent database for this check to
// protect there. Those workflows also legitimately use names
// (`garuda_ci_<package>`, and even the literal `garuda_test` as the service
// container's own bootstrap database) that this guard would otherwise refuse; no
// naming convention can distinguish "a real deployment's garuda_test" from "today's
// disposable CI service container that happens to default to the same name" — the
// name is identical in both cases, so the environment has to be the signal instead.
// Both GITHUB_ACTIONS and CI are checked together (not either alone) because
// GITHUB_ACTIONS=true is set only by GitHub's own runner infrastructure and is not
// something a developer's shell would ever set by accident.
func runningInCI() bool {
	return strings.EqualFold(os.Getenv("GITHUB_ACTIONS"), "true") && strings.EqualFold(os.Getenv("CI"), "true")
}
