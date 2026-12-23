// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package python

import (
	"regexp"
	"strings"
)

// ─────────────────────────────────────────────────────────────────────────────
// Public types
// ─────────────────────────────────────────────────────────────────────────────

// DynamicImportRef captures a dynamically constructed Python import call whose
// module target cannot be statically resolved from string literals.
type DynamicImportRef struct {
	Kind string // "importlib" | "__import__"
	Expr string
	Line int
}

type Module struct {
	Path              string
	Module            string // dotted module path derived from file
	Classes           []Class
	Functions         []Function
	Imports           []Import
	UnresolvedDynamic []DynamicImportRef
}

type Class struct {
	Name       string
	Bases      []string
	Decorators []string
	Docstring  string
	LineStart  int
	LineEnd    int
	IsExported bool
	Methods    []Function
	// FieldTypes holds class-level annotations (`repo: Repo` -> "self.repo":
	// "Repo") for call resolution, whether or not the class gets an __init__.
	FieldTypes map[string]string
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
	Receiver   string // enclosing class name if method
	Docstring  string
	LineStart  int
	LineEnd    int
	IsExported bool
	Calls      []string
	CallSites  []CallSite
	LocalTypes map[string]string // variable name → instantiated class/type name or "call:<fn>"
	Synthetic  bool              // generated __init__ of a dataclass-like class, not written in source
}

type Import struct {
	Module          string
	Names           []string          // for `from X import a, b` (canonical exported names)
	NameAliases     map[string]string // localAlias → exportedName (for `from X import a as b`)
	Alias           string            // for `import X as Y`
	Line            int
	SourceKind      string // "top_level" | "function_local" | "conditional" | "type_checking" | "importlib"
	IsTypeChecking  bool
	IsConditional   bool
	IsFunctionLocal bool
}

type pyContextBlock struct {
	kind   string // "type_checking" | "conditional"
	indent int
}

var (
	rePyTypeCheckingIf = regexp.MustCompile(`^if\s+(?:typing\.)?TYPE_CHECKING\s*:`)
	rePyConditionalBlk = regexp.MustCompile(`^(?:if\b.*|elif\b.*|else|try|except\b.*|finally)\s*:`)
)

// analysisFrame tracks an open block (class or function) during parsing.
type analysisFrame struct {
	kind     string // "class" or "def"
	indent   int
	classIdx int // index into m.Classes, -1 if none
	funcIdx  int // index into m.Functions or m.Classes[classIdx].Methods
}

// ─────────────────────────────────────────────────────────────────────────────
// Regexes — applied only to logical, string-stripped lines
// ─────────────────────────────────────────────────────────────────────────────

