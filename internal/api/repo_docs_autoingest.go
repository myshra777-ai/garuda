// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/myshra777-ai/garuda/internal/knowledge"
	"github.com/myshra777-ai/garuda/internal/knowledge/markdown"
	"github.com/myshra777-ai/garuda/internal/store"
)

// Limits for documents taken from a repository when it is added. Documents
// past a limit are counted and reported in docCoverage, never dropped
// silently. GARUDA_MAX_AUTO_DOCS raises or lowers the document limit.
const (
	defaultMaxAutoDocs = 200
	maxAutoDocBytes    = 256 << 10
	maxAutoDocDepth    = 16
	maxOmittedListed   = 25
)

// maxAutoDocs is the number of documents read from one repository.
func maxAutoDocs() int {
	if v, err := strconv.Atoi(strings.TrimSpace(os.Getenv("GARUDA_MAX_AUTO_DOCS"))); err == nil && v > 0 {
		return v
	}
	return defaultMaxAutoDocs
}

// docCoverage says how complete Garuda's reading of a repository's rules
// documents is: how many it found, how many it read, and which it left out
// and why. A governance result is only as complete as the documents behind
// it, so this is shown next to the rule results.
type docCoverage struct {
	Eligible   int          `json:"eligible"`
	Selected   int          `json:"selected"`
	Ingested   int          `json:"ingested"`
	Limit      int          `json:"limit"`
	OverLimit  int          `json:"omitted_over_limit"`
	TooLarge   int          `json:"omitted_too_large"`
	Empty      int          `json:"omitted_empty"`
	TooDeep    int          `json:"omitted_too_deep"`
	Unreadable int          `json:"omitted_unreadable"`
	Omitted    []omittedDoc `json:"omitted,omitempty"`
	Complete   bool         `json:"complete"`
}

// omittedDoc is one rules document Garuda found but did not read.
type omittedDoc struct {
	Path   string `json:"path"`
	Reason string `json:"reason"` // over_limit | too_large | empty | too_deep | unreadable
}

func (c *docCoverage) omit(path, reason string) {
	switch reason {
	case "over_limit":
		c.OverLimit++
	case "too_large":
		c.TooLarge++
	case "empty":
		c.Empty++
	case "too_deep":
		c.TooDeep++
	case "unreadable":
		c.Unreadable++
	}
	if len(c.Omitted) < maxOmittedListed {
		c.Omitted = append(c.Omitted, omittedDoc{Path: path, Reason: reason})
	}
}

// repoRuleDoc is a rules document found in a repository: an AI agent
// instruction file (AGENTS.md, CLAUDE.md, .cursorrules, *.mdc, ...) or an
// architecture decision record.
type repoRuleDoc struct {
	AbsPath string
	RelPath string // slash-separated, relative to the repository root
	DocType string // AGENT_RULES or ADR
}

// Directories whose documents are not the project's own current rules.
var autoDocSkipDirs = map[string]bool{
	".git": true, "node_modules": true, "vendor": true, ".garuda": true,
	"third_party": true, "third-party": true, "dist": true, "build": true,
	"testdata": true, "fixtures": true, "__fixtures__": true, "__tests__": true,
	"examples": true, "example": true, "samples": true, ".venv": true, "venv": true,
	"site-packages": true, "__pycache__": true, ".next": true, "coverage": true,
}

// Directory names that hold decision records.
var adrDirNames = map[string]bool{
	"adr": true, "adrs": true, "decisions": true, "decision-records": true,
	"architecture-decisions": true, "architecture-decision-records": true,
}

var adrFileName = regexp.MustCompile(`(?i)^(adr[-_ ]?)?\d{3,5}[-_].+\.md$`)

