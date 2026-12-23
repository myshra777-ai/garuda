//go:build !cgo

// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

// Package typescript provides a 100% pure-Go TypeScript AST & call-graph extractor
// when compiled with CGO_ENABLED=0 (no GCC/Clang/MinGW/Xcode required).
package typescript

import (
	"context"
	"regexp"
	"sort"
	"strings"
)

// Parser is a zero-CGO structural TypeScript parser.
type Parser struct{}

// NewParser constructs a pure-Go TypeScript parser.
// tsParserBackend is part of every cache key: the tree-sitter and fallback
// parsers extract different modules from the same source, and both builds
// share one cache directory.
const tsParserBackend = "fallback"

func NewParser() *Parser {
	return &Parser{}
}

// Close is a no-op for the pure-Go parser.
func (p *Parser) Close() {}

var (
	reFromClause   = regexp.MustCompile(`\bfrom\s+['"][^'"]+['"]`)
	reTSImport     = regexp.MustCompile(`(?m)^\s*import\s+(.+?)\s+from\s+['"]([^'"]+)['"]`)
	reTSReExport   = regexp.MustCompile(`(?m)^\s*export\s+(\*(?:\s+as\s+[A-Za-z_$][A-Za-z0-9_$]*)?|\{[^}]+\})\s+from\s+['"]([^'"]+)['"]`)
	reTSProperty   = regexp.MustCompile(`^\s*(?:(?:public|private|protected)\s+)?(readonly\s+)?([A-Za-z_$][A-Za-z0-9_$]*)(\?)?\s*:\s*([^;=]+)\s*[;=]?`)
	reTSNewAssign  = regexp.MustCompile(`(?:(?:const|let|var)\s+)?((?:this\.)?[A-Za-z_$][A-Za-z0-9_$]*)\s*(?::\s*([^=]+))?=\s*new\s+([A-Za-z_$][A-Za-z0-9_$.]*)\s*(?:<[^>]*>)?\s*\(`)
	reTSCallAssign = regexp.MustCompile(`(?:(?:const|let|var)\s+)?((?:this\.)?[A-Za-z_$][A-Za-z0-9_$]*)\s*(?::\s*([^=]+))?=\s*(?:await\s+)?((?:this\.)?[A-Za-z_$][A-Za-z0-9_$.]*)\s*\(`)
	reTSChainCall  = regexp.MustCompile(`(?:\(\s*await\s+((?:this\.)?[A-Za-z_$][A-Za-z0-9_$.]*)\s*\([^)]*\)\s*\)|((?:this\.)?[A-Za-z_$][A-Za-z0-9_$.]*)\s*\([^)]*\))\s*\.\s*([A-Za-z_$][A-Za-z0-9_$]*)\s*\(`)
	reTSNewExpr    = regexp.MustCompile(`\bnew\s+([A-Za-z_$][A-Za-z0-9_$.]*)\s*(?:<[^>]*>)?\s*\(`)
	reTSCallExpr   = regexp.MustCompile(`\b((?:this\.|super\.)?[A-Za-z_$][A-Za-z0-9_$]*(?:\.[A-Za-z_$][A-Za-z0-9_$]*)*)\s*\(`)
)