var (
	reClass       = regexp.MustCompile(`^class\s+([A-Za-z_][A-Za-z0-9_]*)\s*(?:\(([^)]*)\))?\s*:`)
	reDef         = regexp.MustCompile(`^(?:async\s+)?def\s+([A-Za-z_][A-Za-z0-9_]*)\s*\(([^)]*)\)\s*(?:->\s*([^:]+))?\s*:`)
	reImport      = regexp.MustCompile(`^import\s+(.+)$`)
	reFromImpt    = regexp.MustCompile(`^from\s+([A-Za-z0-9_.]+)\s+import\s+(.+)$`)
	reDecor       = regexp.MustCompile(`^@([A-Za-z_][A-Za-z0-9_.]*(?:\([^)]*\))?)`)
	rePyCall      = regexp.MustCompile(`\b([A-Za-z_][A-Za-z0-9_]*(?:\.[A-Za-z_][A-Za-z0-9_]*)*)\s*\(`)
	rePySuperCall = regexp.MustCompile(`\bsuper\s*\(\s*[^)]*\)\s*\.\s*([A-Za-z_][A-Za-z0-9_]*)\s*\(`)
	rePyChainCall = regexp.MustCompile(`\b((?:self|cls)\.[A-Za-z_][A-Za-z0-9_]*|[A-Za-z_][A-Za-z0-9_]*)\s*\([^)]*\)\s*\.\s*([A-Za-z_][A-Za-z0-9_]*)\s*\(`)
	rePyAssign    = regexp.MustCompile(`^\s*((?:self\.|cls\.)?[A-Za-z_][A-Za-z0-9_]*)\s*(?::\s*([A-Za-z_][A-Za-z0-9_.\[\], |]*))?\s*=\s*(?:await\s+)?([A-Za-z_][A-Za-z0-9_.]*)\s*\(`)
	rePyTypeAnnot = regexp.MustCompile(`^\s*((?:self\.|cls\.)?[A-Za-z_][A-Za-z0-9_]*)\s*:\s*([A-Za-z_][A-Za-z0-9_.\[\], |]+)`)
	rePyParamTyp  = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*)\s*:\s*([A-Za-z_][A-Za-z0-9_.\[\], |]+)`)
)

// Parse reads Python source and returns a structural module with type annotations and call sites.
func Parse(src, path, moduleName string) (*Module, error) {
	lines := stripAndClean(src)
	m := &Module{Path: path, Module: moduleName}

	var stack []analysisFrame
	var ctxStack []pyContextBlock
	lastDecorators := []string{}
	importlibAliases := map[string]bool{"importlib": true}
	importModuleAliases := map[string]bool{}

	for i := 0; i < len(lines); i++ {
		ln := lines[i]
		if strings.TrimSpace(ln.Text) == "" {
			continue
		}

		indent := ln.Indent
		text := ln.Text

		// Pop stack: any block with indent >= current is closed
		for len(stack) > 0 && indent <= stack[len(stack)-1].indent {
			closeBlock(m, &stack, lines, i)
		}
		for len(ctxStack) > 0 && indent <= ctxStack[len(ctxStack)-1].indent {
			ctxStack = ctxStack[:len(ctxStack)-1]
		}
		inTypeChecking := false
		inConditional := false
		for _, blk := range ctxStack {
			if blk.kind == "type_checking" {
				inTypeChecking = true
			} else if blk.kind == "conditional" {
				inConditional = true
			}
		}
		inFunction := false
		for _, fr := range stack {
			if fr.kind == "def" {
				inFunction = true
				break
			}
		}
		if rePyTypeCheckingIf.MatchString(text) {
			ctxStack = append(ctxStack, pyContextBlock{kind: "type_checking", indent: indent})
			continue
		}
		if rePyConditionalBlk.MatchString(text) {
			ctxStack = append(ctxStack, pyContextBlock{kind: "conditional", indent: indent})
		}
		// Decorator — accumulate for next def/class
		if dm := reDecor.FindStringSubmatch(text); dm != nil {
			lastDecorators = append(lastDecorators, dm[1])
			continue
		}

		// Class
		if cm := reClass.FindStringSubmatch(text); cm != nil {
			cls := Class{
				Name:       cm[1],
				Bases:      parseBases(cm[2]),
				Decorators: lastDecorators,
				LineStart:  ln.LineNum,
				IsExported: !strings.HasPrefix(cm[1], "_"),
			}
			lastDecorators = nil
			m.Classes = append(m.Classes, cls)
			stack = append(stack, analysisFrame{kind: "class", indent: indent, classIdx: len(m.Classes) - 1, funcIdx: -1})
			continue
		}

		// Function / method
		dm := reDef.FindStringSubmatch(text)
		if dm == nil {
			dm = matchNestedDef(text)
		}
		if dm != nil {
			localTypes := parseParamTypes(dm[2])
			fn := Function{
				Name:       dm[1],
				Params:     parseParams(dm[2]),
				ReturnType: UnwrapPythonTypeAnnotation(strings.TrimSpace(dm[3])),
				Decorators: lastDecorators,
				IsAsync:    strings.HasPrefix(strings.TrimSpace(text), "async"),
				LineStart:  ln.LineNum,
				IsExported: !strings.HasPrefix(dm[1], "_"),
				LocalTypes: localTypes,
			}
			lastDecorators = nil

			if len(stack) > 0 && stack[len(stack)-1].kind == "class" {
				ci := stack[len(stack)-1].classIdx
				fn.Receiver = m.Classes[ci].Name
				// A class that writes its own __init__ replaces the generated one.
				if fn.Name == "__init__" && len(m.Classes[ci].Methods) > 0 && m.Classes[ci].Methods[0].Synthetic {
					m.Classes[ci].Methods[0] = fn
					stack = append(stack, analysisFrame{kind: "def", indent: indent, classIdx: ci, funcIdx: 0})
					continue
				}
				m.Classes[ci].Methods = append(m.Classes[ci].Methods, fn)
				stack = append(stack, analysisFrame{kind: "def", indent: indent, classIdx: ci, funcIdx: len(m.Classes[ci].Methods) - 1})
			} else {
				m.Functions = append(m.Functions, fn)
				stack = append(stack, analysisFrame{kind: "def", indent: indent, classIdx: -1, funcIdx: len(m.Functions) - 1})
			}
			continue
		}

		// Class-level attribute type annotations: `repo: OrderRepository` inside class body
		if len(stack) > 0 && stack[len(stack)-1].kind == "class" {
			ci := stack[len(stack)-1].classIdx
			if ci >= 0 && ci < len(m.Classes) {
				if tam := rePyTypeAnnot.FindStringSubmatch(text); tam != nil {
					fieldName := strings.TrimSpace(tam[1])
					fieldType := UnwrapPythonTypeAnnotation(tam[2])
					if fieldName != "" && fieldType != "" && !isPythonKeywordOrBuiltin(fieldType) {
						if !strings.HasPrefix(fieldName, "self.") && !strings.HasPrefix(fieldName, "cls.") {
							fieldName = "self." + fieldName
						}
						if m.Classes[ci].FieldTypes == nil {
							m.Classes[ci].FieldTypes = make(map[string]string)
						}
						m.Classes[ci].FieldTypes[fieldName] = fieldType
						// Only dataclass-like classes get a generated __init__; a plain
						// class with annotations has none, and one that writes its own
						// keeps that (540 phantom __init__ across a 6,171-file corpus).
						if len(m.Classes[ci].Methods) == 0 && generatesInit(m.Classes[ci]) {
							m.Classes[ci].Methods = append(m.Classes[ci].Methods, Function{
								Name:       "__init__",
								Receiver:   m.Classes[ci].Name,
								LineStart:  ln.LineNum,
								LineEnd:    ln.LineNum,
								IsExported: false,
								Synthetic:  true,
							})
						}
					}
				}
			}
		}

		// Extract function/method body calls and local constructor/type bindings when inside an open def block
		if len(stack) > 0 && stack[len(stack)-1].kind == "def" {
			top := stack[len(stack)-1]
			var targetFn *Function
			if top.classIdx >= 0 && top.classIdx < len(m.Classes) && top.funcIdx >= 0 {
				targetFn = &m.Classes[top.classIdx].Methods[top.funcIdx]
			} else if top.classIdx == -1 && top.funcIdx >= 0 && top.funcIdx < len(m.Functions) {
				targetFn = &m.Functions[top.funcIdx]
			}

			if targetFn != nil {
				if targetFn.LocalTypes == nil {
					targetFn.LocalTypes = make(map[string]string)
				}
				if am := rePyAssign.FindStringSubmatch(text); am != nil {
					lhs := strings.TrimSpace(am[1])
					explicitAnnot := UnwrapPythonTypeAnnotation(am[2])
					rhs := strings.TrimSpace(am[3])
					if lhs != "" {
						if explicitAnnot != "" && !isPythonKeywordOrBuiltin(explicitAnnot) {
							targetFn.LocalTypes[lhs] = explicitAnnot
						} else if rhs != "" && !isPythonKeywordOrBuiltin(rhs) {
							targetFn.LocalTypes[lhs] = rhs
						}
					}
				} else if tam := rePyTypeAnnot.FindStringSubmatch(text); tam != nil {
					lhs := strings.TrimSpace(tam[1])
					annot := UnwrapPythonTypeAnnotation(tam[2])
					if lhs != "" && annot != "" && !isPythonKeywordOrBuiltin(annot) {
						targetFn.LocalTypes[lhs] = annot
					}
				}

				// 1. Check super().method() calls
				for _, sm := range rePySuperCall.FindAllStringSubmatch(text, -1) {
					mName := strings.TrimSpace(sm[1])
					if mName != "" {
						callee := "super." + mName
						targetFn.Calls = append(targetFn.Calls, callee)
						targetFn.CallSites = append(targetFn.CallSites, CallSite{Target: callee, Line: ln.LineNum})
					}
				}

				// 2. Check chained calls like `self.get_repo().fetch_order()` or `get_repo().fetch_order()`
				for _, cm := range rePyChainCall.FindAllStringSubmatch(text, -1) {
					producer := strings.TrimSpace(cm[1])
					chainedMethod := strings.TrimSpace(cm[2])
					if producer != "" && chainedMethod != "" && !isPythonKeywordOrBuiltin(producer) {
						callee := producer + "()." + chainedMethod
						targetFn.Calls = append(targetFn.Calls, callee)
						targetFn.CallSites = append(targetFn.CallSites, CallSite{Target: callee, Line: ln.LineNum})
					}
				}

				// 3. Standard calls
				for _, mcall := range rePyCall.FindAllStringSubmatch(text, -1) {
					callee := mcall[1]
					if isPythonKeywordOrBuiltin(callee) {
						continue
					}
					targetFn.Calls = append(targetFn.Calls, callee)
					targetFn.CallSites = append(targetFn.CallSites, CallSite{Target: callee, Line: ln.LineNum})
				}
			}
		}

		// Imports — at module level, inside functions, or conditional/TYPE_CHECKING blocks
		classifyImportKind := func(imp *Import) {
			imp.IsTypeChecking = inTypeChecking
			imp.IsConditional = inConditional
			imp.IsFunctionLocal = inFunction
			switch {
			case inTypeChecking:
				imp.SourceKind = "type_checking"
			case inFunction:
				imp.SourceKind = "function_local"
			case inConditional:
				imp.SourceKind = "conditional"
			default:
				imp.SourceKind = "top_level"
			}
		}
		if im := reImport.FindStringSubmatch(text); im != nil {
			for _, spec := range splitTopLevel(im[1], ',') {
				spec = strings.TrimSpace(spec)
				if spec == "" {
					continue
				}
				imp := Import{Line: ln.LineNum}
				if asIdx := strings.Index(spec, " as "); asIdx >= 0 {
					imp.Module = strings.TrimSpace(spec[:asIdx])
					imp.Alias = strings.TrimSpace(spec[asIdx+4:])
				} else {
					imp.Module = spec
				}
				if imp.Module == "importlib" {
					if imp.Alias != "" {
						importlibAliases[imp.Alias] = true
					} else {
						importlibAliases["importlib"] = true
					}
				}
				classifyImportKind(&imp)
				m.Imports = append(m.Imports, imp)
			}
			continue
		}
		if fm := reFromImpt.FindStringSubmatch(text); fm != nil {
			mod := fm[1]
			names := []string{}
			aliases := make(map[string]string)
			// `from m import (a, b,)` wraps the whole list in parentheses;
			// splitting at top-level commas first made it one name "a, b,".
			specList := strings.TrimSpace(fm[2])
			if strings.HasPrefix(specList, "(") && strings.HasSuffix(specList, ")") {
				specList = specList[1 : len(specList)-1]
			}
			for _, rawSpec := range splitTopLevel(specList, ',') {
				spec := strings.TrimSpace(rawSpec)
				spec = strings.Trim(spec, "()")
				spec = strings.TrimSpace(spec)
				if spec == "" {
					continue
				}
				if asIdx := strings.Index(spec, " as "); asIdx >= 0 {
					orig := strings.TrimSpace(spec[:asIdx])
					al := strings.TrimSpace(spec[asIdx+4:])
					if orig != "" {
						names = append(names, orig)
						if al != "" {
							aliases[al] = orig
						}
					}
				} else {
					names = append(names, spec)
					aliases[spec] = spec
				}
			}
			if mod == "importlib" {
				for localName, origName := range aliases {
					if origName == "import_module" {
						importModuleAliases[localName] = true
					}
				}
			}
			imp := Import{
				Module:      mod,
				Names:       names,
				NameAliases: aliases,
				Line:        ln.LineNum,
			}
			classifyImportKind(&imp)
			m.Imports = append(m.Imports, imp)
			continue
		}

		// Statically resolvable and unresolvable importlib.import_module / __import__ calls.
		staticImp, unresolvedDyn := extractDynamicImportCalls(text, ln.LineNum, moduleName, importlibAliases, importModuleAliases)
		for i := range staticImp {
			staticImp[i].IsTypeChecking = inTypeChecking
			staticImp[i].IsConditional = inConditional
			staticImp[i].IsFunctionLocal = inFunction
			m.Imports = append(m.Imports, staticImp[i])
		}
		m.UnresolvedDynamic = append(m.UnresolvedDynamic, unresolvedDyn...)
	}

	// Close any remaining open blocks
	for len(stack) > 0 {
		closeBlock(m, &stack, lines, len(lines))
	}

	attachDocstrings(m, lines)
	return m, nil
}

// UnwrapPythonTypeAnnotation strips Optional[T], Union[T, None], Awaitable[T],
// Annotated[T, ...], Final[T], ClassVar[T], and `T | None` wrappers to yield T.
func UnwrapPythonTypeAnnotation(raw string) string {
	t := strings.TrimSpace(raw)
	t = strings.Trim(t, `"'`)
	if t == "" || t == "None" || t == "Any" {
		return ""
	}
	if pipe := strings.Index(t, "|"); pipe >= 0 {
		for _, part := range strings.Split(t, "|") {
			p := strings.TrimSpace(part)
			if p != "" && p != "None" {
				t = p
				break
			}
		}
	}
	wrappers := []string{
		"Optional[", "typing.Optional[",
		"Awaitable[", "typing.Awaitable[",
		"Union[", "typing.Union[",
		"Final[", "typing.Final[",
		"ClassVar[", "typing.ClassVar[",
		"Annotated[", "typing.Annotated[",
	}
	for _, w := range wrappers {
		if strings.HasPrefix(t, w) && strings.HasSuffix(t, "]") {
			inner := t[len(w) : len(t)-1]
			parts := splitTopLevel(inner, ',')
			for _, p := range parts {
				cand := strings.TrimSpace(p)
				if cand != "" && cand != "None" && cand != "Any" {
					return UnwrapPythonTypeAnnotation(cand)
				}
			}
		}
	}
	return strings.TrimSpace(t)
}

