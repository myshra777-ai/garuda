// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package typescript

import (
	"regexp"
	"strings"
)

var (
	reESMImportBare       = regexp.MustCompile(`^\s*import\s+['"]([^'"]+)['"]`)
	reDynamicImportAssign = regexp.MustCompile(`^\s*(?:export\s+)?(?:const|let|var)\s+(\{[^}]+\}|[A-Za-z_$][A-Za-z0-9_$]*)\s*=\s*(?:await\s+)?import\s*\((.+)\)\s*;?\s*$`)
	reRequireAssign       = regexp.MustCompile(`^\s*(?:export\s+)?(?:const|let|var)\s+(\{[^}]+\}|[A-Za-z_$][A-Za-z0-9_$]*)\s*=\s*require\s*\((.+)\)(?:\.[A-Za-z_$][A-Za-z0-9_$]*)?\s*;?\s*$`)
	reDynamicImportCall   = regexp.MustCompile(`\bimport\s*\(\s*([^)]+)\s*\)`)
	reRequireCall         = regexp.MustCompile(`\brequire\s*\(\s*([^)]+)\s*\)`)
	reCJSExportsProp      = regexp.MustCompile(`^\s*(?:module\.)?exports\.([A-Za-z_$][A-Za-z0-9_$]*)\s*=\s*(.+?)\s*;?\s*$`)
	reCJSModuleExports    = regexp.MustCompile(`^\s*module\.exports\s*=\s*(.+?)\s*;?\s*$`)
	reCJSSimpleIdent      = regexp.MustCompile(`^([A-Za-z_$][A-Za-z0-9_$]*)$`)
)

// extractCJSAndDynamic enriches Module with CommonJS require/module.exports,
// bare side-effect ESM imports, statically resolvable dynamic import() targets,
// and explicitly records unresolvable dynamic import()/require() expressions.
func extractCJSAndDynamic(src []byte, m *Module) {
	if m == nil {
		return
	}
	cleaned := stripCommentsPreserveLines(src)
	lines := strings.Split(cleaned, "\n")

	seenImports := make(map[string]bool, len(m.Imports))
	importKey := func(line int, source string) string {
		return strings.TrimSpace(source) + ":" + itoa(line)
	}
	for _, imp := range m.Imports {
		seenImports[importKey(imp.Line, imp.Source)] = true
	}

	addImport := func(imp Import) {
		if imp.Source == "" {
			return
		}
		k := importKey(imp.Line, imp.Source)
		if seenImports[k] {
			return
		}
		seenImports[k] = true
		m.Imports = append(m.Imports, imp)
	}

	seenDyn := make(map[string]bool)
	addUnresolved := func(kind, expr string, lineNum int) {
		expr = strings.TrimSpace(expr)
		k := kind + ":" + itoa(lineNum) + ":" + expr
		if seenDyn[k] {
			return
		}
		seenDyn[k] = true
		m.UnresolvedDynamic = append(m.UnresolvedDynamic, DynamicImportRef{
			Kind: kind,
			Expr: expr,
			Line: lineNum,
		})
	}

	exportedNames := make(map[string]bool)

	for idx, rawLine := range lines {
		lineNum := idx + 1
		trimmed := strings.TrimSpace(rawLine)
		if trimmed == "" {
			continue
		}

		// 1. Bare side-effect ESM import: `import './internal.mjs';`
		if bm := reESMImportBare.FindStringSubmatch(trimmed); bm != nil {
			addImport(Import{
				Source:      strings.TrimSpace(bm[1]),
				NameAliases: make(map[string]string),
				Line:        lineNum,
			})
			continue
		}

		// 2. Destructured / bound dynamic import or require assignment.
		handledLine := false
		if dm := reDynamicImportAssign.FindStringSubmatch(trimmed); dm != nil {
			handledLine = true
			if target, ok := staticStringArg(dm[2]); ok {
				imp := buildBindingImport(dm[1], target, lineNum)
				addImport(imp)
			} else {
				addUnresolved("dynamic_import", dm[2], lineNum)
			}
		} else if rm := reRequireAssign.FindStringSubmatch(trimmed); rm != nil {
			handledLine = true
			if target, ok := staticStringArg(rm[2]); ok {
				imp := buildBindingImport(rm[1], target, lineNum)
				addImport(imp)
			} else {
				addUnresolved("require", rm[2], lineNum)
			}
		}

		// 3. Inline / bare dynamic import(...) and require(...) calls on the line.
		if !handledLine {
			for _, match := range reDynamicImportCall.FindAllStringSubmatch(trimmed, -1) {
				if target, ok := staticStringArg(match[1]); ok {
					addImport(Import{
						Source:      target,
						NameAliases: make(map[string]string),
						Line:        lineNum,
					})
				} else {
					addUnresolved("dynamic_import", match[1], lineNum)
				}
			}
			for _, match := range reRequireCall.FindAllStringSubmatch(trimmed, -1) {
				if target, ok := staticStringArg(match[1]); ok {
					addImport(Import{
						Source:      target,
						NameAliases: make(map[string]string),
						Line:        lineNum,
					})
				} else {
					addUnresolved("require", match[1], lineNum)
				}
			}
		}

		// 4. CommonJS exports tracking.
		if pm := reCJSExportsProp.FindStringSubmatch(trimmed); pm != nil {
			exportedNames[pm[1]] = true
			if rhsIdent := reCJSSimpleIdent.FindStringSubmatch(strings.TrimSpace(pm[2])); rhsIdent != nil {
				exportedNames[rhsIdent[1]] = true
			}
		} else if mm := reCJSModuleExports.FindStringSubmatch(trimmed); mm != nil {
			rhs := strings.TrimSpace(mm[1])
			if strings.HasPrefix(rhs, "{") && strings.HasSuffix(rhs, "}") {
				inner := rhs[1 : len(rhs)-1]
				for _, entry := range strings.Split(inner, ",") {
					part := strings.TrimSpace(entry)
					if part == "" {
						continue
					}
					if colon := strings.IndexByte(part, ':'); colon >= 0 {
						val := strings.TrimSpace(part[colon+1:])
						if reCJSSimpleIdent.MatchString(val) {
							exportedNames[val] = true
						}
					} else if reCJSSimpleIdent.MatchString(part) {
						exportedNames[part] = true
					}
				}
			} else if reCJSSimpleIdent.MatchString(rhs) {
				exportedNames[rhs] = true
			}
		}
	}

	if len(exportedNames) > 0 {
		for i := range m.Functions {
			if exportedNames[m.Functions[i].Name] {
				m.Functions[i].IsExported = true
			}
		}
		for i := range m.Classes {
			if exportedNames[m.Classes[i].Name] {
				m.Classes[i].IsExported = true
			}
		}
	}
}

