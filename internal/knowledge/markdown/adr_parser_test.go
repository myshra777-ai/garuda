// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package markdown

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
	"github.com/myshra777-ai/garuda/internal/knowledge"
)

func writeADR(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "0001-payments.md")
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

var testTenant = uuid.MustParse("00000000-0000-0000-0000-000000000001")

const paymentADR = "# ADR 0001: Payment Refund Processing\n" +
	"\n" +
	"Status: accepted. This preamble must be ignored.\n" +
	"\n" +
	"## Context\n" +
	"\n" +
	"- `RefundHandler` must call `IdempotencyStore`\n" +
	"\n" +
	"## Decision\n" +
	"\n" +
	"- `RefundHandler` must not call `DirectBankAPI`\n" +
	"- `RefundHandler` must be idempotent\n" +
	"- The HTTP server MUST use the chi router.\n" +
	"* Payment service SHOULD log every request\n" +
	"- > quoted text must be skipped\n" +
	"- | table | must | be skipped |\n" +
	"\n" +
	"```go\n" +
	"// code must be skipped\n" +
	"```\n" +
	"\n" +
	"## Alternatives considered\n" +
	"\n" +
	"- We must not extract rules from this section\n"

func TestParseADR_ExtractsClaimsFromNormativeSections(t *testing.T) {
	path := writeADR(t, paymentADR)
	claims, err := ParseADR(path, testTenant, "payments")
	if err != nil {
		t.Fatalf("ParseADR: %v", err)
	}

	type key struct {
		subject string
		mod     knowledge.Modality
		pred    knowledge.Predicate
		object  string
	}
	want := map[key]bool{
		{"RefundHandler", knowledge.ModalityMust, knowledge.PredicateCalls, "IdempotencyStore"}:    true,
		{"RefundHandler", knowledge.ModalityMustNot, knowledge.PredicateCalls, "DirectBankAPI"}:    true,
		{"RefundHandler", knowledge.ModalityMust, knowledge.PredicateIdempotent, "IdempotencyKey"}: true,
		{"HTTP server", knowledge.ModalityMust, knowledge.Predicate("use"), "the chi router"}:      true,
		{"Payment service", knowledge.ModalityShould, knowledge.Predicate("log"), "every request"}: true,
	}

	if len(claims) != len(want) {
		for _, c := range claims {
			t.Logf("claim: %q %s %s %q (section %q)", c.Subject, c.Modality, c.Predicate, c.Object, c.SectionTitle)
		}
		t.Fatalf("got %d claims, want %d", len(claims), len(want))
	}
	for _, c := range claims {
		k := key{c.Subject, c.Modality, c.Predicate, c.Object}
		if !want[k] {
			t.Errorf("unexpected claim %+v", k)
		}
		if c.DocumentTitle != "ADR 0001: Payment Refund Processing" {
			t.Errorf("document title = %q", c.DocumentTitle)
		}
		if c.DocumentType != "ADR" || c.Workspace != "payments" || c.TenantID != testTenant {
			t.Errorf("metadata not set: %+v", c)
		}
		if c.Status != knowledge.StatusUnverified {
			t.Errorf("new claims must start UNVERIFIED, got %s", c.Status)
		}
		if c.LineStart == 0 || c.LineStart != c.LineEnd {
			t.Errorf("line numbers not set: %d-%d", c.LineStart, c.LineEnd)
		}
		if c.ID == uuid.Nil {
			t.Error("claim ID not set")
		}
	}
}

func TestParseADR_ProvenanceAndConfidence(t *testing.T) {
	path := writeADR(t, paymentADR)
	claims, err := ParseADR(path, testTenant, "payments")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range claims {
		switch {
		case c.Predicate == knowledge.PredicateCalls:
			if c.Provenance != knowledge.ProvenanceExtracted || c.Confidence != 0.95 {
				t.Errorf("backticked call claim: provenance %s confidence %v", c.Provenance, c.Confidence)
			}
		case c.Predicate == knowledge.PredicateIdempotent:
			if c.Provenance != knowledge.ProvenanceExtracted || c.Confidence != 0.90 {
				t.Errorf("idempotency claim: provenance %s confidence %v", c.Provenance, c.Confidence)
			}
		default:
			if c.Provenance != knowledge.ProvenanceInferred || c.Confidence != 0.75 {
				t.Errorf("natural-language claim: provenance %s confidence %v", c.Provenance, c.Confidence)
			}
		}
	}
}

