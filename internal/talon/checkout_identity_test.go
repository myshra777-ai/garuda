// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package talon

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// These tests need only git, not a database, so they run natively on every
// platform job and exercise the platform-specific directoryIdentity.

func gitInDir(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=garuda-test", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false", "-c", "core.autocrlf=false"}, args...)...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

func newCheckoutRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join(root, "repo")
	if err := os.MkdirAll(filepath.Join(repo, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "sub", "a.go"), []byte("package sub\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitInDir(t, repo, "init", "-q")
	gitInDir(t, repo, "add", ".")
	gitInDir(t, repo, "commit", "-q", "-m", "init")
	return repo
}

var identityDigest = regexp.MustCompile(`^[0-9a-f]{64}$`)

func TestResolveCheckout_StableIdentityForTheSameCheckout(t *testing.T) {
	repo := newCheckoutRepo(t)
	ctx := context.Background()

	first, err := ResolveCheckout(ctx, repo)
	if err != nil {
		t.Fatalf("ResolveCheckout: %v", err)
	}
	if first.Root != repo {
		t.Errorf("Root = %q, want %q", first.Root, repo)
	}
	if first.GitDir != first.CommonDir {
		t.Errorf("main checkout GitDir %q != CommonDir %q", first.GitDir, first.CommonDir)
	}
	if !identityDigest.MatchString(first.DirectoryIdentity) {
		t.Errorf("DirectoryIdentity = %q, want a SHA-256 hex digest", first.DirectoryIdentity)
	}
	second, err := ResolveCheckout(ctx, repo)
	if err != nil {
		t.Fatalf("ResolveCheckout (again): %v", err)
	}
	if second != first {
		t.Errorf("identity changed between calls:\n first=%+v\nsecond=%+v", first, second)
	}
}

func TestResolveCheckout_LinkedWorktreeIsADistinctCheckout(t *testing.T) {
	repo := newCheckoutRepo(t)
	ctx := context.Background()
	wt := filepath.Join(filepath.Dir(repo), "wt")
	gitInDir(t, repo, "worktree", "add", "-q", "--detach", wt)

	main, err := ResolveCheckout(ctx, repo)
	if err != nil {
		t.Fatalf("ResolveCheckout(main): %v", err)
	}
	linked, err := ResolveCheckout(ctx, wt)
	if err != nil {
		t.Fatalf("ResolveCheckout(worktree): %v", err)
	}
	if linked.CommonDir != main.CommonDir {
		t.Errorf("worktree CommonDir %q, want shared %q", linked.CommonDir, main.CommonDir)
	}
	if linked.Root == main.Root || linked.GitDir == main.GitDir {
		t.Errorf("worktree must have its own root and git dir: main=%+v linked=%+v", main, linked)
	}
	if linked.DirectoryIdentity == main.DirectoryIdentity {
		t.Error("worktree must not share the main checkout's directory identity")
	}
}

func TestResolveCheckout_SymlinkResolvesToTheSameCheckout(t *testing.T) {
	repo := newCheckoutRepo(t)
	ctx := context.Background()
	link := filepath.Join(filepath.Dir(repo), "link")
	if err := os.Symlink(repo, link); err != nil {
		t.Skipf("symlinks unavailable here: %v", err)
	}
	direct, err := ResolveCheckout(ctx, repo)
	if err != nil {
		t.Fatalf("ResolveCheckout(repo): %v", err)
	}
	viaLink, err := ResolveCheckout(ctx, link)
	if err != nil {
		t.Fatalf("ResolveCheckout(link): %v", err)
	}
	if viaLink != direct {
		t.Errorf("symlinked path resolved to a different checkout:\ndirect=%+v\n  link=%+v", direct, viaLink)
	}
}

func TestResolveCheckout_RejectsSubdirectory(t *testing.T) {
	repo := newCheckoutRepo(t)
	if _, err := ResolveCheckout(context.Background(), filepath.Join(repo, "sub")); err == nil {
		t.Fatal("ResolveCheckout(subdirectory) succeeded; want the checkout-root error")
	}
}