func buildBindingImport(lhs, source string, line int) Import {
	lhs = strings.TrimSpace(lhs)
	if strings.HasPrefix(lhs, "{") && strings.HasSuffix(lhs, "}") {
		imp := Import{
			Source:      source,
			NameAliases: make(map[string]string),
			Line:        line,
		}
		inner := lhs[1 : len(lhs)-1]
		for _, spec := range strings.Split(inner, ",") {
			s := strings.TrimSpace(spec)
			if s == "" {
				continue
			}
			// CommonJS uses `{ orig: alias }` destructuring.
			if colon := strings.IndexByte(s, ':'); colon >= 0 {
				orig := strings.TrimSpace(s[:colon])
				alias := strings.TrimSpace(s[colon+1:])
				if orig != "" {
					imp.Names = append(imp.Names, orig)
					if alias != "" {
						imp.NameAliases[alias] = orig
					} else {
						imp.NameAliases[orig] = orig
					}
				}
			} else {
				imp.Names = append(imp.Names, s)
				imp.NameAliases[s] = s
			}
		}
		return imp
	}
	return Import{
		Source:      source,
		Default:     lhs,
		Namespace:   lhs,
		NameAliases: make(map[string]string),
		Line:        line,
	}
}

func staticStringArg(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if len(s) < 2 {
		return "", false
	}
	q := s[0]
	if (q == '\'' || q == '"' || q == '`') && s[len(s)-1] == q {
		inner := s[1 : len(s)-1]
		// Reject template interpolation (`./dir/${name}`) or embedded quotes/concatenation.
		if q == '`' && strings.Contains(inner, "${") {
			return "", false
		}
		if strings.ContainsRune(inner, rune(q)) {
			return "", false
		}
		return strings.TrimSpace(inner), inner != ""
	}
	return "", false
}

// stripCommentsPreserveLines removes // and /* ... */ comments outside strings
// while preserving newline count so reported line numbers remain exact.
func stripCommentsPreserveLines(src []byte) string {
	var b strings.Builder
	b.Grow(len(src))
	var quote byte
	for i := 0; i < len(src); i++ {
		c := src[i]
		if quote != 0 {
			b.WriteByte(c)
			if c == '\\' && i+1 < len(src) {
				i++
				b.WriteByte(src[i])
			} else if c == quote {
				quote = 0
			}
			continue
		}
		if c == '\'' || c == '"' || c == '`' {
			quote = c
			b.WriteByte(c)
			continue
		}
		if c == '/' && i+1 < len(src) {
			if src[i+1] == '/' {
				for i < len(src) && src[i] != '\n' {
					i++
				}
				if i < len(src) {
					b.WriteByte('\n')
				}
				continue
			}
			if src[i+1] == '*' {
				i += 2
				for i+1 < len(src) && !(src[i] == '*' && src[i+1] == '/') {
					if src[i] == '\n' {
						b.WriteByte('\n')
					}
					i++
				}
				i++
				continue
			}
		}
		b.WriteByte(c)
	}
	return b.String()
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	return string(buf[i:])
}
