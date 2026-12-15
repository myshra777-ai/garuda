// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package analyzer

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/myshra777-ai/garuda/internal/ast/typescript"
)

// Language groups the repository-wide analysis knows how to run. TypeScript and
// JavaScript share one analyzer, so they form a single group.
const (
	LanguageGroupGo         = "go"
	LanguageGroupTypeScript = "typescript"
	LanguageGroupPython     = "python"
	LanguageGroupJava       = "java"
)

// languageGroupOrder is the fixed merge order. A stable order keeps the merged
// graph fingerprint deterministic for the same inputs.
var languageGroupOrder = []string{LanguageGroupGo, LanguageGroupTypeScript, LanguageGroupPython, LanguageGroupJava}

// skippedLanguageDirs are never searched for sources when detecting languages:
// dependency trees, virtual environments, build output and test data.
var skippedLanguageDirs = map[string]bool{
	"vendor": true, "node_modules": true, "testdata": true,
	"venv": true, "env": true, "__pycache__": true, "site-packages": true,
	"dist": true, "build": true, "out": true, "coverage": true, "bin": true,
}

// DetectLanguageGroups reports every language group with source files or a
// project marker anywhere under absPath, in merge order. Hidden directories and
// skippedLanguageDirs are not searched. Go is reported only for a root go.mod or
// go.work, because the Go workspace analyzer is rooted there.
func DetectLanguageGroups(absPath string) []string {
	found := map[string]bool{}
	for _, m := range []string{"go.mod", "go.work"} {
		if _, err := os.Stat(filepath.Join(absPath, m)); err == nil {
			found[LanguageGroupGo] = true
		}
	}
	_ = filepath.WalkDir(absPath, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			if path != absPath && (strings.HasPrefix(name, ".") || skippedLanguageDirs[name]) {
				return filepath.SkipDir
			}
			return nil
		}
		switch {
		case typescript.IsJSOrTSExtension(filepath.Ext(name)), name == "tsconfig.json", name == "jsconfig.json":
			found[LanguageGroupTypeScript] = true
		case strings.HasSuffix(name, ".py"), name == "pyproject.toml", name == "setup.py":
			found[LanguageGroupPython] = true
		case strings.HasSuffix(name, ".java"):
			found[LanguageGroupJava] = true
		}
		if len(found) == len(languageGroupOrder) {
			return filepath.SkipAll
		}
		return nil
	})
	groups := make([]string, 0, len(found))
	for _, g := range languageGroupOrder {
		if found[g] {
			groups = append(groups, g)
		}
	}
	return groups
}

// LanguageGroupReport records the outcome of analysing one additional language.
// A failed or empty language is not fatal: its files have no entities, so the
// coverage gate reports them as unresolved gaps.
type LanguageGroupReport struct {
	Group         string
	Entities      int
	Relationships int
	Err           error
}

// MergeAdditionalLanguages analyses every language group detected under absPath
// that is not in covered, and merges the results into result in merge order.
// Go is never added here: it needs a root go.mod, and then it is the primary.
func MergeAdditionalLanguages(ctx context.Context, absPath string, covered map[string]bool, result *Result) (*Result, []LanguageGroupReport) {
	var reports []LanguageGroupReport
	for _, g := range DetectLanguageGroups(absPath) {
		if covered[g] || g == LanguageGroupGo {
			continue
		}
		var (
			extra *Result
			err   error
		)
		switch g {
		case LanguageGroupTypeScript:
			extra, err = AnalyzeTypeScriptWorkspace(ctx, absPath)
		case LanguageGroupPython:
			extra, err = AnalyzePythonWorkspace(ctx, absPath)
		case LanguageGroupJava:
			extra, err = AnalyzeJavaWorkspace(ctx, absPath)
		}
		rep := LanguageGroupReport{Group: g, Err: err}
		if err == nil && extra != nil {
			rep.Entities, rep.Relationships = len(extra.Entities), len(extra.Relationships)
			if rep.Entities > 0 {
				result = MergeResults(result, extra)
			}
		}
		reports = append(reports, rep)
	}
	return result, reports
}
