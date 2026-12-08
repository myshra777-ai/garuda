//go:build !cgo

// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package typescript

import (
	"regexp"
	"strings"
)

// Declaration headers that span several lines.
//
// The pure-Go parser matched each declaration on one line, so it missed
// whatever a formatter wraps: `export function createStep<\n  TInvoke,\n ...`,
// `export const useStore = (\n  query?: ...\n) => {`, `export class
// StepResponse<TOutput, TCompensateInput = TOutput> {`, and every
// `import {\n a,\n b\n} from "x"`. On medusajs/medusa that left 1,157 call
// edges for 1.28M lines. These helpers join a declaration's lines until its
// header is complete and parse it with a small bracket-aware scanner.

const maxHeaderLines = 40

const identPattern = `[A-Za-z_$][A-Za-z0-9_$]*`

var (
	reFuncStart  = regexp.MustCompile(`^\s*(export\s+)?(default\s+)?(?:declare\s+)?(async\s+)?function\s*\*?\s*(` + identPattern + `)`)
	reArrowStart = regexp.MustCompile(`^\s*(export\s+)?(?:declare\s+)?(?:const|let|var)\s+(` + identPattern + `)\s*`)
	reCJSFnStart = regexp.MustCompile(`^\s*(?:module\.)?exports\.(` + identPattern + `)\s*=`)
	reClassStart = regexp.MustCompile(`^\s*(export\s+)?(?:default\s+)?(?:declare\s+)?(abstract\s+)?class\s+(` + identPattern + `)`)
	reIfaceStart = regexp.MustCompile(`^\s*(export\s+)?(?:declare\s+)?interface\s+(` + identPattern + `)`)
	// A class member that may be a method: modifiers, optional get/set, a
	// name, then generics or a parameter list.
	reMemberStart = regexp.MustCompile(`^\s*((?:(?:public|private|protected|readonly|static|override|abstract|declare|async)\s+)*)(?:(?:get|set)\s+)?\*?\s*(#?` + identPattern + `)\s*\??\s*(?:<|\()`)
	// A class property holding an arrow function: `handle = async (req) => {`.
	reMemberArrowStart = regexp.MustCompile(`^\s*((?:(?:public|private|protected|readonly|static|override)\s+)*)(#?` + identPattern + `)\s*(?::[^=]*)?=\s*(async\s+)?(?:<|\(|` + identPattern + `\s*=>)`)
)

type headerStatus int

const (
	headerNeedMore headerStatus = iota
	headerDone
	headerFail
)

// declHeader is a parsed function, method or arrow header.
type declHeader struct {
	name       string
	params     string
	returnType string
	exported   bool
	async      bool
	arrow      bool
}

// classHeader is a parsed class or interface header.
type classHeader struct {
	name       string
	extends    []string
	implements []string
	exported   bool
	abstract   bool
}

// skipBalanced returns the index just past the bracket that closes the one
// at s[pos], skipping string literals. ok is false when s ends first.
func skipBalanced(s string, pos int, open, close byte) (int, bool) {
	depth := 0
	var quote byte
	for i := pos; i < len(s); i++ {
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
		case open:
			depth++
		case close:
			// The '>' of an arrow (`() => void`) inside generics is not a
			// closing angle bracket.
			if close == '>' && i > 0 && s[i-1] == '=' {
				continue
			}
			depth--
			if depth == 0 {
				return i + 1, true
			}
		}
	}
	return len(s), false
}

func skipSpace(s string, i int) int {
	for i < len(s) && (s[i] == ' ' || s[i] == '\t' || s[i] == '\r' || s[i] == '\n') {
		i++
	}
	return i
}

