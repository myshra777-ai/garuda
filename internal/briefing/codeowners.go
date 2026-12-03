// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package briefing

import (
	"bufio"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// CodeownerRule represents a single parsed line from a GitHub-compatible CODEOWNERS file.
type CodeownerRule struct {
	Pattern string
	Owners  []string
}

// Codeowners holds parsed ownership rules loaded from .github/CODEOWNERS, CODEOWNERS, or docs/CODEOWNERS.
type Codeowners struct {
	SourcePath string
	Rules      []CodeownerRule
}

// LoadCodeowners searches standard CODEOWNERS locations under repoDir.
// Returns an empty Codeowners (with SourcePath == "") if no file is found.
func LoadCodeowners(repoDir string) *Codeowners {
	co := &Codeowners{}
	if strings.TrimSpace(repoDir) == "" {
		return co
	}
	candidates := []string{
		filepath.Join(repoDir, ".github", "CODEOWNERS"),
		filepath.Join(repoDir, "CODEOWNERS"),
		filepath.Join(repoDir, "docs", "CODEOWNERS"),
	}
	for _, c := range candidates {
		f, err := os.Open(c)
		if err != nil {
			continue
		}
		defer f.Close()
		co.SourcePath = c
		scanner := bufio.NewScanner(f)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			fields := strings.Fields(line)
			if len(fields) < 2 {
				continue
			}
			var owners []string
			for _, tok := range fields[1:] {
				if strings.HasPrefix(tok, "#") {
					break
				}
				owners = append(owners, tok)
			}
			if len(owners) > 0 {
				co.Rules = append(co.Rules, CodeownerRule{
					Pattern: fields[0],
					Owners:  owners,
				})
			}
		}
		return co
	}
	return co
}

// Match returns the owners for a repository-relative forward-slash path using
// GitHub CODEOWNERS last-matching-rule precedence.
func (c *Codeowners) Match(relPath string) []string {
	if c == nil || len(c.Rules) == 0 || strings.TrimSpace(relPath) == "" {
		return nil
	}
	clean := strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(relPath)), "./")
	clean = strings.TrimPrefix(clean, "/")

	var matched []string
	for _, r := range c.Rules {
		if matchCodeownerPattern(r.Pattern, clean) {
			matched = r.Owners
		}
	}
	return matched
}

func matchCodeownerPattern(pattern, relPath string) bool {
	p := strings.TrimSpace(pattern)
	if p == "" {
		return false
	}
	if p == "*" || p == "/*" || p == "**" {
		return true
	}

	anchored := strings.HasPrefix(p, "/")
	p = strings.TrimPrefix(p, "/")

	// Directory prefix pattern: "internal/store/" matches any file underneath.
	if strings.HasSuffix(p, "/") {
		dir := strings.TrimSuffix(p, "/")
		if anchored {
			return relPath == dir || strings.HasPrefix(relPath, dir+"/")
		}
		return relPath == dir || strings.HasPrefix(relPath, dir+"/") || strings.Contains(relPath, "/"+dir+"/")
	}

	// Trailing wildcard directory pattern: "internal/store/*" or "internal/**"
	if strings.HasSuffix(p, "/**") {
		prefix := strings.TrimSuffix(p, "/**")
		return relPath == prefix || strings.HasPrefix(relPath, prefix+"/")
	}
	if strings.HasSuffix(p, "/*") {
		prefix := strings.TrimSuffix(p, "/*")
		if strings.HasPrefix(relPath, prefix+"/") {
			rest := strings.TrimPrefix(relPath, prefix+"/")
			return !strings.Contains(rest, "/")
		}
		return false
	}

	// Exact or glob match against full path or basename (when unanchored and no slash).
	if !anchored && !strings.Contains(p, "/") {
		if ok, _ := path.Match(p, path.Base(relPath)); ok {
			return true
		}
	}
	if ok, _ := path.Match(p, relPath); ok {
		return true
	}
	if strings.HasPrefix(relPath, p+"/") {
		return true
	}
	return false
}

// NormalizeServiceName derives a concise, human-readable service or subsystem name
// from a Go import path, Python module path, or repository-relative file path.
// Example:
//
//	"github.com/myshra777-ai/garuda/cmd/garuda-mcp" -> "cmd/garuda-mcp"
//	"github.com/myshra777-ai/garuda/internal/store" -> "internal/store"
//	"services/payments/refund.py"                   -> "services/payments"
func NormalizeServiceName(pkg, filePath string) string {
	raw := strings.TrimSpace(pkg)
	if raw != "" {
		// Strip standard Go module host/org/repo prefix when present.
		parts := strings.Split(raw, "/")
		if len(parts) >= 4 && strings.Contains(parts[0], ".") {
			parts = parts[3:]
		}
		if len(parts) >= 2 {
			// Group by top 2 path segments (e.g., cmd/garuda-api, internal/store, pkg/auth).
			return parts[0] + "/" + parts[1]
		}
		return strings.Join(parts, "/")
	}

	fp := strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(filePath)), "./")
	fp = strings.TrimPrefix(fp, "/")
	if fp == "" {
		return "(root)"
	}
	dir := path.Dir(fp)
	if dir == "." || dir == "" {
		return "(root)"
	}
	parts := strings.Split(dir, "/")
	if len(parts) >= 2 {
		return parts[0] + "/" + parts[1]
	}
	return parts[0]
}

// SortedKeysDesc returns map keys sorted by count descending, then alphabetically.
func SortedKeysDesc(counts map[string]int, limit int) []string {
	type kv struct {
		k string
		v int
	}
	list := make([]kv, 0, len(counts))
	for k, v := range counts {
		if strings.TrimSpace(k) == "" {
			continue
		}
		list = append(list, kv{k: k, v: v})
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].v != list[j].v {
			return list[i].v > list[j].v
		}
		return list[i].k < list[j].k
	})
	if limit > 0 && len(list) > limit {
		list = list[:limit]
	}
	out := make([]string, 0, len(list))
	for _, item := range list {
		out = append(out, item.k)
	}
	return out
}
