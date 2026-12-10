// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package typescript

import (
	"path/filepath"
	"strings"
)

// DynamicImportRef captures a dynamically constructed import() or require()
// call whose module target cannot be resolved statically.
type DynamicImportRef struct {
	Kind string // "dynamic_import" | "require"
	Expr string
	Line int
}

// Module is the parsed representation of a single TypeScript or JavaScript file.
type Module struct {
	Path              string
	Module            string // derived from file path
	Classes           []Class
	Interfaces        []Interface
	Functions         []Function
	Imports           []Import
	ReExports         []Import // export { X as Y } from './mod' or export * from './mod'
	UnresolvedDynamic []DynamicImportRef
}

var (
	tsFileExts   = []string{".tsx", ".ts", ".mts", ".cts"}
	jsFileExts   = []string{".jsx", ".js", ".mjs", ".cjs"}
	jstsFileExts = []string{".tsx", ".ts", ".mts", ".cts", ".jsx", ".js", ".mjs", ".cjs"}
)

// IsTSExtension returns true for TypeScript source extensions (.ts, .tsx, .mts, .cts).
func IsTSExtension(ext string) bool {
	ext = strings.ToLower(ext)
	for _, candidate := range tsFileExts {
		if ext == candidate {
			return true
		}
	}
	return false
}

// IsJSExtension returns true for JavaScript source extensions (.js, .jsx, .mjs, .cjs).
func IsJSExtension(ext string) bool {
	ext = strings.ToLower(ext)
	for _, candidate := range jsFileExts {
		if ext == candidate {
			return true
		}
	}
	return false
}

// IsJSOrTSExtension returns true for supported JavaScript or TypeScript extensions.
func IsJSOrTSExtension(ext string) bool {
	return IsTSExtension(ext) || IsJSExtension(ext)
}

// LanguageForFile returns "javascript" for JS extensions and "typescript" otherwise.
func LanguageForFile(path string) string {
	if IsJSExtension(filepath.Ext(path)) {
		return "javascript"
	}
	return "typescript"
}

// TrimJSOrTSExtension removes a known JS/TS extension from p.
func TrimJSOrTSExtension(p string) string {
	lower := strings.ToLower(p)
	for _, ext := range jstsFileExts {
		if strings.HasSuffix(lower, ext) {
			return p[:len(p)-len(ext)]
		}
	}
	return p
}

type Class struct {
	Name       string
	Extends    string   // base class
	Implements []string // implemented interfaces
	Decorators []string
	LineStart  int
	LineEnd    int
	IsExported bool
	IsAbstract bool
	Methods    []Function
	Properties []Property
}

type Interface struct {
	Name       string
	Extends    []string
	LineStart  int
	LineEnd    int
	IsExported bool
	Properties []Property
}

type CallSite struct {
	Target string
	Line   int
}

type Function struct {
	Name       string
	Params     []string
	ReturnType string
	Decorators []string
	IsAsync    bool
	IsArrow    bool
	Receiver   string // enclosing class/interface if method
	LineStart  int
	LineEnd    int
	IsExported bool
	Calls      []string
	CallSites  []CallSite
	LocalTypes map[string]string // variable/param name → class/type name
	ParamTypes []string          // declared parameter types (core names)
}

type Property struct {
	Name       string
	Type       string
	IsOptional bool
	IsReadonly bool
}

type Import struct {
	Source      string            // module path
	Names       []string          // named imports (exported names)
	NameAliases map[string]string // localAlias → exportedName
	Default     string            // default import name
	Namespace   string            // * as X (holds X) or "*" for `export * from`
	Line        int
	IsTypeOnly  bool
}

// UnwrapTSTypeAnnotation strips Promise<T>, Observable<T>, Readonly<T>, Array<T>,
// T[], and union suffixes (`| null | undefined`) to yield the core type name T.
func UnwrapTSTypeAnnotation(raw string) string {
	t := strings.TrimSpace(raw)
	t = strings.TrimPrefix(t, ":")
	t = strings.TrimSpace(t)
	if t == "" || t == "void" || t == "any" || t == "unknown" || t == "never" {
		return ""
	}
	if pipe := strings.Index(t, "|"); pipe >= 0 {
		for _, part := range strings.Split(t, "|") {
			p := strings.TrimSpace(part)
			if p != "" && p != "null" && p != "undefined" && p != "void" {
				t = p
				break
			}
		}
	}
	wrappers := []string{"Promise<", "Observable<", "Readonly<", "Array<", "Partial<", "Required<"}
	for _, w := range wrappers {
		if strings.HasPrefix(t, w) && strings.HasSuffix(t, ">") {
			inner := t[len(w) : len(t)-1]
			return UnwrapTSTypeAnnotation(inner)
		}
	}
	t = strings.TrimSuffix(t, "[]")
	if lt := strings.Index(t, "<"); lt > 0 {
		t = t[:lt]
	}
	return strings.TrimSpace(t)
}
