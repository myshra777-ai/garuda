// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConfinePath(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "docs", "adr"), 0o755); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "escape")); err != nil {
		t.Fatal(err)
	}
	// A symlink to an outside directory, nested below a real directory.
	if err := os.Symlink(outside, filepath.Join(root, "docs", "out")); err != nil {
		t.Fatal(err)
	}
	realRoot, _ := filepath.EvalSymlinks(root)
	for _, c := range []struct {
		in string
		ok bool
	}{
		{"docs/adr", true},
		{filepath.Join(root, "docs", "adr"), true},
		{"docs/new-file.md", true}, // does not exist yet
		{".", true},
		{"../x", false},
		{"docs/../../x", false},
		{"/etc/passwd", false},
		{outside, false},
		{"escape", false},                           // symlink pointing outside
		{"escape/file.md", false},                   // through the symlink
		{"escape/new-directory/rulebook.md", false}, // through the symlink, into a directory not created yet
		{"docs/new-dir/deeper/file.md", true},       // several missing levels inside the root
		{"", false},
		{"docs/out/new/x.md", false},
		{"docs/a..b.md", false}, // over-strict by design: any ".." is refused
	} {
		got, ok := confinePath(root, c.in)
		if ok != c.ok {
			t.Errorf("confinePath(%q) ok=%v, want %v (got %q)", c.in, ok, c.ok, got)
		}
		if ok && got != realRoot && !strings.HasPrefix(got, realRoot+string(filepath.Separator)) {
			t.Errorf("confinePath(%q) = %q, outside %q", c.in, got, realRoot)
		}
	}
}

func TestSafeWorkspaceDirName(t *testing.T) {
	for _, ok := range []string{"default", "fin-polar", "go-validation-10", "audit.sandbox"} {
		if got := safeWorkspaceDirName(ok); got != ok {
			t.Errorf("%q became %q", ok, got)
		}
	}
	for _, bad := range []string{"../../home", "a/b", "..", "x..y", "", " ", "/abs", `a\b`, strings.Repeat("a", 200)} {
		got := safeWorkspaceDirName(bad)
		if !strings.HasPrefix(got, "ws-") || strings.ContainsAny(got, `/\`) || strings.Contains(got, "..") {
			t.Errorf("%q became unsafe segment %q", bad, got)
		}
	}
	if safeWorkspaceDirName("../a") == safeWorkspaceDirName("../b") {
		t.Error("different unsafe names share a directory")
	}
	if filepath.Dir(isolatedWorkspaceDir("../../etc")) != filepath.Join(os.TempDir(), "garuda-workspaces") {
		t.Error("isolated workspace dir escaped garuda-workspaces")
	}
}
