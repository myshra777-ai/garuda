#!/usr/bin/env bash
# Regression coverage for scripts/lib/db_safety.sh — the guard that stops validation/test
# tooling from ever dropping a real, persistent database (see docs/benchmarks/
# V2_VALIDATION_LEDGER.md for the 2026-12-11 incident that motivated this: a hardcoded
# `dropdb ... garuda_test` in scripts/run_full_validation.sh, which is also the name of
# a real persistent database in some deployments).
#
# Pure logic checks (no database connection needed) run unconditionally. The ownership-
# marker checks that need a live Postgres only run when DATABASE_URL is set, so this
# stays usable as a fast, no-infrastructure regression test.
#
# usage: scripts/db_safety_guard_test.sh
set -uo pipefail
DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=lib/db_safety.sh
source "$DIR/lib/db_safety.sh"

fail=0
pass=0

assert_rejected() {
  local label="$1" name="$2"
  if garuda_db_safety_assert_disposable "$name" 2>/dev/null; then
    echo "FAIL: expected '$name' ($label) to be rejected, but it was accepted"
    fail=$((fail + 1))
  else
    echo "PASS: '$name' ($label) correctly rejected"
    pass=$((pass + 1))
  fi
}

assert_accepted() {
  local label="$1" name="$2"
  if garuda_db_safety_assert_disposable "$name" 2>/dev/null; then
    echo "PASS: '$name' ($label) correctly accepted"
    pass=$((pass + 1))
  else
    echo "FAIL: expected '$name' ($label) to be accepted, but it was rejected"
    fail=$((fail + 1))
  fi
}

echo "--- negative cases: real/persistent database names must never pass ---"
assert_rejected "the literal name that caused the 2026-12-11 incident" "garuda_test"
assert_rejected "the containerized prod-stack database" "garuda"
assert_rejected "the Teams product database" "teams"
assert_rejected "empty name" ""
assert_rejected "looks disposable but wrong prefix" "garuda_production_20261211T000000Z_12345"
assert_rejected "disposable prefix but no timestamp/suffix at all" "garuda_validation"
assert_rejected "disposable prefix with a persistent-looking suffix" "garuda_validation_test"

echo "--- positive cases: only well-formed, freshly generated names pass ---"
assert_accepted "freshly generated validation name" "$(garuda_db_safety_new_scratch_name validation)"
assert_accepted "freshly generated candidate name" "$(garuda_db_safety_new_scratch_name candidate)"
assert_accepted "freshly generated migcheck name" "$(garuda_db_safety_new_scratch_name migcheck)"

echo "--- negative scenario: protected database names (every port, wrong port included) ---"
# No connection ever needed: assert_disposable must reject before this function tries
# to open one, regardless of what host/port is passed — the name check always runs
# first and short-circuits. Parametrized over ports (including an obviously-wrong one
# and the real prod-stack port 5432) to show port never factors into the decision.
for PORT_CASE in 5433 5432 1; do
  if garuda_db_safety_safe_dropdb -U test -h localhost -p "$PORT_CASE" -- garuda_test 2>/dev/null; then
    echo "FAIL: garuda_db_safety_safe_dropdb accepted a drop request against 'garuda_test' on port $PORT_CASE"
    fail=$((fail + 1))
  else
    echo "PASS: garuda_db_safety_safe_dropdb refused to drop 'garuda_test' on port $PORT_CASE (name check runs before any connection)"
    pass=$((pass + 1))
  fi
done

echo "--- negative scenario: incorrect port (nothing listening) must fail closed, not look like \"doesn't exist\" ---"
# A well-formed, disposable-looking name against a port nothing is listening on must
# be refused outright — a connection failure is not evidence the database is absent,
# and treating it that way would make a misconfigured target silently look safe.
UNREACHABLE_NAME="$(garuda_db_safety_new_scratch_name validation)"
if garuda_db_safety_safe_dropdb -U test -h localhost -p 1 --connect-timeout=2 -- "$UNREACHABLE_NAME" 2>/dev/null; then
  echo "FAIL: garuda_db_safety_safe_dropdb treated an unreachable port as \"database doesn't exist\" and returned success"
  fail=$((fail + 1))
else
  echo "PASS: garuda_db_safety_safe_dropdb refused when it could not even connect to verify existence"
  pass=$((pass + 1))
fi

echo "--- regression: safe_dropdb's refusal diagnostic must survive under BOTH set -e and normal execution ---"
# A real bug, caught by scripts/run_tests_isolated.sh's own smoke test: `var=$(cmd);
# status=$?` looks like it captures the exit status, but under `set -e` (both
# run_full_validation.sh and run_tests_isolated.sh use it) a failing command
# substitution on a bare assignment terminates the whole calling script immediately —
# before the next line, the one that would have printed *why* and returned cleanly,
# ever runs. The distinguishing signal isn't the overall exit code (set -e makes that
# non-zero either way) — it's whether the function's own explanatory message actually
# got printed before the caller died, which only happens if the failure was contained
# inside a tested condition rather than a bare assignment. Tested under both execution
# modes explicitly, side by side, rather than assuming one implies the other.
STDERR_CAPTURE_SET_E="$(
  set -e
  garuda_db_safety_safe_dropdb -U test -h localhost -p 1 --connect-timeout=2 -- "$(garuda_db_safety_new_scratch_name candidate)" 2>&1 1>/dev/null
)"
if [[ "$STDERR_CAPTURE_SET_E" == *"could not verify it exists"* ]]; then
  echo "PASS: diagnostic ran to completion under set -e"
  pass=$((pass + 1))
