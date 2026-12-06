// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package knowledge

import "testing"

func TestMatchesProtectedPath(t *testing.T) {
	cases := []struct {
		doc, pattern, file string
		want               bool
	}{
		{"AGENTS.md", "sdk/python/", "sdk/python/polar_sdk/models.py", true},
		{"AGENTS.md", "sdk/python/", "sdk/pythonista/x.py", false},
		{"AGENTS.md", "sdk/generator/", "sdk/python/x.py", false},
		{"AGENTS.md", "api/v3/client", "api/v3/client/index.ts", true},
		{"AGENTS.md", "api/v3/client", "api/v3/clientele.ts", false},
		{"AGENTS.md", "api/openapi.yaml", "api/openapi.yaml", true},
		{"AGENTS.md", "api/openapi.yaml", "api/openapi.yaml.bak", false},
		{"AGENTS.md", "api/*.gen.go", "api/server.gen.go", true},
		{"AGENTS.md", "api/*.gen.go", "api/v3/server.gen.go", false},
		{"AGENTS.md", "**/migrations/", "packages/modules/order/src/migrations/Migration1.ts", true},
		{"AGENTS.md", "**/package.json", "package.json", true},
		{"AGENTS.md", ".env*", ".env.local", true},
		{"AGENTS.md", "frontend/docs/pages/**", "frontend/docs/pages/a/b.mdx", true},
		// A one-directory pattern in a nested file is relative to that file.
		{"www/apps/api-reference/CLAUDE.md", "generated/", "www/apps/api-reference/generated/x.json", true},
		{"www/apps/api-reference/CLAUDE.md", "generated/", "generated/x.json", false},
		// A longer one may be written from the repository root.
		{"packages/design-system/ui-preset/AGENTS.md", "src/theme/**", "packages/design-system/ui-preset/src/theme/colors.ts", true},
		// Files in agent-config folders describe the whole repository.
		{".agents/skills/api/SKILL.md", "api/client/", "api/client/go/client.go", true},
		{"AGENTS.md", "sdk/python/", "", false},
	}
	for _, c := range cases {
		if got := MatchesProtectedPath(c.doc, c.pattern, c.file); got != c.want {
			t.Errorf("MatchesProtectedPath(%q, %q, %q) = %v, want %v", c.doc, c.pattern, c.file, got, c.want)
		}
	}
}

func TestIsTaskScopedDoc(t *testing.T) {
	if !IsTaskScopedDoc(".claude/skills/fixing-bugs/SKILL.md") || IsTaskScopedDoc("AGENTS.md") {
		t.Fatal("SKILL.md files are task-scoped; AGENTS.md is not")
	}
}
