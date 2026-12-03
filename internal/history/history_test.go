// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package history

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func initTestRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Alice Dev",
			"GIT_AUTHOR_EMAIL=alice@example.com",
			"GIT_COMMITTER_NAME=Alice Dev",
			"GIT_COMMITTER_EMAIL=alice@example.com",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
		}
	}
	run("init")
	run("config", "user.name", "Alice Dev")
	run("config", "user.email", "alice@example.com")

	if err := os.MkdirAll(filepath.Join(dir, "docs", "adr"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "docs", "adr", "0001-store-isolation.md"),
		[]byte("# ADR-0001: Store Isolation\n\n## Decision\nHandlers MUST NOT import database/sql directly.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", ".")
	run("commit", "-m", "feat: initial service\n\nDecision: enforce store isolation per ADR-0001")

	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n\nfunc main() {\n\tprintln(\"hi\")\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "main.go")
	run("commit", "-m", "fix: log startup message")

	return dir
}

func TestScanWindow_AuthorsOffByDefaultAndIncremental(t *testing.T) {
	dir := initTestRepo(t)
	ctx := context.Background()

	rep, err := ScanWindow(ctx, Options{RepoDir: dir, MaxCommits: 10})
	if err != nil {
		t.Fatalf("ScanWindow failed: %v", err)
	}
	if rep.CommitCount != 2 {
		t.Fatalf("expected 2 commits, got %d", rep.CommitCount)
	}
	for _, c := range rep.Commits {
		if c.AuthorName != "" || c.AuthorEmail != "" {
			t.Errorf("expected author details omitted by default, got name=%q email=%q", c.AuthorName, c.AuthorEmail)
		}
	}
	if len(rep.ExtractedDecisions) < 2 {
		t.Errorf("expected decisions from both commit and docs/adr, got %d", len(rep.ExtractedDecisions))
	}

	// Incremental scan from the first commit should return only the second commit.
	firstSHA := rep.Commits[1].SHA
	inc, err := ScanWindow(ctx, Options{RepoDir: dir, SinceCommit: firstSHA, IncludeAuthors: true})
	if err != nil {
		t.Fatalf("incremental ScanWindow failed: %v", err)
	}
	if !inc.Incremental || inc.CommitCount != 1 {
		t.Fatalf("expected incremental=true and 1 commit, got incremental=%v count=%d", inc.Incremental, inc.CommitCount)
	}
	if inc.Commits[0].AuthorName != "Alice Dev" {
		t.Errorf("expected author name when IncludeAuthors=true, got %q", inc.Commits[0].AuthorName)
	}
}

func TestAttributeFinding_MatchesGitBlame(t *testing.T) {
	dir := initTestRepo(t)
	ctx := context.Background()

	origin, err := AttributeFinding(ctx, dir, "main.go", 4, false)
	if err != nil {
		t.Fatalf("AttributeFinding failed: %v", err)
	}
	if origin.CommitSHA == "" || origin.Date == "" {
		t.Fatalf("expected non-empty commit SHA and date, got %+v", origin)
	}
	if origin.AuthorName != "" || origin.AuthorEmail != "" {
		t.Errorf("expected author details omitted by default, got %+v", origin)
	}
	if !strings.Contains(origin.Summary, "log startup message") {
		t.Errorf("expected introducing commit summary 'log startup message', got %q", origin.Summary)
	}
}

func TestComputeRuleTrends(t *testing.T) {
	snaps := []RuleSnapshot{
		{RuleID: "rule-worsening", CommitSHA: "c1", RecordedAt: "2026-11-01T00:00:00Z", Status: "SUPPORTED", ViolationCount: 0},
		{RuleID: "rule-worsening", CommitSHA: "c2", RecordedAt: "2026-11-02T00:00:00Z", Status: "CONTRADICTED", ViolationCount: 2},
		{RuleID: "rule-worsening", CommitSHA: "c3", RecordedAt: "2026-11-03T00:00:00Z", Status: "CONTRADICTED", ViolationCount: 5},
		{RuleID: "rule-resolved", CommitSHA: "c1", RecordedAt: "2026-11-01T00:00:00Z", Status: "CONTRADICTED", ViolationCount: 3},
		{RuleID: "rule-resolved", CommitSHA: "c2", RecordedAt: "2026-11-02T00:00:00Z", Status: "SUPPORTED", ViolationCount: 0},
	}

	trends := ComputeRuleTrends(snaps)
	if len(trends) != 2 {
		t.Fatalf("expected 2 rule trends, got %d", len(trends))
	}
	byID := map[string]RuleTrend{}
	for _, tr := range trends {
		byID[tr.RuleID] = tr
	}
	if byID["rule-worsening"].FirstBrokenCommit != "c2" || byID["rule-worsening"].Trend != "worsening" || byID["rule-worsening"].PeakCount != 5 {
		t.Errorf("unexpected worsening trend: %+v", byID["rule-worsening"])
	}
	if byID["rule-resolved"].FirstBrokenCommit != "c1" || byID["rule-resolved"].Trend != "resolved" {
		t.Errorf("unexpected resolved trend: %+v", byID["rule-resolved"])
	}
}