// Parse parses TypeScript source bytes into a structured Module without requiring CGO.
func (p *Parser) Parse(_ context.Context, src []byte, path, moduleName string) (*Module, error) {
	text := string(src)
	lines := strings.Split(text, "\n")
	m := &Module{Path: path, Module: moduleName}

	// 1. Extract Imports and Barrel Re-Exports. A formatter wraps long
	// import lists over several lines; join them up to the `from` clause.
	for idx := 0; idx < len(lines); idx++ {
		lineNum := idx + 1
		trimmed := strings.TrimSpace(lines[idx])
		isImport := strings.HasPrefix(trimmed, "import ")
		isReExport := strings.HasPrefix(trimmed, "export ") && (strings.HasPrefix(strings.TrimSpace(trimmed[len("export "):]), "{") ||
			strings.HasPrefix(strings.TrimSpace(trimmed[len("export "):]), "*") ||
			strings.HasPrefix(strings.TrimSpace(trimmed[len("export "):]), "type {"))
		if !isImport && !isReExport {
			continue
		}
		stmt := trimmed
		last := idx
		if !reFromClause.MatchString(stmt) && strings.Contains(stmt, "{") && !strings.Contains(stmt, "}") {
			for j := idx + 1; j < len(lines) && j < idx+maxHeaderLines; j++ {
				stmt += " " + strings.TrimSpace(stripTSLineComment(lines[j]))
				if strings.Contains(lines[j], "}") {
					if j+1 < len(lines) && !reFromClause.MatchString(stmt) && strings.HasPrefix(strings.TrimSpace(lines[j+1]), "from") {
						stmt += " " + strings.TrimSpace(lines[j+1])
						j++
					}
					last = j
					break
				}
			}
		}
		if isImport {
			if im := reTSImport.FindStringSubmatch(stmt); im != nil {
				m.Imports = append(m.Imports, parseTSImportClause(im[1], im[2], lineNum))
			}
		} else if rm := reTSReExport.FindStringSubmatch(stmt); rm != nil {
			clause := strings.TrimSpace(rm[1])
			source := strings.TrimSpace(rm[2])
			if clause == "*" {
				m.ReExports = append(m.ReExports, Import{
					Source:      source,
					Namespace:   "*",
					NameAliases: make(map[string]string),
					Line:        lineNum,
				})
			} else {
				m.ReExports = append(m.ReExports, parseTSImportClause(clause, source, lineNum))
			}
		}
		idx = last
	}

	// 2. Scan lines for Classes, Interfaces, Functions, and Arrows. Headers
	// may span several lines (see headers_nocgo.go).
	for i := 0; i < len(lines); i++ {
		line := stripTSLineComment(lines[i])
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}

		// Class declaration
		if reClassStart.MatchString(line) {
			if ch, _, ok := parseMultiline(lines, i, func(s string) (classHeader, headerStatus) { return parseClassLikeHeader(s, false) }); ok {
				endIdx := findMatchingBraceLine(lines, i)
				cls := Class{
					Name:       ch.name,
					IsExported: ch.exported,
					IsAbstract: ch.abstract,
					Implements: ch.implements,
					LineStart:  i + 1,
					LineEnd:    endIdx + 1,
				}
				if len(ch.extends) > 0 {
					cls.Extends = ch.extends[0]
				}
				parseTSClassBody(lines, i+1, endIdx, &cls)
				m.Classes = append(m.Classes, cls)
				i = endIdx
				continue
			}
		}

		// Interface declaration
		if reIfaceStart.MatchString(line) {
			if ih, _, ok := parseMultiline(lines, i, func(s string) (classHeader, headerStatus) { return parseClassLikeHeader(s, true) }); ok {
				endIdx := findMatchingBraceLine(lines, i)
				iface := Interface{
					Name:       ih.name,
					IsExported: ih.exported,
					Extends:    ih.extends,
					LineStart:  i + 1,
					LineEnd:    endIdx + 1,
				}
				for j := i + 1; j < endIdx && j < len(lines); j++ {
					pLine := strings.TrimSpace(stripTSLineComment(lines[j]))
					if pLine == "" || pLine == "}" {
						continue
					}
					if pm := reTSProperty.FindStringSubmatch(pLine); pm != nil && !strings.Contains(pLine, "(") {
						iface.Properties = append(iface.Properties, Property{
							Name:       strings.TrimSpace(pm[2]),
							Type:       UnwrapTSTypeAnnotation(pm[4]),
							IsOptional: strings.TrimSpace(pm[3]) == "?",
							IsReadonly: strings.TrimSpace(pm[1]) != "",
						})
					}
				}
				m.Interfaces = append(m.Interfaces, iface)
				i = endIdx
				continue
			}
		}

		// Top-level function declaration
		if reFuncStart.MatchString(line) {
			if fh, _, ok := parseMultiline(lines, i, parseFuncHeader); ok {
				endIdx := findMatchingBraceLine(lines, i)
				m.Functions = append(m.Functions, functionFromHeader(lines, fh, i, endIdx, ""))
				i = endIdx
				continue
			}
		}

		// Top-level arrow/function expression or CommonJS exports assignment.
		if (reArrowStart.MatchString(line) || reCJSFnStart.MatchString(line)) && (strings.HasPrefix(trimmed, "export") || strings.HasPrefix(trimmed, "module.") || line == trimmed) {
			if ah, _, ok := parseMultiline(lines, i, parseArrowHeader); ok {
				var endIdx int
				if ah.arrow {
					endIdx = findArrowBodyEnd(lines, i)
				} else {
					endIdx = findMatchingBraceLine(lines, i)
				}
				m.Functions = append(m.Functions, functionFromHeader(lines, ah, i, endIdx, ""))
				i = endIdx
				continue
			}
		}

		// Any other block-opening statement at module level (an object
		// literal, a call with a callback) is skipped whole so its inner
		// lines are not read as declarations.
	}

	extractCJSAndDynamic(src, m)
	return m, nil
}