// scanTypeUntil reads a type annotation from s[i:] up to the first stop
// byte at bracket depth 0. stopArrow also stops at "=>". It returns the
// type text, the index of the stop, and whether a stop was found.
func scanTypeUntil(s string, i int, stops string, stopArrow, leadingObjectType bool) (string, int, bool) {
	start := i
	depth := 0
	var quote byte
	for ; i < len(s); i++ {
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
			continue
		case '(', '[', '<':
			depth++
			continue
		case ')', ']':
			depth--
			continue
		case '>':
			if i > 0 && s[i-1] == '=' {
				if depth == 0 && stopArrow {
					return strings.TrimSpace(s[start : i-1]), i - 1, true
				}
				continue
			}
			depth--
			continue
		case '{':
			if leadingObjectType && depth == 0 && strings.TrimSpace(s[start:i]) == "" {
				// An object type: `): { ok: boolean } {`.
				end, ok := skipBalanced(s, i, '{', '}')
				if !ok {
					return "", len(s), false
				}
				i = end - 1
				continue
			}
		}
		if depth == 0 && strings.IndexByte(stops, c) >= 0 {
			if c == '=' && i+1 < len(s) && s[i+1] == '>' {
				if stopArrow {
					return strings.TrimSpace(s[start:i]), i, true
				}
				continue
			}
			return strings.TrimSpace(s[start:i]), i, true
		}
	}
	return "", len(s), false
}

// parseParamsAndBody parses `<generics>(params): Ret {` (or `=>` when arrow)
// starting at s[i].
func parseParamsAndBody(s string, i int, arrow bool, h *declHeader) headerStatus {
	i = skipSpace(s, i)
	if i >= len(s) {
		return headerNeedMore
	}
	if s[i] == '<' {
		end, ok := skipBalanced(s, i, '<', '>')
		if !ok {
			return headerNeedMore
		}
		i = skipSpace(s, end)
		if i >= len(s) {
			return headerNeedMore
		}
	}
	if s[i] != '(' {
		return headerFail
	}
	end, ok := skipBalanced(s, i, '(', ')')
	if !ok {
		return headerNeedMore
	}
	h.params = s[i+1 : end-1]
	i = skipSpace(s, end)
	if i >= len(s) {
		return headerNeedMore
	}
	if s[i] == ':' {
		stops := "{;"
		if arrow {
			stops = ";"
		}
		ret, at, found := scanTypeUntil(s, i+1, stops, arrow, true)
		if !found {
			return headerNeedMore
		}
		h.returnType = ret
		i = at
	}
	if arrow {
		if strings.HasPrefix(s[i:], "=>") {
			return headerDone
		}
		return headerFail
	}
	if s[i] == '{' {
		return headerDone
	}
	return headerFail
}

// parseFuncHeader parses `export async function name<T>(params): Ret {`.
func parseFuncHeader(s string) (declHeader, headerStatus) {
	m := reFuncStart.FindStringSubmatchIndex(s)
	if m == nil {
		return declHeader{}, headerFail
	}
	h := declHeader{
		name:     s[m[8]:m[9]],
		exported: m[2] >= 0,
		async:    m[6] >= 0,
	}
	return h, parseParamsAndBody(s, m[1], false, &h)
}

