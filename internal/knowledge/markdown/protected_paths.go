// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package markdown

import (
	"regexp"
	"strings"
)

// A protected-path rule forbids changing files rather than calling code:
// "Never edit `sdk/python/`, `sdk/typescript/`, or `server/packages/sdk/`
// directly" (polar AGENTS.md). Such a rule cannot be checked against a
// repository snapshot, only against a change, so Garuda checks it on every
// diff it is asked to judge.
var (
	protectVerbRegex = regexp.MustCompile(`(?i)^(?:[a-z]+:\s*)?(?:do not|don't|never|must not)\s+(?:directly\s+|manually\s+)?(?:edit|modify|change|touch|hand-edit|write to|commit changes to)\b`)
	// pathSpanRegex is a backticked span that names files: it has a
	// slash or a glob, and no spaces.
	pathSpanRegex = regexp.MustCompile(`^[A-Za-z0-9_.@*{}\-]+(?:/[A-Za-z0-9_.@*{}\-]*)+$|^[A-Za-z0-9_.@\-]*\*[A-Za-z0-9_.*\-]*$`)
	// protectTailRegex is what may follow the paths without making the
	// rule conditional: "directly", "by hand", "manually".
	protectTailRegex = regexp.MustCompile(`(?i)^[\s,)]*(?:directly|by hand|manually|yourself)\b`)
	// anyBeforeRegex is "any" right before a name: "any `migrations/`".
	anyBeforeRegex = regexp.MustCompile(`(?i)\bany\s*$`)
)

// isFileName is a bare file name with a known extension (`yarn.lock`,
// `package.json`) or a dot-file glob (`.env*`).
func isFileName(s string) bool {
	if strings.ContainsAny(s, " /") {
		return false
	}
	if dot := strings.LastIndex(s, "."); dot > 0 && fileExtensions[strings.ToLower(s[dot+1:])] {
		return true
	}
	// A dot-file (`.npmrc`, `.env*`), not a bare extension: "Never
	// hand-edit generated `.mdx`" names a kind of file, not a path.
	if !strings.HasPrefix(s, ".") || len(s) < 2 {
		return false
	}
	ext := strings.ToLower(strings.TrimRight(s[1:], "*"))
	return !fileExtensions[ext] && !docExtensions[ext]
}

var docExtensions = map[string]bool{"mdx": true, "rst": true, "html": true, "css": true, "jsx": true, "tsx": true, "java": true, "rb": true, "rs": true, "cs": true, "kt": true, "swift": true, "vue": true, "svelte": true}

// protectedPaths returns the paths a "never edit `X/`" sentence protects, or
// nil when the sentence is not such a rule or applies only in a situation
// ("Don't update `www/` when you change code in `packages/`").
func protectedPaths(sentence string) []string {
	loc := protectVerbRegex.FindStringIndex(sentence)
	if loc == nil {
		return nil
	}
	clauseEnd := len(sentence)
	if m := protectClauseBreak.FindStringIndex(sentence[loc[1]:]); m != nil {
		clauseEnd = loc[1] + m[0]
	}
	var paths []string
	lastEnd := loc[1]
	for _, b := range backtickRegex.FindAllStringSubmatchIndex(sentence, -1) {
		if b[0] < loc[1] || b[1] > clauseEnd {
			continue
		}
		raw := strings.TrimSpace(sentence[b[2]:b[3]])
		isPath := pathSpanRegex.MatchString(raw) || isFileName(raw)
		// "Never modify `tag := ...` in `tests/x/Justfile`" protects a line
		// in the file, not the file: the first name after the verb must be
		// the path.
		if len(paths) == 0 && !isPath {
			return nil
		}
		// "`src/components/` (icons, `index.ts`, `__tests__/`)": names in
		// parentheses describe what the path holds.
		if len(paths) > 0 && strings.Count(sentence[lastEnd:b[0]], "(") > strings.Count(sentence[lastEnd:b[0]], ")") {
			continue
		}
		if !isPath || strings.Contains(raw, "..") || strings.HasPrefix(raw, "/") {
			continue
		}
		raw = strings.TrimPrefix(raw, "./")
		// "Never touch any `migrations/` directory": anywhere in the tree.
		if anyBeforeRegex.MatchString(sentence[loc[1]:b[0]]) && !strings.HasPrefix(raw, "**/") {
			raw = "**/" + raw
		}
		paths = append(paths, raw)
		lastEnd = b[1]
	}
	if len(paths) == 0 {
		return nil
	}
	tail := sentence[lastEnd:clauseEnd]
	if !protectTailRegex.MatchString(tail) && conditionalTailRegex.MatchString(tail) {
		return nil
	}
	return paths
}

// protectClauseBreak ends the part of a sentence a protected-path rule
// covers: what to do instead is not protected ("change the template in
// `sdk/generator/` ... then regenerate").
var protectClauseBreak = regexp.MustCompile(`(?i)\s[-–—]\s|;|:\s|\b(?:instead|use|change|edit|update|run|regenerate)\b`)