func parseTSClassBody(lines []string, startIdx, endIdx int, cls *Class) {
	for i := startIdx; i < endIdx && i < len(lines); i++ {
		line := stripTSLineComment(lines[i])
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || trimmed == "}" || strings.HasPrefix(trimmed, "@") {
			continue
		}
		if reMemberArrowStart.MatchString(line) || reMemberStart.MatchString(line) {
			if mh, _, ok := parseMultiline(lines, i, parseMemberHeader); ok {
				var mEnd int
				if mh.arrow {
					mEnd = findArrowBodyEnd(lines, i)
				} else {
					mEnd = findMatchingBraceLine(lines, i)
				}
				if mEnd >= endIdx {
					mEnd = endIdx - 1
				}
				if mEnd < i {
					mEnd = i
				}
				cls.Methods = append(cls.Methods, functionFromHeader(lines, mh, i, mEnd, cls.Name))
				i = mEnd
				continue
			}
		}
		if pm := reTSProperty.FindStringSubmatch(line); pm != nil && !strings.Contains(line, "(") {
			cls.Properties = append(cls.Properties, Property{
				Name:       strings.TrimSpace(pm[2]),
				Type:       UnwrapTSTypeAnnotation(pm[4]),
				IsOptional: strings.TrimSpace(pm[3]) == "?",
				IsReadonly: strings.TrimSpace(pm[1]) != "",
			})
		}
	}
}

// functionFromHeader builds a Function from a parsed header spanning lines
// start..end and reads the calls in its body.
func functionFromHeader(lines []string, h declHeader, start, end int, receiver string) Function {
	localTypes := make(map[string]string)
	fn := Function{
		Name:       h.name,
		Params:     parseTSParams(h.params, localTypes),
		ReturnType: UnwrapTSTypeAnnotation(h.returnType),
		IsAsync:    h.async,
		IsArrow:    h.arrow,
		IsExported: h.exported,
		Receiver:   receiver,
		LineStart:  start + 1,
		LineEnd:    end + 1,
		LocalTypes: localTypes,
	}
	for _, t := range localTypes {
		if !strings.HasPrefix(t, "this.") {
			fn.ParamTypes = append(fn.ParamTypes, t)
		}
	}
	sort.Strings(fn.ParamTypes)
	if end < start {
		end = start
	}
	if end >= len(lines) {
		end = len(lines) - 1
	}
	fn.Calls, fn.CallSites = extractTSBodyCallsWithLines(lines[start:end+1], start+1, fn.Name, fn.LocalTypes)
	return fn
}

