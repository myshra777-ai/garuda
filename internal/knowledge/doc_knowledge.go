// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package knowledge

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// DocKnowledgeItem captures a non-normative structural documentation fact
// (API reference section, ADR design note, constant/symbol ref, YAML/JSON key).
// Normative MUST/MUST_NOT rules remain strictly in ClaimIR / document_claims.
type DocKnowledgeItem struct {
	DocumentPath   string   `json:"document_path"`
	DocumentTitle  string   `json:"document_title"`
	DocFormat      string   `json:"doc_format"`
	SectionHeading string   `json:"section_heading"`
	FactKind       string   `json:"fact_kind"` // section | api_symbol | code_constant | yaml_key | json_key
	Subject        string   `json:"subject"`
	Summary        string   `json:"summary"`
	CodeRefs       []string `json:"code_refs,omitempty"`
	LineStart      int      `json:"line_start"`
	LineEnd        int      `json:"line_end"`
	Normative      bool     `json:"normative"` // always false for structural documentation facts
	RepoRevision   string   `json:"repo_revision,omitempty"`
	ContentSHA256  string   `json:"content_sha256"`
}

var (
	reMDHeader     = regexp.MustCompile(`^(#{1,6})\s+(.+)$`)
	reMDBacktick   = regexp.MustCompile("`([^`\n]+)`")
	reCodeConst    = regexp.MustCompile(`\b([A-Z][A-Z0-9_]{3,})\b`)
	reCodeIdentDot = regexp.MustCompile(`\b([A-Za-z_][A-Za-z0-9_]*(?:\.[A-Za-z_][A-Za-z0-9_]*)+|[a-zA-Z0-9_-]+/[a-zA-Z0-9_./-]+)\b`)
	reISOTime      = regexp.MustCompile(`\b(\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}Z?)\b`)
)

// ExtractStructuredKnowledge extracts non-normative structural documentation
// knowledge from Markdown, plain text, YAML, JSON, PDF, or DOCX files.
func ExtractStructuredKnowledge(filePath, docPath, repoRev string) ([]DocKnowledgeItem, error) {
	ext := strings.ToLower(filepath.Ext(filePath))
	rawBytes, err := os.ReadFile(filePath)
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256(rawBytes)
	shaHex := hex.EncodeToString(digest[:])

	switch ext {
	case ".yaml", ".yml":
		return extractYAMLKnowledge(docPath, string(rawBytes), repoRev, shaHex), nil
	case ".json":
		return extractJSONKnowledge(docPath, rawBytes, repoRev, shaHex), nil
	case ".md", ".markdown", ".txt", ".rst":
		return extractMarkdownKnowledge(docPath, ext[1:], string(rawBytes), repoRev, shaHex), nil
	default:
		norm, nErr := NormalizeDocument(filePath)
		if nErr != nil {
			return nil, nErr
		}
		return extractMarkdownKnowledge(docPath, strings.TrimPrefix(ext, "."), norm, repoRev, shaHex), nil
	}
}

