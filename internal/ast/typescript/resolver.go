// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package typescript

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// tsResolver resolves an import specifier to a workspace module. Besides
// relative paths and the root tsconfig.json it understands:
//
//   - the nearest tsconfig.json's "paths" (each app of a monorepo has its
//     own, e.g. "@/*" in medusa's docs apps), following a relative "extends";
//   - workspace packages by their package.json "name" and "exports"
//     (`import { promiseAll } from "@medusajs/framework/utils"` resolves to
//     packages/core/framework/src/utils), mapping a built path such as
//     ./dist/utils/index.js back to its source.
//
// Without these, calls across the packages of a monorepo were not recorded.
type tsResolver struct {
	root         string
	moduleByPath map[string]string
	moduleIDs    map[string]string
	rootCfg      *tsConfigPaths
	cfgCache     map[string]*tsConfigFile
	pkgs         map[string]*wsPackage
}

type tsConfigFile struct {
	dir     string
	baseURL string
	paths   map[string][]string
}

type wsPackage struct {
	name    string
	dir     string
	main    []string          // candidate entry files for the bare name
	exports map[string]string // "./utils" → "./dist/utils/index.js"
}

func newTSResolver(root string, moduleByPath, moduleIDs map[string]string, rootCfg *tsConfigPaths) *tsResolver {
	return &tsResolver{
		root:         root,
		moduleByPath: moduleByPath,
		moduleIDs:    moduleIDs,
		rootCfg:      rootCfg,
		cfgCache:     map[string]*tsConfigFile{},
		pkgs:         discoverWorkspacePackages(root),
	}
}

var (
	jsonLineComment  = regexp.MustCompile(`(?m)^\s*//.*$`)
	jsonBlockComment = regexp.MustCompile(`(?s)/\*.*?\*/`)
	jsonTrailComma   = regexp.MustCompile(`,(\s*[}\]])`)
)

// parseJSONC parses JSON with comments and trailing commas (tsconfig).
func parseJSONC(data []byte, v any) error {
	s := jsonBlockComment.ReplaceAllString(string(data), "")
	s = jsonLineComment.ReplaceAllString(s, "")
	s = jsonTrailComma.ReplaceAllString(s, "$1")
	return json.Unmarshal([]byte(s), v)
}

func loadTSConfig(path string, depth int) *tsConfigFile {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var raw struct {
		Extends         any `json:"extends"`
		CompilerOptions struct {
			BaseURL string              `json:"baseUrl"`
			Paths   map[string][]string `json:"paths"`
		} `json:"compilerOptions"`
	}
	if parseJSONC(data, &raw) != nil {
		return nil
	}
	dir := filepath.Dir(path)
	cfg := &tsConfigFile{dir: dir, paths: raw.CompilerOptions.Paths}
	if raw.CompilerOptions.BaseURL != "" {
		cfg.baseURL = filepath.Join(dir, raw.CompilerOptions.BaseURL)
	}
	if ext, ok := raw.Extends.(string); ok && depth < 3 && strings.HasPrefix(ext, ".") {
		extPath := filepath.Join(dir, ext)
		if !strings.HasSuffix(extPath, ".json") {
			extPath += ".json"
		}
		if parent := loadTSConfig(extPath, depth+1); parent != nil {
			if cfg.paths == nil {
				cfg.paths = parent.paths
				if cfg.baseURL == "" {
					cfg.baseURL = parent.baseURL
					if cfg.baseURL == "" {
						cfg.baseURL = parent.dir
					}
				}
			}
			if cfg.baseURL == "" {
				cfg.baseURL = parent.baseURL
			}
		}
	}
	if cfg.baseURL == "" && len(cfg.paths) > 0 {
		cfg.baseURL = dir // paths without baseUrl resolve from the tsconfig's folder
	}
	return cfg
}

// nearestConfig returns the closest tsconfig.json or jsconfig.json at or above dir
// (within the root) that defines paths or a baseUrl.
func (r *tsResolver) nearestConfig(dir string) *tsConfigFile {
	if c, ok := r.cfgCache[dir]; ok {
		return c
	}
	var found *tsConfigFile
	for _, name := range []string{"tsconfig.json", "jsconfig.json"} {
		if cfg := loadTSConfig(filepath.Join(dir, name), 0); cfg != nil && (len(cfg.paths) > 0 || cfg.baseURL != "") {
			found = cfg
			break
		}
	}
	if found == nil {
		if parent := filepath.Dir(dir); parent != dir && strings.HasPrefix(parent, r.root) {
			found = r.nearestConfig(parent)
		}
	}
	r.cfgCache[dir] = found
	return found
}

func (r *tsResolver) resolve(currentDir, importPath string) string {
	if strings.HasPrefix(importPath, ".") {
		return resolveRelativeImport(currentDir, importPath, r.moduleByPath)
	}
	if cfg := r.nearestConfig(currentDir); cfg != nil {
		if mod := resolveWithPaths(cfg.baseURL, cfg.paths, importPath, r.moduleByPath); mod != "" {
			return mod
		}
	}
	if mod := r.resolvePackage(importPath); mod != "" {
		return mod
	}
	return resolveTSImportTarget(r.root, currentDir, importPath, r.moduleByPath, r.moduleIDs, r.rootCfg)
}

