// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package analyzer

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"github.com/myshra777-ai/garuda/internal/ast/typescript"
)

// TypeScript import resolution — Path A.
//
// Reads every .ts/.tsx file, extracts import/require statements, and
// resolves each to a concrete file in the workspace. Emits IMPORTS
// relationships with ResolutionMethodTSImport.
//
// Resolution handles:
//
//   import { X } from './relative'        → relative path resolution
//   import X from '../parent'             → parent path resolution
//   import X from 'package-name'          → node_modules or tsconfig path
//   require('module')                     → CommonJS require
//
// The node_modules lookup is limited to files that were analyzed as
// part of the workspace; external packages remain as-is.

var (
	// Masked-code patterns match syntax structure while preserving byte offsets into commentFree.
	// import ... from '...' / export ... from '...'
	tsImportFromRe = regexp.MustCompile(`^\s*(?:import|export)\s+.*?from\s+['"]([^'"]*)['"]`)
	// import '...' (bare side-effect import)
	tsImportBareRe = regexp.MustCompile(`^\s*import\s+['"]([^'"]*)['"]`)
	// import('...') dynamic import with string literal
	tsDynamicImportRe = regexp.MustCompile(`\bimport\s*\(\s*['"]([^'"]*)['"]\s*\)`)
	// const X = require('...')
	tsRequireRe = regexp.MustCompile(`\brequire\s*\(\s*['"]([^'"]*)['"]\s*\)`)
	// import type ... / export type ...
	tsTypeOnlyStmtRe = regexp.MustCompile(`^\s*(?:import|export)\s+type\b`)
	// import { type A, type B } from '...'
	tsNamedBlockRe = regexp.MustCompile(`^\s*(?:import|export)\s*\{([^}]*)\}\s*from\b`)
)

// tsconfig holds the subset of tsconfig.json we care about.
type tsconfig struct {
	CompilerOptions struct {
		BaseURL string              `json:"baseUrl"`
		Paths   map[string][]string `json:"paths"`
	} `json:"compilerOptions"`
}

// tsModuleIndex maps a relative module path (from a source file) to the
// concrete file that provides it.
type tsModuleIndex struct {
	// byCleanPath: canonical "./foo/bar" from project root → file
	byCleanPath map[string]string
	// baseURL and paths from tsconfig.json, if present
	tsconfig *tsconfig
	rootDir  string
}

func buildTSModuleIndex(absPath string) *tsModuleIndex {
	idx := &tsModuleIndex{
		byCleanPath: make(map[string]string),
		rootDir:     absPath,
	}

	// Load tsconfig.json if present
	tsconfigPath := filepath.Join(absPath, "tsconfig.json")
	if data, err := os.ReadFile(tsconfigPath); err == nil {
		var cfg tsconfig
		if err := json.Unmarshal(data, &cfg); err == nil {
			idx.tsconfig = &cfg
		}
	}

	_ = filepath.Walk(absPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if info.IsDir() {
			base := info.Name()
			if strings.HasPrefix(base, ".") || base == "node_modules" || base == "dist" || base == "build" {
				return filepath.SkipDir
			}
			return nil
		}
		ext := filepath.Ext(path)
		if !typescript.IsJSOrTSExtension(ext) {
			return nil
		}
		rel, _ := filepath.Rel(absPath, path)
		rel = filepath.ToSlash(rel)
		noExt := typescript.TrimJSOrTSExtension(rel)
		noExt = strings.TrimSuffix(noExt, "/index")
		idx.byCleanPath[noExt] = path
		return nil
	})
	return idx
}

// resolveImport returns the file that a TS import specifier refers to,
// or "" if the specifier does not resolve within the workspace.
func (idx *tsModuleIndex) resolveImport(fromFile, specifier string) string {
	// Relative import
	if strings.HasPrefix(specifier, "./") || strings.HasPrefix(specifier, "../") {
		base := filepath.Dir(fromFile)
		full := filepath.Join(base, specifier)
		rel, _ := filepath.Rel(idx.rootDir, full)
		rel = typescript.TrimJSOrTSExtension(filepath.ToSlash(rel))
		if f, ok := idx.byCleanPath[rel]; ok {
			return f
		}
		// Try with /index appended
		if f, ok := idx.byCleanPath[rel+"/index"]; ok {
			return f
		}
		return ""
	}

	// tsconfig paths mapping
	if idx.tsconfig != nil && idx.tsconfig.CompilerOptions.BaseURL != "" {
		baseURL := idx.tsconfig.CompilerOptions.BaseURL
		for _, pattern := range typescript.SortedPathPatterns(idx.tsconfig.CompilerOptions.Paths) {
			targets := idx.tsconfig.CompilerOptions.Paths[pattern]
			// Support single-wildcard patterns like "@app/*"
			if strings.Contains(pattern, "*") {
				prefix := strings.TrimSuffix(pattern, "*")
				if strings.HasPrefix(specifier, prefix) {
					rest := strings.TrimPrefix(specifier, prefix)
					for _, target := range targets {
						resolved := strings.ReplaceAll(target, "*", rest)
						candidate := filepath.ToSlash(filepath.Join(baseURL, resolved))
						if f, ok := idx.byCleanPath[candidate]; ok {
							return f
						}
					}
				}
			} else if pattern == specifier {
				for _, target := range targets {
					candidate := filepath.ToSlash(filepath.Join(baseURL, target))
					if f, ok := idx.byCleanPath[candidate]; ok {
						return f
					}
				}
			}
		}
	}

	// Non-relative — likely a package. Not in this workspace index.
	return ""
}

