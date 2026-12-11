// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package diff

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/myshra777-ai/garuda/internal/testsafety"
)

func TestValidateRepoRelativePath_AndCollectGitDeltasContainment(t *testing.T) {
	repo := t.TempDir()
	outside := t.TempDir()

	validCases := []struct {
		in   string
		want string
	}{
		{"internal/diff/diff.go", "internal/diff/diff.go"},
		{"./internal/diff/diff.go", "internal/diff/diff.go"},
		{filepath.Join(repo, "cmd", "garuda", "main.go"), "cmd/garuda/main.go"},
	}
	for _, tc := range validCases {
		got, err := validateRepoRelativePath(repo, tc.in)
		if err != nil {
			t.Fatalf("validateRepoRelativePath(%q) unexpected error: %v", tc.in, err)
		}
		if got != tc.want {
			t.Errorf("validateRepoRelativePath(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	invalidCases := []string{
		"",
		"   ",
		".",
		"./",
		"../etc/passwd",
		"internal/diff/../../../etc/passwd",
		`.\..\..\etc\passwd`,
		"/etc/passwd",
		filepath.Join(outside, "secret.go"),
		"internal/diff/\x00evil.go",
		"internal/a..b/file.go",
	}
	for _, bad := range invalidCases {
		if got, err := validateRepoRelativePath(repo, bad); !errors.Is(err, ErrInvalidPath) {
			t.Errorf("validateRepoRelativePath(%q) = (%q, %v), want ErrInvalidPath", bad, got, err)
		}
		if _, _, err := CollectGitDeltas(repo, false, "", []string{bad}); bad != "" && bad != "   " && !errors.Is(err, ErrInvalidPath) {
			t.Errorf("CollectGitDeltas(explicitFiles=%q) error = %v, want ErrInvalidPath", bad, err)
		}
		res, err := ResolveTouchedEntities(context.Background(), nil, uuid.New(), repo, "diff", "HEAD~1..HEAD", []FileDelta{
			{FilePath: bad, Status: "D"},
		})
		if !errors.Is(err, ErrInvalidPath) {
			t.Errorf("ResolveTouchedEntities(%q) = (%v, %v), want ErrInvalidPath", bad, res, err)
		}
		if res != nil {
			t.Errorf("ResolveTouchedEntities(%q) returned non-nil TargetResolution on rejected path", bad)
		}
	}
}

func TestVerifyDeletedFileAbsent_RootContainmentAndSymlinks(t *testing.T) {
	repo := t.TempDir()
	outside := t.TempDir()

	if err := os.MkdirAll(filepath.Join(repo, "pkg"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "pkg", "existing.go"), []byte("package pkg\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside, "secret.go"), []byte("package secret\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(repo, "escape_dir")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "secret.go"), filepath.Join(repo, "escape_file.go")); err != nil {
		t.Fatal(err)
	}

	rootFS, err := os.OpenRoot(repo)
	if err != nil {
		t.Fatalf("OpenRoot: %v", err)
	}
	defer rootFS.Close()

	// 1. Genuinely deleted file inside repository root (both existing parent dir and deleted parent dir).
	for _, deleted := range []string{"pkg/deleted.go", "gone_pkg/deleted.go"} {
		absent, err := verifyDeletedFileAbsent(rootFS, deleted)
		if err != nil {
			t.Fatalf("verifyDeletedFileAbsent(%q) unexpected error: %v", deleted, err)
		}
		if !absent {
			t.Errorf("verifyDeletedFileAbsent(%q) = false, want true", deleted)
		}
	}

	// 2. File still exists on disk: not deleted cleanly.
	absent, err := verifyDeletedFileAbsent(rootFS, "pkg/existing.go")
	if err != nil {
		t.Fatalf("verifyDeletedFileAbsent(existing.go) unexpected error: %v", err)
	}
	if absent {
		t.Errorf("verifyDeletedFileAbsent(existing.go) = true, want false")
	}

	// 3. Symlink escaping repository root (to existing file, non-existent file inside outside dir, or file symlink): must fail closed.
	for _, escaped := range []string{"escape_dir/secret.go", "escape_dir/missing.go", "escape_file.go"} {
		absent, err := verifyDeletedFileAbsent(rootFS, escaped)
		if !errors.Is(err, ErrInvalidPath) {
			t.Errorf("verifyDeletedFileAbsent(%q) error = %v, want ErrInvalidPath", escaped, err)
		}
		if absent {
			t.Errorf("verifyDeletedFileAbsent(%q) marked escaped symlink as resolved", escaped)
		}
	}
}

func TestResolveTouchedEntities_DBContainment(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL not set; skipping PostgreSQL deleted-file containment check")
	}
	if err := testsafety.RequireDisposableDatabase(dsn); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("pgxpool.New: %v", err)
	}
	defer pool.Close()

	repo := t.TempDir()
	outside := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, "pkg"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "pkg", "existing.go"), []byte("package pkg\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(repo, "escape")); err != nil {
		t.Fatal(err)
	}

	wsID := uuid.New()
	// Valid deleted file resolves cleanly.
	res, err := ResolveTouchedEntities(ctx, pool, wsID, repo, "diff", "HEAD~1..HEAD", []FileDelta{
		{FilePath: "pkg/deleted.go", Status: "D"},
		{FilePath: "pkg/existing.go", Status: "D"},
	})
	if err != nil {
		t.Fatalf("ResolveTouchedEntities valid deleted: %v", err)
	}
	if len(res.ResolvedFiles) != 1 || res.ResolvedFiles[0] != "pkg/deleted.go" {
		t.Errorf("ResolvedFiles = %v, want [pkg/deleted.go]", res.ResolvedFiles)
	}

	// Symlink escape in deleted delta fails closed.
	resBad, errBad := ResolveTouchedEntities(ctx, pool, wsID, repo, "diff", "HEAD~1..HEAD", []FileDelta{
		{FilePath: "escape/nonexistent.go", Status: "D"},
	})
	if !errors.Is(errBad, ErrInvalidPath) || resBad != nil {
		t.Errorf("ResolveTouchedEntities(symlink escape) = (%v, %v), want (nil, ErrInvalidPath)", resBad, errBad)
	}
}
