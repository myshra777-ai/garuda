// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package testsafety

import "testing"

// forceNotCI clears both CI markers for the duration of the test, regardless of
// whether the test binary itself happens to be running inside actual CI right now
// (it does, when this runs in .github/workflows) — otherwise these naming-pattern
// cases would silently stop testing the naming logic at all under CI, which is
// exactly where this package's own correctness matters most.
func forceNotCI(t *testing.T) {
	t.Helper()
	t.Setenv("GITHUB_ACTIONS", "")
	t.Setenv("CI", "")
}

func TestRequireDisposableDatabase(t *testing.T) {
	forceNotCI(t)
	cases := []struct {
		name    string
		dbURL   string
		wantErr bool
	}{
		{"the real persistent database that caused the 2026-12-11 incident", "postgres://test:test@localhost:5433/garuda_test?sslmode=disable", true},
		{"the containerized prod-stack database", "postgres://garuda:x@postgres:5432/garuda?sslmode=disable", true},
		{"the Teams product database", "postgres://x:y@db:5432/teams?sslmode=disable", true},
		{"empty path", "postgres://test:test@localhost:5433/?sslmode=disable", true},
		{"unparseable URL", "not a url at all", true},
		{"well-formed inttest name from scripts/run_tests_isolated.sh", "postgres://test:test@localhost:5433/garuda_inttest_20261211T200616Z_690017727?sslmode=disable", false},
		{"well-formed validation name from scripts/run_full_validation.sh", "postgres://test:test@localhost:5433/garuda_validation_20261211T183426Z_2195810510?sslmode=disable", false},
		{"disposable-looking prefix but wrong shape", "postgres://test:test@localhost:5433/garuda_validation?sslmode=disable", true},
		{"a CI-style per-package database name, outside CI", "postgres://test:test@localhost:5433/garuda_ci_api?sslmode=disable", true},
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

// TestRequireDisposableDatabase_TrustsOnlyRealGitHubActions is the regression for
// the 2026-12-12 CI break: .github/workflows/ci-hygiene.yml and garuda-ci.yml each
// run `go test` directly against their own job-scoped Postgres service container,
// using names (garuda_ci_api, and even the literal garuda_test) this package would
// otherwise refuse. The fix must trust an actual GitHub Actions job, and nothing
// weaker — a single env var set alone must not be enough.
func TestRequireDisposableDatabase_TrustsOnlyRealGitHubActions(t *testing.T) {
	protectedURL := "postgres://test:test@localhost:5433/garuda_test?sslmode=disable"

	t.Run("neither CI marker set: refused", func(t *testing.T) {
		forceNotCI(t)
		if err := RequireDisposableDatabase(protectedURL); err == nil {
			t.Error("expected refusal with no CI markers set, got nil")
		}
	})
	t.Run("CI=true alone, not GITHUB_ACTIONS: still refused", func(t *testing.T) {
		t.Setenv("CI", "true")
		t.Setenv("GITHUB_ACTIONS", "")
		if err := RequireDisposableDatabase(protectedURL); err == nil {
			t.Error("expected refusal with only CI=true set, got nil")
		}
	})
	t.Run("GITHUB_ACTIONS=true alone, not CI: still refused", func(t *testing.T) {
		t.Setenv("CI", "")
		t.Setenv("GITHUB_ACTIONS", "true")
		if err := RequireDisposableDatabase(protectedURL); err == nil {
			t.Error("expected refusal with only GITHUB_ACTIONS=true set, got nil")
		}
	})
	t.Run("both CI=true and GITHUB_ACTIONS=true: trusted, matching the real workflows", func(t *testing.T) {
		t.Setenv("CI", "true")
		t.Setenv("GITHUB_ACTIONS", "true")
		if err := RequireDisposableDatabase(protectedURL); err != nil {
			t.Errorf("expected a real GitHub Actions job to be trusted, got: %v", err)
		}
		if err := RequireDisposableDatabase("postgres://test:test@localhost:5433/garuda_ci_api?sslmode=disable"); err != nil {
			t.Errorf("expected the CI workflow's own garuda_ci_api database to be trusted, got: %v", err)
		}
	})
}
