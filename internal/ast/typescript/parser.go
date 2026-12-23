//go:build cgo

// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package typescript

import (
	"context"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
	"github.com/smacker/go-tree-sitter/typescript/typescript"

	"github.com/myshra777-ai/garuda/internal/ast/treesitter"
)

// Parser wraps a tree-sitter parser configured for the TypeScript grammar.
type Parser struct {
	inner *treesitter.Parser
}

// NewParser constructs a TypeScript parser.
// tsParserBackend is part of every cache key: the tree-sitter and fallback
// parsers extract different modules from the same source, and both builds
// share one cache directory.
const tsParserBackend = "tree-sitter"

func NewParser() *Parser {
	return &Parser{
		inner: treesitter.Wrap(treesitter.LanguageTypeScript, typescript.GetLanguage()),
	}
}

// Close releases parser resources.
func (p *Parser) Close() {
	if p != nil && p.inner != nil {
		p.inner.Close()
	}
}

// Parse parses source bytes and returns a structured Module.
func (p *Parser) Parse(ctx context.Context, src []byte, path, moduleName string) (*Module, error) {
	parsed, err := p.inner.Parse(ctx, src)
	if err != nil {
		return nil, err
	}
	defer parsed.Tree.Close()

	m := &Module{Path: path, Module: moduleName}

	parsed.Walk(func(n *sitter.Node) bool {
		switch n.Type() {
		case "class_declaration", "abstract_class_declaration":
			cls := extractClass(n, parsed)
			m.Classes = append(m.Classes, cls)
			return false
		case "interface_declaration":
			iface := extractInterface(n, parsed)
			m.Interfaces = append(m.Interfaces, iface)
			return false
		case "function_declaration":
			fn := extractFunction(n, parsed, "")
			fn.IsExported = isExportedNode(n)
			m.Functions = append(m.Functions, fn)
			return false
		case "import_statement":
			imp := extractImport(n, parsed)
			m.Imports = append(m.Imports, imp)
			return false
		case "assignment_expression":
			if parent := n.Parent(); parent != nil && parent.Type() == "expression_statement" {
				if gp := parent.Parent(); gp != nil && gp.Type() == "program" {
					leftNode := treesitter.ChildByField(n, "left")
					rightNode := treesitter.ChildByField(n, "right")
					if leftNode != nil && rightNode != nil {
						leftText := strings.TrimSpace(parsed.NodeText(leftNode))
						var exportName string
						if strings.HasPrefix(leftText, "module.exports.") {
							exportName = strings.TrimPrefix(leftText, "module.exports.")
						} else if strings.HasPrefix(leftText, "exports.") {
							exportName = strings.TrimPrefix(leftText, "exports.")
						}
						if exportName != "" && !strings.Contains(exportName, ".") {
							if fn, ok := extractFunctionFromValue(exportName, rightNode, n, parsed, true); ok {
								m.Functions = append(m.Functions, fn)
								return false
							}
						}
					}
				}
			}
		}
		return true
	})

	parsed.Walk(func(n *sitter.Node) bool {
		if n.Type() != "export_statement" {
			return true
		}
		if srcNode := treesitter.ChildByField(n, "source"); srcNode != nil {
			reExp := extractImport(n, parsed)
			if reExp.Source != "" {
				if len(reExp.Names) == 0 && reExp.Default == "" && reExp.Namespace == "" {
					reExp.Namespace = "*"
				}
				m.ReExports = append(m.ReExports, reExp)
			}
		}
		for i := 0; i < int(n.NamedChildCount()); i++ {
			child := n.NamedChild(i)
			if child == nil {
				continue
			}
			switch child.Type() {
			case "class_declaration", "abstract_class_declaration":
				markExported(&m.Classes, child, parsed)
			case "interface_declaration":
				markExportedInterface(&m.Interfaces, child, parsed)
			case "function_declaration":
				markExportedFunction(&m.Functions, child, parsed)
			case "lexical_declaration", "variable_declaration":
				extractExportedArrow(child, parsed, m)
			}
		}
		return true
	})

	extractCJSAndDynamic(src, m)
	return m, nil
}

