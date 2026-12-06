// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package markdown

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/google/uuid"
	"github.com/myshra777-ai/garuda/internal/knowledge"
)

// Sentences from real instruction files (polar, medusa, openmeter,
// hatchet, formance, lightdash) and what each protects.
func TestProtectedPaths(t *testing.T) {
	cases := []struct {
		sentence string
		want     []string
	}{
		{"Never edit `sdk/python/`, `sdk/typescript/`, or `server/packages/sdk/` directly.",
			[]string{"sdk/python/", "sdk/typescript/", "server/packages/sdk/"}},
		{"Never hand-edit `generated/` — regenerate.", []string{"generated/"}},
		{"Do not hand-edit `src/theme/**`;", []string{"src/theme/**"}},
		{"Never edit generated files manually (`api/openapi.yaml`, `api/client/`, `api/*.gen.go`)",
			[]string{"api/openapi.yaml", "api/client/", "api/*.gen.go"}},
		// Names in parentheses after a path describe what it holds.
		{"Never hand-edit, add, or rename files in `src/components/` (icons, `index.ts`, `__tests__/`).",
			[]string{"src/components/"}},
		// "any `x/`" is anywhere in the tree.
		{"Never touch any `package.json`, any `migrations/` directory, `.github/`, `yarn.lock`, or `.env*`.",
			[]string{"**/package.json", "**/migrations/", ".github/", "yarn.lock", ".env*"}},
		// What to do instead is not protected.
		{"Never edit `sdk/typescript/` directly; change the template in `sdk/generator/` instead.",
			[]string{"sdk/typescript/"}},

		// Not protected-path rules.
		{"Don't update the documentation under `www/` when you change code in `packages/`.", nil},
		{"Never modify `tag := \"antithesis\"` in `tests/antithesis/*/Justfile`.", nil},
		{"Never hand-edit generated `.mdx`;", nil},
		{"never read files in `packages/formula-tests/`", nil},
		{"Do not call `session.commit()`.", nil},
		{"Never edit the migration file by hand.", nil},
	}
	for _, c := range cases {
		if got := protectedPaths(c.sentence); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q\n got  %q\n want %q", c.sentence, got, c.want)
		}
	}
}

func TestParseADR_ProtectedPathClaims(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "AGENTS.md")
	doc := "# Repo\n\n## Architecture\n\n**Never edit `sdk/python/` or `sdk/typescript/` directly.** The release regenerates them.\n\n- Do not call `session.commit()`.\n"
	if err := os.WriteFile(p, []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	claims, err := ParseADR(p, uuid.Nil, "ws")
	if err != nil {
		t.Fatal(err)
	}
	var got [][3]string
	for _, c := range claims {
		got = append(got, [3]string{c.Subject, string(c.Predicate), c.Object})
	}
	want := [][3]string{
		{knowledge.SubjectAnyCode, "MODIFIES", "sdk/python/"},
		{knowledge.SubjectAnyCode, "MODIFIES", "sdk/typescript/"},
		{knowledge.SubjectAnyCode, "CALLS", "session.commit"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for _, c := range claims[:2] {
		if c.Modality != knowledge.ModalityMustNot {
			t.Errorf("%s: modality %s, want MUST_NOT", c.Object, c.Modality)
		}
	}
}
