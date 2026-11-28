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