func TestParseADR_LineNumbersPointAtSource(t *testing.T) {
	path := writeADR(t, paymentADR)
	claims, err := ParseADR(path, testTenant, "payments")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range claims {
		if c.Object == "DirectBankAPI" && c.LineStart != 11 {
			t.Fatalf("DirectBankAPI rule is on line 11, parser reported %d", c.LineStart)
		}
	}
}

func TestParseADR_MissingFile(t *testing.T) {
	if _, err := ParseADR(filepath.Join(t.TempDir(), "nope.md"), testTenant, "w"); err == nil {
		t.Fatal("expected an error for a missing file")
	}
}

func TestParseADR_NoNormativeSectionsGivesNoClaims(t *testing.T) {
	path := writeADR(t, "# Notes\n\n- The service must use TLS\n\n## Background\n\n- The API must be fast\n")
	claims, err := ParseADR(path, testTenant, "w")
	if err != nil {
		t.Fatal(err)
	}
	if len(claims) != 0 {
		t.Fatalf("expected no claims outside normative sections, got %d", len(claims))
	}
}

func TestParseADRPublic_RewritesDocumentPath(t *testing.T) {
	path := writeADR(t, paymentADR)
	claims, err := ParseADRPublic(path, "docs/adr/0001.docx", testTenant, "payments")
	if err != nil {
		t.Fatal(err)
	}
	if len(claims) == 0 {
		t.Fatal("expected claims")
	}
	for _, c := range claims {
		if c.DocumentPath != "docs/adr/0001.docx" {
			t.Fatalf("document path = %q, want the original source path", c.DocumentPath)
		}
	}
}

func TestDetectModality(t *testing.T) {
	cases := map[string]knowledge.Modality{
		"X must call Y":             knowledge.ModalityMust,
		"X MUST NOT call Y":         knowledge.ModalityMustNot,
		"X shall not call Y":        knowledge.ModalityMustNot,
		"X cannot call Y":           knowledge.ModalityMustNot,
		"X never calls Y":           knowledge.ModalityMustNot,
		"X requires Y":              knowledge.ModalityMust,
		"X has to call Y":           knowledge.ModalityMust,
		"X should call Y":           knowledge.ModalityShould,
		"X is recommended":          knowledge.ModalityShould,
		"X calls Y":                 "",
		"the mustard must be fresh": knowledge.ModalityMust,
		"customers buy mustard":     "",
	}
	for line, want := range cases {
		if got := detectModality(line); got != want {
			t.Errorf("detectModality(%q) = %q, want %q", line, got, want)
		}
	}
}

