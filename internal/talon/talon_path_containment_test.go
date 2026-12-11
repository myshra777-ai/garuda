// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package talon

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/myshra777-ai/garuda/internal/store"
	"github.com/myshra777-ai/garuda/internal/testsafety"
)

func TestRunGuard_PropagatesInvalidPathToCoverageGate(t *testing.T) {
	dbURL := os.Getenv("GARUDA_TEST_DATABASE_URL")
	if dbURL == "" {
		dbURL = os.Getenv("DATABASE_URL")
	}
	if dbURL == "" {
		t.Skip("skipping DB-backed Talon containment test: neither GARUDA_TEST_DATABASE_URL nor DATABASE_URL is set")
	}
	if err := testsafety.RequireDisposableDatabase(dbURL); err != nil {
		t.Fatal(err)
	}

	st, err := store.NewPostgresStore(dbURL)
	if err != nil {
		t.Fatalf("connect postgres: %v", err)
	}
	t.Cleanup(func() { st.Close() })

	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	ClearTalonCache()

	ctx := context.Background()
	tenantID := uuid.New()
	wsName := "ws-talon-path-" + uuid.NewString()[:8]
	if _, err := st.Pool().Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, $2)`, tenantID, "tenant-"+wsName); err != nil {
		t.Fatalf("insert tenant: %v", err)
	}
	t.Cleanup(func() {
		_, _ = st.Pool().Exec(context.Background(), `DELETE FROM tenants WHERE id = $1`, tenantID)
	})

	repo := t.TempDir()
	outside := t.TempDir()
	wsID, err := st.RegisterWorkspace(ctx, tenantID, wsName, repo, false)
	if err != nil {
		t.Fatalf("register workspace: %v", err)
	}

	policyDir := filepath.Join(repo, "policies")
	if err := os.MkdirAll(policyDir, 0o755); err != nil {
		t.Fatal(err)
	}

	for _, bad := range []string{"../etc/passwd", "/etc/passwd", filepath.Join(outside, "leak.go")} {
		v, err := RunGuard(ctx, st, tenantID, wsID, GuardOptions{
			RepoDir:       repo,
			WorkspaceName: wsName,
			PolicyDir:     policyDir,
			ExplicitFiles: []string{bad},
			NetNewOnly:    true,
		})
		if err != nil {
			t.Fatalf("RunGuard(%q) unexpected error: %v", bad, err)
		}
		if v.AgentShouldProceed {
			t.Errorf("RunGuard(%q) AgentShouldProceed = true, want false", bad)
		}
		if v.Outcome != "REVIEW" {
			t.Errorf("RunGuard(%q) Outcome = %q, want REVIEW", bad, v.Outcome)
		}
		if v.EvidenceCoverage == nil || v.EvidenceCoverage.Verdict != CoverageInconclusive {
			t.Errorf("RunGuard(%q) EvidenceCoverage = %+v, want INCONCLUSIVE", bad, v.EvidenceCoverage)
		} else if !strings.Contains(strings.Join(v.EvidenceCoverage.Gaps, " "), "invalid repository path") {
			t.Errorf("RunGuard(%q) Gaps = %v, want invalid repository path error", bad, v.EvidenceCoverage.Gaps)
		}
		if len(v.TouchedFiles) != 0 {
			t.Errorf("RunGuard(%q) TouchedFiles = %v, want empty", bad, v.TouchedFiles)
		}
	}
}