// parseArrowHeader parses `export const name: T = async <T>(params): Ret =>`
// as well as `const name = async function(params) {` function expressions.
func parseArrowHeader(s string) (declHeader, headerStatus) {
	var h declHeader
	var i int
	if cm := reCJSFnStart.FindStringSubmatchIndex(s); cm != nil {
		h = declHeader{name: s[cm[2]:cm[3]], exported: true}
		i = cm[1]
	} else {
		m := reArrowStart.FindStringSubmatchIndex(s)
		if m == nil {
			return declHeader{}, headerFail
		}
		h = declHeader{name: s[m[4]:m[5]], exported: m[2] >= 0, arrow: true}
		i = skipSpace(s, m[1])
		if i >= len(s) {
			return h, headerNeedMore
		}
		if s[i] == ':' {
			_, at, found := scanTypeUntil(s, i+1, "=;", false, true)
			if !found {
				return h, headerNeedMore
			}
			if s[at] != '=' {
				return h, headerFail
			}
			i = at
		}
		if s[i] != '=' || (i+1 < len(s) && (s[i+1] == '=' || s[i+1] == '>')) {
			return h, headerFail
		}
		i++
	}
	i = skipSpace(s, i)
	if i >= len(s) {
		return h, headerNeedMore
	}
	if strings.HasPrefix(s[i:], "async") && (i+5 == len(s) || !isIdentByte(s[i+5])) {
		h.async = true
		i = skipSpace(s, i+5)
		if i >= len(s) {
			return h, headerNeedMore
		}
	}
	// Function expression assigned to variable or CJS export: `= function [name](...) {`
	if strings.HasPrefix(s[i:], "function") && (i+8 == len(s) || !isIdentByte(s[i+8])) {
		h.arrow = false
		i = skipSpace(s, i+8)
		if i < len(s) && s[i] == '*' {
			i = skipSpace(s, i+1)
		}
		if i < len(s) && isIdentStart(s[i]) {
			for i < len(s) && isIdentByte(s[i]) {
				i++
			}
		}
		return h, parseParamsAndBody(s, i, false, &h)
	}
	// A single unparenthesised parameter: `x => ...`.
	if isIdentStart(s[i]) {
		j := i
		for j < len(s) && isIdentByte(s[j]) {
			j++
		}
		k := skipSpace(s, j)
		if k >= len(s) {
			return h, headerNeedMore
		}
		if strings.HasPrefix(s[k:], "=>") {
			h.params = s[i:j]
			return h, headerDone
		}
		return h, headerFail
	}
	h.arrow = true
	return h, parseParamsAndBody(s, i, true, &h)
}

// parseMemberHeader parses a class method header (`async get<T>(a): R {`)
// or an arrow-function property (`handle = async (req) => {`).
func parseMemberHeader(s string) (declHeader, headerStatus) {
	if m := reMemberArrowStart.FindStringSubmatchIndex(s); m != nil {
		h := declHeader{name: s[m[4]:m[5]], arrow: true, async: m[6] >= 0}
		eq := strings.Index(s[m[4]:], "=")
		if eq < 0 {
			return h, headerFail
		}
		i := skipSpace(s, m[4]+eq+1)
		if h.async {
			i = skipSpace(s, i+len("async"))
		}
		if i < len(s) && isIdentStart(s[i]) {
			j := i
			for j < len(s) && isIdentByte(s[j]) {
				j++
			}
			h.params = s[i:j]
			return h, headerDone
		}
		return h, parseParamsAndBody(s, i, true, &h)
	}
	m := reMemberStart.FindStringSubmatchIndex(s)
	if m == nil {
		return declHeader{}, headerFail
	}
	h := declHeader{name: strings.TrimPrefix(s[m[4]:m[5]], "#")}
	if isTSControlKeyword(h.name) || isTSStatementKeyword(h.name) {
		return h, headerFail
	}
	h.async = strings.Contains(s[m[2]:m[3]], "async")
	return h, parseParamsAndBody(s, m[5], false, &h)
}

// parseTypeList splits `A<B, C>, D` at depth-0 commas.
func parseTypeList(s string) []string {
	var out []string
	depth := 0
	start := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '<', '(', '[', '{':
			depth++
		case '>', ')', ']', '}':
			depth--
		case ',':
			if depth == 0 {
				if v := UnwrapTSTypeAnnotation(s[start:i]); v != "" {
					out = append(out, v)
				}
				start = i + 1
			}
		}
	}
	if v := UnwrapTSTypeAnnotation(s[start:]); v != "" {
		out = append(out, v)
	}
	return out
}

