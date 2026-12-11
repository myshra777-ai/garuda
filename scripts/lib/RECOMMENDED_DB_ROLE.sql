-- Recommended Postgres role for validation/test tooling (scripts/lib/db_safety.sh).
--
-- This file is a REFERENCE for an operator to review and apply manually, once, on a
-- server where validation/test tooling will run. Nothing in this repository executes
-- it automatically, and db_safety.sh does not assume it has been applied — the shell
-- guard (naming allow-list + ownership markers) is meant to hold even without this,
-- but naming conventions and markers are additional safeguards, not a substitute for
-- the database refusing the operation itself. Review and adjust names/passwords before
-- running any of this against a real server.
--
-- Principle: a validation/test role must be able to create and own its OWN disposable
-- databases, and nothing else. It must never be able to touch a database it did not
-- create itself for a single run, no matter what any script does or fails to do.
--
-- Replace 'garuda_validation' and the password placeholder before use.

-- 1. The role itself: can log in and create databases, but is not a superuser and has
--    no special bypass-RLS or replication rights.
CREATE ROLE garuda_validation WITH
  LOGIN
  PASSWORD 'REPLACE_ME'
  NOSUPERUSER
  NOCREATEROLE
  CREATEDB
  NOREPLICATION
  NOBYPASSRLS;

-- 2. Explicitly revoke anything this role (AND PUBLIC, see below) might otherwise
--    have on the known persistent/protected databases. These statements must be run
--    while connected TO EACH of those databases (Postgres privileges on a database's
--    objects are local to that database).
--
--    PROVEN EMPIRICALLY (2026-12-12, disposable Docker Postgres fixture — see
--    docs/benchmarks/V2_VALIDATION_LEDGER.md): revoking only from the named role is
--    NOT enough. Postgres grants CONNECT on every database to PUBLIC by default, and
--    that is inherited regardless of what is revoked from garuda_validation
--    specifically. In the fixture: after revoking only from garuda_validation, the
--    role could still CONNECT and run a trivial SELECT — DROP DATABASE was correctly
--    refused ("must be owner"), but connectivity itself was not closed. Only after
--    also running `REVOKE ALL PRIVILEGES ON DATABASE ... FROM PUBLIC` did the role's
--    CONNECT attempt fail outright ("permission denied for database ... User does
--    not have CONNECT privilege"). Both REVOKEs are required, in this order:
--
--    Run connected to "garuda_test":
--      REVOKE ALL PRIVILEGES ON ALL TABLES IN SCHEMA public FROM garuda_validation;
--      REVOKE ALL PRIVILEGES ON SCHEMA public FROM garuda_validation;
--      REVOKE ALL PRIVILEGES ON DATABASE garuda_test FROM garuda_validation;
--      REVOKE ALL PRIVILEGES ON DATABASE garuda_test FROM PUBLIC;
--
--    Run connected to "garuda" (the containerized prod-stack database):
--      REVOKE ALL PRIVILEGES ON ALL TABLES IN SCHEMA public FROM garuda_validation;
--      REVOKE ALL PRIVILEGES ON SCHEMA public FROM garuda_validation;
--      REVOKE ALL PRIVILEGES ON DATABASE garuda FROM garuda_validation;
--      REVOKE ALL PRIVILEGES ON DATABASE garuda FROM PUBLIC;
--
--    Run connected to "teams" (the Teams product database), if it lives on the same
--    server/cluster:
--      REVOKE ALL PRIVILEGES ON ALL TABLES IN SCHEMA public FROM garuda_validation;
--      REVOKE ALL PRIVILEGES ON SCHEMA public FROM garuda_validation;
--      REVOKE ALL PRIVILEGES ON DATABASE teams FROM garuda_validation;
--      REVOKE ALL PRIVILEGES ON DATABASE teams FROM PUBLIC;
--
--    Revoking CONNECT from PUBLIC on these databases affects every other role on the
--    server the same way, not just garuda_validation — review who else legitimately
--    needs access before applying the FROM PUBLIC lines on a server with other users.
--
--    A role with CREATEDB can still create a database named exactly "garuda_test" if
--    that name is free — but since garuda_validation does not and will never own the
--    real garuda_test (it already exists, owned by someone else), CREATE DATABASE
--    against that exact name will simply fail with "already exists." The REVOKEs
--    above matter if a protected database is ever (re)created and this role (or
--    PUBLIC) was granted anything on it in the meantime.

-- 3. Databases garuda_validation DOES create (matching
--    scripts/lib/db_safety.sh's garuda_(validation|candidate|migcheck|restore_verify)_*
--    naming pattern) are owned by it automatically on CREATE DATABASE, so it can drop
--    them again without any extra grant. No further privileges are needed for the
--    disposable-database lifecycle this role exists for.
