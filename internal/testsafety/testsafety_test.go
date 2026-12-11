// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package testsafety

import "testing"

func TestRequireDisposableDatabase(t *testing.T) {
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
