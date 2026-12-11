// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package store

import (
	"os"
	"testing"

	"github.com/myshra777-ai/garuda/internal/testsafety"
)

// getTestPostgresStore returns a *PostgresStore connected to the test
// database, or skips the test if no database is configured. Mirrors
// the same helper in internal/api and test/benchmark.
func getTestPostgresStore(t *testing.T) *PostgresStore {
	t.Helper()

	dbURL := os.Getenv("GARUDA_TEST_DATABASE_URL")
	if dbURL == "" {
		dbURL = os.Getenv("DATABASE_URL")
	}
	if dbURL == "" {
		t.Skip("skipping DB-backed store test: neither GARUDA_TEST_DATABASE_URL nor DATABASE_URL is set")
	}
	if err := testsafety.RequireDisposableDatabase(dbURL); err != nil {
		t.Fatal(err)
	}

	pgStore, err := NewPostgresStore(dbURL)
	if err != nil {
		t.Fatalf("failed to initialize postgres store: %v", err)
	}

	t.Cleanup(func() {
		pgStore.Close()
	})

	return pgStore
}
