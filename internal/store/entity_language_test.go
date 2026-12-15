// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package store

import "testing"

func TestStoredEntityLanguage(t *testing.T) {
	cases := []struct{ language, file, want string }{
		{"", "internal/store/postgres.go", "go"},
		{"", "/abs/path/main.go", "go"},
		{"typescript", "web/app.ts", "typescript"},
		{"python", "scripts/tool.py", "python"},
		{"", "web/app.ts", ""},
		{"", "notes.gold", ""},
		{"java", "src/Main.java", "java"},
	}
	for _, c := range cases {
		if got := storedEntityLanguage(c.language, c.file); got != c.want {
			t.Errorf("storedEntityLanguage(%q, %q) = %q, want %q", c.language, c.file, got, c.want)
		}
	}
}