// datedFileName is a file named by date (2025-06-26-...): release notes,
// migration guides and blog posts, not numbered decision records.
var datedFileName = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}`)

// notDecisionDirs hold numbered or dated documents that are not decisions.
var notDecisionDirs = []string{"migration", "changelog", "release", "blog", "news", "upgrade"}

// discoverRepoRuleDocs lists the rules documents in a repository, in a
// stable order, without reading their contents, and reports how many it
// found and why any were left out. Templates, READMEs inside decision
// folders, and anything under vendored, generated, example or test-fixture
// folders are not rules documents and are not counted.
func discoverRepoRuleDocs(root string) ([]repoRuleDoc, docCoverage) {
	var out []repoRuleDoc
	var cov docCoverage
	limit := maxAutoDocs()
	cov.Limit = limit
	root = filepath.Clean(root)
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, rErr := filepath.Rel(root, path)
		if rErr != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if path == root {
				return nil
			}
			if autoDocSkipDirs[strings.ToLower(d.Name())] {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil // symlinks could point outside the repository
		}
		lowerName := strings.ToLower(d.Name())
		if strings.Contains(lowerName, "template") {
			return nil
		}
		docType := ""
		lowerRel := strings.ToLower(rel)
		switch {
		case strings.HasSuffix(lowerName, ".mdc") || lowerName == ".cursorrules" || strings.Contains(lowerRel, ".cursor/rules/"):
			docType = "POLICY"
		case markdown.IsAgentInstructionFile(d.Name()):
			docType = "AGENT_RULES"
		case strings.HasSuffix(lowerName, ".md") && lowerName != "readme.md" && inADRDir(rel):
			docType = "ADR"
		case adrFileName.MatchString(d.Name()) && !datedFileName.MatchString(d.Name()) &&
			strings.Contains(lowerRel, "docs/") && !inNonDecisionDir(rel):
			docType = "ADR"
		case strings.HasSuffix(lowerName, ".md") && lowerName != "readme.md" &&
			(strings.Contains(lowerRel, "/specs/") || strings.HasPrefix(lowerRel, "specs/") ||
				strings.HasSuffix(lowerName, "-spec.md") || strings.HasSuffix(lowerName, "_spec.md")):
			docType = "SPEC"
		}
		if docType == "" {
			return nil
		}
		cov.Eligible++
		info, iErr := d.Info()
		switch {
		case iErr != nil:
			cov.omit(rel, "unreadable")
		case info.Size() == 0:
			cov.omit(rel, "empty")
		case info.Size() > maxAutoDocBytes:
			cov.omit(rel, "too_large")
		case strings.Count(rel, "/") > maxAutoDocDepth:
			cov.omit(rel, "too_deep")
		default:
			out = append(out, repoRuleDoc{AbsPath: path, RelPath: rel, DocType: docType})
		}
		return nil
	})
	// Agent files first (they are what AI coding tools follow), then ADRs;
	// shallower paths first within each kind.
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].DocType != out[j].DocType {
			return out[i].DocType == "AGENT_RULES"
		}
		di, dj := strings.Count(out[i].RelPath, "/"), strings.Count(out[j].RelPath, "/")
		if di != dj {
			return di < dj
		}
		return out[i].RelPath < out[j].RelPath
	})
	if len(out) > limit {
		for _, d := range out[limit:] {
			cov.omit(d.RelPath, "over_limit")
		}
		out = out[:limit]
	}
	cov.Selected = len(out)
	cov.Complete = cov.Selected == cov.Eligible
	return out, cov
}

func inNonDecisionDir(rel string) bool {
	lower := strings.ToLower(rel)
	for _, d := range notDecisionDirs {
		if strings.Contains(lower, d) {
			return true
		}
	}
	return false
}

func inADRDir(rel string) bool {
	parts := strings.Split(strings.ToLower(rel), "/")
	for _, p := range parts[:len(parts)-1] {
		if adrDirNames[p] {
			return true
		}
	}
	return false
}

// docTitle is the first Markdown heading, or the file path when there is none.
func docTitle(content, relPath string) string {
	for _, line := range strings.SplitN(content, "\n", 40) {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "# ") {
			return strings.TrimSpace(strings.TrimPrefix(t, "# "))
		}
	}
	return relPath
}

// ingestRepoRuleDocs reads the repository's rules documents into the
// workspace: each document is recorded, its checkable rules are extracted
// and saved, and the rules are evaluated against the code graph that was
// just indexed. It returns how many documents and rules were taken in, and
// the coverage report, which is also saved for the Docs & Rules graph.
func ingestRepoRuleDocs(ctx context.Context, pgStore *store.PostgresStore, tenantID, workspaceID uuid.UUID, workspaceName, root string) (docs, rules int, cov docCoverage) {
	if pgStore == nil || pgStore.Pool() == nil || workspaceID == uuid.Nil {
		return 0, 0, cov
	}
	found, cov := discoverRepoRuleDocs(root)
	defer func() {
		cov.Ingested = docs
		cov.Complete = cov.Ingested == cov.Eligible
		saveDocCoverage(ctx, pgStore, tenantID, workspaceID, cov)
	}()
	if len(found) == 0 {
		return 0, 0, cov
	}
	var allClaims []knowledge.ClaimIR
	for _, doc := range found {
		data, err := os.ReadFile(doc.AbsPath)
		if err != nil {
			cov.omit(doc.RelPath, "unreadable")
			continue
		}
		content := string(data)
		title := docTitle(content, doc.RelPath)
		sum := sha256.Sum256(data)
		if _, err := pgStore.Pool().Exec(ctx, `
			INSERT INTO workspace_documents (id, tenant_id, workspace_id, workspace_name, title, doc_type, path, content, sha256_hash, status)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, 'INGESTED')
			ON CONFLICT (tenant_id, workspace_id, path) DO UPDATE
			SET title = EXCLUDED.title, doc_type = EXCLUDED.doc_type, content = EXCLUDED.content,
			    sha256_hash = EXCLUDED.sha256_hash, updated_at = NOW()
		`, uuid.New(), tenantID, workspaceID, workspaceName, title, doc.DocType, doc.RelPath, content, hex.EncodeToString(sum[:])); err != nil {
			cov.omit(doc.RelPath, "unreadable")
			continue
		}
		docs++
		claims, err := markdown.ParseADR(doc.AbsPath, tenantID, workspaceName)
		if err != nil {
			continue
		}
		for i := range claims {
			claims[i].TenantID = tenantID
			claims[i].Workspace = workspaceName
			claims[i].DocumentTitle = title
			claims[i].DocumentType = doc.DocType
			claims[i].DocumentPath = doc.RelPath
		}
		allClaims = append(allClaims, claims...)
	}
	// One save for every document: saving replaces a document's earlier
	// rules by path and file name, so saving two AGENTS.md files one after
	// the other would drop the first file's rules.
	if len(allClaims) > 0 {
		if err := store.NewClaimStore(pgStore.Pool()).SaveClaims(ctx, allClaims); err == nil {
			rules = len(allClaims)
			_, _, _ = knowledge.NewEvaluator(pgStore.Pool()).EvaluateWorkspace(ctx, tenantID, workspaceID)
		}
	}
	return docs, rules, cov
}

// saveDocCoverage records the latest coverage report for the workspace.
func saveDocCoverage(ctx context.Context, pgStore *store.PostgresStore, tenantID, workspaceID uuid.UUID, cov docCoverage) {
	data, err := json.Marshal(cov)
	if err != nil {
		return
	}
	_, _ = pgStore.Pool().Exec(ctx, `
		INSERT INTO workspace_doc_coverage (workspace_id, tenant_id, coverage, updated_at)
		VALUES ($1, $2, $3, NOW())
		ON CONFLICT (workspace_id) DO UPDATE SET coverage = EXCLUDED.coverage, updated_at = NOW()
	`, workspaceID, tenantID, data)
}

// loadDocCoverage returns the workspace's latest coverage report, if any.
func loadDocCoverage(ctx context.Context, pgStore *store.PostgresStore, workspaceID uuid.UUID) *docCoverage {
	if pgStore == nil || pgStore.Pool() == nil || workspaceID == uuid.Nil {
		return nil
	}
	var data []byte
	if err := pgStore.Pool().QueryRow(ctx, `SELECT coverage FROM workspace_doc_coverage WHERE workspace_id = $1`, workspaceID).Scan(&data); err != nil {
		return nil
	}
	var cov docCoverage
	if json.Unmarshal(data, &cov) != nil {
		return nil
	}
	return &cov
}
