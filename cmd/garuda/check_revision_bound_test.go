// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestInspectGitCandidateState_CleanDirtyAndMismatch(t *testing.T) {
	repoDir := t.TempDir()
	runGit := func(args ...string) string {
		cmd := exec.Command("git", append([]string{"-C", repoDir}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v (%s)", args, err, string(out))
		}
		return strings.TrimSpace(string(out))
	}

	runGit("init", "-b", "main")
	runGit("config", "user.email", "w1@test.invalid")
	runGit("config", "user.name", "Wave 1 Test")

	mainGo := filepath.Join(repoDir, "main.go")
	if err := os.WriteFile(mainGo, []byte("package main\nfunc main() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit("add", "main.go")
	runGit("commit", "-m", "v1")
	rev1 := runGit("rev-parse", "HEAD")

	if err := os.WriteFile(mainGo, []byte("package main\nfunc helper() {}\nfunc main() { helper() }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit("add", "main.go")
	runGit("commit", "-m", "v2")
	rev2 := runGit("rev-parse", "HEAD")

	// Clean candidate tree on rev2 with matching diff range rev1...rev2
	head, expected, dirty, mismatch := inspectGitCandidateState(repoDir, rev1+"..."+rev2)
	if head != rev2 || expected != rev2 || dirty || mismatch != nil {
		t.Fatalf("clean state = (%q, %q, %v, %v), want (%q, %q, false, nil)", head, expected, dirty, mismatch, rev2, rev2)
	}

	// Asking to check rev1 while checked out at rev2 must report candidate mismatch
	_, _, _, mismatchRev1 := inspectGitCandidateState(repoDir, rev2+"..."+rev1)
	if mismatchRev1 == nil {
		t.Fatal("expected candidate mismatch when worktree HEAD != diff rhs commit")
	}

	// Uncommitted change marks dirty and sets -dirty expected commit
	if err := os.WriteFile(filepath.Join(repoDir, "untracked.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, expectedDirty, wtDirty, _ := inspectGitCandidateState(repoDir, "")
	if !wtDirty || !strings.HasSuffix(expectedDirty, "-dirty") {
		t.Fatalf("dirty state = (dirty=%v, expected=%q), want true and -dirty suffix", wtDirty, expectedDirty)
	}
}