func extractClass(n *sitter.Node, f *treesitter.ParsedFile) Class {
	cls := Class{
		LineStart:  treesitter.NodeLine(n),
		LineEnd:    treesitter.NodeEndLine(n),
		IsAbstract: n.Type() == "abstract_class_declaration",
	}

	if nameNode := treesitter.ChildByField(n, "name"); nameNode != nil {
		cls.Name = f.NodeText(nameNode)
	}

	if heritage := treesitter.FindChildByType(n, "class_heritage"); heritage != nil {
		for i := 0; i < int(heritage.NamedChildCount()); i++ {
			clause := heritage.NamedChild(i)
			if clause == nil {
				continue
			}
			switch clause.Type() {
			case "extends_clause":
				if t := firstTypeName(clause, f); t != "" {
					cls.Extends = UnwrapTSTypeAnnotation(t)
				}
			case "implements_clause":
				for j := 0; j < int(clause.NamedChildCount()); j++ {
					c := clause.NamedChild(j)
					if c != nil {
						cls.Implements = append(cls.Implements, UnwrapTSTypeAnnotation(f.NodeText(c)))
					}
				}
			}
		}
	}

	if body := treesitter.ChildByField(n, "body"); body != nil {
		for i := 0; i < int(body.NamedChildCount()); i++ {
			member := body.NamedChild(i)
			if member == nil {
				continue
			}
			switch member.Type() {
			case "method_definition":
				fn := extractMethod(member, f, cls.Name)
				cls.Methods = append(cls.Methods, fn)
			case "public_field_definition", "property_definition":
				cls.Properties = append(cls.Properties, extractProperty(member, f))
			}
		}
	}

	return cls
}

func extractInterface(n *sitter.Node, f *treesitter.ParsedFile) Interface {
	iface := Interface{
		LineStart: treesitter.NodeLine(n),
		LineEnd:   treesitter.NodeEndLine(n),
	}
	if nameNode := treesitter.ChildByField(n, "name"); nameNode != nil {
		iface.Name = f.NodeText(nameNode)
	}
	for i := 0; i < int(n.NamedChildCount()); i++ {
		c := n.NamedChild(i)
		if c != nil && c.Type() == "extends_clause" {
			for j := 0; j < int(c.NamedChildCount()); j++ {
				tc := c.NamedChild(j)
				if tc != nil {
					iface.Extends = append(iface.Extends, UnwrapTSTypeAnnotation(f.NodeText(tc)))
				}
			}
		}
	}
	if body := treesitter.ChildByField(n, "body"); body != nil {
		for i := 0; i < int(body.NamedChildCount()); i++ {
			p := body.NamedChild(i)
			if p != nil && p.Type() == "property_signature" {
				iface.Properties = append(iface.Properties, extractProperty(p, f))
			}
		}
	}
	return iface
}

func extractFunction(n *sitter.Node, f *treesitter.ParsedFile, receiver string) Function {
	fn := Function{
		LineStart:  treesitter.NodeLine(n),
		LineEnd:    treesitter.NodeEndLine(n),
		Receiver:   receiver,
		LocalTypes: make(map[string]string),
	}
	if nameNode := treesitter.ChildByField(n, "name"); nameNode != nil {
		fn.Name = f.NodeText(nameNode)
	}
	if params := treesitter.ChildByField(n, "parameters"); params != nil {
		fn.Params = extractParamNames(params, f)
		extractParamTypes(params, f, fn.LocalTypes)
	}
	if rt := treesitter.ChildByField(n, "return_type"); rt != nil {
		fn.ReturnType = UnwrapTSTypeAnnotation(f.NodeText(rt))
	}
	fn.IsAsync = hasChildOfType(n, "async")
	fn.Calls, fn.CallSites = extractCallTargets(n, f, fn.LocalTypes)
	return fn
}

func extractMethod(n *sitter.Node, f *treesitter.ParsedFile, receiver string) Function {
	fn := Function{
		LineStart:  treesitter.NodeLine(n),
		LineEnd:    treesitter.NodeEndLine(n),
		Receiver:   receiver,
		LocalTypes: make(map[string]string),
	}
	if nameNode := treesitter.ChildByField(n, "name"); nameNode != nil {
		fn.Name = f.NodeText(nameNode)
	}
	if params := treesitter.ChildByField(n, "parameters"); params != nil {
		fn.Params = extractParamNames(params, f)
		extractParamTypes(params, f, fn.LocalTypes)
	}
	if rt := treesitter.ChildByField(n, "return_type"); rt != nil {
		fn.ReturnType = UnwrapTSTypeAnnotation(f.NodeText(rt))
	}
	fn.IsAsync = hasChildOfType(n, "async")
	fn.Calls, fn.CallSites = extractCallTargets(n, f, fn.LocalTypes)
	return fn
}