func isPythonKeywordOrBuiltin(callee string) bool {
	switch callee {
	case "if", "for", "while", "return", "yield", "with", "except", "elif", "assert",
		"print", "len", "range", "isinstance", "super", "str", "int", "float", "bool",
		"list", "dict", "set", "tuple", "getattr", "setattr", "hasattr", "enumerate", "zip":
		return true
	default:
		return false
	}
}

func parseParamTypes(s string) map[string]string {
	out := make(map[string]string)
	if strings.TrimSpace(s) == "" {
		return out
	}
	for _, p := range splitTopLevel(s, ',') {
		p = strings.TrimSpace(p)
		if eq := strings.Index(p, "="); eq >= 0 {
			p = strings.TrimSpace(p[:eq])
		}
		if m := rePyParamTyp.FindStringSubmatch(p); m != nil {
			tName := UnwrapPythonTypeAnnotation(m[2])
			if tName != "" && !isPythonKeywordOrBuiltin(tName) {
				out[m[1]] = tName
			}
		}
	}
	return out
}

func closeBlock(m *Module, stack *[]analysisFrame, lines []cleanLine, endIdx int) {
	if len(*stack) == 0 {
		return
	}
	f := (*stack)[len(*stack)-1]
	*stack = (*stack)[:len(*stack)-1]

	endLine := 0
	if endIdx > 0 && endIdx <= len(lines) {
		endLine = lines[endIdx-1].LineNum
	} else if len(lines) > 0 {
		endLine = lines[len(lines)-1].LineNum
	}

	if f.kind == "class" && f.classIdx >= 0 && f.classIdx < len(m.Classes) {
		m.Classes[f.classIdx].LineEnd = endLine
	}
	if f.kind == "def" {
		if f.classIdx >= 0 && f.classIdx < len(m.Classes) {
			methods := m.Classes[f.classIdx].Methods
			if f.funcIdx >= 0 && f.funcIdx < len(methods) {
				m.Classes[f.classIdx].Methods[f.funcIdx].LineEnd = endLine
			}
		} else if f.funcIdx >= 0 && f.funcIdx < len(m.Functions) {
			m.Functions[f.funcIdx].LineEnd = endLine
		}
	}
}

