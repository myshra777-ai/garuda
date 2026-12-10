// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package typescript

import (
	"regexp"
	"strings"
)

var (
	reESMImportBare       = regexp.MustCompile(`^\s*import\s+(['"][^'"]*['"])`)
	reDynamicImportAssign = regexp.MustCompile(`^\s*(?:export\s+)?(?:const|let|var)\s+(\{[^}]+\}|[A-Za-z_$][A-Za-z0-9_$]*)\s*=\s*(?:await\s+)?import\s*\((.+)\)\s*;?\s*$`)
	reRequireAssign       = regexp.MustCompile(`^\s*(?:export\s+)?(?:const|let|var)\s+(\{[^}]+\}|[A-Za-z_$][A-Za-z0-9_$]*)\s*=\s*require\s*\((.+)\)(?:\.[A-Za-z_$][A-Za-z0-9_$]*)?\s*;?\s*$`)
	reDynamicImportCall   = regexp.MustCompile(`\bimport\s*\(`)
	reRequireCall         = regexp.MustCompile(`\brequire\s*\(`)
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
	maskedCode, commentFree := maskNonCodePreserveLayout(src)
	maskedLines := strings.Split(maskedCode, "\n")
	origLines := strings.Split(commentFree, "\n")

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

	for idx, rawMasked := range maskedLines {
		lineNum := idx + 1
		if strings.TrimSpace(rawMasked) == "" {
			continue
		}
		rawOrig := origLines[idx]

		// 1. Bare side-effect ESM import: `import './internal.mjs';`
		if loc := reESMImportBare.FindStringSubmatchIndex(rawMasked); len(loc) >= 4 {
			if target, ok := staticStringArg(rawOrig[loc[2]:loc[3]]); ok {
				addImport(Import{
					Source:      target,
					NameAliases: make(map[string]string),
					Line:        lineNum,
				})
				continue
			}
		}

		// 2. Destructured / bound dynamic import or require assignment.
		handledLine := false
		if loc := reDynamicImportAssign.FindStringSubmatchIndex(rawMasked); len(loc) >= 6 {
			handledLine = true
			binding := rawOrig[loc[2]:loc[3]]
			rawArg := rawOrig[loc[4]:loc[5]]
			if target, ok := staticStringArg(rawArg); ok {
				addImport(buildBindingImport(binding, target, lineNum))
			} else {
				addUnresolved("dynamic_import", rawArg, lineNum)
			}
		} else if loc := reRequireAssign.FindStringSubmatchIndex(rawMasked); len(loc) >= 6 {
			handledLine = true
			binding := rawOrig[loc[2]:loc[3]]
			rawArg := rawOrig[loc[4]:loc[5]]
			if target, ok := staticStringArg(rawArg); ok {
				addImport(buildBindingImport(binding, target, lineNum))
			} else {
				addUnresolved("require", rawArg, lineNum)
			}
		}

		// 3. Inline / bare dynamic import(...) and require(...) calls on the line.
		if !handledLine {
			scanCalls := func(re *regexp.Regexp, kind string) {
				for _, loc := range re.FindAllStringIndex(rawMasked, -1) {
					if isMemberOrDeclCall(rawMasked, loc[0]) {
						continue
					}
					openParen := strings.LastIndexByte(rawMasked[:loc[1]], '(')
					if openParen < 0 {
						continue
					}
					argStart, argEnd, closeParen, ok := extractBalancedParenSpan(rawMasked, openParen)
					if !ok || isFollowedByBrace(rawMasked, closeParen+1) {
						continue
					}
					rawArg := strings.TrimSpace(rawOrig[argStart:argEnd])
					if rawArg == "" {
						continue
					}
					if target, isStatic := staticStringArg(rawArg); isStatic {
						addImport(Import{
							Source:      target,
							NameAliases: make(map[string]string),
							Line:        lineNum,
						})
					} else {
						addUnresolved(kind, rawArg, lineNum)
					}
				}
			}
			scanCalls(reDynamicImportCall, "dynamic_import")
			scanCalls(reRequireCall, "require")
		}

		// 4. CommonJS exports tracking (match structure on maskedCode, read identifiers from origLine).
		if loc := reCJSExportsProp.FindStringSubmatchIndex(rawMasked); len(loc) >= 6 {
			exportedNames[rawOrig[loc[2]:loc[3]]] = true
			if rhsIdent := reCJSSimpleIdent.FindStringSubmatch(strings.TrimSpace(rawOrig[loc[4]:loc[5]])); rhsIdent != nil {
				exportedNames[rhsIdent[1]] = true
			}
		} else if loc := reCJSModuleExports.FindStringSubmatchIndex(rawMasked); len(loc) >= 4 {
			rhs := strings.TrimSpace(rawOrig[loc[2]:loc[3]])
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
// while preserving byte positions and newlines.
func stripCommentsPreserveLines(src []byte) string {
	_, commentFree := maskNonCodePreserveLayout(src)
	return commentFree
}

// MaskNonCodePreserveLayout produces two strings of identical byte length and
// newline positions as src: maskedCode (non-code replaced with spaces) and
// commentFree (comments replaced with spaces while string/template contents
// stay intact so literal targets can be sliced by matching byte offsets).
func MaskNonCodePreserveLayout(src []byte) (string, string) {
	return maskNonCodePreserveLayout(src)
}

// maskNonCodePreserveLayout produces two strings of identical byte length and
// newline positions as src:
//   - maskedCode: comments, string contents ('...'/'...'/`...` outside ${...}),
//     and regex literal contents are replaced with spaces so regex scanners only
//     see active JavaScript/TypeScript code tokens.
//   - commentFree: comments are replaced with spaces while string/template
//     contents stay intact so original argument literals can be sliced by byte offset.
func maskNonCodePreserveLayout(src []byte) (string, string) {
	masked := make([]byte, len(src))
	commentFree := make([]byte, len(src))

	const (
		stateCode = iota
		stateSingle
		stateDouble
		stateTemplate
		stateRegex
		stateLineComment
		stateBlockComment
	)

	state := stateCode
	regexClass := false
	canStartRegex := true
	lastWord := make([]byte, 0, 16)
	var interpBraces []int

	flushWord := func() {
		if len(lastWord) == 0 {
			return
		}
		switch string(lastWord) {
		case "return", "case", "throw", "typeof", "void", "delete", "await", "yield", "in", "of", "else", "new", "do":
			canStartRegex = true
		default:
			canStartRegex = false
		}
		lastWord = lastWord[:0]
	}

	for i := 0; i < len(src); i++ {
		c := src[i]
		keepLF := byte(' ')
		if c == '\n' {
			keepLF = '\n'
		}

		switch state {
		case stateLineComment:
			masked[i] = keepLF
			commentFree[i] = keepLF
			if c == '\n' {
				state = stateCode
				canStartRegex = true
			}

		case stateBlockComment:
			masked[i] = keepLF
			commentFree[i] = keepLF
			if c == '*' && i+1 < len(src) && src[i+1] == '/' {
				masked[i+1] = ' '
				commentFree[i+1] = ' '
				i++
				state = stateCode
			}

		case stateSingle, stateDouble:
			commentFree[i] = c
			quoteByte := byte('\'')
			if state == stateDouble {
				quoteByte = '"'
			}
			if c == '\\' && i+1 < len(src) {
				masked[i] = keepLF
				next := src[i+1]
				if next == '\n' {
					masked[i+1] = '\n'
				} else {
					masked[i+1] = ' '
				}
				commentFree[i+1] = next
				i++
				continue
			}
			if c == quoteByte {
				masked[i] = c
				state = stateCode
				canStartRegex = false
			} else if c == '\n' {
				masked[i] = '\n'
				// Unterminated single/double quote at unescaped newline: recover to code state.
				state = stateCode
				canStartRegex = true
			} else {
				masked[i] = ' '
			}

		case stateTemplate:
			commentFree[i] = c
			if c == '\\' && i+1 < len(src) {
				masked[i] = keepLF
				next := src[i+1]
				if next == '\n' {
					masked[i+1] = '\n'
				} else {
					masked[i+1] = ' '
				}
				commentFree[i+1] = next
				i++
				continue
			}
			if c == '`' {
				masked[i] = c
				state = stateCode
				canStartRegex = false
			} else if c == '$' && i+1 < len(src) && src[i+1] == '{' {
				masked[i] = '$'
				masked[i+1] = '{'
				commentFree[i+1] = '{'
				i++
				interpBraces = append(interpBraces, 1)
				state = stateCode
				canStartRegex = true
			} else {
				masked[i] = keepLF
			}

		case stateRegex:
			commentFree[i] = c
			if c == '\\' && i+1 < len(src) && src[i+1] != '\n' {
				masked[i] = ' '
				masked[i+1] = ' '
				commentFree[i+1] = src[i+1]
				i++
				continue
			}
			if c == '\n' {
				masked[i] = '\n'
				state = stateCode
				regexClass = false
				canStartRegex = true
				continue
			}
			if c == '[' {
				regexClass = true
				masked[i] = ' '
				continue
			}
			if c == ']' {
				regexClass = false
				masked[i] = ' '
				continue
			}
			if c == '/' && !regexClass {
				masked[i] = '/'
				state = stateCode
				canStartRegex = false
			} else {
				masked[i] = ' '
			}

		case stateCode:
			if c == '/' && i+1 < len(src) {
				if src[i+1] == '/' {
					flushWord()
					masked[i] = ' '
					commentFree[i] = ' '
					masked[i+1] = ' '
					commentFree[i+1] = ' '
					i++
					state = stateLineComment
					continue
				}
				if src[i+1] == '*' {
					flushWord()
					masked[i] = ' '
					commentFree[i] = ' '
					masked[i+1] = ' '
					commentFree[i+1] = ' '
					i++
					state = stateBlockComment
					continue
				}
				flushWord()
				if canStartRegex {
					masked[i] = c
					commentFree[i] = c
					state = stateRegex
					regexClass = false
					continue
				}
			}

			masked[i] = c
			commentFree[i] = c

			switch c {
			case '\'':
				flushWord()
				state = stateSingle
			case '"':
				flushWord()
				state = stateDouble
			case '`':
				flushWord()
				state = stateTemplate
			case '{':
				flushWord()
				if n := len(interpBraces); n > 0 {
					interpBraces[n-1]++
				}
				canStartRegex = true
			case '}':
				flushWord()
				if n := len(interpBraces); n > 0 {
					interpBraces[n-1]--
					if interpBraces[n-1] == 0 {
						interpBraces = interpBraces[:n-1]
						state = stateTemplate
						continue
					}
				}
				canStartRegex = true
			case '(', '[', ',', ';', ':', '?', '=', '!', '&', '|', '^', '~', '+', '-', '*', '%', '<', '>':
				flushWord()
				canStartRegex = true
			case ')', ']':
				flushWord()
				canStartRegex = false
			case ' ', '\t', '\r', '\n':
				flushWord()
			default:
				if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '$' {
					if len(lastWord) < cap(lastWord) {
						lastWord = append(lastWord, c)
					} else {
						canStartRegex = false
					}
				} else {
					flushWord()
				}
			}
		}
	}

	return string(masked), string(commentFree)
}

func isMemberOrDeclCall(maskedLine string, callStart int) bool {
	j := callStart - 1
	for j >= 0 && (maskedLine[j] == ' ' || maskedLine[j] == '\t') {
		j--
	}
	if j >= 0 && maskedLine[j] == '.' {
		return true
	}
	if j >= len("function")-1 && maskedLine[j-len("function")+1:j+1] == "function" {
		prev := j - len("function")
		if prev < 0 || !isIdentChar(maskedLine[prev]) {
			return true
		}
	}
	return false
}

func isIdentChar(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '$'
}

func extractBalancedParenSpan(maskedLine string, openParen int) (int, int, int, bool) {
	depth := 0
	for i := openParen; i < len(maskedLine); i++ {
		switch maskedLine[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return openParen + 1, i, i, true
			}
		}
	}
	return 0, 0, 0, false
}

func isFollowedByBrace(maskedLine string, start int) bool {
	for i := start; i < len(maskedLine); i++ {
		switch maskedLine[i] {
		case ' ', '\t':
			continue
		case '{':
			return true
		default:
			return false
		}
	}
	return false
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
