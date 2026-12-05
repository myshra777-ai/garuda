// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package knowledge

import "testing"

func TestRuleScopeDir(t *testing.T) {
	cases := map[string]string{
		"AGENTS.md":                         "",
		"CLAUDE.md":                         "",
		"clients/AGENTS.md":                 "clients",
		"server/AGENTS.md":                  "server",
		"server/polar/backoffice/AGENTS.md": "server/polar/backoffice",
		".agents/skills/e2e/SKILL.md":       "",
		".claude/CLAUDE.md":                 "",
		"sandboxes/data-apps/template/.claude/skills/reusable-visualization/SKILL.md": "sandboxes/data-apps/template",
		"docs/adr/0001-x.md":                "",
		"adr/0006-migration.md":             "",
		"api/spec/AGENTS.md":                "api/spec",
		"/abs/path/AGENTS.md":               "",
		"../outside/AGENTS.md":              "",
		"":                                  "",
	}
	for in, want := range cases {
		if got := ruleScopeDir(in); got != want {
			t.Errorf("ruleScopeDir(%q) = %q, want %q", in, got, want)
		}
	}
}