func (r *tsResolver) matchesConfiguredAlias(currentDir, importPath string) bool {
	check := func(paths map[string][]string) bool {
		for pattern := range paths {
			if star := strings.Index(pattern, "*"); star >= 0 {
				prefix, suffix := pattern[:star], pattern[star+1:]
				if strings.HasPrefix(importPath, prefix) && strings.HasSuffix(importPath, suffix) && len(importPath) >= len(prefix)+len(suffix) {
					return true
				}
			} else if pattern == importPath {
				return true
			}
		}
		return false
	}
	if cfg := r.nearestConfig(currentDir); cfg != nil && check(cfg.paths) {
		return true
	}
	if r.rootCfg != nil && check(r.rootCfg.CompilerOptions.Paths) {
		return true
	}
	return false
}

func resolveWithPaths(baseDir string, paths map[string][]string, importPath string, moduleByPath map[string]string) string {
	if baseDir == "" {
		return ""
	}
	// Longest matching pattern first, as TypeScript does.
	patterns := make([]string, 0, len(paths))
	for p := range paths {
		patterns = append(patterns, p)
	}
	sortPathPatterns(patterns)
	for _, pattern := range patterns {
		targets := paths[pattern]
		if star := strings.Index(pattern, "*"); star >= 0 {
			prefix, suffix := pattern[:star], pattern[star+1:]
			if strings.HasPrefix(importPath, prefix) && strings.HasSuffix(importPath, suffix) && len(importPath) >= len(prefix)+len(suffix) {
				rest := importPath[len(prefix) : len(importPath)-len(suffix)]
				for _, t := range targets {
					if mod := resolveRelativeImport(baseDir, "./"+strings.ReplaceAll(t, "*", rest), moduleByPath); mod != "" {
						return mod
					}
				}
			}
		} else if pattern == importPath {
			for _, t := range targets {
				if mod := resolveRelativeImport(baseDir, "./"+t, moduleByPath); mod != "" {
					return mod
				}
			}
		}
	}
	return ""
}

// resolvePackage resolves `@scope/pkg` or `@scope/pkg/sub/path` against the
// workspace's own packages.
func (r *tsResolver) resolvePackage(importPath string) string {
	if len(r.pkgs) == 0 {
		return ""
	}
	name, sub := importPath, ""
	for {
		if pkg, ok := r.pkgs[name]; ok {
			return r.resolveInPackage(pkg, sub)
		}
		slash := strings.LastIndex(name, "/")
		if slash <= 0 {
			return ""
		}
		if sub == "" {
			sub = name[slash+1:]
		} else {
			sub = name[slash+1:] + "/" + sub
		}
		name = name[:slash]
	}
}

func (r *tsResolver) resolveInPackage(pkg *wsPackage, sub string) string {
	key := "."
	if sub != "" {
		key = "./" + sub
	}
	var targets []string
	if t, ok := pkg.exports[key]; ok {
		targets = append(targets, t)
	} else {
		for _, pat := range matchingExportPatterns(pkg.exports, key) {
			star := strings.Index(pat, "*")
			prefix, suffix := pat[:star], pat[star+1:]
			targets = append(targets, strings.ReplaceAll(pkg.exports[pat], "*", key[len(prefix):len(key)-len(suffix)]))
		}
	}
	if sub == "" {
		targets = append(targets, pkg.main...)
		targets = append(targets, "./src/index", "./index", "./lib/index")
	} else {
		targets = append(targets, "./src/"+sub, "./"+sub, "./lib/"+sub)
	}
	for _, t := range targets {
		for _, cand := range sourceCandidates(t) {
			if mod := resolveRelativeImport(pkg.dir, cand, r.moduleByPath); mod != "" {
				return mod
			}
		}
	}
	return ""
}

var builtDirRegex = regexp.MustCompile(`^\./(?:dist|build|lib|out|esm|cjs|dist/esm|dist/cjs|dist/types|types)/`)

// sourceCandidates maps a published path to the source files it was built
// from: ./dist/utils/index.js → ./src/utils/index, ./dist/utils/index.
func sourceCandidates(t string) []string {
	t = strings.TrimSpace(t)
	if t == "" {
		return nil
	}
	if !strings.HasPrefix(t, ".") {
		t = "./" + t
	}
	for _, ext := range []string{".d.mts", ".d.cts", ".d.ts", ".mjs", ".cjs", ".js", ".jsx", ".ts", ".tsx"} {
		if strings.HasSuffix(t, ext) {
			t = strings.TrimSuffix(t, ext)
			break
		}
	}
	out := []string{t}
	if builtDirRegex.MatchString(t) {
		out = append(out, builtDirRegex.ReplaceAllString(t, "./src/"), builtDirRegex.ReplaceAllString(t, "./"))
	}
	return out
}