func extractCallTargets(root *sitter.Node, f *treesitter.ParsedFile, localTypes map[string]string) ([]string, []CallSite) {
	var calls []string
	var sites []CallSite
	var walk func(node *sitter.Node)
	walk = func(node *sitter.Node) {
		if node == nil {
			return
		}
		lineNum := treesitter.NodeLine(node)
		switch node.Type() {
		case "variable_declarator":
			nameNode := treesitter.ChildByField(node, "name")
			typeNode := treesitter.ChildByField(node, "type")
			valNode := treesitter.ChildByField(node, "value")
			if nameNode != nil && localTypes != nil {
				varName := strings.TrimSpace(f.NodeText(nameNode))
				if typeNode != nil {
					if tName := UnwrapTSTypeAnnotation(f.NodeText(typeNode)); tName != "" {
						localTypes[varName] = tName
					}
				} else if valNode != nil && valNode.Type() == "new_expression" {
					if ctorNode := treesitter.ChildByField(valNode, "constructor"); ctorNode != nil {
						ctorName := UnwrapTSTypeAnnotation(f.NodeText(ctorNode))
						if varName != "" && ctorName != "" {
							localTypes[varName] = ctorName
						}
					}
				} else if valNode != nil {
					// `const x = foo()` / `const x = await this.getRepo()`: record the callee so
					// integration.resolveTypeBinding can map it to the callee's (unwrapped) return
					// type. Mirrors the regex parser's reTSCallAssign behaviour.
					inner := valNode
					if inner.Type() == "await_expression" && inner.NamedChildCount() > 0 {
						inner = inner.NamedChild(0)
					}
					if inner != nil && inner.Type() == "call_expression" {
						if fnNode := treesitter.ChildByField(inner, "function"); fnNode != nil {
							callee := strings.TrimSpace(f.NodeText(fnNode))
							if varName != "" && callee != "" {
								if _, exists := localTypes[varName]; !exists {
									localTypes[varName] = callee
								}
							}
						}
					}
				}
			}
		case "assignment_expression":
			leftNode := treesitter.ChildByField(node, "left")
			rightNode := treesitter.ChildByField(node, "right")
			if leftNode != nil && rightNode != nil && rightNode.Type() == "new_expression" {
				if ctorNode := treesitter.ChildByField(rightNode, "constructor"); ctorNode != nil {
					lhs := strings.TrimSpace(f.NodeText(leftNode))
					ctorName := UnwrapTSTypeAnnotation(f.NodeText(ctorNode))
					if lhs != "" && ctorName != "" && localTypes != nil {
						localTypes[lhs] = ctorName
					}
				}
			}
		case "new_expression":
			if ctorNode := treesitter.ChildByField(node, "constructor"); ctorNode != nil {
				txt := UnwrapTSTypeAnnotation(f.NodeText(ctorNode))
				if txt != "" {
					calls = append(calls, txt)
					sites = append(sites, CallSite{Target: txt, Line: lineNum})
				}
			}
		case "call_expression":
			if fnNode := treesitter.ChildByField(node, "function"); fnNode != nil {
				txt := strings.TrimSpace(f.NodeText(fnNode))
				if txt != "" {
					calls = append(calls, txt)
					sites = append(sites, CallSite{Target: txt, Line: lineNum})
				}
			}
		}
		for i := 0; i < int(node.NamedChildCount()); i++ {
			walk(node.NamedChild(i))
		}
	}
	walk(root)
	return calls, sites
}

func extractProperty(n *sitter.Node, f *treesitter.ParsedFile) Property {
	p := Property{}
	if nameNode := treesitter.ChildByField(n, "name"); nameNode != nil {
		p.Name = f.NodeText(nameNode)
	}
	if ta := treesitter.ChildByField(n, "type"); ta != nil {
		p.Type = UnwrapTSTypeAnnotation(f.NodeText(ta))
	}
	p.IsOptional = hasChildOfType(n, "?")
	p.IsReadonly = hasChildOfType(n, "readonly")
	return p
}