type cleanLine struct {
	Text    string
	Indent  int
	LineNum int
	Blank   bool
}

func stripAndClean(src string) []cleanLine {
	rawLines := strings.Split(src, "\n")
	out := make([]cleanLine, 0, len(rawLines))

	inTripleQuote := false
	var tripleDelim string
	bracketDepth := 0
	var buffer strings.Builder
	bufferLineNum := 0
	bufferIndent := 0

	for i := 0; i < len(rawLines); i++ {
		lineNum := i + 1
		line := strings.TrimRight(rawLines[i], " \t\r")

		if inTripleQuote {
			idx := strings.Index(line, tripleDelim)
			if idx < 0 {
				continue
			}
			inTripleQuote = false
			// The code after the closing delimiter still counts: in
			// `text("""\n SELECT 1\n """)` it holds the `)` that closes the
			// call, and losing it left the bracket open, so the rest of the
			// file was swallowed into one statement.
			if bracketDepth == 0 {
				// `""" + PART + """` closes one string and opens the next;
				// missing the reopen inverted string state for the rest of
				// the file (Graphify's hooks.py lost its last 23 functions).
				if _, reopen := openTripleQuote(line[idx+3:]); reopen != "" {
					inTripleQuote = true
					tripleDelim = reopen
				}
				continue
			}
			line = strings.Repeat(" ", bufferIndent) + line[idx+3:]
		}

		// Python joins a physical line ending in an unescaped backslash with
		// the one after it. Treating them separately left `def continued \` as
		// a header without a parameter list, so reDef never matched and the
		// definition vanished from the graph without any error. A line that
		// opens a triple-quoted string is left alone: there the backslash sits
		// inside the string (`_SCRIPT = """\`), and joining would hide the
		// opening delimiter from the check below and spill the string body
		// into the code stream (typing.py's `Callable.__doc__ = \`).
		for i+1 < len(rawLines) && hasLineContinuation(line) {
			if p, _ := openTripleQuote(line); p >= 0 {
				break
			}
			i++
			next := strings.TrimSpace(strings.TrimRight(rawLines[i], " \t\r"))
			line = strings.TrimRight(line[:len(line)-1], " \t") + " " + next
		}

		// A triple-quoted string that opens after code on the same line
		// (`return text("""`) and closes on a later line: keep the code, put an
		// empty literal where the string was, and skip lines until it closes.
		if p, delim := openTripleQuote(line); p >= 0 {
			inTripleQuote = true
			tripleDelim = delim
			if strings.TrimSpace(line[:p]) == "" {
				continue
			}
			line = line[:p] + `""`
		}

		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, `"""`) || strings.HasPrefix(trimmed, `'''`) {
			delim := `"""`
			if strings.HasPrefix(trimmed, `'''`) {
				delim = `'''`
			}
			rest := trimmed[3:]
			if !strings.Contains(rest, delim) {
				inTripleQuote = true
				tripleDelim = delim
			}
			continue
		}

		stripped := stripComment(line)
		if strings.TrimSpace(stripped) == "" {
			continue
		}

		if bracketDepth > 0 {
			buffer.WriteString(" ")
			buffer.WriteString(strings.TrimSpace(stripped))
			bracketDepth += bracketDelta(stripped)
			if bracketDepth <= 0 {
				out = append(out, cleanLine{
					Text:    strings.TrimSpace(buffer.String()),
					Indent:  bufferIndent,
					LineNum: bufferLineNum,
				})
				buffer.Reset()
				bracketDepth = 0
			}
			continue
		}

		indent := 0
		for _, c := range line {
			if c == ' ' {
				indent++
			} else if c == '\t' {
				indent += 4
			} else {
				break
			}
		}

		delta := bracketDelta(stripped)
		if delta > 0 {
			buffer.Reset()
			buffer.WriteString(strings.TrimSpace(stripped))
			bufferIndent = indent
			bufferLineNum = lineNum
			bracketDepth = delta
			continue
		}

		out = append(out, cleanLine{
			Text:    strings.TrimSpace(stripped),
			Indent:  indent,
			LineNum: lineNum,
		})
	}

	return out
}

