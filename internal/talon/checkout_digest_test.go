// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package talon

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func newDigestRepo(t *testing.T, files map[string]string) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for rel, body := range files {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	gitInDir(t, root, "init", "-q")
	gitInDir(t, root, "add", ".")
	gitInDir(t, root, "commit", "-q", "-m", "init")
	return root
}

// A repository without a Go workspace must still bind its analyzer inputs, so
// its Talon graph can be published and guarded.
func TestCheckoutSourceDigest_NonGoRepositoryBindsEveryInput(t *testing.T) {
	ctx := context.Background()
	repo := newDigestRepo(t, map[string]string{
		"package.json":   `{"name":"web"}`,
		"src/app.ts":     "export const a = 1\n",
		"server/main.py": "def main():\n    return 1\n",
	})
	base, err := CheckoutSourceDigest(ctx, repo)
	if err != nil {
		t.Fatalf("CheckoutSourceDigest on a non-Go repository: %v", err)
	}
	if !identityDigest.MatchString(base) {
		t.Fatalf("digest %q is not a SHA-256 hex string", base)
	}
	again, err := CheckoutSourceDigest(ctx, repo)
	if err != nil || again != base {
		t.Fatalf("digest not stable: %q vs %q (%v)", again, base, err)
	}

	if err := os.WriteFile(filepath.Join(repo, "src", "app.ts"), []byte("export const a = 2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	edited, err := CheckoutSourceDigest(ctx, repo)
	if err != nil || edited == base {
		t.Fatalf("editing a tracked TypeScript file must change the digest: %q vs %q (%v)", edited, base, err)
	}

	if err := os.WriteFile(filepath.Join(repo, "server", "extra.py"), []byte("x = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	added, err := CheckoutSourceDigest(ctx, repo)
	if err != nil || added == edited {
		t.Fatalf("an untracked Python file must change the digest: %q vs %q (%v)", added, edited, err)
	}
}

// With a go.mod present, Go workspace discovery must still succeed; a broken
// module fails closed instead of falling back to the Git-only digest.
func TestCheckoutSourceDigest_BrokenGoModuleFailsClosed(t *testing.T) {
	repo := newDigestRepo(t, map[string]string{
		"go.mod":  "this is not a go.mod file\n",
		"main.go": "package main\n",
	})
	if _, err := CheckoutSourceDigest(context.Background(), repo); err == nil {
		t.Fatal("a repository with an unparseable go.mod must not produce a digest")
	}
}