func extractImport(n *sitter.Node, f *treesitter.ParsedFile) Import {
	imp := Import{
		Line:        treesitter.NodeLine(n),
		NameAliases: make(map[string]string),
	}
	if src := treesitter.ChildByField(n, "source"); src != nil {
		imp.Source = strings.Trim(f.NodeText(src), `"'`)
	}
	rawStmt := strings.TrimSpace(f.NodeText(n))
	if strings.HasPrefix(rawStmt, "import type ") || strings.HasPrefix(rawStmt, "import\ttype ") ||
		strings.HasPrefix(rawStmt, "export type ") || strings.HasPrefix(rawStmt, "export\ttype ") {
		imp.IsTypeOnly = true
	}
	totalNamed := 0
	typeNamed := 0
	if clause := treesitter.FindChildByType(n, "import_clause"); clause != nil {
		for i := 0; i < int(clause.NamedChildCount()); i++ {
			c := clause.NamedChild(i)
			if c == nil {
				continue
			}
			switch c.Type() {
			case "identifier":
				imp.Default = strings.TrimSpace(f.NodeText(c))
			case "namespace_import":
				nsIdent := ""
				for j := 0; j < int(c.NamedChildCount()); j++ {
					nc := c.NamedChild(j)
					if nc != nil && nc.Type() == "identifier" {
						nsIdent = strings.TrimSpace(f.NodeText(nc))
						break
					}
				}
				if nsIdent == "" {
					raw := strings.TrimSpace(f.NodeText(c))
					if idx := strings.Index(raw, " as "); idx >= 0 {
						nsIdent = strings.TrimSpace(raw[idx+4:])
					} else {
						nsIdent = raw
					}
				}
				imp.Namespace = nsIdent
			case "named_imports":
				for j := 0; j < int(c.NamedChildCount()); j++ {
					spec := c.NamedChild(j)
					if spec == nil {
						continue
					}
					totalNamed++
					if strings.HasPrefix(strings.TrimSpace(f.NodeText(spec)), "type ") {
						typeNamed++
					}
					nameNode := treesitter.ChildByField(spec, "name")
					aliasNode := treesitter.ChildByField(spec, "alias")
					if nameNode != nil {
						orig := strings.TrimSpace(f.NodeText(nameNode))
						imp.Names = append(imp.Names, orig)
						if aliasNode != nil {
							al := strings.TrimSpace(f.NodeText(aliasNode))
							if al != "" {
								imp.NameAliases[al] = orig
							}
						} else {
							imp.NameAliases[orig] = orig
						}
					}
				}
			}
		}
	} else if expClause := treesitter.FindChildByType(n, "export_clause"); expClause != nil {
		for j := 0; j < int(expClause.NamedChildCount()); j++ {
			spec := expClause.NamedChild(j)
			if spec == nil {
				continue
			}
			totalNamed++
			if strings.HasPrefix(strings.TrimSpace(f.NodeText(spec)), "type ") {
				typeNamed++
			}
			nameNode := treesitter.ChildByField(spec, "name")
			aliasNode := treesitter.ChildByField(spec, "alias")
			if nameNode != nil {
				orig := strings.TrimSpace(f.NodeText(nameNode))
				imp.Names = append(imp.Names, orig)
				if aliasNode != nil {
					al := strings.TrimSpace(f.NodeText(aliasNode))
					if al != "" {
						imp.NameAliases[al] = orig
					}
				} else {
					imp.NameAliases[orig] = orig
				}
			}
		}
	}
	if !imp.IsTypeOnly && totalNamed > 0 && typeNamed == totalNamed && imp.Default == "" && imp.Namespace == "" {
		imp.IsTypeOnly = true
	}
	return imp
}

func extractFunctionFromValue(name string, valueNode, spanNode *sitter.Node, f *treesitter.ParsedFile, exported bool) (Function, bool) {
	if name == "" || valueNode == nil {
		return Function{}, false
	}
	vType := valueNode.Type()
	if vType != "arrow_function" && vType != "function" && vType != "function_expression" {
		return Function{}, false
	}
	localTypes := make(map[string]string)
	fn := Function{
		Name:       name,
		IsArrow:    vType == "arrow_function",
		IsAsync:    hasChildOfType(valueNode, "async"),
		IsExported: exported,
		LineStart:  treesitter.NodeLine(spanNode),
		LineEnd:    treesitter.NodeEndLine(spanNode),
		LocalTypes: localTypes,
	}
	if params := treesitter.ChildByField(valueNode, "parameters"); params != nil {
		fn.Params = extractParamNames(params, f)
		extractParamTypes(params, f, fn.LocalTypes)
	}
	if rt := treesitter.ChildByField(valueNode, "return_type"); rt != nil {
		fn.ReturnType = UnwrapTSTypeAnnotation(f.NodeText(rt))
	}
	fn.Calls, fn.CallSites = extractCallTargets(valueNode, f, fn.LocalTypes)
	return fn, true
}