// openTripleQuote returns the position and delimiter of a triple-quoted
// string that opens on this line and does not close on it, or -1. Ordinary
// quoted strings, triple-quoted strings closed on the same line and comments
// are skipped.
func openTripleQuote(line string) (int, string) {
	for i := 0; i < len(line); i++ {
		c := line[i]
		switch {
		case c == '#':
			return -1, ""
		case (c == '"' || c == '\'') && i+2 < len(line) && line[i+1] == c && line[i+2] == c:
			delim := line[i : i+3]
			end := strings.Index(line[i+3:], delim)
			if end < 0 {
				return i, delim
			}
			i += 3 + end + 2
		case c == '"' || c == '\'':
			for j := i + 1; j < len(line); j++ {
				if line[j] == '\\' {
					j++
					continue
				}
				if line[j] == c {
					i = j
					break
				}
				if j == len(line)-1 {
					i = j
				}
			}
		}
	}
	return -1, ""
}

// hasLineContinuation reports whether this physical line ends in a backslash
// that Python reads as a line join. A backslash inside a comment does not
// continue the line, and an even run of trailing backslashes is an escaped
// backslash rather than a continuation.
func hasLineContinuation(line string) bool {
	if !strings.HasSuffix(line, `\`) {
		return false
	}
	// If the backslash does not survive comment stripping it sat inside a
	// comment, where Python does not continue the line.
	if !strings.HasSuffix(stripComment(line), `\`) {
		return false
	}
	n := 0
	for j := len(line) - 1; j >= 0 && line[j] == '\\'; j-- {
		n++
	}
	return n%2 == 1
}

// isFStringQuote reports whether the quote at line[q] opens an f-string, by
// reading back over the literal's prefix. The prefix must be a complete token:
// in `elif"x"` the trailing `f` belongs to the keyword, not to a prefix.
func isFStringQuote(line string, q int) bool {
	for n := 2; n >= 1; n-- {
		if q-n < 0 {
			continue
		}
		switch strings.ToLower(line[q-n : q]) {
		case "f", "fr", "rf":
		default:
			continue
		}
		return q-n == 0 || !isPyIdentChar(line[q-n-1])
	}
	return false
}

func isPyIdentChar(c byte) bool {
	return c == '_' || c == '.' ||
		(c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
}

// skipQuoted returns the index of the last character on this line of the
// string literal whose opening quote is at line[q], or the last index of the
// line when the literal does not close here.
//
// For f-strings it tracks replacement-field nesting so that PEP 701 strings
// reusing the outer delimiter — `f"{mapping["("]}"` — are consumed whole.
// Toggling quote state per character ended that literal at the inner quote,
// counted its `(` as real code and left the bracket depth open, so every
// definition after it was swallowed into one statement.
func skipQuoted(line string, q int, isF bool) int {
	c := line[q]
	if end, ok := skipTripleQuoted(line, q); ok {
		return end
	}
	depth := 0 // open replacement fields
	for j := q + 1; j < len(line); j++ {
		switch {
		// Only a quote or another backslash is escaped for the purpose of
		// finding the literal's end. Consuming the character after every
		// backslash swallowed the first brace of `rf'...\{{'`, where the
		// backslash is literal, and left a replacement field open for the
		// rest of the line (yt_dlp's jsinterp.py lost 10 definitions).
		case line[j] == '\\' && j+1 < len(line) &&
			(line[j+1] == '\\' || line[j+1] == '"' || line[j+1] == '\''):
			j++
		case isF && line[j] == '{':
			if depth == 0 && j+1 < len(line) && line[j+1] == '{' {
				j++ // `{{` is a literal brace
				continue
			}
			depth++
		case isF && line[j] == '}':
			if depth > 0 {
				depth--
			} else if j+1 < len(line) && line[j+1] == '}' {
				j++ // `}}` is a literal brace
			}
		case isF && depth > 0 && (line[j] == '"' || line[j] == '\''):
			j = skipQuoted(line, j, isFStringQuote(line, j))
		case line[j] == c && depth == 0:
			return j
		}
	}
	return len(line) - 1
}

func stripComment(line string) string {
	for i := 0; i < len(line); i++ {
		switch c := line[i]; {
		case c == '\\' && i+1 < len(line):
			i++
		case c == '"' || c == '\'':
			i = skipQuoted(line, i, isFStringQuote(line, i))
		case c == '#':
			return line[:i]
		}
	}
	return line
}

// skipTripleQuoted reports whether a triple-quoted string starts at line[i]
// and returns the index of its last character on this line. Toggling quote
// state per character read r"""import\(['"]x['"]\)""" as a closed string
// followed by an unclosed bracket, and the rest of the file was swallowed
// into one statement: Graphify's 15,593-line extract.py lost every function
// after line 3,096.
func skipTripleQuoted(line string, i int) (int, bool) {
	if i+2 >= len(line) || (line[i] != '"' && line[i] != '\'') || line[i+1] != line[i] || line[i+2] != line[i] {
		return 0, false
	}
	delim := line[i : i+3]
	for j := i + 3; j+2 < len(line); j++ {
		if line[j] == '\\' {
			j++
			continue
		}
		if line[j:j+3] == delim {
			return j + 2, true
		}
	}
	return len(line) - 1, true
}

func bracketDelta(line string) int {
	depth := 0
	for i := 0; i < len(line); i++ {
		switch c := line[i]; {
		case c == '\\' && i+1 < len(line):
			i++
		case c == '"' || c == '\'':
			i = skipQuoted(line, i, isFStringQuote(line, i))
		case c == '(' || c == '[' || c == '{':
			depth++
		case c == ')' || c == ']' || c == '}':
			depth--
		}
	}
	return depth
}

func parseBases(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	var bases []string
	for _, b := range splitTopLevel(s, ',') {
		b = strings.TrimSpace(b)
		if b == "" || b == "metaclass=type" {
			continue
		}
		if strings.Contains(b, "=") {
			continue
		}
		bases = append(bases, b)
	}
	return bases
}

func parseParams(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	var params []string
	for _, p := range splitTopLevel(s, ',') {
		p = strings.TrimSpace(p)
		if p == "" || p == "*" || p == "/" {
			continue
		}
		if eq := strings.Index(p, "="); eq >= 0 {
			p = strings.TrimSpace(p[:eq])
		}
		if colon := strings.Index(p, ":"); colon >= 0 {
			p = strings.TrimSpace(p[:colon])
		}
		p = strings.TrimLeft(p, "*")
		params = append(params, p)
	}
	return params
}

func splitTopLevel(s string, sep rune) []string {
	var parts []string
	depth := 0
	inSingle, inDouble := false, false
	var buf strings.Builder
	for i := 0; i < len(s); i++ {
		c := rune(s[i])
		if c == '\\' && i+1 < len(s) {
			buf.WriteRune(c)
			i++
			buf.WriteByte(s[i])
			continue
		}
		switch {
		case c == '\'' && !inDouble:
			inSingle = !inSingle
		case c == '"' && !inSingle:
			inDouble = !inDouble
		case !inSingle && !inDouble && (c == '(' || c == '[' || c == '{'):
			depth++
		case !inSingle && !inDouble && (c == ')' || c == ']' || c == '}'):
			depth--
		case c == sep && depth == 0 && !inSingle && !inDouble:
			parts = append(parts, buf.String())
			buf.Reset()
			continue
		}
		buf.WriteRune(c)
	}
	if buf.Len() > 0 {
		parts = append(parts, buf.String())
	}
	return parts
}

func attachDocstrings(m *Module, lines []cleanLine) {
	_ = m
	_ = lines
}

var reDefHead = regexp.MustCompile(`^(?:async\s+)?def\s+([A-Za-z_][A-Za-z0-9_]*)\s*\(`)

// matchNestedDef parses a def whose parameters contain parentheses, as in
// FastAPI's `session: AsyncSession = Depends(get_db_session)`, which reDef
// cannot match. It returns the same groups as reDef: the whole match, the
// name, the parameter list and the return annotation.
func matchNestedDef(text string) []string {
	head := reDefHead.FindStringSubmatch(text)
	if head == nil {
		return nil
	}
	open := len(head[0]) - 1
	depth := 0
	var quote byte
	closeAt := -1
	for i := open; i < len(text) && closeAt < 0; i++ {
		c := text[i]
		switch {
		case quote != 0:
			if c == '\\' {
				i++
			} else if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '(' || c == '[' || c == '{':
			depth++
		case c == ')' || c == ']' || c == '}':
			depth--
			if depth == 0 {
				closeAt = i
			}
		}
	}
	if closeAt < 0 {
		return nil
	}
	rest := strings.TrimSpace(text[closeAt+1:])
	ret := ""
	if strings.HasPrefix(rest, "->") {
		colon := topLevelColon(rest)
		if colon < 0 {
			return nil
		}
		ret = strings.TrimSpace(rest[2:colon])
		rest = rest[colon:]
	}
	if !strings.HasPrefix(rest, ":") {
		return nil
	}
	return []string{text, head[1], text[open+1 : closeAt], ret}
}

// topLevelColon is the index of the first ":" outside brackets.
func topLevelColon(s string) int {
	depth := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		case ':':
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// extractDynamicImportCalls scans a single cleaned Python code line outside
// string literals for calls to importlib.import_module(...), aliased
// import_module(...), and __import__(...). Pure string-literal module targets
// become static Import records with SourceKind "importlib"; variable or
// computed arguments are recorded in UnresolvedDynamic without fabricating edges.
func extractDynamicImportCalls(
	text string,
	lineNum int,
	currentModule string,
	importlibAliases map[string]bool,
	importModuleAliases map[string]bool,
) ([]Import, []DynamicImportRef) {
	if !strings.Contains(text, "(") {
		return nil, nil
	}
	var imports []Import
	var unresolved []DynamicImportRef
	var quote byte
	for i := 0; i < len(text); i++ {
		c := text[i]
		if quote != 0 {
			if c == '\\' {
				i++
			} else if c == quote {
				quote = 0
			}
			continue
		}
		if c == '"' || c == '\'' {
			quote = c
			continue
		}
		if !(c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')) {
			continue
		}
		start := i
		for i < len(text) && (text[i] == '_' || text[i] == '.' || (text[i] >= 'a' && text[i] <= 'z') || (text[i] >= 'A' && text[i] <= 'Z') || (text[i] >= '0' && text[i] <= '9')) {
			i++
		}
		ident := text[start:i]
		kind := ""
		if ident == "__import__" {
			kind = "__import__"
		} else if dot := strings.IndexByte(ident, '.'); dot > 0 {
			modPart := ident[:dot]
			fnPart := ident[dot+1:]
			if importlibAliases[modPart] && fnPart == "import_module" {
				kind = "importlib"
			}
		} else if importModuleAliases[ident] {
			kind = "importlib"
		}
		if kind == "" {
			i--
			continue
		}
		j := i
		for j < len(text) && (text[j] == ' ' || text[j] == '\t') {
			j++
		}
		if j >= len(text) || text[j] != '(' {
			i--
			continue
		}
		closeIdx := findMatchingParen(text, j)
		if closeIdx < 0 {
			continue
		}
		i = closeIdx
		rawArgs := strings.TrimSpace(text[j+1 : closeIdx])
		args := splitTopLevel(rawArgs, ',')
		if len(args) == 0 {
			continue
		}
		modLit, ok := parseSimplePythonStringLiteral(args[0])
		if !ok || strings.TrimSpace(modLit) == "" {
			unresolved = append(unresolved, DynamicImportRef{
				Kind: kind,
				Expr: rawArgs,
				Line: lineNum,
			})
			continue
		}
		modLit = strings.TrimSpace(modLit)
		if strings.HasPrefix(modLit, ".") {
			pkgCtx := currentModule
			if len(args) >= 2 {
				arg2 := strings.TrimSpace(args[1])
				if strings.HasPrefix(arg2, "package=") {
					arg2 = strings.TrimSpace(strings.TrimPrefix(arg2, "package="))
				}
				if pLit, pOk := parseSimplePythonStringLiteral(arg2); pOk && pLit != "" {
					pkgCtx = pLit
				} else if len(args) >= 2 {
					unresolved = append(unresolved, DynamicImportRef{Kind: kind, Expr: rawArgs, Line: lineNum})
					continue
				}
			}
			modLit = resolveRelativePackageTarget(pkgCtx, modLit)
			if modLit == "" {
				unresolved = append(unresolved, DynamicImportRef{Kind: kind, Expr: rawArgs, Line: lineNum})
				continue
			}
		}
		imports = append(imports, Import{
			Module:     modLit,
			Line:       lineNum,
			SourceKind: "importlib",
		})
	}
	return imports, unresolved
}

func findMatchingParen(s string, openIdx int) int {
	depth := 0
	var quote byte
	for i := openIdx; i < len(s); i++ {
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
		case '"', '\'':
			quote = c
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// parseSimplePythonStringLiteral returns the unquoted string content only if s
// is a single plain string literal (not an f-string, format call, or concat).
func parseSimplePythonStringLiteral(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if len(s) < 2 {
		return "", false
	}
	q := s[0]
	if q != '\'' && q != '"' {
		return "", false
	}
	if s[len(s)-1] != q {
		return "", false
	}
	for i := 1; i < len(s)-1; i++ {
		if s[i] == '\\' {
			i++
			continue
		}
		if s[i] == q {
			return "", false
		}
	}
	return s[1 : len(s)-1], true
}

func resolveRelativePackageTarget(pkgCtx, rel string) string {
	dots := 0
	for dots < len(rel) && rel[dots] == '.' {
		dots++
	}
	rest := rel[dots:]
	parts := strings.Split(pkgCtx, ".")
	// For module file name (pkg.mod), strip file if pkgCtx is currentModule without __init__?
	// Keep parent package when dots == 1 from package string, matching importlib.import_module('.x', 'pkg').
	for i := 1; i < dots && len(parts) > 0; i++ {
		parts = parts[:len(parts)-1]
	}
	if len(parts) == 0 && dots > 1 {
		return ""
	}
	if rest != "" {
		parts = append(parts, rest)
	}
	return strings.Trim(strings.Join(parts, "."), ".")
}

// generatesInit reports whether Python generates __init__ for the class from
// its annotated fields: @dataclass and attrs-style decorators, or a
// NamedTuple base.
func generatesInit(c Class) bool {
	for _, d := range c.Decorators {
		name := d
		if i := strings.IndexByte(name, '('); i >= 0 {
			name = name[:i]
		}
		switch name {
		case "dataclass", "dataclasses.dataclass", "attr.s", "attr.attrs", "attr.define", "attr.frozen", "attr.mutable",
			"attrs.define", "attrs.frozen", "attrs.mutable", "define", "frozen", "mutable":
			return true
		}
	}
	for _, b := range c.Bases {
		if i := strings.IndexByte(b, '['); i >= 0 {
			b = b[:i]
		}
		if b == "NamedTuple" || b == "typing.NamedTuple" {
			return true
		}
	}
	return false
}
