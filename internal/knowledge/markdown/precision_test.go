// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package markdown

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Each case below reproduces a false rule Garuda extracted from its own
// repository (garuda docs ingest ., December 2026).

func parseNamed(t *testing.T, name, body string) []string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	claims, err := ParseADR(p, testTenant, "w")
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, c := range claims {
		out = append(out, c.Subject+" "+string(c.Modality)+" "+string(c.Predicate)+" "+c.Object)
	}
	return out
}

// A "```markdown" line inside an open block is content, not a closing fence.
// Treating every fence line as a toggle inverted the rest of the document.
func TestCodeFenceWithInfoStringDoesNotClose(t *testing.T) {
	body := "# ADR\n\n## Decision\n\n```\n- Example MUST use templates\n```markdown\n- Inner MUST NOT count\n```\n\n- Billing service MUST use idempotency keys\n"
	got := parseNamed(t, "0001-x.md", body)
	if len(got) != 1 || !strings.HasPrefix(got[0], "Billing service") {
		t.Fatalf("want only the rule outside the block, got %v", got)
	}
}

func TestLongerFenceNeedsLongerClose(t *testing.T) {
	body := "# ADR\n\n## Decision\n\n````\n```\n- Nested MUST NOT count\n```\n````\n\n- Ledger service MUST use idempotency keys\n"
	got := parseNamed(t, "0002-x.md", body)
	if len(got) != 1 || !strings.HasPrefix(got[0], "Ledger service") {
		t.Fatalf("got %v", got)
	}
}

// The contract Garuda writes into AGENTS.md is Garuda's output; reading it
// back produced "claim_exists IDEMPOTENT IdempotencyKey" and copies of its
// own policies.
func TestGeneratedContractBlockIsNotRead(t *testing.T) {
	body := "# Team rules\n\n- Never call `os.Exit` in library code.\n\n" + GeneratedContractStart + "\n# " + GeneratedContractMarker +
		"\n\n- **`[MUST]`** `RunGuard` **MUST CALLS** `CompileContract`\n" + GeneratedContractEnd + "\n\n- Never use `panic`.\n"
	got := parseNamed(t, "AGENTS.md", body)
	if len(got) != 2 || !strings.HasSuffix(got[0], "os.Exit") || !strings.HasSuffix(got[1], "panic") {
		t.Fatalf("want the two team rules around the generated block, got %v", got)
	}
}

func TestGeneratedContractIsNotRead(t *testing.T) {
	body := "# " + GeneratedContractMarker + "\n\n- **`[MUST]`** `RunGuard` **MUST CALLS** `CompileContract`\n- Handlers MUST call `Store` before `DB`.\n"
	if got := parseNamed(t, "AGENTS.md", body); len(got) != 0 {
		t.Fatalf("generated contract produced %v", got)
	}
}

// From skills/*/SKILL.md: "Never invoke mutating tools (`a`, `b`) without
// explicit human authorization (`GARUDA_MCP_APPROVER`)" was read as an
// unconditional ban, including "* CALLS GARUDA_MCP_APPROVER".
func TestConditionalProhibitionAndEnvNames(t *testing.T) {
	body := "# Skill\n\n- Never invoke mutating tools (`garuda.approve_base_rulebook`, `garuda.decide_logic_variant`) without explicit human authorization (`GARUDA_MCP_APPROVER`).\n- Never use `GARUDA_DEBUG_TOKEN` or `os.Exit`.\n"
	got := parseNamed(t, "SKILL.md", body)
	if len(got) != 1 || !strings.HasSuffix(got[0], "os.Exit") {
		t.Fatalf("want only the unconditional ban on os.Exit, got %v", got)
	}
}

// A plain-English rule whose first word after the modal is not a verb (a
// URL, a path) used to make a predicate longer than the store allows, and
// the whole document failed to save.
func TestPredicateMustBeAVerb(t *testing.T) {
	body := "# ADR\n\n## Decision\n\n- The client MUST https://example.com/a/very/long/path/that/is/not/a/verb/at/all/and/keeps/going the endpoint\n- The client MUST retry failed uploads\n"
	got := parseNamed(t, "0003-x.md", body)
	if len(got) != 1 || !strings.Contains(got[0], " retry ") {
		t.Fatalf("got %v", got)
	}
}

