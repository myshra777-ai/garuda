#!/usr/bin/env bash
# Shared guard against validation/test tooling ever running a destructive database
# operation (DROP DATABASE, or a dropdb/createdb pair standing in for it) against a
# database it did not itself create for this one run.
#
# Background: scripts/run_full_validation.sh used to hardcode
# `dropdb -U test -h localhost -p 5433 garuda_test`. In at least one real deployment
# "garuda_test" on port 5433 is not disposable — it is the live, persistent database
# backing the CLI/API/MCP/Talon services for that environment (confirmed and recorded
# 2026-12-11, see docs/benchmarks/V2_VALIDATION_LEDGER.md). A hardcoded name can never
# tell the difference between "the throwaway database this script expects" and
# "someone's real, irreplaceable workspace data that happens to share that name."
#
# Every script that needs a scratch database for a single run should:
#   1. source this file,
#   2. get a name from garuda_db_safety_new_scratch_name,
#   3. drop any stale same-name leftover via garuda_db_safety_safe_dropdb (never dropdb directly),
#   4. createdb it, then call garuda_db_safety_mark_owned immediately,
#   5. drop it again the same way when done.
# garuda_db_safety_safe_dropdb is the only function here that touches an existing
# database destructively, and it fails closed: it refuses unless the name is both
# well-formed AND (when the database already exists) carries the ownership marker this
# same library wrote. Names are never taken on trust alone.
#
# NAMING AND MARKERS ARE DEFENSE IN DEPTH, NOT THE ONLY LAYER. The credentials this
# library's callers connect with should themselves be unable to own, DROP, or own
# objects in any persistent/protected database, independent of what this shell code
# checks — a bug or a future caller that bypasses this library entirely should still
# hit a Postgres permission error, not a successful destructive statement. See
# scripts/lib/RECOMMENDED_DB_ROLE.sql for the exact grants a validation-only role
# needs (CREATEDB, no superuser, no ownership of or privileges on garuda/garuda_test/
# teams) — that SQL is a reference for an operator to apply out of band; nothing in
# this repo applies it automatically, and this library does not assume it has been.

set -uo pipefail

# Names a validation/test run must never be allowed to target destructively, no matter
# what a caller passes in. Defense in depth below the allow-list pattern, not the only
# check — a name could still be well-formed and still get refused here.
GARUDA_DB_SAFETY_PROTECTED_NAMES=(garuda garuda_test garuda_test_legacy teams postgres template0 template1)

# The only shape a scratch/candidate database name may take for
# garuda_db_safety_safe_dropdb to ever act on it. Every name garuda_db_safety_new_scratch_name
# produces matches this by construction.
GARUDA_DB_SAFETY_DISPOSABLE_PATTERN='^garuda_(validation|candidate|migcheck|restore_verify|inttest)_[0-9]{8}T[0-9]{6}Z_[0-9]+$'

# garuda_db_safety_new_scratch_name <validation|candidate|migcheck|restore_verify|inttest>
# Prints a name that is unique to this call and always matches the disposable-name
# allow-list, so anything created under it can later be safely dropped.
garuda_db_safety_new_scratch_name() {
  local kind="${1:-}"
  case "$kind" in
    validation|candidate|migcheck|restore_verify|inttest) ;;
    *)
      echo "garuda_db_safety_new_scratch_name: unknown kind '$kind' (expected validation|candidate|migcheck|restore_verify|inttest)" >&2
      return 1
      ;;
  esac
  printf 'garuda_%s_%s_%s%s\n' "$kind" "$(date -u +%Y%m%dT%H%M%SZ)" "$RANDOM" "$RANDOM"
}

# garuda_db_safety_assert_disposable <dbname>
# Fails closed: non-zero unless dbname both matches the allow-list pattern AND is not
# one of the explicitly protected names. Missing/empty input is refused, not treated as
# "no name given, nothing to check."
garuda_db_safety_assert_disposable() {
  local dbname="${1:-}"
  if [[ -z "$dbname" ]]; then
    echo "garuda_db_safety_assert_disposable: refusing empty/missing database name (fail closed)" >&2
    return 1
  fi
  local protected
  for protected in "${GARUDA_DB_SAFETY_PROTECTED_NAMES[@]}"; do
    if [[ "$dbname" == "$protected" ]]; then
      echo "garuda_db_safety_assert_disposable: refusing '$dbname' — explicitly protected persistent database name" >&2
      return 1
    fi
  done
  if ! [[ "$dbname" =~ $GARUDA_DB_SAFETY_DISPOSABLE_PATTERN ]]; then
    echo "garuda_db_safety_assert_disposable: refusing '$dbname' — does not match the disposable validation-DB naming pattern ($GARUDA_DB_SAFETY_DISPOSABLE_PATTERN); fail closed rather than guess" >&2
    return 1
  fi
  return 0
}