func TestExtractNaturalLanguageClaim(t *testing.T) {
	cases := []struct {
		line            string
		subj, pred, obj string
		modality        knowledge.Modality
	}{
		{"The HTTP server MUST use the chi router.", "HTTP server", "use", "the chi router", knowledge.ModalityMust},
		{"The router MUST NOT use the default mux.", "router", "use", "the default mux", knowledge.ModalityMustNot},
		{"SQLModel MUST be a class in models", "SQLModel", "is_a", "class", knowledge.ModalityMust},
		{"Ledger MUST be an append-only table", "Ledger", "is_a", "append-only", knowledge.ModalityMust},
		{"Payments must always use idempotency keys", "Payments", "use", "idempotency keys", knowledge.ModalityMust},
		// Word boundaries: "requirement" is not "require", "shallow" is not "shall".
		{"The requirement handler must call the audit log", "requirement handler", "call", "the audit log", knowledge.ModalityMust},
		{"Shallow copies must not leak secrets", "Shallow copies", "leak", "secrets", knowledge.ModalityMustNot},
		// Rejected shapes.
		{"MUST use the chi router", "", "", "", knowledge.ModalityMust},            // no subject
		{"This must happen soon", "", "", "", knowledge.ModalityMust},              // deictic subject
		{"Investors, auditors must verify it", "", "", "", knowledge.ModalityMust}, // clause, not a noun phrase
		{"The service must comply", "", "", "", knowledge.ModalityMust},            // no object
		{"The service must use a", "", "", "", knowledge.ModalityMust},             // stopword object
		{"The service is fine", "", "", "", ""},                                    // no modal
		// Shapes seen in real ADRs (formancehq/ledger).
		{"The design should therefore batch work with Ledger writes", "design", "batch", "work with Ledger writes", knowledge.ModalityShould},
		{"Shipping EN-1779 itself is separate and must not depend on this migration", "", "", "", knowledge.ModalityMustNot},
		{"The override requires a continuous option-aware path", "", "", "", knowledge.ModalityMust},
	}
	for _, tc := range cases {
		s, p, o := extractNaturalLanguageClaim(tc.line, tc.modality)
		if s != tc.subj || string(p) != tc.pred || o != tc.obj {
			t.Errorf("extractNaturalLanguageClaim(%q) = (%q, %q, %q), want (%q, %q, %q)", tc.line, s, p, o, tc.subj, tc.pred, tc.obj)
		}
	}
}

func TestIsNormativeSection(t *testing.T) {
	for _, s := range []string{"Decision", "Consequences", "Design notes", "Security Policy", "Invariants", "Behaviour"} {
		if !isNormativeSection(s) {
			t.Errorf("%q should be normative", s)
		}
	}
	for _, s := range []string{"Preamble", "Alternatives considered", "Status", "References"} {
		if isNormativeSection(s) {
			t.Errorf("%q should not be normative", s)
		}
	}
}