// parseClassLikeHeader parses a class or interface header up to its `{`.
func parseClassLikeHeader(s string, iface bool) (classHeader, headerStatus) {
	var h classHeader
	var i int
	if iface {
		m := reIfaceStart.FindStringSubmatchIndex(s)
		if m == nil {
			return h, headerFail
		}
		h.name, h.exported, i = s[m[4]:m[5]], m[2] >= 0, m[1]
	} else {
		m := reClassStart.FindStringSubmatchIndex(s)
		if m == nil {
			return h, headerFail
		}
		h.name, h.exported, h.abstract, i = s[m[6]:m[7]], m[2] >= 0, m[4] >= 0, m[1]
	}
	i = skipSpace(s, i)
	if i >= len(s) {
		return h, headerNeedMore
	}
	if s[i] == '<' {
		end, ok := skipBalanced(s, i, '<', '>')
		if !ok {
			return h, headerNeedMore
		}
		i = end
	}
	// The rest up to `{` at depth 0 holds extends / implements.
	rest, at, found := scanTypeUntil(s, i, "{;", false, false)
	if !found {
		return h, headerNeedMore
	}
	if s[at] != '{' {
		return h, headerFail
	}
	ext, impl := rest, ""
	if k := indexWord(rest, "implements"); k >= 0 {
		ext, impl = rest[:k], rest[k+len("implements"):]
	}
	ext = strings.TrimSpace(ext)
	if strings.HasPrefix(ext, "extends") {
		h.extends = parseTypeList(ext[len("extends"):])
	} else if ext != "" {
		return h, headerFail
	}
	h.implements = parseTypeList(impl)
	return h, headerDone
}

func indexWord(s, w string) int {
	for i := 0; i+len(w) <= len(s); i++ {
		if s[i:i+len(w)] == w && (i == 0 || !isIdentByte(s[i-1])) && (i+len(w) == len(s) || !isIdentByte(s[i+len(w)])) {
			return i
		}
	}
	return -1
}

func isIdentStart(c byte) bool {
	return c == '_' || c == '$' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func isIdentByte(c byte) bool {
	return isIdentStart(c) || (c >= '0' && c <= '9')
}

func isTSStatementKeyword(w string) bool {
	switch w {
	case "else", "do", "try", "finally", "new", "await", "throw", "delete", "void", "yield", "case", "default", "import", "export", "const", "let", "var":
		return true
	}
	return false
}

// joinLines joins lines[i:j+1] after stripping line comments.
func joinLines(lines []string, i, j int) string {
	var b strings.Builder
	for k := i; k <= j && k < len(lines); k++ {
		if k > i {
			b.WriteByte(' ')
		}
		b.WriteString(stripTSLineComment(lines[k]))
	}
	return b.String()
}

// parseMultiline runs parse over a growing window of lines starting at i
// and returns the result and the header's last line.
func parseMultiline[T any](lines []string, i int, parse func(string) (T, headerStatus)) (T, int, bool) {
	var zero T
	for j := i; j < len(lines) && j < i+maxHeaderLines; j++ {
		v, st := parse(joinLines(lines, i, j))
		switch st {
		case headerDone:
			return v, j, true
		case headerFail:
			return zero, i, false
		}
	}
	return zero, i, false
}

// findArrowBodyEnd returns the last line of an arrow function whose header
// starts at line i: the line where the body (a block or an expression)
// closes back to bracket depth 0.
func findArrowBodyEnd(lines []string, i int) int {
	depth := 0
	seenArrow := false
	seenBody := false
	var quote byte
	for k := i; k < len(lines); k++ {
		line := stripTSLineComment(lines[k])
		for p := 0; p < len(line); p++ {
			c := line[p]
			if quote != 0 {
				if c == '\\' {
					p++
				} else if c == quote {
					quote = 0
				}
				continue
			}
			switch c {
			case '\'', '"', '`':
				quote = c
				if seenArrow {
					seenBody = true
				}
				continue
			case '(', '[', '{':
				depth++
			case ')', ']', '}':
				depth--
				if seenBody && depth <= 0 {
					if depth < 0 {
						return k
					}
				}
			case '=':
				if p+1 < len(line) && line[p+1] == '>' && depth == 0 && !seenArrow {
					seenArrow = true
					p++
					continue
				}
			case ';':
				if seenBody && depth == 0 {
					return k
				}
			}
			if seenArrow && c != ' ' && c != '\t' && c != '\r' {
				seenBody = true
			}
		}
		if seenBody && depth == 0 && quote != '`' {
			return k
		}
		if quote == '\'' || quote == '"' {
			quote = 0 // an unterminated quote does not span lines
		}
	}
	return i
}
