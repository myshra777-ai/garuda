// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package analyzer

import (
	"path/filepath"
	"strings"
)

// generatedSuffixes are file-name endings that code generators use. They are
// a fallback for languages and caches where Go's "Code generated ... DO NOT
// EDIT." header (go/ast.IsGenerated) was not read.
var generatedSuffixes = []string{
	".pb.go", ".pb.gw.go", "_gen.go", ".gen.go",
	"_pb2.py", "_pb2_grpc.py", "_pb2.pyi",
	".pb.ts", "_pb.ts", ".pb.js", "_pb.js", ".generated.ts", ".generated.tsx",
}

// IsGeneratedPath reports whether a file path looks like generated code by
// name alone: a known generator suffix, a zz_generated* file, or a file under
// a __generated__ directory.
func IsGeneratedPath(path string) bool {
	if path == "" {
		return false
	}
	p := filepath.ToSlash(path)
	base := strings.ToLower(filepath.Base(p))
	if strings.HasPrefix(base, "zz_generated") {
		return true
	}
	for _, suf := range generatedSuffixes {
		if strings.HasSuffix(base, suf) {
			return true
		}
	}
	return strings.Contains(p, "/__generated__/")
}

// IsDeclarationPath reports whether path is a TypeScript ambient declaration file.
func IsDeclarationPath(path string) bool {
	if path == "" {
		return false
	}
	lower := strings.ToLower(strings.ReplaceAll(path, "\\", "/"))
	return strings.HasSuffix(lower, ".d.ts") ||
		strings.HasSuffix(lower, ".d.mts") ||
		strings.HasSuffix(lower, ".d.cts")
}

// NormalizeRepoRelativePath resolves symlinks when possible, converts Windows
// separators to forward slashes, and strips repoRoot when filePath lies inside it.
func NormalizeRepoRelativePath(repoRoot, filePath string) string {
	norm := func(p string) string {
		p = strings.TrimSpace(p)
		if p == "" {
			return ""
		}
		if resolved, err := filepath.EvalSymlinks(p); err == nil && resolved != "" {
			p = resolved
		}
		return strings.TrimRight(strings.ReplaceAll(filepath.ToSlash(p), "\\", "/"), "/")
	}
	root := norm(repoRoot)
	file := strings.ReplaceAll(filepath.ToSlash(strings.TrimSpace(filePath)), "\\", "/")
	if resolved, err := filepath.EvalSymlinks(filePath); err == nil && resolved != "" {
		file = strings.ReplaceAll(filepath.ToSlash(resolved), "\\", "/")
	}
	if root != "" && root != "." && strings.HasPrefix(strings.ToLower(file), strings.ToLower(root)+"/") {
		return file[len(root)+1:]
	}
	return strings.TrimLeft(file, "/")
}

var (
	testSegmentSet = map[string]bool{
		"test": true, "tests": true, "testdata": true,
		"testutil": true, "testutils": true, "testhelper": true, "testhelpers": true,
		"testing": true, "test-util": true, "test-utils": true,
		"__tests__": true, "__fixtures__": true, "__mocks__": true,
		"mock": true, "mocks": true, "fixture": true, "fixtures": true,
		"active_contradictions": true, "garuda-bench": true, "docs_src": true,
		"integration-test": true, "integration-tests": true,
		"e2e": true, "example": true, "examples": true,
	}
	testFileSuffixes = []string{
		"_test.go", "_test.py",
		".test.js", ".test.jsx", ".test.ts", ".test.tsx", ".test.mjs", ".test.cjs", ".test.py",
		".spec.js", ".spec.jsx", ".spec.ts", ".spec.tsx", ".spec.mjs", ".spec.cjs", ".spec.py",
		".fixture.js", ".fixture.jsx", ".fixture.ts", ".fixture.tsx", ".fixture.mjs", ".fixture.py", ".fixture.go",
		".fixtures.js", ".fixtures.jsx", ".fixtures.ts", ".fixtures.tsx", ".fixtures.mjs", ".fixtures.py", ".fixtures.go",
	}
)

// IsProductionPath performs repository-relative, segment-aware classification of
// whether filePath (and optional dotted pkg) represents production source code
// rather than tests, fixtures, generated outputs, or declaration files.
func IsProductionPath(repoRoot, filePath, pkg string) bool {
	if IsGeneratedPath(filePath) || IsDeclarationPath(filePath) {
		return false
	}
	rel := strings.ToLower(NormalizeRepoRelativePath(repoRoot, filePath))
	if rel != "" {
		base := filepath.Base(rel)
		if base == "conftest.py" || (strings.HasPrefix(base, "test_") && strings.HasSuffix(base, ".py")) {
			return false
		}
		for _, suf := range testFileSuffixes {
			if strings.HasSuffix(rel, suf) {
				return false
			}
		}
		for _, seg := range strings.Split(rel, "/") {
			if testSegmentSet[seg] {
				return false
			}
		}
	}
	pk := strings.ToLower(strings.TrimSpace(pkg))
	if pk == "test" || pk == "tests" || strings.HasPrefix(pk, "test.") || strings.HasPrefix(pk, "tests.") {
		return false
	}
	return true
}
