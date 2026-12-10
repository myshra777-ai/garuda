// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

// Package overview implements P6 Company Brain (`garuda overview`): a fast,
// human- and agent-readable architectural summary of a repository or workspace,
// including service boundaries, language mix, API contract surface, governing
// docs, and an executive Meeting Mode output.
package overview

import (
	"context"
	"fmt"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/myshra777-ai/garuda/internal/briefing"
	"github.com/myshra777-ai/garuda/internal/contract"
	"github.com/myshra777-ai/garuda/internal/impact"
	"github.com/myshra777-ai/garuda/internal/store"
)

// ModuleStat summarizes one top-level package/module directory.
type ModuleStat struct {
	Path      string `json:"path"`
	FileCount int    `json:"file_count"`
}

// OverviewHub identifies a high-centrality symbol across the repository/workspace (GA52-GAP-03).
type OverviewHub struct {
	Name         string `json:"name"`
	Kind         string `json:"kind"`
	Package      string `json:"package"`
	FilePath     string `json:"file_path,omitempty"`
	InboundEdges int    `json:"inbound_edges"`
}

// OverviewEntrypoint summarizes an application entrypoint (HTTP handler, CLI cmd, MCP tool, server main).
type OverviewEntrypoint struct {
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Category string `json:"category"` // cli | http | mcp | main | api
	Package  string `json:"package,omitempty"`
	FilePath string `json:"file_path,omitempty"`
	Line     int    `json:"line,omitempty"`
}

// OverviewBridge summarizes an internal/module import or call edge across packages.
type OverviewBridge struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Type  string `json:"type"`
	Count int    `json:"count"`
}

// Report is the structured output of `garuda overview`.
type Report struct {
	Repository        string                    `json:"repository"`
	Workspace         string                    `json:"workspace,omitempty"`
	RepoPath          string                    `json:"repo_path"`
	GeneratedAt       string                    `json:"generated_at"`
	Languages         map[string]int            `json:"languages"`
	TotalCodeFiles    int                       `json:"total_code_files"`
	TopModules        []ModuleStat              `json:"top_modules"`
	TopHubs           []OverviewHub             `json:"top_hubs,omitempty"`
	Entrypoints       []OverviewEntrypoint      `json:"entrypoints,omitempty"`
	ImportBridges     []OverviewBridge          `json:"import_bridges,omitempty"`
	DocKnowledgeCount int                       `json:"doc_knowledge_count,omitempty"`
	Services          []string                  `json:"services,omitempty"`
	Owners            []string                  `json:"owners,omitempty"`
	GoverningDocs     []string                  `json:"governing_docs,omitempty"`
	ContractSummary   *contract.ContractSummary `json:"contract_summary,omitempty"`
}

var skipOverviewDirs = map[string]bool{
	".git": true, "node_modules": true, "vendor": true, "dist": true,
	"build": true, "testdata": true, ".garuda": true, ".next": true,
	"__pycache__": true, ".venv": true,
}

