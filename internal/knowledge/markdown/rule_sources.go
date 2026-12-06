// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package markdown

import (
	"path"
	"strings"
)

// ruleDocSkipDirs are directories whose documents are not the project's own
// current rules: dependencies, build output, test fixtures and examples.
var ruleDocSkipDirs = map[string]bool{
	".git": true, "node_modules": true, "vendor": true, ".garuda": true,
	"third_party": true, "third-party": true, "dist": true, "build": true,
	"testdata": true, "fixtures": true, "__fixtures__": true, "__tests__": true,
	"examples": true, "example": true, "samples": true, ".venv": true, "venv": true,
	"site-packages": true, "__pycache__": true, ".next": true, "coverage": true,
}

// SkipRuleDocDir reports whether a directory (by name) is left out when
// looking for a project's rules documents. Both `garuda docs ingest` and
// the dashboard's repository ingest use it, so they read the same files.
func SkipRuleDocDir(name string) bool {
	return ruleDocSkipDirs[strings.ToLower(name)]
}

// Files that record what changed, not what must hold: a changelog quotes old
// rules and bug reports as history.
var (
	nonRuleDocPrefixes = []string{"changelog", "release_notes", "release-notes", "releasenotes", "relnotes",
		// llms.txt / llms-full.txt: the docs site concatenated for LLMs,
		// generated from pages that are read on their own.
		"llms.", "llms-"}
	nonRuleDocNames = map[string]bool{"changes": true, "history": true, "news": true}
)

// IsNonRuleDoc reports whether a document (slash-separated path relative to
// the repository root) is history rather than rules: changelogs, release
// notes, and anything under a history/ or changelog/ folder.
func IsNonRuleDoc(rel string) bool {
	rel = strings.ToLower(strings.ReplaceAll(rel, "\\", "/"))
	base := path.Base(rel)
	for _, p := range nonRuleDocPrefixes {
		if strings.HasPrefix(base, p) {
			return true
		}
	}
	if nonRuleDocNames[strings.TrimSuffix(base, path.Ext(base))] {
		return true
	}
	for _, seg := range strings.Split(path.Dir(rel), "/") {
		switch seg {
		case "history", "changelog", "changelogs", "release-notes", "releases":
			return true
		}
	}
	return false
}
