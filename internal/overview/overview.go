// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

// Package overview implements P6 Company Brain (`garuda overview`): a fast,
// human- and agent-readable architectural summary of a repository or workspace,
// including service boundaries, language mix, API contract surface, governing
// docs, and an executive Meeting Mode output.
package overview

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/myshra777-ai/garuda/internal/briefing"
	"github.com/myshra777-ai/garuda/internal/contract"
	"github.com/myshra777-ai/garuda/internal/impact"
)

// ModuleStat summarizes one top-level package/module directory.
type ModuleStat struct {
	Path      string `json:"path"`
	FileCount int    `json:"file_count"`
}

// Report is the structured output of `garuda overview`.
type Report struct {
	Repository      string                    `json:"repository"`
	RepoPath        string                    `json:"repo_path"`
	GeneratedAt     string                    `json:"generated_at"`
	Languages       map[string]int            `json:"languages"`
	TotalCodeFiles  int                       `json:"total_code_files"`
	TopModules      []ModuleStat              `json:"top_modules"`
	Services        []string                  `json:"services,omitempty"`
	Owners          []string                  `json:"owners,omitempty"`
	GoverningDocs   []string                  `json:"governing_docs,omitempty"`
	ContractSummary *contract.ContractSummary `json:"contract_summary,omitempty"`
}

var skipOverviewDirs = map[string]bool{
	".git": true, "node_modules": true, "vendor": true, "dist": true,
	"build": true, "testdata": true, ".garuda": true, ".next": true,
	"__pycache__": true, ".venv": true,
}

// Build scans a repository directory to produce an immediate architectural overview.
func Build(repoPath string) (*Report, error) {
	absRoot, err := filepath.Abs(repoPath)
	if err != nil {
		return nil, err
	}
	r := &Report{
		Repository:  filepath.Base(absRoot),
		RepoPath:    absRoot,
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		Languages:   map[string]int{},
	}

	modCounts := map[string]int{}
	_ = filepath.WalkDir(absRoot, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if d.IsDir() {
			if skipOverviewDirs[d.Name()] && path != absRoot {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(absRoot, path)
		if err != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		base := d.Name()
		lower := strings.ToLower(base)

		// Detect governing docs
		if base == "CLAUDE.md" || base == "AGENTS.md" || base == "README.md" ||
			strings.HasSuffix(lower, ".mdc") || strings.Contains(strings.ToLower(rel), "/adr") {
			r.GoverningDocs = append(r.GoverningDocs, rel)
		}

		lang := detectLang(lower)
		if lang == "" {
			return nil
		}
		r.Languages[lang]++
		r.TotalCodeFiles++

		parts := strings.Split(rel, "/")
		modKey := parts[0]
		if len(parts) >= 2 && (parts[0] == "internal" || parts[0] == "cmd" || parts[0] == "pkg" || parts[0] == "src" || parts[0] == "packages") {
			modKey = parts[0] + "/" + parts[1]
		}
		modCounts[modKey]++
		return nil
	})

	for k, v := range modCounts {
		r.TopModules = append(r.TopModules, ModuleStat{Path: k, FileCount: v})
	}
	sort.Slice(r.TopModules, func(i, j int) bool {
		if r.TopModules[i].FileCount != r.TopModules[j].FileCount {
			return r.TopModules[i].FileCount > r.TopModules[j].FileCount
		}
		return r.TopModules[i].Path < r.TopModules[j].Path
	})
	if len(r.TopModules) > 12 {
		r.TopModules = r.TopModules[:12]
	}
	sort.Strings(r.GoverningDocs)
	if len(r.GoverningDocs) > 15 {
		r.GoverningDocs = r.GoverningDocs[:15]
	}

	// Services & owners from services.yaml + CODEOWNERS
	ownerSet := map[string]bool{}
	if cat, err := impact.LoadServiceCatalog(absRoot, ""); err == nil && cat != nil {
		for _, svc := range cat.Services {
			label := svc.Name
			if svc.Tier != "" {
				label += " (" + string(svc.Tier) + ")"
			}
			r.Services = append(r.Services, label)
			for _, o := range svc.Owners {
				ownerSet[o] = true
			}
		}
	}
	if co := briefing.LoadCodeowners(absRoot); co != nil {
		for _, rule := range co.Rules {
			for _, o := range rule.Owners {
				ownerSet[o] = true
			}
		}
	}
	for o := range ownerSet {
		r.Owners = append(r.Owners, o)
	}
	sort.Strings(r.Services)
	sort.Strings(r.Owners)

	// Attach P5 contract surface summary
	if cr, err := contract.AnalyzeRepository(absRoot); err == nil && cr != nil {
		sum := cr.Summary
		r.ContractSummary = &sum
	}

	return r, nil
}

func detectLang(lower string) string {
	switch {
	case strings.HasSuffix(lower, ".go"):
		return "go"
	case strings.HasSuffix(lower, ".ts") || strings.HasSuffix(lower, ".tsx"):
		return "typescript"
	case strings.HasSuffix(lower, ".js") || strings.HasSuffix(lower, ".jsx"):
		return "javascript"
	case strings.HasSuffix(lower, ".py"):
		return "python"
	case strings.HasSuffix(lower, ".java"):
		return "java"
	case strings.HasSuffix(lower, ".rs"):
		return "rust"
	default:
		return ""
	}
}

// FormatMarkdown renders either a standard engineering overview or a concise executive Meeting Mode brief.
func FormatMarkdown(r *Report, meetingMode bool) string {
	var b strings.Builder
	if meetingMode {
		fmt.Fprintf(&b, "# Executive Architecture Brief — %s\n\n", r.Repository)
	} else {
		fmt.Fprintf(&b, "## Garuda P6 Architecture Overview — `%s`\n\n", r.Repository)
	}

	var langBits []string
	for k, v := range r.Languages {
		langBits = append(langBits, fmt.Sprintf("%s (%d)", k, v))
	}
	sort.Strings(langBits)
	fmt.Fprintf(&b, "- **Codebase size:** %d source files (%s)\n", r.TotalCodeFiles, strings.Join(langBits, ", "))
	if len(r.Services) > 0 {
		fmt.Fprintf(&b, "- **Declared services (`services.yaml`):** %s\n", strings.Join(r.Services, ", "))
	}
	if len(r.Owners) > 0 {
		fmt.Fprintf(&b, "- **Code owners:** %s\n", strings.Join(r.Owners, ", "))
	}
	if r.ContractSummary != nil {
		cs := r.ContractSummary
		fmt.Fprintf(&b, "- **API surface (`P5`):** %d spec file(s) (%d endpoints) · %d code routes · %d internal client calls · %d contract mismatches\n",
			cs.SpecFiles, cs.SpecEndpoints, cs.CodeRoutes, cs.ClientCalls, cs.TotalMismatches)
	}
	b.WriteString("\n### Core Modules\n| Module | Source Files |\n|---|---|\n")
	for _, m := range r.TopModules {
		fmt.Fprintf(&b, "| `%s` | %d |\n", m.Path, m.FileCount)
	}
	if len(r.GoverningDocs) > 0 {
		b.WriteString("\n### Governing Docs & Agent Rules\n")
		for _, d := range r.GoverningDocs {
			fmt.Fprintf(&b, "- `%s`\n", d)
		}
	}
	return b.String()
}