func parseTSParams(rawParams string, localTypes map[string]string) []string {
	var names []string
	if strings.TrimSpace(rawParams) == "" {
		return names
	}
	for _, part := range splitTopLevel(rawParams, ',') {
		p := strings.TrimSpace(part)
		if p == "" {
			continue
		}
		for _, mod := range []string{"public ", "private ", "protected ", "readonly "} {
			p = strings.TrimSpace(strings.TrimPrefix(p, mod))
		}
		if eq := strings.Index(p, "="); eq >= 0 {
			p = strings.TrimSpace(p[:eq])
		}
		if colon := strings.Index(p, ":"); colon >= 0 {
			pName := strings.TrimSuffix(strings.TrimSpace(p[:colon]), "?")
			tName := UnwrapTSTypeAnnotation(p[colon+1:])
			if pName != "" {
				names = append(names, pName)
				if tName != "" && localTypes != nil {
					localTypes[pName] = tName
					localTypes["this."+pName] = tName
				}
			}
		} else {
			pName := strings.TrimSuffix(strings.TrimSpace(p), "?")
			if pName != "" {
				names = append(names, pName)
			}
		}
	}
	return names
}

// splitTopLevel splits s at sep outside brackets and strings, so a
// parameter typed Record<string, Order> stays one parameter.
func splitTopLevel(s string, sep byte) []string {
	var out []string
	depth := 0
	var quote byte
	start := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if c == '\\' {
				i++
			} else if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '\'', '"', '`':
			quote = c
		case '(', '[', '{', '<':
			depth++
		case ')', ']', '}':
			depth--
		case '>':
			if i == 0 || s[i-1] != '=' {
				depth--
			}
		default:
			if c == sep && depth == 0 {
				out = append(out, s[start:i])
				start = i + 1
			}
		}
	}
	return append(out, s[start:])
}

func extractTSBodyCallsWithLines(bodyLines []string, startLine int, selfFuncName string, localTypes map[string]string) ([]string, []CallSite) {
	var calls []string
	var sites []CallSite
	for idx, raw := range bodyLines {
		lineNum := startLine + idx
		line := stripTSLineComment(raw)
		for _, nam := range reTSNewAssign.FindAllStringSubmatch(line, -1) {
			lhs := strings.TrimSpace(nam[1])
			annot := UnwrapTSTypeAnnotation(nam[2])
			ctor := UnwrapTSTypeAnnotation(nam[3])
			if lhs != "" && localTypes != nil {
				if annot != "" {
					localTypes[lhs] = annot
				} else if ctor != "" {
					localTypes[lhs] = ctor
				}
			}
		}
		for _, cam := range reTSCallAssign.FindAllStringSubmatch(line, -1) {
			lhs := strings.TrimSpace(cam[1])
			annot := UnwrapTSTypeAnnotation(cam[2])
			rhsCall := strings.TrimSpace(cam[3])
			if lhs != "" && localTypes != nil {
				if annot != "" {
					localTypes[lhs] = annot
				} else if rhsCall != "" && !isTSControlKeyword(rhsCall) && !strings.HasPrefix(rhsCall, "new ") {
					if _, exists := localTypes[lhs]; !exists {
						localTypes[lhs] = rhsCall
					}
				}
			}
		}
		for _, chm := range reTSChainCall.FindAllStringSubmatch(line, -1) {
			producer := strings.TrimSpace(chm[1])
			if producer == "" {
				producer = strings.TrimSpace(chm[2])
			}
			chainedMethod := strings.TrimSpace(chm[3])
			if producer != "" && chainedMethod != "" && !isTSControlKeyword(producer) {
				target := producer + "()." + chainedMethod
				calls = append(calls, target)
				sites = append(sites, CallSite{Target: target, Line: lineNum})
			}
		}
		for _, nm := range reTSNewExpr.FindAllStringSubmatch(line, -1) {
			ctor := UnwrapTSTypeAnnotation(nm[1])
			if ctor != "" {
				calls = append(calls, ctor)
				sites = append(sites, CallSite{Target: ctor, Line: lineNum})
			}
		}
		for _, cm := range reTSCallExpr.FindAllStringSubmatch(line, -1) {
			callee := strings.TrimSpace(cm[1])
			if callee == "" || isTSControlKeyword(callee) {
				continue
			}
			if idx == 0 && callee == selfFuncName {
				continue
			}
			if strings.Contains(line, "new "+callee+"(") {
				continue
			}
			calls = append(calls, callee)
			sites = append(sites, CallSite{Target: callee, Line: lineNum})
		}
	}
	return calls, sites
}

