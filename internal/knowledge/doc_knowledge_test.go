// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package knowledge

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExtractStructuredKnowledge_MarkdownAPIAndADRConstants(t *testing.T) {
	dir := t.TempDir()
	apiDoc := filepath.Join(dir, "context.md")
	apiContent := `# Context

Each request creates a Context delegating req/res.

## ctx.cookies.set(name, value, [options])

Set cookie using Keygrip signatures when signed is true (uses .sig suffix).
Setting ctx.status configures res.statusCode via res.writeHead and res.end.
`
	if err := os.WriteFile(apiDoc, []byte(apiContent), 0644); err != nil {
		t.Fatal(err)
	}
	items, err := ExtractStructuredKnowledge(apiDoc, "docs/api/context.md", "abc123")
	if err != nil {
		t.Fatalf("ExtractStructuredKnowledge apiDoc failed: %v", err)
	}
	if len(items) < 2 {
		t.Fatalf("expected >= 2 sections, got %d", len(items))
	}
	for _, it := range items {
		if it.Normative {
			t.Fatalf("structural doc item unexpectedly marked Normative=true: %+v", it)
		}
		if it.RepoRevision != "abc123" {
			t.Fatalf("expected repo_revision abc123, got %q", it.RepoRevision)
		}
	}
	foundCookies := false
	for _, it := range items {
		if strings.Contains(it.SectionHeading, "ctx.cookies.set") {
			foundCookies = true
			if !strings.Contains(it.Summary, "Keygrip") || !strings.Contains(it.Summary, ".sig") ||
				!strings.Contains(it.Summary, "res.statusCode") || !strings.Contains(it.Summary, "res.writeHead") || !strings.Contains(it.Summary, "res.end") {
				t.Fatalf("missing expected API summary details in %q", it.Summary)
			}
		}
	}
	if !foundCookies {
		t.Fatalf("did not extract ctx.cookies.set section")
	}

	adrDoc := filepath.Join(dir, "0002-merkle.md")
	adrContent := `# ADR 0002: Merkle Integrity Layer

## Genesis Constants

- Domain separation prefix: ` + "`GARUDA_CHAIN_GENESIS_V1`" + `
- Canonical fixed timestamp: ` + "`2026-09-11T00:00:00Z`" + `
- Hash algorithm: SHA256 inside ` + "`internal/merkle`" + `
`
	if err := os.WriteFile(adrDoc, []byte(adrContent), 0644); err != nil {
		t.Fatal(err)
	}
	adrItems, err := ExtractStructuredKnowledge(adrDoc, "docs/adr/0002-merkle.md", "def456")
	if err != nil {
		t.Fatalf("ExtractStructuredKnowledge adrDoc failed: %v", err)
	}
	joinedRefs := ""
	for _, it := range adrItems {
		if it.Normative {
			t.Fatalf("ADR structural item must remain Normative=false")
		}
		joinedRefs += " " + strings.Join(it.CodeRefs, " ")
	}
	for _, want := range []string{"GARUDA_CHAIN_GENESIS_V1", "2026-09-11T00:00:00Z", "internal/merkle"} {
		if !strings.Contains(joinedRefs, want) {
			t.Fatalf("expected constant/ref %q in CodeRefs (%q)", want, joinedRefs)
		}
	}
}

func TestExtractStructuredKnowledge_YAMLAndJSON(t *testing.T) {
	dir := t.TempDir()
	yamlFile := filepath.Join(dir, "policy.yaml")
	if err := os.WriteFile(yamlFile, []byte("version: v1\nservice:\n  owner: platform-security\n"), 0644); err != nil {
		t.Fatal(err)
	}
	yItems, err := ExtractStructuredKnowledge(yamlFile, "policy.yaml", "rev1")
	if err != nil || len(yItems) < 2 {
		t.Fatalf("expected YAML items, got err=%v len=%d", err, len(yItems))
	}
	for _, it := range yItems {
		if it.Normative || it.FactKind != "yaml_key" {
			t.Fatalf("unexpected YAML item: %+v", it)
		}
	}

	jsonFile := filepath.Join(dir, "manifest.json")
	if err := os.WriteFile(jsonFile, []byte(`{"name":"demo","scripts":{"build":"go build ./cmd/garuda"}}`), 0644); err != nil {
		t.Fatal(err)
	}
	jItems, err := ExtractStructuredKnowledge(jsonFile, "manifest.json", "rev1")
	if err != nil || len(jItems) < 2 {
		t.Fatalf("expected JSON items, got err=%v len=%d", err, len(jItems))
	}
	for _, it := range jItems {
		if it.Normative || it.FactKind != "json_key" {
			t.Fatalf("unexpected JSON item: %+v", it)
		}
	}
}