func extractExportedArrow(n *sitter.Node, f *treesitter.ParsedFile, m *Module) {
	for i := 0; i < int(n.NamedChildCount()); i++ {
		decl := n.NamedChild(i)
		if decl == nil || decl.Type() != "variable_declarator" {
			continue
		}
		nameNode := treesitter.ChildByField(decl, "name")
		valueNode := treesitter.ChildByField(decl, "value")
		if nameNode == nil || valueNode == nil {
			continue
		}
		if fn, ok := extractFunctionFromValue(f.NodeText(nameNode), valueNode, decl, f, true); ok {
			m.Functions = append(m.Functions, fn)
		}
	}
}

func extractParamNames(params *sitter.Node, f *treesitter.ParsedFile) []string {
	var names []string
	for i := 0; i < int(params.NamedChildCount()); i++ {
		p := params.NamedChild(i)
		if p == nil {
			continue
		}
		if nameNode := treesitter.ChildByField(p, "pattern"); nameNode != nil {
			names = append(names, f.NodeText(nameNode))
		} else if p.Type() == "required_parameter" || p.Type() == "optional_parameter" {
			if nameNode := treesitter.ChildByField(p, "pattern"); nameNode != nil {
				names = append(names, f.NodeText(nameNode))
			}
		} else {
			names = append(names, f.NodeText(p))
		}
	}
	return names
}

func extractParamTypes(params *sitter.Node, f *treesitter.ParsedFile, localTypes map[string]string) {
	if localTypes == nil {
		return
	}
	for i := 0; i < int(params.NamedChildCount()); i++ {
		p := params.NamedChild(i)
		if p == nil {
			continue
		}
		nameNode := treesitter.ChildByField(p, "pattern")
		typeNode := treesitter.ChildByField(p, "type")
		if nameNode != nil && typeNode != nil {
			pName := strings.TrimSpace(f.NodeText(nameNode))
			tName := UnwrapTSTypeAnnotation(f.NodeText(typeNode))
			if pName != "" && tName != "" {
				localTypes[pName] = tName
				localTypes["this."+pName] = tName
			}
		}
	}
}

func firstTypeName(node *sitter.Node, f *treesitter.ParsedFile) string {
	for i := 0; i < int(node.NamedChildCount()); i++ {
		c := node.NamedChild(i)
		if c == nil {
			continue
		}
		switch c.Type() {
		case "type_identifier", "identifier", "generic_type", "nested_type_identifier":
			return f.NodeText(c)
		}
	}
	return ""
}

func hasChildOfType(n *sitter.Node, typ string) bool {
	for i := 0; i < int(n.ChildCount()); i++ {
		c := n.Child(i)
		if c != nil && (c.Type() == typ || c.Type() == "?") {
			if typ == "?" && c.Type() == "?" {
				return true
			}
			if typ != "?" && c.Type() == typ {
				return true
			}
		}
	}
	return false
}

func isExportedNode(n *sitter.Node) bool {
	parent := n.Parent()
	return parent != nil && parent.Type() == "export_statement"
}

func markExported(classes *[]Class, node *sitter.Node, f *treesitter.ParsedFile) {
	if name := treesitter.ChildByField(node, "name"); name != nil {
		n := f.NodeText(name)
		for i := range *classes {
			if (*classes)[i].Name == n {
				(*classes)[i].IsExported = true
				return
			}
		}
	}
}

func markExportedInterface(ifaces *[]Interface, node *sitter.Node, f *treesitter.ParsedFile) {
	if name := treesitter.ChildByField(node, "name"); name != nil {
		n := f.NodeText(name)
		for i := range *ifaces {
			if (*ifaces)[i].Name == n {
				(*ifaces)[i].IsExported = true
				return
			}
		}
	}
}

func markExportedFunction(fns *[]Function, node *sitter.Node, f *treesitter.ParsedFile) {
	if name := treesitter.ChildByField(node, "name"); name != nil {
		n := f.NodeText(name)
		for i := range *fns {
			if (*fns)[i].Name == n {
				(*fns)[i].IsExported = true
				return
			}
		}
	}
}
