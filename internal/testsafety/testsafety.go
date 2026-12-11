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
//
// 2026-12-12 correction: an earlier version of this function trusted ANY database
// name outright whenever CI=true and GITHUB_ACTIONS=true were both set, to unblock
// GitHub Actions workflows using their own job-scoped names. That was too broad — it
// let the mere presence of ambient CI environment variables authorize an arbitrary
// connection, independent of which database was actually being targeted, which is
// exactly the kind of environment-based trust this package exists to replace with an
// explicit check. Protected names are now rejected unconditionally, with no
// environment-based exception of any kind, and CI databases are recognized by an
// explicit, unforgeable identity (their name must embed the actual running job's own
// GITHUB_RUN_ID) rather than by the ambient environment alone.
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

// ciDisposablePattern matches only names a GitHub Actions workflow in this repo
// generates for its own job-scoped databases (see .github/workflows/ci-hygiene.yml
// and garuda-ci.yml): garuda_ci_<run id>_<label>. The run id is captured and
// cross-checked in RequireDisposableDatabase against this process's own
// GITHUB_RUN_ID — a name matching this shape is not, by itself, sufficient evidence;
// it must also name the exact job that is currently running.
var ciDisposablePattern = regexp.MustCompile(`^garuda_ci_([0-9]+)_[a-zA-Z0-9_]+$`)

// protectedNames must never be treated as disposable, under any condition, in any
// environment, including inside a CI job. There is no exception to this list: unlike
// the pattern checks below, nothing — no environment variable, no ambient CI
// marker — can cause a name on this list to be accepted.
var protectedNames = map[string]bool{
	"garuda":             true,
	"garuda_test":        true,
	"garuda_test_legacy": true,
	"teams":              true,
	"postgres":           true,
	"template0":          true,
	"template1":          true,
}

// RequireDisposableDatabase returns a non-nil error unless dbURL's database name is
// provably disposable. The same checks run the same way regardless of environment —
// there is no "skip validation under CI" branch. A name is accepted only if:
//  1. it is not on the protectedNames list (checked first, unconditionally), and
//  2. it matches either the general disposable-name pattern used by
//     scripts/lib/db_safety.sh, or the CI-specific pattern below, in which case the
//     run id embedded in the name must equal this process's actual GITHUB_RUN_ID AND
//     GITHUB_ACTIONS must be "true" — both signals are required, not just a
//     plausible-looking name, and not just ambient environment variables alone.
//
// Call this before any integration test connects to dbURL, so a bare `go test` run
// against an arbitrary (possibly real, possibly persistent) DATABASE_URL fails fast
// and loud instead of silently reading from or writing to it.
func RequireDisposableDatabase(dbURL string) error {
	u, err := url.Parse(dbURL)
	if err != nil {
		return fmt.Errorf("could not parse database URL to verify it is disposable: %w", err)
	}
	name := strings.TrimPrefix(u.Path, "/")

	if protectedNames[name] {
		return fmt.Errorf("refusing to run against database %q: explicitly protected persistent database name — never allowed, in CI or anywhere else", name)
	}

	if disposablePattern.MatchString(name) {
		return nil
	}

	if m := ciDisposablePattern.FindStringSubmatch(name); m != nil {
		embeddedRunID := m[1]
		actualRunID := os.Getenv("GITHUB_RUN_ID")
		if actualRunID != "" && actualRunID == embeddedRunID && strings.EqualFold(os.Getenv("GITHUB_ACTIONS"), "true") {
			return nil
		}
		return fmt.Errorf("refusing to run against database %q: its name claims CI job run %q, but this process's actual GITHUB_RUN_ID is %q (or GITHUB_ACTIONS is not \"true\") — a plausible-looking name is not ownership evidence by itself", name, embeddedRunID, actualRunID)
	}

	return fmt.Errorf("refusing to run against database %q: does not match the disposable test-database naming convention (%s) or the CI job-scoped convention (%s) — run tests via scripts/run_tests_isolated.sh or `make test`, not a bare `go test` against an arbitrary DATABASE_URL", name, disposablePattern.String(), ciDisposablePattern.String())
}