func TestStripBulletPrefix(t *testing.T) {
	cases := map[string]string{
		"- rule":   "rule",
		"* rule":   "rule",
		"+ rule":   "rule",
		"• rule":   "rule",
		"-   rule": "rule",
		"rule":     "rule",
		"-rule":    "-rule",
		"- ":       "",
	}
	for in, want := range cases {
		if got := stripBulletPrefix(in); got != want {
			t.Errorf("stripBulletPrefix(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestIsValidSubjectAndStopword(t *testing.T) {
	if !isValidSubject("Payment service") || isValidSubject("") || isValidSubject("a, b") ||
		isValidSubject("it") || isValidSubject("one two three four five six seven") ||
		isValidSubject("shipping EN-1779 itself is separate and") || isValidSubject("ledger writes and") {
		t.Fatal("isValidSubject returned an unexpected result")
	}
	if !isStopword(" The ") || isStopword("ledger") {
		t.Fatal("isStopword returned an unexpected result")
	}
}

// agentGuide is shaped like real AGENTS.md files: wrapped bullets, numbered
// invariants with bold labels, prohibitions with no subject, and backticked
// file names and snippets that are not code entities.
const agentGuide = "# Agent guide\n" +
	"\n" +
	"## Go conventions\n" +
	"\n" +
	"- Do not introduce `context.Background()` or `context.TODO()` to bypass context\n" +
	"  propagation. Propagate the caller context.\n" +
	"- Production constructors must receive a `*slog.Logger`; do not fall back to\n" +
	"  `slog.Default()`.\n" +
	"- Never use `panic` in non-test code.\n" +
	"- New `OpenWriteSession` call sites require a justified lifecycle and must\n" +
	"  satisfy `.golangci.yaml` enforcement.\n" +
	"- Impossible states fail loudly: never silently `return nil` or `continue`.\n" +
	"- Do not use `Div` before exact rounding decisions.\n" +
	"\n" +
	"## Non-negotiable invariants\n" +
	"\n" +
	"1. **Ledger writes:** `CheckoutHandler` must call `LedgerClient` before\n" +
	"   returning.\n" +
	"2. **CRITICAL: Never call `session.commit()`**\n" +
	"3. `ReportBuilder` must not import `billing.Internal`.\n" +
	"\n" +
	"## Examples\n" +
	"\n" +
	"- Never call `os.Exit` here.\n"

func TestParseADR_AgentInstructionFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "AGENTS.md")
	if err := os.WriteFile(p, []byte(agentGuide), 0o600); err != nil {
		t.Fatal(err)
	}
	claims, err := ParseADR(p, testTenant, "w")
	if err != nil {
		t.Fatal(err)
	}
	type key struct {
		subject string
		mod     knowledge.Modality
		pred    knowledge.Predicate
		object  string
	}
	any := knowledge.SubjectAnyCode
	want := map[key]bool{
		{any, knowledge.ModalityMustNot, knowledge.PredicateCalls, "context.Background"}:             true,
		{any, knowledge.ModalityMustNot, knowledge.PredicateCalls, "context.TODO"}:                   true,
		{any, knowledge.ModalityMustNot, knowledge.PredicateCalls, "slog.Default"}:                   true,
		{any, knowledge.ModalityMustNot, knowledge.PredicateCalls, "panic"}:                          true,
		{any, knowledge.ModalityMustNot, knowledge.PredicateCalls, "session.commit"}:                 true,
		{"CheckoutHandler", knowledge.ModalityMust, knowledge.PredicateCalls, "LedgerClient"}:        true,
		{"ReportBuilder", knowledge.ModalityMustNot, knowledge.PredicateImports, "billing.Internal"}: true,
	}
	got := map[key]bool{}
	for _, c := range claims {
		k := key{c.Subject, c.Modality, c.Predicate, c.Object}
		got[k] = true
		if !want[k] {
			t.Errorf("unexpected claim %+v (from %q)", k, c.RawStatement)
		}
		if k.subject == "CheckoutHandler" && (c.LineStart != 17 || c.LineEnd != 18) {
			t.Errorf("wrapped item should span lines 17-18, got %d-%d", c.LineStart, c.LineEnd)
		}
	}
	for k := range want {
		if !got[k] {
			t.Errorf("missing claim %+v", k)
		}
	}
}

func TestCodeIdentifiersSkipsFilesAndSnippets(t *testing.T) {
	syms := codeIdentifiers("use `slog.Default()`, not `flake.lock`, `.golangci.yaml`, `return nil`, `pkg/x.Y` or `*slog.Logger`")
	if len(syms) != 1 || syms[0].name != "slog.Default" {
		t.Fatalf("want only slog.Default, got %+v", syms)
	}
}

// From saleor/saleor AGENTS.md: the "e.g." inside the parentheses used to
// end the sentence, so the prohibition and its examples were never joined.
func TestParseADR_AbbreviationDoesNotSplitRule(t *testing.T) {
	doc := "# Agent guide\n\n## Code style\n\n- Do not use Django signals (e.g. `post_save`, `pre_delete`, `@receiver`). Call the relevant logic explicitly instead.\n"
	p := filepath.Join(t.TempDir(), "AGENTS.md")
	if err := os.WriteFile(p, []byte(doc), 0o600); err != nil {
		t.Fatal(err)
	}
	claims, err := ParseADR(p, testTenant, "w")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, c := range claims {
		if c.Modality == knowledge.ModalityMustNot && c.Subject == knowledge.SubjectAnyCode {
			got[c.Object] = true
		}
	}
	if !got["post_save"] || !got["pre_delete"] {
		t.Fatalf("expected MUST_NOT rules for post_save and pre_delete, got %+v", claims)
	}
}

// A modal outside the span between two code names does not make a rule
// about them. Seen in openmeterio/openmeter api/spec/AGENTS.md: "the AIP
// spec uses `unknown`, never `any`" became "`any` MUST_NOT CALLS `unknown`".
func TestParseADR_ModalMustSitBetweenNames(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "AGENTS.md")
	body := "# Spec\n\n" +
		"The check is vacuous when either side is `any` (the AIP spec uses `unknown`, never `any`, so no field hits it).\n\n" +
		"- `CheckoutHandler` must not call `BankClient` directly.\n"
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	claims, err := ParseADR(p, uuid.New(), "ws")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range claims {
		if c.Subject == "any" || c.Object == "unknown" {
			t.Errorf("descriptive sentence became a rule: %s %s %s %s", c.Subject, c.Modality, c.Predicate, c.Object)
		}
	}
	found := false
	for _, c := range claims {
		if c.Subject == "CheckoutHandler" && c.Modality == knowledge.ModalityMustNot && c.Object == "BankClient" {
			found = true
		}
	}
	if !found {
		t.Errorf("real rule missing; got %+v", claims)
	}
}