func TestRuleSourceFilters(t *testing.T) {
	for _, tc := range []struct {
		rel  string
		want bool
	}{
		{"CHANGELOG.md", true},
		{"docs/history/RELEASE_NOTES_v1.9.9.md", true},
		{"RELEASE_NOTES.md", true},
		{"HISTORY.md", true},
		{"docs/adr/0001-history-of-auth.md", false},
		{"AGENTS.md", false},
		{"docs/news-feed-design.md", false},
	} {
		if got := IsNonRuleDoc(tc.rel); got != tc.want {
			t.Errorf("IsNonRuleDoc(%q) = %v, want %v", tc.rel, got, tc.want)
		}
	}
	for _, d := range []string{"testdata", "fixtures", "Examples", "node_modules"} {
		if !SkipRuleDocDir(d) {
			t.Errorf("SkipRuleDocDir(%q) = false", d)
		}
	}
	if SkipRuleDocDir("docs") {
		t.Error("docs/ must not be skipped")
	}
}

// False rules found in the December 2026 benchmark (dlt, formance, polar,
// lightdash); each made a repository BLOCK on its own code.
func TestProhibitionNamesMustBeWhatTheVerbTakes(t *testing.T) {
	cases := map[string]bool{
		// The verb takes "a bubble"; the names are what the bubble must not do.
		"Do not use a bubble for real network I/O: `net.Listen`, `net.Dial`, `httptest.Server`, or gRPC over TCP.": false,
		// A name followed by a noun names a feature of it.
		"Do not use `dlt` state when it may grow to millions of elements.": false,
		"Do not use the unscoped npm package `lightdash`;":                 false,
		// "on the `t` of the bubble" limits where the call is forbidden.
		"Do not call `Parallel`, `Run`, or `Deadline` on the `t` of the bubble.": false,
		// Still rules.
		"Never use `panic` in non-test code.":                                      true,
		"Do not use Django signals (e.g. `post_save`, `pre_delete`, `@receiver`).": true,
		"Never use `@trigger.dev/sdk/v3` or deprecated `client.defineJob` pattern": true,
		// A purpose clause does not limit a ban: introducing either call
		// is what bypasses propagation.
		"Do not introduce `context.Background()` or `context.TODO()` to bypass context propagation.": true,
		"Never use `time.Sleep` in tests - use `require.Eventually`":                                 false,
		"Do not use `tentative` as an Appointment status;":                                           false,
	}
	for sentence, want := range cases {
		_, objs := subjectlessProhibition(sentence)
		if got := len(objs) > 0; got != want {
			t.Errorf("%q: rule=%v (objects %v), want rule=%v", sentence, got, objs, want)
		}
	}
}

// `garuda docs ingest` parses a normalized temporary copy; whether a file is
// an agent instruction file must come from the source's name.
func TestParseADRPublicDetectsAgentFileFromSource(t *testing.T) {
	p := filepath.Join(t.TempDir(), "garuda-norm-123.md")
	body := "# Guide\n\n## Decision\n\n- Services must use repositories for persistence.\n"
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	asDoc, err := ParseADRPublic(p, "docs/adr/0001-persistence.md", testTenant, "w")
	if err != nil {
		t.Fatal(err)
	}
	asAgent, err := ParseADRPublic(p, "server/AGENTS.md", testTenant, "w")
	if err != nil {
		t.Fatal(err)
	}
	// Plain-English rules are read from ADRs, not from agent files.
	if len(asDoc) == 0 || len(asAgent) != 0 {
		t.Fatalf("ADR claims %d (want >0), agent-file claims %d (want 0)", len(asDoc), len(asAgent))
	}
	if asDoc[0].DocumentTitle != "Guide" || asDoc[0].DocumentPath != "docs/adr/0001-persistence.md" {
		t.Fatalf("title/path = %q/%q", asDoc[0].DocumentTitle, asDoc[0].DocumentPath)
	}
}

func TestLLMSDumpsAreNotRules(t *testing.T) {
	for _, p := range []string{"www/apps/book/public/llms-full.txt", "docs/llms.txt"} {
		if !IsNonRuleDoc(p) {
			t.Errorf("%s should not be a rule source", p)
		}
	}
	if IsNonRuleDoc("docs/llm-guidelines.md") {
		t.Error("docs/llm-guidelines.md is a rule source")
	}
}