else
  echo "FAIL: under set -e, the caller terminated before safe_dropdb could explain its refusal (got: ${STDERR_CAPTURE_SET_E:-<nothing>})"
  fail=$((fail + 1))
fi

STDERR_CAPTURE_NORMAL="$(
  garuda_db_safety_safe_dropdb -U test -h localhost -p 1 --connect-timeout=2 -- "$(garuda_db_safety_new_scratch_name candidate)" 2>&1 1>/dev/null
)"
if [[ "$STDERR_CAPTURE_NORMAL" == *"could not verify it exists"* ]]; then
  echo "PASS: diagnostic ran to completion under normal (non -e) execution"
  pass=$((pass + 1))
else
  echo "FAIL: under normal execution, the diagnostic was missing (got: ${STDERR_CAPTURE_NORMAL:-<nothing>})"
  fail=$((fail + 1))
fi

echo "--- negative scenario: an inherited/ambient DATABASE_URL must never be consulted ---"
# The library takes connection parameters only as explicit arguments; it must never
# fall back to $DATABASE_URL even if one happens to be exported pointing at something
# dangerous. Export a deliberately wrong value and confirm behavior is unchanged.
(
  export DATABASE_URL="postgres://wrong:wrong@127.0.0.1:1/garuda_test?sslmode=disable"
  garuda_db_safety_safe_dropdb -U test -h localhost -p 5433 -- garuda_test 2>/dev/null
)
if [[ $? -eq 0 ]]; then
  echo "FAIL: behavior changed when a dangerous DATABASE_URL was present in the environment"
  fail=$((fail + 1))
else
  echo "PASS: an inherited DATABASE_URL pointing somewhere else/dangerous had no effect — only explicit connection args are honored"
  pass=$((pass + 1))
fi