// Plain-English rules whose subject or object is a whole clause are not
// kept. Seen in polarsource/polar ADRs: "Reserve 422 for request-payload
// validation" MUST_NOT "re-raise" ..., and an object of 40 words.
func TestParseADR_PlainRulesStayShort(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "0002-errors.md")
	body := "# ADR-0002: Errors\n\n## Decision\n\n" +
		"Reserve 422 for request-payload validation and never re-raise a business error as a validation error.\n\n" +
		"KMS cannot rotate it — automatic rotation covers only symmetric encryption keys whose material AWS generates, and asymmetric keys are excluded.\n\n" +
		"Output schemas must not include default values.\n"
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	claims, err := ParseADR(p, uuid.New(), "ws")
	if err != nil {
		t.Fatal(err)
	}
	var kept []string
	for _, c := range claims {
		kept = append(kept, c.Subject+" | "+c.Object)
		if len(c.Subject) > 40 || len(c.Object) > 60 {
			t.Errorf("clause kept as a rule: %q %s %q", c.Subject, c.Predicate, c.Object)
		}
	}
	found := false
	for _, c := range claims {
		if c.Subject == "Output schemas" {
			found = true
		}
	}
	if !found {
		t.Errorf("short plain rule dropped; kept %v", kept)
	}
}

// What to use instead is not prohibited. trigger.dev's task skill says
// "Never use `node-fetch` - Use the built-in `fetch` function"; Garuda read
// it as "no code may call fetch".
func TestParseADR_ProhibitionStopsAtClauseBreak(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "SKILL.md")
	body := "# Tasks\n\n" +
		"1. **Never use `node-fetch`** - Use the built-in `fetch` function\n" +
		"2. Never use `@trigger.dev/sdk/v3` or deprecated `client.defineJob` pattern\n" +
		"3. Do not call `oldClient`; prefer `newClient`.\n"
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	claims, err := ParseADR(p, uuid.New(), "ws")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, c := range claims {
		got[c.Object] = true
	}
	if got["fetch"] || got["newClient"] {
		t.Errorf("the recommended replacement became a prohibition: %v", got)
	}
	if !got["client.defineJob"] || !got["oldClient"] {
		t.Errorf("real prohibitions missing: %v", got)
	}
}

// A backticked name followed by "field", "column" or the like is data, not a
// function. saleor's AGENTS.md says "Don't use the `id` DB field in Django
// models"; Garuda read it as "no code may call id" and matched
// `id.isdigit()` in a resolver.
func TestParseADR_DataNameIsNotACallRule(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "AGENTS.md")
	body := "# Code style\n\n" +
		"Don't use the `id` DB field in Django models, instead use `pk` when referencing the object ID.\n\n" +
		"Never read the `legacy_mode` flag directly.\n\n" +
		"- **NEVER use** `styles`(v8) or `sx`(v6) props.\n\n" +
		"Do not use the removed `activeIndex` prop to control highlighting.\n\n" +
		"Do not call `panic`, `log.Fatal` or `os.Exit` in handlers.\n\n" +
		"Do not call `os.Exit` in library code.\n"
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	claims, err := ParseADR(p, uuid.New(), "ws")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, c := range claims {
		got[c.Object] = true
	}
	if got["id"] || got["pk"] || got["legacy_mode"] || got["styles"] || got["sx"] || got["activeIndex"] {
		t.Errorf("a data name became a call rule: %v", got)
	}
	if !got["os.Exit"] || !got["panic"] || !got["log.Fatal"] {
		t.Errorf("the call rule was lost: %v", got)
	}
}
