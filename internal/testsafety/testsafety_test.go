// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package testsafety

import "testing"

// clearCIEnv removes every CI-related marker this package consults, regardless of
// whether the test binary itself happens to be running inside real CI right now (it
// does, whenever this runs in .github/workflows) — otherwise the non-CI cases below
// would silently stop testing what they claim to test.
func clearCIEnv(t *testing.T) {
	t.Helper()
	t.Setenv("GITHUB_ACTIONS", "")
	t.Setenv("GITHUB_RUN_ID", "")
	t.Setenv("CI", "")
}

func TestRequireDisposableDatabase(t *testing.T) {
	clearCIEnv(t)
	cases := []struct {
		name    string
		dbURL   string
		wantErr bool
	}{
		// Protected / unsafe targets.
		{"the real persistent database that caused the 2026-12-11 incident", "postgres://test:test@localhost:5433/garuda_test?sslmode=disable", true},
		{"the containerized prod-stack database", "postgres://garuda:x@postgres:5432/garuda?sslmode=disable", true},
		{"the Teams product database", "postgres://x:y@db:5432/teams?sslmode=disable", true},
		{"empty path", "postgres://test:test@localhost:5433/?sslmode=disable", true},
		{"unparseable URL", "not a url at all", true},
		{"disposable-looking prefix but wrong shape", "postgres://test:test@localhost:5433/garuda_validation?sslmode=disable", true},
		{"CI-shaped name but no CI environment present (inherited/stale config)", "postgres://test:test@localhost:5433/garuda_ci_999_api?sslmode=disable", true},
		// Legitimate disposable names (scripts/lib/db_safety.sh convention).
		{"well-formed inttest name from scripts/run_tests_isolated.sh", "postgres://test:test@localhost:5433/garuda_inttest_20261211T200616Z_690017727?sslmode=disable", false},
		{"well-formed validation name from scripts/run_full_validation.sh", "postgres://test:test@localhost:5433/garuda_validation_20261211T183426Z_2195810510?sslmode=disable", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := RequireDisposableDatabase(c.dbURL)
			if c.wantErr && err == nil {
				t.Errorf("expected an error for %q, got nil", c.dbURL)
			}
			if !c.wantErr && err != nil {
				t.Errorf("expected no error for %q, got %v", c.dbURL, err)
			}
		})
	}
}

// TestRequireDisposableDatabase_ProtectedNamesNeverExemptByEnvironment is the direct
// regression for the 2026-12-12 correction: no combination of CI environment
// variables may ever let a protected name through, even one that also happens to be
// a real, current GitHub Actions job. Protected-name rejection must be unconditional.
func TestRequireDisposableDatabase_ProtectedNamesNeverExemptByEnvironment(t *testing.T) {
	t.Setenv("GITHUB_ACTIONS", "true")
	t.Setenv("CI", "true")
	t.Setenv("GITHUB_RUN_ID", "123456")
	for _, name := range []string{"garuda_test", "garuda", "teams", "postgres"} {
		url := "postgres://test:test@localhost:5433/" + name + "?sslmode=disable"
		t.Run(name, func(t *testing.T) {
			if err := RequireDisposableDatabase(url); err == nil {
				t.Errorf("protected name %q was accepted despite real-looking CI environment variables — protected names must never be exempt", name)
			}
		})
	}
}

// TestRequireDisposableDatabase_CIJobScopedIdentity covers the actual fix: a CI
// database is trusted only when its name's embedded run id matches this process's
// own GITHUB_RUN_ID AND GITHUB_ACTIONS=true — never from the name alone, never from
// the environment alone, and never from a mismatch between the two (which is exactly
// what "inherited configuration" from a stale or copy-pasted environment would look
// like: CI markers set, but for a different job's database than the one named).
func TestRequireDisposableDatabase_CIJobScopedIdentity(t *testing.T) {
	const thisJobsURL = "postgres://test:test@localhost:5433/garuda_ci_5555555_api?sslmode=disable"
	const otherJobsURL = "postgres://test:test@localhost:5433/garuda_ci_4444444_api?sslmode=disable"
	const malformedURL = "postgres://test:test@localhost:5433/garuda_ci_not_a_number_api?sslmode=disable"

	t.Run("no CI environment at all: refused", func(t *testing.T) {
		clearCIEnv(t)
		if err := RequireDisposableDatabase(thisJobsURL); err == nil {
			t.Error("expected refusal with no CI environment present")
		}
	})
	t.Run("GITHUB_RUN_ID set but GITHUB_ACTIONS missing: refused", func(t *testing.T) {
		clearCIEnv(t)
		t.Setenv("GITHUB_RUN_ID", "5555555")
		if err := RequireDisposableDatabase(thisJobsURL); err == nil {
			t.Error("expected refusal without GITHUB_ACTIONS=true")
		}
	})
	t.Run("GITHUB_ACTIONS=true but GITHUB_RUN_ID missing: refused", func(t *testing.T) {
		clearCIEnv(t)
		t.Setenv("GITHUB_ACTIONS", "true")
		if err := RequireDisposableDatabase(thisJobsURL); err == nil {
			t.Error("expected refusal without a matching GITHUB_RUN_ID")
		}
	})
	t.Run("inherited/stale config: both markers present but naming a DIFFERENT job's database: refused", func(t *testing.T) {
		clearCIEnv(t)
		t.Setenv("GITHUB_ACTIONS", "true")
		t.Setenv("GITHUB_RUN_ID", "5555555")
		if err := RequireDisposableDatabase(otherJobsURL); err == nil {
			t.Error("expected refusal when the name's run id does not match this process's own GITHUB_RUN_ID")
		}
	})
	t.Run("malformed run id component in an otherwise CI-shaped name: refused", func(t *testing.T) {
		clearCIEnv(t)
		t.Setenv("GITHUB_ACTIONS", "true")
		t.Setenv("GITHUB_RUN_ID", "5555555")
		if err := RequireDisposableDatabase(malformedURL); err == nil {
			t.Error("expected refusal for a non-numeric run id component")
		}
	})
	t.Run("positive: real job identity matches exactly, name and environment agree", func(t *testing.T) {
		clearCIEnv(t)
		t.Setenv("GITHUB_ACTIONS", "true")
		t.Setenv("GITHUB_RUN_ID", "5555555")
		if err := RequireDisposableDatabase(thisJobsURL); err != nil {
			t.Errorf("expected a database correctly naming this exact job's run id to be trusted, got: %v", err)
		}
	})
}