func parseTSImportClause(clause, source string, line int) Import {
	imp := Import{
		Source:      strings.TrimSpace(source),
		NameAliases: make(map[string]string),
		Line:        line,
	}
	c := strings.TrimSpace(clause)
	if strings.HasPrefix(c, "type ") || strings.HasPrefix(c, "type\t") {
		// `import type ...` / `export type ... from`: matches the cgo parser.
		imp.IsTypeOnly = true
		c = strings.TrimSpace(c[len("type"):])
	}
	if strings.HasPrefix(c, "* as ") {
		imp.Namespace = strings.TrimSpace(strings.TrimPrefix(c, "* as "))
		return imp
	}
	if bStart := strings.Index(c, "{"); bStart >= 0 {
		prefix := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(c[:bStart]), ","))
		if prefix != "" {
			imp.Default = prefix
		}
		bEnd := strings.LastIndex(c, "}")
		if bEnd > bStart {
			inner := c[bStart+1 : bEnd]
			totalNamed, typeNamed := 0, 0
			for _, spec := range strings.Split(inner, ",") {
				s := strings.TrimSpace(spec)
				if s == "" {
					continue
				}
				totalNamed++
				if strings.HasPrefix(s, "type ") {
					typeNamed++
					s = strings.TrimSpace(s[len("type "):])
				}
				if asIdx := strings.Index(s, " as "); asIdx >= 0 {
					orig := strings.TrimSpace(s[:asIdx])
					al := strings.TrimSpace(s[asIdx+4:])
					if orig != "" {
						imp.Names = append(imp.Names, orig)
						if al != "" {
							imp.NameAliases[al] = orig
						}
					}
				} else {
					imp.Names = append(imp.Names, s)
					imp.NameAliases[s] = s
				}
			}
			if totalNamed > 0 && typeNamed == totalNamed && imp.Default == "" {
				imp.IsTypeOnly = true
			}
		}
		return imp
	}
	imp.Default = strings.TrimSpace(strings.TrimPrefix(c, "type "))
	return imp
}

func findMatchingBraceLine(lines []string, startIdx int) int {
	depth := 0
	started := false
	for i := startIdx; i < len(lines); i++ {
		line := stripTSLineComment(lines[i])
		for j := 0; j < len(line); j++ {
			switch line[j] {
			case '{':
				depth++
				started = true
			case '}':
				depth--
				if started && depth <= 0 {
					return i
				}
			}
		}
	}
	return startIdx
}

func stripTSLineComment(s string) string {
	inSingle, inDouble, inBacktick := false, false, false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '\\' && i+1 < len(s) {
			i++
			continue
		}
		switch {
		case c == '\'' && !inDouble && !inBacktick:
			inSingle = !inSingle
		case c == '"' && !inSingle && !inBacktick:
			inDouble = !inDouble
		case c == '`' && !inSingle && !inDouble:
			inBacktick = !inBacktick
		case c == '/' && i+1 < len(s) && s[i+1] == '/' && !inSingle && !inDouble && !inBacktick:
			return s[:i]
		}
	}
	return s
}

func isTSControlKeyword(w string) bool {
	switch w {
	case "if", "for", "while", "switch", "catch", "function", "return", "typeof", "instanceof", "super", "async", "await":
		return true
	default:
		return false
	}
}