func extractMarkdownKnowledge(docPath, format, src, repoRev, shaHex string) []DocKnowledgeItem {
	lines := strings.Split(src, "\n")
	docTitle := filepath.Base(docPath)
	titleSet := false

	type sectionBuf struct {
		heading   string
		lineStart int
		lineEnd   int
		prose     []string
		codeLines []string
		refs      map[string]bool
	}
	cur := &sectionBuf{heading: "Preamble", lineStart: 1, lineEnd: 1, refs: map[string]bool{}}
	var sections []*sectionBuf

	flushSection := func(endLine int) {
		if cur.heading == "Preamble" && len(cur.prose) == 0 && len(cur.codeLines) == 0 {
			return
		}
		if cur.lineEnd < cur.lineStart {
			cur.lineEnd = endLine
		}
		sections = append(sections, cur)
	}

	inGenerated := false
	inCode := false
	fenceChar := byte(0)
	fenceLen := 0

	addRefsFromLine := func(s string, target map[string]bool) {
		for _, m := range reMDBacktick.FindAllStringSubmatch(s, -1) {
			tok := strings.TrimSpace(m[1])
			if tok != "" && len(tok) <= 120 {
				target[tok] = true
			}
		}
		for _, m := range reCodeConst.FindAllStringSubmatch(s, -1) {
			target[m[1]] = true
		}
		for _, m := range reISOTime.FindAllStringSubmatch(s, -1) {
			target[m[1]] = true
		}
		for _, m := range reCodeIdentDot.FindAllStringSubmatch(s, -1) {
			tok := strings.TrimSpace(m[1])
			if !strings.HasPrefix(tok, "http://") && !strings.HasPrefix(tok, "https://") && len(tok) <= 120 {
				target[tok] = true
			}
		}
	}

	for idx, raw := range lines {
		lineNo := idx + 1
		trimmed := strings.TrimSpace(raw)
		if strings.HasPrefix(trimmed, "<!-- GARUDA-TALON:START") {
			inGenerated = true
			continue
		}
		if inGenerated {
			if strings.HasPrefix(trimmed, "<!-- GARUDA-TALON:END") {
				inGenerated = false
			}
			continue
		}

		// Markdown code fence toggle (``` or ~~~)
		if len(trimmed) >= 3 && (trimmed[0] == '`' || trimmed[0] == '~') {
			ch := trimmed[0]
			cnt := 0
			for cnt < len(trimmed) && trimmed[cnt] == ch {
				cnt++
			}
			rest := strings.TrimSpace(trimmed[cnt:])
			if !inCode && cnt >= 3 {
				inCode = true
				fenceChar, fenceLen = ch, cnt
				cur.lineEnd = lineNo
				continue
			} else if inCode && ch == fenceChar && cnt >= fenceLen && rest == "" {
				inCode = false
				cur.lineEnd = lineNo
				continue
			}
		}

		if inCode {
			if trimmed != "" {
				cur.codeLines = append(cur.codeLines, trimmed)
				addRefsFromLine(trimmed, cur.refs)
			}
			cur.lineEnd = lineNo
			continue
		}

		if hm := reMDHeader.FindStringSubmatch(trimmed); hm != nil {
			headingText := strings.TrimSpace(hm[2])
			if !titleSet && len(hm[1]) == 1 {
				docTitle = headingText
				titleSet = true
			}
			flushSection(lineNo - 1)
			cur = &sectionBuf{
				heading:   headingText,
				lineStart: lineNo,
				lineEnd:   lineNo,
				refs:      map[string]bool{},
			}
			addRefsFromLine(headingText, cur.refs)
			continue
		}

		if trimmed != "" {
			cur.prose = append(cur.prose, trimmed)
			addRefsFromLine(trimmed, cur.refs)
			cur.lineEnd = lineNo
		}
	}
	flushSection(len(lines))

	var items []DocKnowledgeItem
	for _, sec := range sections {
		refList := make([]string, 0, len(sec.refs))
		for k := range sec.refs {
			refList = append(refList, k)
		}
		sort.Strings(refList)
		if len(refList) > 40 {
			refList = refList[:40]
		}

		summaryParts := append([]string{}, sec.prose...)
		if len(sec.codeLines) > 0 && len(summaryParts) < 4 {
			summaryParts = append(summaryParts, sec.codeLines...)
		}
		summary := strings.Join(summaryParts, " ")
		if len(summary) > 1200 {
			summary = summary[:1197] + "..."
		}
		if summary == "" && len(refList) == 0 {
			summary = sec.heading
		}

		items = append(items, DocKnowledgeItem{
			DocumentPath:   docPath,
			DocumentTitle:  docTitle,
			DocFormat:      format,
			SectionHeading: sec.heading,
			FactKind:       "section",
			Subject:        sec.heading,
			Summary:        summary,
			CodeRefs:       refList,
			LineStart:      sec.lineStart,
			LineEnd:        sec.lineEnd,
			Normative:      false,
			RepoRevision:   repoRev,
			ContentSHA256:  shaHex,
		})
	}
	return items
}