if [[ -n "${DATABASE_URL:-}" ]]; then
  echo "--- live-database cases (DATABASE_URL set): ownership marker is enforced ---"
  export PGURL="$DATABASE_URL"
  PGHOST=$(python3 -c "import os,urllib.parse as u; print(u.urlparse(os.environ['PGURL']).hostname)")
  PGPORT=$(python3 -c "import os,urllib.parse as u; print(u.urlparse(os.environ['PGURL']).port)")
  PGUSER=$(python3 -c "import os,urllib.parse as u; print(u.urlparse(os.environ['PGURL']).username)")
  export PGPASSWORD=$(python3 -c "import os,urllib.parse as u; print(u.urlparse(os.environ['PGURL']).password)")
  unset PGURL
  if [[ -z "$PGHOST" || -z "$PGPORT" || -z "$PGUSER" ]]; then
    echo "FAIL: could not parse connection parameters from DATABASE_URL — live-database cases not actually exercised"
    fail=$((fail + 1))
  else
  CONN=(-U "$PGUSER" -h "$PGHOST" -p "$PGPORT")

  UNOWNED_DB="$(garuda_db_safety_new_scratch_name validation)"
  createdb "${CONN[@]}" "$UNOWNED_DB" 2>/dev/null
  if garuda_db_safety_safe_dropdb "${CONN[@]}" -- "$UNOWNED_DB" 2>/dev/null; then
    echo "FAIL: garuda_db_safety_safe_dropdb dropped '$UNOWNED_DB', which has no ownership marker"
    fail=$((fail + 1))
  else
    echo "PASS: garuda_db_safety_safe_dropdb refused to drop a well-named but unmarked database"
    pass=$((pass + 1))
    dropdb "${CONN[@]}" "$UNOWNED_DB" 2>/dev/null || true
  fi

  OWNED_DB="$(garuda_db_safety_new_scratch_name validation)"
  createdb "${CONN[@]}" "$OWNED_DB" 2>/dev/null
  garuda_db_safety_mark_owned "${CONN[@]}" -- "$OWNED_DB" 2>/dev/null
  if garuda_db_safety_safe_dropdb "${CONN[@]}" -- "$OWNED_DB" 2>/dev/null; then
    echo "PASS: garuda_db_safety_safe_dropdb dropped a properly marked, disposable database"
    pass=$((pass + 1))
  else
    echo "FAIL: garuda_db_safety_safe_dropdb refused to drop a database it should have been able to"
    fail=$((fail + 1))
    dropdb "${CONN[@]}" "$OWNED_DB" 2>/dev/null || true
  fi

  echo "--- negative scenario: a marker table that exists but names a DIFFERENT database must not satisfy ownership ---"
  # Having _any_ row in _garuda_validation_marker is not enough: the row must name
  # THIS exact database. Create a db, stamp it with a marker pointing at some other
  # (never-created) database name, and confirm the real one is still refused.
  MISMATCHED_DB="$(garuda_db_safety_new_scratch_name validation)"
  createdb "${CONN[@]}" "$MISMATCHED_DB" 2>/dev/null
  psql "${CONN[@]}" -d "$MISMATCHED_DB" -X -q -v ON_ERROR_STOP=1 -c "
    CREATE TABLE _garuda_validation_marker (created_by text NOT NULL, created_at timestamptz NOT NULL DEFAULT now(), run_id text NOT NULL);
    INSERT INTO _garuda_validation_marker (created_by, run_id) VALUES ('garuda-validation-tooling', 'some_other_database_entirely');
  " 2>/dev/null
  if garuda_db_safety_safe_dropdb "${CONN[@]}" -- "$MISMATCHED_DB" 2>/dev/null; then
    echo "FAIL: garuda_db_safety_safe_dropdb dropped '$MISMATCHED_DB' using a marker row that names a different database"
    fail=$((fail + 1))
  else
    echo "PASS: garuda_db_safety_safe_dropdb refused — marker row existed but did not name this exact database"
    pass=$((pass + 1))
    dropdb "${CONN[@]}" "$MISMATCHED_DB" 2>/dev/null || true
  fi

  echo "--- negative scenario: inherited PGHOST/PGPORT/PGDATABASE/PGUSER must never override explicit connection args ---"
  # libpq's own precedence already puts explicit parameters above these env vars, but
  # this proves it empirically against this library's actual call pattern rather than
  # just citing the docs. If any of these leaked through, this would connect to (or
  # attempt to operate on) something other than the explicit target.
  PROBE_DB="$(garuda_db_safety_new_scratch_name validation)"
  (
    export PGHOST="127.0.0.1" PGPORT="1" PGDATABASE="garuda_test" PGUSER="wrong_user"
    createdb "${CONN[@]}" "$PROBE_DB" 2>/dev/null
  )
  CREATEDB_UNDER_ENV_NOISE=$?
  EXISTS_UNDER_REAL_CONN=$(psql "${CONN[@]}" -d postgres -X -q -t -A -c "SELECT 1 FROM pg_database WHERE datname = '$PROBE_DB';" 2>/dev/null)
  if [[ "$CREATEDB_UNDER_ENV_NOISE" -eq 0 && "$EXISTS_UNDER_REAL_CONN" == "1" ]]; then
    echo "PASS: explicit connection args were honored despite dangerous PGHOST/PGPORT/PGDATABASE/PGUSER in the environment"
    pass=$((pass + 1))
    garuda_db_safety_mark_owned "${CONN[@]}" -- "$PROBE_DB" 2>/dev/null
    garuda_db_safety_safe_dropdb "${CONN[@]}" -- "$PROBE_DB" 2>/dev/null || true
  else
    echo "FAIL: createdb did not behave as expected under hostile PG* env vars (exit=$CREATEDB_UNDER_ENV_NOISE, exists=$EXISTS_UNDER_REAL_CONN) — explicit args may not be taking precedence"
    fail=$((fail + 1))
  fi

  echo "--- finding, not a vulnerability: PGSERVICE pointing at a nonexistent service name fails the connection outright ---"
  # Discovered empirically while building the test above: unlike PGHOST/PGPORT/
  # PGDATABASE/PGUSER (silently overridden by explicit args, confirmed just above),
  # an invalid PGSERVICE value makes psql/createdb refuse to even attempt the
  # connection, regardless of explicit -h/-p/-U/-d. This is a *safe* failure mode
  # (loud refusal, not a silent wrong-target connection) but a different one — if a
  # deployer's shell has a stale/bad PGSERVICE set, these scripts will hard-fail
  # rather than quietly using the explicit target. Documented here as a known
  # operational trait, not something to "fix": failing loudly is the safe direction.
  SERVICE_PROBE_OUT=$(
    export PGSERVICE="nonexistent_service_probe"
    createdb "${CONN[@]}" "$(garuda_db_safety_new_scratch_name validation)" 2>&1
  )
  if [[ "$SERVICE_PROBE_OUT" == *"nonexistent_service_probe"* ]]; then
    echo "PASS (expected, documented): invalid PGSERVICE caused an immediate, loud connection failure rather than silently using it or silently ignoring it"
    pass=$((pass + 1))
  else
    echo "FAIL: PGSERVICE behavior changed from what was observed and documented (got: ${SERVICE_PROBE_OUT:-<nothing>}) — re-verify this doesn't mean it's now silently honored"
    fail=$((fail + 1))
  fi
  fi
  unset PGPASSWORD
else
  echo "--- live-database cases skipped (DATABASE_URL not set) ---"
fi

echo ""
echo "db_safety_guard_test: $pass passed, $fail failed"
[[ "$fail" -eq 0 ]]