// ResolveTypeScriptImports walks a TypeScript project and returns
// IMPORTS edges with TS_IMPORT resolution method.
func ResolveTypeScriptImports(absPath string, fileEntityByPath map[string]uuid.UUID) ([]Relationship, error) {
	idx := buildTSModuleIndex(absPath)
	var rels []Relationship

	err := filepath.Walk(absPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if info.IsDir() {
			base := info.Name()
			if strings.HasPrefix(base, ".") || base == "node_modules" || base == "dist" || base == "build" {
				return filepath.SkipDir
			}
			return nil
		}
		ext := filepath.Ext(path)
		if !typescript.IsJSOrTSExtension(ext) {
			return nil
		}

		src, err := os.ReadFile(path)
		if err != nil {
			return nil
		}

		relPath := relPathFrom(absPath, path)
		maskedCode, commentFree := typescript.MaskNonCodePreserveLayout(src)
		maskedLines := strings.Split(maskedCode, "\n")
		commentLines := strings.Split(commentFree, "\n")

		for i, maskedLine := range maskedLines {
			lineNo := i + 1
			if strings.TrimSpace(maskedLine) == "" {
				continue
			}
			origLine := commentLines[i]

			type specEntry struct {
				spec       string
				isTypeOnly bool
			}
			var specifiers []specEntry
			if loc := tsImportFromRe.FindStringSubmatchIndex(maskedLine); len(loc) >= 4 {
				spec := strings.TrimSpace(origLine[loc[2]:loc[3]])
				if spec != "" {
					specifiers = append(specifiers, specEntry{spec: spec, isTypeOnly: isTSLineTypeOnly(maskedLine)})
				}
			}
			if loc := tsImportBareRe.FindStringSubmatchIndex(maskedLine); len(loc) >= 4 {
				spec := strings.TrimSpace(origLine[loc[2]:loc[3]])
				if spec != "" {
					specifiers = append(specifiers, specEntry{spec: spec, isTypeOnly: false})
				}
			}
			for _, loc := range tsDynamicImportRe.FindAllStringSubmatchIndex(maskedLine, -1) {
				if len(loc) >= 4 {
					spec := strings.TrimSpace(origLine[loc[2]:loc[3]])
					if spec != "" {
						specifiers = append(specifiers, specEntry{spec: spec, isTypeOnly: false})
					}
				}
			}
			for _, loc := range tsRequireRe.FindAllStringSubmatchIndex(maskedLine, -1) {
				if len(loc) >= 4 {
					spec := strings.TrimSpace(origLine[loc[2]:loc[3]])
					if spec != "" {
						specifiers = append(specifiers, specEntry{spec: spec, isTypeOnly: false})
					}
				}
			}

			for _, entry := range specifiers {
				targetFile := idx.resolveImport(path, entry.spec)
				if targetFile == "" {
					continue
				}
				targetRel := relPathFrom(absPath, targetFile)
				resMethod := "TS_IMPORT"
				if entry.isTypeOnly {
					resMethod = "TS_TYPE_ONLY"
				}
				rels = append(rels, Relationship{
					From:             tsEntityNameFromPath(relPath),
					To:               tsEntityNameFromPath(targetRel),
					Type:             string(RelImports),
					IsTypeOnly:       entry.isTypeOnly,
					Confidence:       0.95,
					ResolutionStatus: "RESOLVED",
					ResolutionMethod: resMethod,
					EpistemicClass:   "OBSERVATION",
					Evidence: Evidence{
						File:      relPath,
						Line:      lineNo,
						LineStart: lineNo,
						LineEnd:   lineNo,
						Analyzer:  "typescript/import-resolution",
					},
				})
			}
		}
		return nil
	})

	if err != nil {
		return nil, fmt.Errorf("typescript import walk: %w", err)
	}
	return rels, nil
}

// isTSLineTypeOnly returns true if a masked import/export-from line only imports/exports types.
func isTSLineTypeOnly(maskedLine string) bool {
	if tsTypeOnlyStmtRe.MatchString(maskedLine) {
		return true
	}
	if m := tsNamedBlockRe.FindStringSubmatch(maskedLine); m != nil {
		inner := strings.TrimSpace(m[1])
		if inner == "" {
			return false
		}
		specs := strings.Split(inner, ",")
		total := 0
		typed := 0
		for _, sp := range specs {
			sp = strings.TrimSpace(sp)
			if sp == "" {
				continue
			}
			total++
			if strings.HasPrefix(sp, "type ") || strings.HasPrefix(sp, "type\t") {
				typed++
			}
		}
		return total > 0 && typed == total
	}
	return false
}

// tsEntityNameFromPath converts a relative file path to the hierarchical
// dotted name the TypeScript analyzer uses for entity names.
//
//	src/client.ts         → src.client
//	packages/client/x.tsx → packages.client.x
//	foo/index.ts          → foo
//
// This matches the naming convention in internal/ast/typescript/integration.go.
func tsEntityNameFromPath(relPath string) string {
	rel := typescript.TrimJSOrTSExtension(filepath.ToSlash(relPath))
	rel = strings.TrimSuffix(rel, "/index")
	return strings.ReplaceAll(rel, "/", ".")
}
