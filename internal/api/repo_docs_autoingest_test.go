// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package api

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func writeDoc(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestDiscoverRepoRuleDocs proves that adding a repository finds its own
// rules documents (agent files and decision records) and leaves out
// templates, READMEs, vendored code, examples and test fixtures.
func TestDiscoverRepoRuleDocs(t *testing.T) {
	root := t.TempDir()
	body := "# Rules\n\n- Do not use `context.Background`.\n"
	for _, rel := range []string{
		"AGENTS.md",
		"CLAUDE.md",
		"api/AGENTS.md",
		".cursor/rules/go.mdc",
		".github/copilot-instructions.md",
		"docs/adr/0001-use-postgres.md",
		"docs/decisions/0002-events.md",
		"docs/architecture/0003-ledger.md",
		// Left out:
		"docs/adr/README.md",
		"docs/adr/0000-template.md",
		"vendor/x/AGENTS.md",
		"node_modules/y/CLAUDE.md",
		"examples/demo/AGENTS.md",
		"internal/testdata/AGENTS.md",
		"docs/guide.md",
		"0004-not-in-docs.md",
		"docs/migration-guides/2025-06-26-subscription-alignment.md",
		"docs/2026-01-01-release.md",
		"docs/upgrades/0007-upgrade-to-v2.md",
	} {
		writeDoc(t, root, rel, body)
	}
	writeDoc(t, root, "docs/adr/0005-empty.md", "")

	got, cov := discoverRepoRuleDocs(root)
	var paths []string
	types := map[string]string{}
	for _, d := range got {
		paths = append(paths, d.RelPath)
		types[d.RelPath] = d.DocType
	}
	want := []string{
		"AGENTS.md",
		"CLAUDE.md",
		".github/copilot-instructions.md",
		"api/AGENTS.md",
		".cursor/rules/go.mdc",
		"docs/adr/0001-use-postgres.md",
		"docs/architecture/0003-ledger.md",
		"docs/decisions/0002-events.md",
	}
	if !reflect.DeepEqual(paths, want) {
		t.Fatalf("discovered\n  %v\nwant\n  %v", paths, want)
	}
	if types["AGENTS.md"] != "AGENT_RULES" || types["docs/adr/0001-use-postgres.md"] != "ADR" {
		t.Errorf("wrong document types: %v", types)
	}
	// The empty decision record is a rules document that was not read, and
	// the coverage report says so.
	if cov.Eligible != len(want)+1 || cov.Selected != len(want) || cov.Empty != 1 || cov.Complete {
		t.Errorf("coverage = %+v, want %d eligible, %d selected, 1 empty, incomplete", cov, len(want)+1, len(want))
	}
	if len(cov.Omitted) != 1 || cov.Omitted[0].Path != "docs/adr/0005-empty.md" || cov.Omitted[0].Reason != "empty" {
		t.Errorf("omitted = %+v", cov.Omitted)
	}
}

func TestDiscoverRepoRuleDocs_Cap(t *testing.T) {
	t.Setenv("GARUDA_MAX_AUTO_DOCS", "5")
	root := t.TempDir()
	for i := 0; i < 15; i++ {
		writeDoc(t, root, filepath.ToSlash(filepath.Join("docs", "adr", "0"+itoa3(i)+"-d.md")), "# D\n")
	}
	got, cov := discoverRepoRuleDocs(root)
	if len(got) != 5 {
		t.Fatalf("want at most 5 documents, got %d", len(got))
	}
	// Documents past the limit are reported, never dropped silently.
	if cov.Eligible != 15 || cov.Selected != 5 || cov.OverLimit != 10 || cov.Limit != 5 || cov.Complete {
		t.Errorf("coverage = %+v", cov)
	}
	if len(cov.Omitted) != 10 || cov.Omitted[0].Reason != "over_limit" {
		t.Errorf("omitted = %+v", cov.Omitted)
	}
}

// By default every rules document is read, however deep and however many.
func TestDiscoverRepoRuleDocs_NoDefaultLimitOrDepth(t *testing.T) {
	if got := maxAutoDocs(); got != 0 {
		t.Fatalf("default limit = %d, want 0 (no limit)", got)
	}
	root := t.TempDir()
	writeDoc(t, root, "AGENTS.md", "# Root\n")
	writeDoc(t, root, "a/b/c/d/e/f/g/h/i/j/k/l/m/n/o/p/q/r/s/t/AGENTS.md", "# Deep\n")
	for i := 0; i < 250; i++ {
		writeDoc(t, root, "docs/adr/"+itoa3(i)+"-decision.md", "# ADR\n")
	}
	writeDoc(t, root, "CHANGELOG.md", "# Changes\n")
	writeDoc(t, root, "test/fixtures/docs/adr/0001-x.md", "# Fixture\n")
	got, cov := discoverRepoRuleDocs(root)
	if len(got) != 252 || cov.Eligible != 252 || cov.TooDeep != 0 || cov.OverLimit != 0 || !cov.Complete {
		t.Errorf("got %d documents, coverage %+v; want all 252 rules documents", len(got), cov)
	}
}

func itoa3(i int) string {
	return string([]byte{byte('0' + i/100%10), byte('0' + i/10%10), byte('0' + i%10)})
}

func TestDocTitle(t *testing.T) {
	if got := docTitle("intro\n# ADR 7: Ledger\nbody", "docs/adr/7.md"); got != "ADR 7: Ledger" {
		t.Errorf("got %q", got)
	}
	if got := docTitle("no heading", "AGENTS.md"); got != "AGENTS.md" {
		t.Errorf("got %q", got)
	}
}