func extractYAMLKnowledge(docPath, src, repoRev, shaHex string) []DocKnowledgeItem {
	var root yaml.Node
	if err := yaml.Unmarshal([]byte(src), &root); err != nil {
		return nil
	}
	docTitle := filepath.Base(docPath)
	var items []DocKnowledgeItem
	var walk func(n *yaml.Node, prefix string)
	walk = func(n *yaml.Node, prefix string) {
		if n == nil || len(items) >= 80 {
			return
		}
		switch n.Kind {
		case yaml.DocumentNode:
			for _, c := range n.Content {
				walk(c, prefix)
			}
		case yaml.MappingNode:
			for i := 0; i+1 < len(n.Content); i += 2 {
				kNode, vNode := n.Content[i], n.Content[i+1]
				key := strings.TrimSpace(kNode.Value)
				pathKey := key
				if prefix != "" {
					pathKey = prefix + "." + key
				}
				if vNode.Kind == yaml.ScalarNode {
					val := strings.TrimSpace(vNode.Value)
					if key == "title" && prefix == "" && val != "" {
						docTitle = val
					}
					items = append(items, DocKnowledgeItem{
						DocumentPath:   docPath,
						DocumentTitle:  docTitle,
						DocFormat:      "yaml",
						SectionHeading: pathKey,
						FactKind:       "yaml_key",
						Subject:        pathKey,
						Summary:        fmt.Sprintf("%s = %s", pathKey, val),
						CodeRefs:       extractRefsSlice(val),
						LineStart:      kNode.Line,
						LineEnd:        vNode.Line,
						Normative:      false,
						RepoRevision:   repoRev,
						ContentSHA256:  shaHex,
					})
				} else {
					walk(vNode, pathKey)
				}
			}
		case yaml.SequenceNode:
			for idx, c := range n.Content {
				if idx >= 15 {
					break
				}
				if c.Kind == yaml.ScalarNode {
					val := strings.TrimSpace(c.Value)
					items = append(items, DocKnowledgeItem{
						DocumentPath:   docPath,
						DocumentTitle:  docTitle,
						DocFormat:      "yaml",
						SectionHeading: prefix,
						FactKind:       "yaml_key",
						Subject:        fmt.Sprintf("%s[%d]", prefix, idx),
						Summary:        val,
						CodeRefs:       extractRefsSlice(val),
						LineStart:      c.Line,
						LineEnd:        c.Line,
						Normative:      false,
						RepoRevision:   repoRev,
						ContentSHA256:  shaHex,
					})
				} else {
					walk(c, fmt.Sprintf("%s[%d]", prefix, idx))
				}
			}
		}
	}
	walk(&root, "")
	return items
}

func extractJSONKnowledge(docPath string, raw []byte, repoRev, shaHex string) []DocKnowledgeItem {
	var parsed any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil
	}
	docTitle := filepath.Base(docPath)
	var items []DocKnowledgeItem
	var walk func(v any, prefix string, depth int)
	walk = func(v any, prefix string, depth int) {
		if depth > 4 || len(items) >= 80 {
			return
		}
		switch m := v.(type) {
		case map[string]any:
			keys := make([]string, 0, len(m))
			for k := range m {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				pathKey := k
				if prefix != "" {
					pathKey = prefix + "." + k
				}
				val := m[k]
				switch sv := val.(type) {
				case string:
					if k == "name" && prefix == "" && sv != "" {
						docTitle = sv
					}
					items = append(items, DocKnowledgeItem{
						DocumentPath:   docPath,
						DocumentTitle:  docTitle,
						DocFormat:      "json",
						SectionHeading: pathKey,
						FactKind:       "json_key",
						Subject:        pathKey,
						Summary:        fmt.Sprintf("%s = %s", pathKey, sv),
						CodeRefs:       extractRefsSlice(sv),
						LineStart:      1,
						LineEnd:        1,
						Normative:      false,
						RepoRevision:   repoRev,
						ContentSHA256:  shaHex,
					})
				case float64, bool:
					items = append(items, DocKnowledgeItem{
						DocumentPath:   docPath,
						DocumentTitle:  docTitle,
						DocFormat:      "json",
						SectionHeading: pathKey,
						FactKind:       "json_key",
						Subject:        pathKey,
						Summary:        fmt.Sprintf("%s = %v", pathKey, sv),
						LineStart:      1,
						LineEnd:        1,
						Normative:      false,
						RepoRevision:   repoRev,
						ContentSHA256:  shaHex,
					})
				default:
					walk(val, pathKey, depth+1)
				}
			}
		case []any:
			for idx, elem := range m {
				if idx >= 15 {
					break
				}
				walk(elem, fmt.Sprintf("%s[%d]", prefix, idx), depth+1)
			}
		}
	}
	walk(parsed, "", 0)
	return items
}

func extractRefsSlice(s string) []string {
	seen := map[string]bool{}
	for _, m := range reCodeIdentDot.FindAllStringSubmatch(s, -1) {
		seen[m[1]] = true
	}
	for _, m := range reCodeConst.FindAllStringSubmatch(s, -1) {
		seen[m[1]] = true
	}
	if len(seen) == 0 {
		return nil
	}
	out := make([]string, 0, len(seen))
	for k := range seen {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
