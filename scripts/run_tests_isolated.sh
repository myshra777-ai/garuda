#!/usr/bin/env bash
# Runs the Go test suite against a disposable, uniquely-named database instead of
# whatever DATABASE_URL happens to already be exported in the caller's shell.
#
# Audit finding (2026-12-11, see docs/benchmarks/V2_VALIDATION_LEDGER.md): several
# internal/store integration tests (wave3_store_test.go, workspace_dashboard_test.go)
# read DATABASE_URL directly and, if it is set, connect and write to whatever database
# that is — with no scratch-database isolation of their own. In an environment where
# DATABASE_URL defaults to a real persistent database (as it does via ~/.bashrc in at
# least one deployment), running `go test` directly leaves real writes (new rows,
# cleaned up best-effort via t.Cleanup, which silently does nothing if a cleanup query
# errors, e.g. on a foreign-key constraint) in a database that was never meant to be a
# test fixture. This script closes that gap for the test suite the same way
# scripts/run_full_validation.sh was closed for setup/acceptance: by always running
# against a freshly created, uniquely named, ownership-marked, and quietly-dropped-on-exit
# database — regardless of what DATABASE_URL was set to beforehand.
#
# usage: scripts/run_tests_isolated.sh [go test args...]
#   defaults to the same packages scripts/run_full_validation.sh's Makefile `test`
#   target already covered: ./internal/... ./cmd/...
#
# Deliberately does not pass -race by default (heavier, memory-intensive); pass it
# explicitly as an argument when host memory is healthy enough to afford it.
set -euo pipefail
DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$DIR/.."

# shellcheck source=lib/db_safety.sh
source "$DIR/lib/db_safety.sh"

PGHOST="${GARUDA_TEST_PGHOST:-localhost}"
PGPORT="${GARUDA_TEST_PGPORT:-5433}"
PGUSER="${GARUDA_TEST_PGUSER:-test}"
export PGPASSWORD="${GARUDA_TEST_PGPASSWORD:-test}"
CONN=(-U "$PGUSER" -h "$PGHOST" -p "$PGPORT")

TEST_DB="$(garuda_db_safety_new_scratch_name inttest)"
echo "Isolated test database for this run: $TEST_DB on $PGHOST:$PGPORT (dropped on exit; never a shared/persistent database)"

cleanup() {
  garuda_db_safety_safe_dropdb "${CONN[@]}" -- "$TEST_DB" 2>/dev/null || true
}
trap cleanup EXIT

garuda_db_safety_safe_dropdb "${CONN[@]}" -- "$TEST_DB"
createdb "${CONN[@]}" "$TEST_DB"
garuda_db_safety_mark_owned "${CONN[@]}" -- "$TEST_DB"

export DATABASE_URL="postgres://${PGUSER}:${PGPASSWORD}@${PGHOST}:${PGPORT}/${TEST_DB}?sslmode=disable"
# Several test files check this specific name as an alternative/preferred source
# (internal/store/merkle_v1_test.go, test_helpers_test.go) — point it at the same
# isolated database so every integration test in the suite is covered, not just the
# ones that happen to read DATABASE_URL.
export GARUDA_TEST_DATABASE_URL="$DATABASE_URL"

go run cmd/migrate/main.go

if [[ $# -gt 0 ]]; then
  go test "$@"
else
  go test ./internal/... ./cmd/...
fi