var skipPackageDirs = map[string]bool{"node_modules": true, "dist": true, "build": true, "out": true, "coverage": true, ".next": true, ".nuxt": true, ".turbo": true, ".git": true}

// discoverWorkspacePackages reads every package.json in the repository
// (outside node_modules and build output) that has a name.
func discoverWorkspacePackages(root string) map[string]*wsPackage {
	pkgs := map[string]*wsPackage{}
	_ = filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if info.IsDir() {
			if path != root && (skipPackageDirs[info.Name()] || strings.HasPrefix(info.Name(), ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		if info.Name() != "package.json" {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		var raw struct {
			Name    string          `json:"name"`
			Main    string          `json:"main"`
			Module  string          `json:"module"`
			Types   string          `json:"types"`
			Typings string          `json:"typings"`
			Source  string          `json:"source"`
			Exports json.RawMessage `json:"exports"`
		}
		if json.Unmarshal(data, &raw) != nil || raw.Name == "" {
			return nil
		}
		if _, dup := pkgs[raw.Name]; dup {
			return nil // keep the first (shallowest walk order) copy
		}
		pkg := &wsPackage{name: raw.Name, dir: filepath.Dir(path), exports: map[string]string{}}
		for _, m := range []string{raw.Source, raw.Types, raw.Typings, raw.Module, raw.Main} {
			if m != "" {
				pkg.main = append(pkg.main, m)
			}
		}
		parseExports(raw.Exports, pkg.exports)
		pkgs[raw.Name] = pkg
		return nil
	})
	return pkgs
}

// parseExports flattens a package.json "exports" field into subpath → file,
// preferring the condition that points at types or source.
func parseExports(raw json.RawMessage, out map[string]string) {
	if len(raw) == 0 {
		return
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		out["."] = s
		return
	}
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil {
		return
	}
	isSubpathMap := false
	for k := range m {
		if strings.HasPrefix(k, ".") {
			isSubpathMap = true
			break
		}
	}
	if !isSubpathMap {
		if t := pickCondition(raw); t != "" {
			out["."] = t
		}
		return
	}
	for k, v := range m {
		if t := pickCondition(v); t != "" {
			out[k] = t
		}
	}
}

// pickCondition returns the file a conditional export points to, trying
// "source", "types", "import", "module", "require", "default" in turn.
func pickCondition(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var arr []json.RawMessage
	if json.Unmarshal(raw, &arr) == nil {
		for _, v := range arr {
			if t := pickCondition(v); t != "" {
				return t
			}
		}
		return ""
	}
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil {
		return ""
	}
	for _, cond := range []string{"source", "types", "typescript", "import", "module", "require", "node", "default"} {
		if v, ok := m[cond]; ok {
			if t := pickCondition(v); t != "" {
				return t
			}
		}
	}
	// Any other condition, in a fixed order: ranging over the map picked
	// a different file from run to run.
	rest := make([]string, 0, len(m))
	for k := range m {
		rest = append(rest, k)
	}
	sort.Strings(rest)
	for _, k := range rest {
		if t := pickCondition(m[k]); t != "" {
			return t
		}
	}
	return ""
}

// matchingExportPatterns returns the wildcard "exports" keys that match a
// subpath, in the order Node.js tries them: the longest text before the
// "*" first, then the longer key. @medusajs/medusa maps both "./loaders/*"
// and "./*", and "./loaders/x" matches both; ranging over the map tried
// them in a random order, so the same import resolved to different files
// from run to run.
func matchingExportPatterns(exports map[string]string, key string) []string {
	var out []string
	for pat := range exports {
		star := strings.Index(pat, "*")
		if star < 0 {
			continue
		}
		prefix, suffix := pat[:star], pat[star+1:]
		if strings.HasPrefix(key, prefix) && strings.HasSuffix(key, suffix) && len(key) >= len(prefix)+len(suffix) {
			out = append(out, pat)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		pi, pj := strings.Index(out[i], "*"), strings.Index(out[j], "*")
		if pi != pj {
			return pi > pj
		}
		if len(out[i]) != len(out[j]) {
			return len(out[i]) > len(out[j])
		}
		return out[i] < out[j]
	})
	return out
}

// sortPathPatterns orders tsconfig "paths" patterns the way TypeScript
// tries them, longest first, and breaks ties by name so the order never
// depends on map iteration (equal-length patterns used to be tried in a
// random order, and an import matching two of them resolved differently
// from run to run).
func sortPathPatterns(patterns []string) {
	sort.Slice(patterns, func(i, j int) bool {
		if len(patterns[i]) != len(patterns[j]) {
			return len(patterns[i]) > len(patterns[j])
		}
		return patterns[i] < patterns[j]
	})
}

// SortedPathPatterns returns the keys of a tsconfig "paths" map in the
// order TypeScript tries them.
func SortedPathPatterns(paths map[string][]string) []string {
	out := make([]string, 0, len(paths))
	for p := range paths {
		out = append(out, p)
	}
	sortPathPatterns(out)
	return out
}
