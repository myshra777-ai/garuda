// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package analyzer

import (
	"bufio"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// LinguistGenerated reads the repository root's .gitattributes and returns a
// matcher for the paths it marks `linguist-generated` (GitHub's own way of
// saying "generated, hide from diffs and language stats"). polarsource/polar
// marks sdk/python/** and sdk/typescript/** this way; without it the
// generated SDK's helpers ranked as the repository's riskiest code. It
// returns nil when the file is missing or marks nothing.
func LinguistGenerated(root string) func(relPath string) bool {
	f, err := os.Open(filepath.Join(root, ".gitattributes"))
	if err != nil {
		return nil
	}
	defer f.Close()
	var include, exclude []*regexp.Regexp
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 || strings.HasPrefix(fields[0], "!") {
			continue
		}
		for _, attr := range fields[1:] {
			switch attr {
			case "linguist-generated", "linguist-generated=true":
				if re := gitattrPattern(fields[0]); re != nil {
					include = append(include, re)
				}
			case "-linguist-generated", "linguist-generated=false":
				if re := gitattrPattern(fields[0]); re != nil {
					exclude = append(exclude, re)
				}
			}
		}
	}
	if len(include) == 0 {
		return nil
	}
	return func(rel string) bool {
		rel = strings.TrimPrefix(filepath.ToSlash(rel), "./")
		// Later lines win in .gitattributes; an explicit "not generated"
		// anywhere is treated as winning, which errs toward indexing code.
		for _, re := range exclude {
			if re.MatchString(rel) {
				return false
			}
		}
		for _, re := range include {
			if re.MatchString(rel) {
				return true
			}
		}
		return false
	}
}

// gitattrPattern converts a .gitattributes path pattern to a regexp. A
// pattern with no slash matches a file name at any depth; "dir/**" matches
// everything under dir.
func gitattrPattern(p string) *regexp.Regexp {
	anchored := strings.Contains(strings.TrimSuffix(p, "/"), "/")
	p = strings.TrimPrefix(p, "/")
	var b strings.Builder
	b.WriteString("^")
	if !anchored {
		b.WriteString("(?:.*/)?")
	}
	for i := 0; i < len(p); i++ {
		c := p[i]
		switch {
		case strings.HasPrefix(p[i:], "**/"):
			b.WriteString("(?:.*/)?")
			i += 2
		case strings.HasPrefix(p[i:], "/**") && i+3 == len(p):
			b.WriteString("/.*")
			i += 2
		case strings.HasPrefix(p[i:], "**"):
			b.WriteString(".*")
			i++
		case c == '*':
			b.WriteString("[^/]*")
		case c == '?':
			b.WriteString("[^/]")
		default:
			b.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
	// A directory name matches everything inside it.
	b.WriteString("(?:/.*)?$")
	re, err := regexp.Compile(b.String())
	if err != nil {
		return nil
	}
	return re
}

// MarkLinguistGenerated sets Generated on entities in files the repository's
// .gitattributes marks linguist-generated, and returns how many it marked.
func MarkLinguistGenerated(root string, r *Result) int {
	if r == nil {
		return 0
	}
	match := LinguistGenerated(root)
	if match == nil {
		return 0
	}
	n := 0
	for i := range r.Entities {
		e := &r.Entities[i]
		if e.Generated || e.File == "" {
			continue
		}
		rel := e.File
		if filepath.IsAbs(rel) {
			if rr, err := filepath.Rel(root, rel); err == nil {
				rel = rr
			}
		}
		if strings.HasPrefix(rel, "..") {
			continue
		}
		if match(rel) {
			e.Generated = true
			n++
		}
	}
	return n
}