// Build scans a repository directory to produce an immediate architectural overview.
func Build(repoPath string) (*Report, error) {
	absRoot, err := filepath.Abs(repoPath)
	if err != nil {
		return nil, err
	}
	r := &Report{
		Repository:  filepath.Base(absRoot),
		RepoPath:    absRoot,
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		Languages:   map[string]int{},
	}

	modCounts := map[string]int{}
	_ = filepath.WalkDir(absRoot, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if d.IsDir() {
			if skipOverviewDirs[d.Name()] && path != absRoot {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(absRoot, path)
		if err != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		base := d.Name()
		lower := strings.ToLower(base)

		// Detect governing docs
		if base == "CLAUDE.md" || base == "AGENTS.md" || base == "README.md" ||
			strings.HasSuffix(lower, ".mdc") || strings.Contains(strings.ToLower(rel), "/adr") {
			r.GoverningDocs = append(r.GoverningDocs, rel)
		}

		lang := detectLang(lower)
		if lang == "" {
			return nil
		}
		r.Languages[lang]++
		r.TotalCodeFiles++

		parts := strings.Split(rel, "/")
		modKey := parts[0]
		if len(parts) >= 2 && (parts[0] == "internal" || parts[0] == "cmd" || parts[0] == "pkg" || parts[0] == "src" || parts[0] == "packages") {
			modKey = parts[0] + "/" + parts[1]
		}
		modCounts[modKey]++
		return nil
	})

	for k, v := range modCounts {
		r.TopModules = append(r.TopModules, ModuleStat{Path: k, FileCount: v})
	}
	sort.Slice(r.TopModules, func(i, j int) bool {
		if r.TopModules[i].FileCount != r.TopModules[j].FileCount {
			return r.TopModules[i].FileCount > r.TopModules[j].FileCount
		}
		return r.TopModules[i].Path < r.TopModules[j].Path
	})
	if len(r.TopModules) > 12 {
		r.TopModules = r.TopModules[:12]
	}
	sort.Strings(r.GoverningDocs)
	if len(r.GoverningDocs) > 15 {
		r.GoverningDocs = r.GoverningDocs[:15]
	}

	// Services & owners from services.yaml + CODEOWNERS
	ownerSet := map[string]bool{}
	if cat, err := impact.LoadServiceCatalog(absRoot, ""); err == nil && cat != nil {
		for _, svc := range cat.Services {
			label := svc.Name
			if svc.Tier != "" {
				label += " (" + string(svc.Tier) + ")"
			}
			r.Services = append(r.Services, label)
			for _, o := range svc.Owners {
				ownerSet[o] = true
			}
		}
	}
	if co := briefing.LoadCodeowners(absRoot); co != nil {
		for _, rule := range co.Rules {
			for _, o := range rule.Owners {
				ownerSet[o] = true
			}
		}
	}
	for o := range ownerSet {
		r.Owners = append(r.Owners, o)
	}
	sort.Strings(r.Services)
	sort.Strings(r.Owners)

	// Attach P5 contract surface summary
	if cr, err := contract.AnalyzeRepository(absRoot); err == nil && cr != nil {
		sum := cr.Summary
		r.ContractSummary = &sum
	}

	return r, nil
}

// BuildWithStore enriches the directory overview with production-scoped AST hubs,
// CLI/HTTP/MCP entrypoints, top module import bridges, and local doc_knowledge
// from PostgreSQL (GA52-GAP-03).
func BuildWithStore(
	ctx context.Context,
	st *store.PostgresStore,
	tenantID, workspaceID uuid.UUID,
	workspaceName, repoPath string,
) (*Report, error) {
	rep, err := Build(repoPath)
	if err != nil {
		return nil, err
	}
	rep.Workspace = workspaceName
	if st == nil || st.Pool() == nil || workspaceID == uuid.Nil {
		return rep, nil
	}

	// 1. Production-scoped architectural hubs
	if rows, qErr := st.Pool().Query(ctx, `
		SELECT e.name, e.kind, COALESCE(e.package, ''), COALESCE(e.file_path, ''), COUNT(c.id)::int AS callers
		FROM entities e
		JOIN claims c ON c.to_entity_id = e.id
		WHERE e.workspace_id = $1 AND e.kind NOT IN ('external', 'file', 'module')
		`+store.AnchoredProductionSQL("e", "e.workspace_id")+`
		GROUP BY e.id, e.name, e.kind, e.package, e.file_path
		ORDER BY callers DESC, e.name ASC
		LIMIT 12
	`, workspaceID); qErr == nil {
		for rows.Next() {
			var h OverviewHub
			if rows.Scan(&h.Name, &h.Kind, &h.Package, &h.FilePath, &h.InboundEdges) == nil {
				rep.TopHubs = append(rep.TopHubs, h)
			}
		}
		rows.Close()
	}

	// 2. Entrypoints (CLI main, HTTP/API handlers, MCP handlers, Cobra commands)
	if rows, qErr := st.Pool().Query(ctx, `
		SELECT e.name, e.kind, COALESCE(e.package, ''), COALESCE(e.file_path, ''), COALESCE(e.line_start, 0)
		FROM entities e
		WHERE e.workspace_id = $1
		  AND e.kind IN ('function', 'method', 'class')
		  AND (
		      e.name = 'main'
		      OR e.name ILIKE 'Handle%'
		      OR e.name ILIKE 'handle%'
		      OR e.name ILIKE 'ServeHTTP'
		      OR e.name ILIKE 'run%'
		      OR e.name ILIKE '%Router%'
		      OR e.name ILIKE '%Handler%'
		      OR e.name IN ('createServer', 'Application', 'translate', 'translate_stream', 'createContext', 'newEngine')
		      OR e.file_path ILIKE 'cmd/%'
		  )
		  `+store.AnchoredProductionSQL("e", "e.workspace_id")+`
		ORDER BY
		  CASE WHEN e.name = 'main' THEN 0 WHEN e.name ILIKE 'Handle%' THEN 1 WHEN e.file_path ILIKE 'cmd/%' THEN 2 ELSE 3 END,
		  e.file_path ASC, e.line_start ASC
		LIMIT 20
	`, workspaceID); qErr == nil {
		for rows.Next() {
			var ep OverviewEntrypoint
			if rows.Scan(&ep.Name, &ep.Kind, &ep.Package, &ep.FilePath, &ep.Line) == nil {
				ep.Category = classifyEntrypointCategory(ep.Name, ep.Package, ep.FilePath)
				rep.Entrypoints = append(rep.Entrypoints, ep)
			}
		}
		rows.Close()
	}

	// 3. Top module/package IMPORTS or CALLS bridges
	if rows, qErr := st.Pool().Query(ctx, `
		SELECT COALESCE(NULLIF(e1.package, ''), e1.file_path) AS from_pkg,
		       COALESCE(NULLIF(e2.package, ''), e2.name) AS to_pkg,
		       c.claim_type,
		       COUNT(*)::int AS cnt
		FROM claims c
		JOIN entities e1 ON e1.id = c.from_entity_id
		JOIN entities e2 ON e2.id = c.to_entity_id
		WHERE c.workspace_id = $1
		  AND COALESCE(c.is_type_only, false) = false
		  AND c.claim_type IN ('IMPORTS', 'CALLS')
		  AND COALESCE(NULLIF(e1.package, ''), e1.file_path) <> COALESCE(NULLIF(e2.package, ''), e2.name)
		  `+store.AnchoredProductionSQL("e1", "e1.workspace_id")+`
		GROUP BY from_pkg, to_pkg, c.claim_type
		ORDER BY cnt DESC, from_pkg ASC, to_pkg ASC
		LIMIT 15
	`, workspaceID); qErr == nil {
		for rows.Next() {
			var br OverviewBridge
			if rows.Scan(&br.From, &br.To, &br.Type, &br.Count) == nil {
				rep.ImportBridges = append(rep.ImportBridges, br)
			}
		}
		rows.Close()
	}

	// 4. Structured doc knowledge count
	_ = st.Pool().QueryRow(ctx, `
		SELECT COUNT(*)::int FROM document_knowledge WHERE tenant_id = $1 AND workspace_id = $2
	`, tenantID, workspaceID).Scan(&rep.DocKnowledgeCount)

	return rep, nil
}

func classifyEntrypointCategory(name, pkg, file string) string {
	lowerF := strings.ToLower(file)
	lowerN := strings.ToLower(name)
	switch {
	case strings.Contains(lowerF, "garuda-mcp") || strings.Contains(lowerN, "mcp"):
		return "mcp"
	case strings.HasPrefix(lowerF, "cmd/") || lowerN == "main":
		return "cli"
	case strings.Contains(lowerN, "handle") || strings.Contains(lowerN, "servehttp") || strings.Contains(lowerN, "router"):
		return "http"
	default:
		return "api"
	}
}

func detectLang(lower string) string {
	switch {
	case strings.HasSuffix(lower, ".go"):
		return "go"
	case strings.HasSuffix(lower, ".ts") || strings.HasSuffix(lower, ".tsx"):
		return "typescript"
	case strings.HasSuffix(lower, ".js") || strings.HasSuffix(lower, ".jsx"):
		return "javascript"
	case strings.HasSuffix(lower, ".py"):
		return "python"
	case strings.HasSuffix(lower, ".java"):
		return "java"
	case strings.HasSuffix(lower, ".rs"):
		return "rust"
	default:
		return ""
	}
}

// FormatMarkdown renders either a standard engineering overview or a concise executive Meeting Mode brief.
func FormatMarkdown(r *Report, meetingMode bool) string {
	var b strings.Builder
	if meetingMode {
		fmt.Fprintf(&b, "# Executive Architecture Brief — %s\n\n", r.Repository)
	} else {
		fmt.Fprintf(&b, "## Garuda P6 Architecture Overview — `%s`\n\n", r.Repository)
	}

	var langBits []string
	for k, v := range r.Languages {
		langBits = append(langBits, fmt.Sprintf("%s (%d)", k, v))
	}
	sort.Strings(langBits)
	fmt.Fprintf(&b, "- **Codebase size:** %d source files (%s)\n", r.TotalCodeFiles, strings.Join(langBits, ", "))
	if len(r.Services) > 0 {
		fmt.Fprintf(&b, "- **Declared services (`services.yaml`):** %s\n", strings.Join(r.Services, ", "))
	}
	if len(r.Owners) > 0 {
		fmt.Fprintf(&b, "- **Code owners:** %s\n", strings.Join(r.Owners, ", "))
	}
	if r.ContractSummary != nil {
		cs := r.ContractSummary
		fmt.Fprintf(&b, "- **API surface (`P5`):** %d spec file(s) (%d endpoints) · %d code routes · %d internal client calls · %d contract mismatches\n",
			cs.SpecFiles, cs.SpecEndpoints, cs.CodeRoutes, cs.ClientCalls, cs.TotalMismatches)
	}
	b.WriteString("\n### Core Modules\n| Module | Source Files |\n|---|---|\n")
	for _, m := range r.TopModules {
		fmt.Fprintf(&b, "| `%s` | %d |\n", m.Path, m.FileCount)
	}
	if len(r.TopHubs) > 0 {
		b.WriteString("\n### Architectural Hubs (Production-Scoped)\n| Symbol | Kind | Package | Inbound Edges |\n|---|---|---|---|\n")
		for _, h := range r.TopHubs {
			fmt.Fprintf(&b, "| `%s` | %s | `%s` | %d |\n", h.Name, h.Kind, h.Package, h.InboundEdges)
		}
	}
	if len(r.Entrypoints) > 0 {
		b.WriteString("\n### Entrypoints (CLI / HTTP / MCP / API)\n")
		for _, ep := range r.Entrypoints {
			fmt.Fprintf(&b, "- **[%s]** `%s` (`%s:%d`)\n", ep.Category, ep.Name, ep.FilePath, ep.Line)
		}
	}
	if len(r.ImportBridges) > 0 {
		b.WriteString("\n### Top Module Bridges\n")
		for _, br := range r.ImportBridges {
			fmt.Fprintf(&b, "- `%s` --[%s]--> `%s` (%d)\n", br.From, br.Type, br.To, br.Count)
		}
	}
	if len(r.GoverningDocs) > 0 {
		b.WriteString("\n### Governing Docs & Agent Rules\n")
		for _, d := range r.GoverningDocs {
			fmt.Fprintf(&b, "- `%s`\n", d)
		}
	}
	return b.String()
}