# garuda_db_safety_mark_owned <psql connection args...> -- <dbname>
# Call once, immediately after CREATE DATABASE, to stamp an ownership marker inside the
# new database. garuda_db_safety_safe_dropdb refuses to drop anything lacking this
# marker, so a name merely matching the disposable pattern is not, by itself, enough to
# get dropped — it must actually have been created by this library.
garuda_db_safety_mark_owned() {
  local -a conn_args=()
  local dbname=""
  while [[ $# -gt 0 ]]; do
    if [[ "$1" == "--" ]]; then shift; dbname="${1:-}"; shift || true; break; fi
    conn_args+=("$1"); shift
  done
  garuda_db_safety_assert_disposable "$dbname" || return 1
  psql "${conn_args[@]}" -d "$dbname" -X -q -v ON_ERROR_STOP=1 -c "
    CREATE TABLE IF NOT EXISTS _garuda_validation_marker (
      created_by text NOT NULL,
      created_at timestamptz NOT NULL DEFAULT now(),
      run_id text NOT NULL
    );
    INSERT INTO _garuda_validation_marker (created_by, run_id) VALUES ('garuda-validation-tooling', '$dbname');
  "
}

# garuda_db_safety_safe_dropdb <dropdb/psql connection args...> -- <dbname>
# The only sanctioned way for validation/test tooling to drop a database. Refuses
# (does not drop, non-zero exit) unless:
#   1. the name matches the disposable allow-list and is not explicitly protected, AND
#   2. when the database already exists, it carries the ownership marker this same
#      library wrote — a name that merely looks right is not sufficient.
# A database that does not exist at all is a silent no-op success (idempotent pre-clean
# before createdb), matching the behavior the old `dropdb ... || true` was going for.
garuda_db_safety_safe_dropdb() {
  local -a conn_args=()
  local dbname=""
  while [[ $# -gt 0 ]]; do
    if [[ "$1" == "--" ]]; then shift; dbname="${1:-}"; shift || true; break; fi
    conn_args+=("$1"); shift
  done
  garuda_db_safety_assert_disposable "$dbname" || return 1

  # A failed connection/query (wrong host or port, no privilege to even connect,
  # server down) is NOT the same thing as "the database does not exist," and must
  # not be treated as one: that would make a misconfigured target silently look
  # like a safe no-op instead of the ambiguous state it actually is. psql's own
  # exit status is checked explicitly, separately from what it printed.
  # `var=$(cmd); status=$?` looks safe but is not: if this function is sourced into a
  # caller running under `set -e` (both run_full_validation.sh and
  # run_tests_isolated.sh do), a failing command substitution on a bare assignment line
  # terminates the whole script right there — before the next line, the one meant to
  # inspect $?, ever runs. The `if` form below keeps the failure inside a tested
  # condition, so set -e never fires on it, in any caller.
  local exists
  if exists=$(psql "${conn_args[@]}" -d postgres -X -q -t -A -c \
      "SELECT 1 FROM pg_database WHERE datname = '$dbname';" 2>/dev/null); then
    :
  else
    echo "garuda_db_safety_safe_dropdb: refusing to drop '$dbname' — could not verify it exists (psql exited $?, e.g. wrong host/port or no permission to connect); a failed connection is not the same as \"does not exist\" (fail closed)" >&2
    return 1
  fi
  if [[ "$exists" != "1" ]]; then
    return 0
  fi

  # Confirm the server itself reports being connected to exactly the database we
  # asked for, before trusting anything read from inside it. Catches a connection
  # layer that silently resolved to something else (misconfigured alias, search_path
  # trick, a service/alias file redirecting the name) rather than trusting the name
  # we asked for was actually what we got.
  local actual_db
  if actual_db=$(psql "${conn_args[@]}" -d "$dbname" -X -q -t -A -c \
      "SELECT current_database();" 2>/dev/null); then
    :
  else
    echo "garuda_db_safety_safe_dropdb: refusing to drop '$dbname' — could not verify the server's own identity for this connection (psql exited $?); fail closed" >&2
    return 1
  fi
  if [[ "$actual_db" != "$dbname" ]]; then
    echo "garuda_db_safety_safe_dropdb: refusing to drop '$dbname' — connected, but the server reports current_database()='$actual_db', not '$dbname'; names must match exactly before anything destructive runs (fail closed)" >&2
    return 1
  fi

  # The marker must name THIS exact database, not merely exist. A bare "does the
  # table have any row at all" check would accept a database that happens to have
  # some unrelated or stale marker row (e.g. copied from elsewhere, or left over from
  # a run_id scheme that doesn't actually tie to this database's own identity).
  local marker
  if marker=$(psql "${conn_args[@]}" -d "$dbname" -X -q -t -A -c \
      "SELECT 1 FROM _garuda_validation_marker WHERE run_id = '$dbname' LIMIT 1;" 2>/dev/null); then
    :
  else
    echo "garuda_db_safety_safe_dropdb: refusing to drop '$dbname' — could not verify its ownership marker (psql exited $?); fail closed rather than assume unmarked means absent" >&2
    return 1
  fi
  if [[ "$marker" != "1" ]]; then
    echo "garuda_db_safety_safe_dropdb: refusing to drop '$dbname' — it exists but has no _garuda_validation_marker row naming this exact database, so this tooling did not create it (fail closed)" >&2
    return 1
  fi

  dropdb "${conn_args[@]}" "$dbname"
}
