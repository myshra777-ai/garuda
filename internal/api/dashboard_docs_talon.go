// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/myshra777-ai/garuda/internal/analyzer"
	"github.com/myshra777-ai/garuda/internal/knowledge"
	"github.com/myshra777-ai/garuda/internal/knowledge/markdown"
	"github.com/myshra777-ai/garuda/internal/policy"
	"github.com/myshra777-ai/garuda/internal/store"
	"github.com/myshra777-ai/garuda/internal/talon"
)

// =============================================================================
// DOCUMENT-TO-CODE & GUARDRAILS GRAPH ENGINE (/api/v1/dashboard/docs-graph)
// =============================================================================

// LinkedCodeRef represents a code symbol or package governed by or linked to a document component.
type LinkedCodeRef struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Kind        string `json:"kind"`
	Package     string `json:"package"`
	File        string `json:"file,omitempty"`
	Relation    string `json:"relation"`               // IMPLEMENTS | GOVERNED_BY | ENFORCED_ON | VIOLATES
	MatchMethod string `json:"match_method,omitempty"` // ast_exact | package_or_keyword_match | fallback_unindexed_preview
}

// DocSummaryDTO represents an ingested document (ADR, Design Spec, Invariant Doc, Policy YAML, or .garudarules).
type DocSummaryDTO struct {
	ID                 string   `json:"id"`
	Title              string   `json:"title"`
	DocType            string   `json:"doc_type"` // ADR | SPEC | INVARIANT | POLICY | GUARDRAIL
	Path               string   `json:"path"`
	Status             string   `json:"status"` // VERIFIED | ENFORCED | PARTIAL | DRIFT_DETECTED
	ComponentsCount    int      `json:"components_count"`
	LinkedSymbolsCount int      `json:"linked_symbols_count"`
	EnforcedByTalon    bool     `json:"enforced_by_talon"`
	Summary            string   `json:"summary"`
	Tags               []string `json:"tags"`
	UpdatedAt          string   `json:"updated_at"`
}

// DocComponentDTO represents a single extracted component, claim, invariant, or guardrail rule from a document.
type DocComponentDTO struct {
	ID         string          `json:"id"`
	DocID      string          `json:"doc_id"`
	DocTitle   string          `json:"doc_title"`
	DocType    string          `json:"doc_type"`
	DocPath    string          `json:"doc_path"`
	Section    string          `json:"section"`
	Line       int             `json:"line"`
	Modality   string          `json:"modality"`  // MUST | MUST_NOT | BLOCK | REVIEW | DENY | INVARIANT
	Subject    string          `json:"subject"`   // Governed component / layer / symbol
	Predicate  string          `json:"predicate"` // CALLS | IMPORTS | LAYER_BOUNDARY | IDEMPOTENT | REQUIRES_EVIDENCE
	Object     string          `json:"object"`    // Target dependency / contract
	Statement  string          `json:"statement"` // Human-readable rule statement
	Status     string          `json:"status"`    // SUPPORTED | ENFORCED | UNVERIFIED | CONTRADICTED
	Reason     string          `json:"reason"`
	PolicyID   string          `json:"policy_id,omitempty"`
	LinkedCode []LinkedCodeRef `json:"linked_code"`
}

// DocsGraphStats summarizes the Document-to-Code Knowledge Graph metrics.
type DocsGraphStats struct {
	TotalDocuments     int `json:"total_documents"`
	ADRsCount          int `json:"adrs_count"`
	SpecsCount         int `json:"specs_count"`
	PoliciesCount      int `json:"policies_count"`
	TotalComponents    int `json:"total_components"`
	VerifiedComponents int `json:"verified_components"`
	EnforcedByTalon    int `json:"enforced_by_talon"`
	DriftOrUnverified  int `json:"drift_or_unverified"`
	ContradictedCount  int `json:"contradicted_count"`
	ConnectedCodeNodes int `json:"connected_code_nodes"`
	TotalGraphEdges    int `json:"total_graph_edges"`
}

// DocsGraphResponse is the complete payload for the Docs & Rules Lineage Graph and Table view.
type DocsGraphResponse struct {
	Workspace       string            `json:"workspace"`
	GraphSourceMode string            `json:"graph_source_mode"` // live_indexed_ast | fallback_preview_unindexed
	Stats           DocsGraphStats    `json:"stats"`
	Documents       []DocSummaryDTO   `json:"documents"`
	Components      []DocComponentDTO `json:"components"`
	Graph           GraphResponseDTO  `json:"graph"`
	UpdatedAt       string            `json:"updated_at"`
	// DocumentCoverage says how many of the repository's rules documents
	// were found and read, and which were left out and why.
	DocumentCoverage *docCoverage `json:"document_coverage,omitempty"`
}

// DocsIngestRequest allows ingesting a file/directory path OR raw markdown/ADR content from the dashboard UI.
type DocsIngestRequest struct {
	Workspace string `json:"workspace"`
	Path      string `json:"path,omitempty"`
	Title     string `json:"title,omitempty"`
	DocType   string `json:"doc_type,omitempty"` // ADR | SPEC | POLICY | INVARIANT
	Content   string `json:"content,omitempty"`
}

// resolveRepoRoot locates the repository root containing docs/ and policies/.
func resolveRepoRoot() string {
	if envRoot := strings.TrimSpace(os.Getenv("GARUDA_REPO_ROOT")); envRoot != "" {
		if st, err := os.Stat(envRoot); err == nil && st.IsDir() {
			return envRoot
		}
	}
	candidates := []string{".", "..", "../..", "/tmp/garuda"}
	for _, c := range candidates {
		if st, err := os.Stat(filepath.Join(c, "policies")); err == nil && st.IsDir() {
			if abs, err := filepath.Abs(c); err == nil {
				return abs
			}
			return c
		}
	}
	if cwd, err := os.Getwd(); err == nil {
		return cwd
	}
	return "."
}

// workspaceHasIndexedCode checks whether the given (tenantID, workspaceID) has at least
// one indexed repository or non-external AST entity in PostgreSQL.
// Newly created accounts and empty workspaces return (false, 0) so Garuda never
// fabricates or leaks documents, policies, risk hubs, or audit records into empty workspaces.
func workspaceHasIndexedCode(ctx context.Context, pgStore *store.PostgresStore, tenantID, workspaceID uuid.UUID) (bool, int) {
	if pgStore == nil || pgStore.Pool() == nil || workspaceID == uuid.Nil {
		return false, 0
	}
	var reposCount, entitiesCount int
	_ = pgStore.Pool().QueryRow(ctx, `SELECT COUNT(*)::int FROM repositories WHERE workspace_id = $1`, workspaceID).Scan(&reposCount)
	_ = pgStore.Pool().QueryRow(ctx, `SELECT COUNT(*)::int FROM entities WHERE workspace_id = $1 AND kind != 'external'`, workspaceID).Scan(&entitiesCount)
	return (reposCount > 0 || entitiesCount > 0), entitiesCount
}

// buildWorkspaceDocsGraph synthesizes the unified Document -> Component/Rule -> Policy Guardrail -> Code Symbol graph & tables.
func (s *Server) buildWorkspaceDocsGraph(ctx context.Context, pgStore *store.PostgresStore, tenantID, workspaceID uuid.UUID, workspaceName string) DocsGraphResponse {
	repoRoot := resolveRepoRoot()

	// 1. Load indexed code entities from PostgreSQL so we can link docs/rules to real AST symbols & packages
	var entities []EntityRecord
	if pgStore != nil && pgStore.Pool() != nil {
		rows, err := pgStore.Pool().Query(ctx, `
			SELECT e.id::text, e.name, e.kind, COALESCE(e.package, ''), COALESCE(e.file_path, ''),
			       e.is_exported, COALESCE(r.name, $2), `+store.TestCodeSQL("e")+`
			FROM entities e
			LEFT JOIN repositories r ON r.id = e.repository_id
			WHERE e.workspace_id = $1 AND e.kind != 'external'
			ORDER BY e.is_exported DESC, e.name ASC
			LIMIT 2500
		`, workspaceID, workspaceName)
		if err == nil {
			for rows.Next() {
				var e EntityRecord
				if rows.Scan(&e.ID, &e.Name, &e.Kind, &e.Package, &e.File, &e.Exported, &e.Repo, &e.Test) == nil {
					entities = append(entities, e)
				}
			}
			rows.Close()
		}
	}

	hasIndexedCode, _ := workspaceHasIndexedCode(ctx, pgStore, tenantID, workspaceID)
	graphSourceMode := "live_indexed_ast"
	if !hasIndexedCode {
		graphSourceMode = "empty_workspace"
	}

	// Helper to match AST symbols/packages by name, package substring, or keyword
	matchCodeSymbols := func(patterns ...string) []LinkedCodeRef {
		var matched []LinkedCodeRef
		seen := make(map[string]bool)
		for _, rawPat := range patterns {
			pat := strings.ToLower(strings.TrimSpace(rawPat))
			if pat == "" || pat == "*" || pat == "any" {
				continue
			}
			for _, e := range entities {
				if len(matched) >= 5 {
					break
				}
				nameLower := strings.ToLower(e.Name)
				pkgLower := strings.ToLower(e.Package)
				fileLower := strings.ToLower(e.File)
				isExact := (nameLower == pat || strings.HasSuffix(nameLower, "."+pat))
				isHeuristic := (strings.Contains(nameLower, pat) || strings.Contains(pkgLower, pat) || strings.Contains(fileLower, pat))
				if isExact || isHeuristic {
					key := e.Package + "." + e.Name
					if !seen[key] {
						seen[key] = true
						method := "package_or_keyword_match"
						if isExact {
							method = "ast_exact"
						}
						if graphSourceMode != "live_indexed_ast" {
							method = "fallback_unindexed_preview"
						}
						matched = append(matched, LinkedCodeRef{
							ID:          e.ID,
							Name:        e.Name,
							Kind:        e.Kind,
							Package:     e.Package,
							File:        e.File,
							Relation:    "GOVERNED_BY",
							MatchMethod: method,
						})
					}
				}
			}
		}
		// Only a workspace with no indexed code gets placeholder links; in an
		// indexed workspace a rule that names no code links to nothing, rather
		// than to the first two symbols in alphabetical order (on openmeter,
		// "do not call context.Background" was drawn as governing Access and
		// AccessConfig).
		if len(matched) == 0 && len(entities) > 0 && graphSourceMode != "live_indexed_ast" {
			for i := 0; i < len(entities) && len(matched) < 2; i++ {
				e := entities[i]
				matched = append(matched, LinkedCodeRef{
					ID:          e.ID,
					Name:        e.Name,
					Kind:        e.Kind,
					Package:     e.Package,
					File:        e.File,
					Relation:    "GOVERNED_BY",
					MatchMethod: "fallback_unindexed_preview",
				})
			}
		}
		return matched
	}

	// 2. Strict Tenant & Workspace Isolation: never auto-seed host docs/adr/*.md into workspaces.

	docsMap := make(map[string]*DocSummaryDTO)
	var docsOrder []string
	var components []DocComponentDTO

	ensureDoc := func(id, title, docType, path, summary string, enforced bool, tags []string) *DocSummaryDTO {
		if d, ok := docsMap[id]; ok {
			return d
		}
		d := &DocSummaryDTO{
			ID:              id,
			Title:           title,
			DocType:         docType,
			Path:            path,
			Status:          "VERIFIED",
			EnforcedByTalon: enforced,
			Summary:         summary,
			Tags:            tags,
			UpdatedAt:       time.Now().UTC().Format(time.RFC3339),
		}
		docsMap[id] = d
		docsOrder = append(docsOrder, id)
		return d
	}

	// 3. Load Declarative YAML Policies ONLY if this workspace has indexed the local garuda repository
	isCanonicalIndexedWorkspace := hasIndexedCode && tenantID.String() == "00000000-0000-0000-0000-000000000001" && workspaceName == "default"
	policyDir := filepath.Join(repoRoot, "policies")
	if isCanonicalIndexedWorkspace {
		if parsedPolicies, _, _, err := policy.LoadActivePolicies(ctx, pgStore.Pool(), tenantID, workspaceID, policyDir); err == nil {
			for _, pp := range parsedPolicies {
				p := pp.Policy
				docID := "doc:policy:" + p.ID
				relPath := "policies/" + filepath.Base(pp.SourcePath)
				doc := ensureDoc(
					docID,
					"Policy: "+p.Title,
					"POLICY",
					relPath,
					strings.TrimSpace(p.Description),
					true,
					[]string{"YAML Policy", string(p.Then.Decision), p.Scope.Domain},
				)
				doc.Status = "ENFORCED"

				for idx, w := range p.When {
					subj := p.Scope.Package
					if subj == "" {
						subj = p.Scope.Pattern
					}
					if subj == "" {
						subj = p.Scope.Domain
					}
					obj := w.Type
					searchPats := []string{p.Scope.Package, p.Scope.Domain}
					if fromLayer, ok := w.Params["from_layer"].(string); ok && fromLayer != "" {
						subj = fromLayer
						searchPats = append(searchPats, fromLayer)
					}
					if toLayer, ok := w.Params["to_layer"].(string); ok && toLayer != "" {
						obj = toLayer
						searchPats = append(searchPats, toLayer)
					}
					if fromPat, ok := w.Params["from_name_pattern"].(string); ok && fromPat != "" {
						subj = strings.ReplaceAll(fromPat, ".*", "")
						searchPats = append(searchPats, "refund", "payment")
					}
					if toPat, ok := w.Params["to_name_pattern"].(string); ok && toPat != "" {
						obj = strings.Trim(toPat, "^$")
					}
					if strings.Contains(p.ID, "runtime-evidence") {
						searchPats = append(searchPats, "Handle", "runtime")
					}
					if strings.Contains(p.ID, "api-to-store") {
						searchPats = append(searchPats, "internal/api", "internal/store")
					}

					linked := matchCodeSymbols(searchPats...)
					for i := range linked {
						linked[i].Relation = "ENFORCED_ON"
					}

					compID := fmt.Sprintf("comp:pol:%s:%d", p.ID, idx+1)
					components = append(components, DocComponentDTO{
						ID:         compID,
						DocID:      docID,
						DocTitle:   doc.Title,
						DocType:    "POLICY",
						DocPath:    relPath,
						Section:    "when." + w.Type,
						Line:       15 + idx*4,
						Modality:   string(p.Then.Decision),
						Subject:    subj,
						Predicate:  strings.ToUpper(w.Type),
						Object:     obj,
						Statement:  fmt.Sprintf("[%s] %s — %s", p.Then.Decision, p.Title, strings.TrimSpace(p.Then.Reason)),
						Status:     "ENFORCED",
						Reason:     strings.TrimSpace(p.Then.Reason),
						PolicyID:   p.ID,
						LinkedCode: linked,
					})
				}
			}
		}

		// 4. Load .garudarules Guardrail File
		garudaRulesPath := filepath.Join(repoRoot, ".garudarules")
		if st, err := os.Stat(garudaRulesPath); err == nil && !st.IsDir() {
			docID := "doc:guardrail:garudarules"
			doc := ensureDoc(
				docID,
				"Guardrail: .garudarules (Hard Security & Hygiene Rules)",
				"GUARDRAIL",
				".garudarules",
				"Repository-root static security and secret-hygiene guardrails enforced before commit.",
				true,
				[]string{"Hard Enforcement", "Security", "POL-001"},
			)
			doc.Status = "ENFORCED"
			linked := matchCodeSymbols("auth", "jwt", "token", "hygiene")
			for i := range linked {
				linked[i].Relation = "ENFORCED_ON"
			}
			components = append(components, DocComponentDTO{
				ID:         "comp:rule:POL-001",
				DocID:      docID,
				DocTitle:   doc.Title,
				DocType:    "GUARDRAIL",
				DocPath:    ".garudarules",
				Section:    "rules.POL-001",
				Line:       3,
				Modality:   "DENY",
				Subject:    "security.credentials",
				Predicate:  "FORBIDS_PATTERN",
				Object:     "regex:(key|token|secret)",
				Statement:  "[DENY] No hardcoded secrets, API keys, or private tokens permitted in source tree.",
				Status:     "ENFORCED",
				Reason:     "Enforced by Garuda hygiene scanner and Talon pre-commit gate.",
				PolicyID:   "POL-001",
				LinkedCode: linked,
			})
		}
	}

	// 5. Load ADR Claims from PostgreSQL `document_claims`
	if pgStore != nil && pgStore.Pool() != nil {
		rows, err := pgStore.Pool().Query(ctx, `
			SELECT id::text, COALESCE(document_path, 'docs/adr'), COALESCE(document_title, 'ADR'),
			       COALESCE(NULLIF(document_type, ''), 'ADR'),
			       COALESCE(section_title, 'Decision'), COALESCE(line_start, 1),
			       subject, modality, predicate, object,
			       COALESCE(raw_statement, ''), COALESCE(status, 'UNVERIFIED'),
			       COALESCE(contradiction_reason, '')
			FROM document_claims
			WHERE tenant_id = $1 AND workspace_id = $2
			ORDER BY document_path ASC, line_start ASC
			LIMIT 1000
		`, tenantID, workspaceID)
		if err == nil {
			for rows.Next() {
				var id, docPath, docTitle, docType, section, subj, mod, pred, obj, rawStmt, status, reason string
				var lineStart int
				if rows.Scan(&id, &docPath, &docTitle, &docType, &section, &lineStart, &subj, &mod, &pred, &obj, &rawStmt, &status, &reason) == nil {
					docType = strings.ToUpper(strings.TrimSpace(docType))
					if docType == "" {
						docType = "ADR"
					}
					// Agent files are keyed by full path: a repository can have
					// several AGENTS.md files (root and per package).
					baseName := filepath.Base(docPath)
					docID := "doc:" + strings.ToLower(docType) + ":" + strings.TrimSuffix(baseName, filepath.Ext(baseName))
					if docType != "ADR" {
						docID = "doc:" + strings.ToLower(docType) + ":" + strings.TrimSuffix(filepath.ToSlash(docPath), filepath.Ext(docPath))
					}
					relPath := docPath
					if idx := strings.Index(relPath, "docs/"); idx >= 0 {
						relPath = relPath[idx:]
					}
					summary := docType + " governing " + subj + " and " + obj + "."
					if !isCanonicalIndexedWorkspace {
						summary = "Rules taken from " + relPath + "."
					}
					// Talon enforces only Garuda's own workspace contract; a
					// repository's own documents are checked, not enforced.
					doc := ensureDoc(
						docID,
						docTitle,
						docType,
						relPath,
						summary,
						isCanonicalIndexedWorkspace,
						[]string{docType, mod, pred},
					)

					// Link a rule only to the code it names. Extra keywords here used
					// to attach any rule to unrelated "payment" or "store" symbols.
					var linked []LinkedCodeRef
					if isCanonicalIndexedWorkspace {
						linked = matchCodeSymbols(subj, obj)
					} else {
						// A repository's rule links to the code it names exactly,
						// and a contradicted rule to the functions that break it.
						linked = exactRuleSymbols(ctx, pgStore, workspaceID, entities, subj, obj, status, reason)
					}
					// A rule that has not been evaluated is unverified, not supported.
					effectiveStatus := status
					if effectiveStatus == "" {
						effectiveStatus = "UNVERIFIED"
					}
					if reason == "" && effectiveStatus == "UNVERIFIED" {
						reason = "Not checkable against the code graph yet."
					}
					if !isCanonicalIndexedWorkspace {
						// The document's status is its worst rule: one contradicted
						// rule makes the document contradicted.
						rank := map[string]int{"SUPPORTED": 1, "UNVERIFIED": 2, "CONTRADICTED": 3}
						if doc.Status == "VERIFIED" || rank[effectiveStatus] > rank[doc.Status] {
							doc.Status = effectiveStatus
						}
					}
					if rawStmt == "" {
						rawStmt = fmt.Sprintf("[%s] %s %s %s", mod, subj, pred, obj)
					}
					// Garuda's own sample policies apply only to its own workspace.
					var policyLink string
					switch {
					case !isCanonicalIndexedWorkspace:
					case strings.Contains(strings.ToLower(subj), "refund") || strings.Contains(strings.ToLower(subj), "payment"):
						policyLink = "payment-no-direct-db"
					case strings.Contains(strings.ToLower(docTitle), "merkle"):
						policyLink = "architecture-no-api-to-store-bypass"
					}

					components = append(components, DocComponentDTO{
						ID:         "comp:claim:" + id,
						DocID:      docID,
						DocTitle:   doc.Title,
						DocType:    docType,
						DocPath:    relPath,
						Section:    section,
						Line:       lineStart,
						Modality:   mod,
						Subject:    subj,
						Predicate:  pred,
						Object:     obj,
						Statement:  rawStmt,
						Status:     effectiveStatus,
						Reason:     reason,
						PolicyID:   policyLink,
						LinkedCode: linked,
					})
				}
			}
			rows.Close()
		}
	}

	// 5b. Documents read from the repository that yielded no checkable rule
	// still appear, so the page shows everything Garuda read. The cap is far
	// above the auto-ingest limit (200): at 60 the page listed 61 of medusa's
	// 188 documents and 65 of lightdash's 122.
	if pgStore != nil && pgStore.Pool() != nil && !isCanonicalIndexedWorkspace {
		rows, err := pgStore.Pool().Query(ctx, `
			SELECT d.title, d.doc_type, d.path
			  FROM workspace_documents d
			 WHERE d.tenant_id = $1 AND d.workspace_id = $2 AND d.doc_type IN ('AGENT_RULES', 'ADR')
			   AND NOT EXISTS (SELECT 1 FROM document_claims c
			                    WHERE c.tenant_id = d.tenant_id AND c.workspace_id = d.workspace_id AND c.document_path = d.path)
			 ORDER BY d.path
			 LIMIT 1000
		`, tenantID, workspaceID)
		if err == nil {
			for rows.Next() {
				var title, docType, path string
				if rows.Scan(&title, &docType, &path) != nil {
					continue
				}
				id := "doc:" + strings.ToLower(docType) + ":" + strings.TrimSuffix(filepath.ToSlash(path), filepath.Ext(path))
				if docType == "ADR" {
					base := filepath.Base(path)
					id = "doc:adr:" + strings.TrimSuffix(base, filepath.Ext(base))
				}
				doc := ensureDoc(id, title, docType, path, "Read from the repository; no rule in it names code that can be checked.", false, []string{docType})
				doc.Status = "NO_CHECKABLE_RULES"
			}
			rows.Close()
		}
	}

	// 6. Ensure all core ADRs & Design Specs in docs/adr/ and docs/specs/ and docs/invariants.md are represented
	curatedDocs := []struct {
		id       string
		title    string
		docType  string
		path     string
		summary  string
		enforced bool
		tags     []string
		comps    []DocComponentDTO
	}{
		{
			id:       "doc:adr:0001-payment-idempotency",
			title:    "ADR-0001: Payment Refund Processing & Idempotency",
			docType:  "ADR",
			path:     "docs/adr/0001-payment-idempotency.md",
			summary:  "Enforces idempotent payment refund execution and forbids direct bank/DB calls bypassing the store gateway.",
			enforced: true,
			tags:     []string{"ADR-0001", "Payments", "Idempotency", "Hexagonal Boundary"},
			comps: []DocComponentDTO{
				{
					ID:        "comp:adr0001:1",
					Section:   "Decision §1",
					Line:      7,
					Modality:  "MUST",
					Subject:   "RefundHandler",
					Predicate: "CALLS",
					Object:    "IdempotencyStore",
					Statement: "All invocations of `RefundHandler` MUST call `IdempotencyStore` before executing gateway mutations.",
					Status:    "ENFORCED",
					Reason:    "Backed by migrations/058_idempotency_keys.sql and internal/refund rate & idempotency guardrails.",
					PolicyID:  "payment-no-direct-db",
				},
				{
					ID:        "comp:adr0001:2",
					Section:   "Decision §3",
					Line:      9,
					Modality:  "MUST_NOT",
					Subject:   "RefundHandler",
					Predicate: "CALLS",
					Object:    "DirectBankAPI / database/sql",
					Statement: "`RefundHandler` MUST NOT call `DirectBankAPI` or import `database/sql` directly.",
					Status:    "ENFORCED",
					Reason:    "Actively enforced by policy `payment-no-direct-db` and Talon pre-commit guard.",
					PolicyID:  "payment-no-direct-db",
				},
			},
		},
		{
			id:       "doc:adr:0002-merkle-integrity-layer",
			title:    "ADR-0002: Merkle Integrity Layer — Canonical RFC 6962 Design",
			docType:  "ADR",
			path:     "docs/adr/0002-merkle-integrity-layer.md",
			summary:  "Defines deterministic RFC 6962 SHA-256 canonical serialization, tenant-scoped genesis roots, and inclusion proofs.",
			enforced: true,
			tags:     []string{"ADR-0002", "RFC 6962", "Cryptography", "Merkle Tree"},
			comps: []DocComponentDTO{
				{
					ID:        "comp:adr0002:d1",
					Section:   "Decision D1 — Canonical Serialization",
					Line:      33,
					Modality:  "MUST",
					Subject:   "internal/merkle",
					Predicate: "IMPLEMENTS",
					Object:    "CanonicalEncoderV1 (GenesisV1)",
					Statement: "Every hash input in `internal/merkle/` MUST use versioned length-prefixed canonical byte serialization.",
					Status:    "SUPPORTED",
					Reason:    "Verified in internal/merkle/canonical.go, genesis.go, and tree.go.",
				},
				{
					ID:        "comp:adr0002:d3",
					Section:   "Decision D3 — Binary Merkle Inclusion Proof",
					Line:      51,
					Modality:  "MUST",
					Subject:   "store.AppendLeafAndSealTx",
					Predicate: "ANCHORS",
					Object:    "merkle_epoch_leaves",
					Statement: "Every policy evaluation and canonical decision MUST be anchored in `merkle_epoch_leaves` with an O(log n) inclusion proof.",
					Status:    "SUPPORTED",
					Reason:    "Verified in internal/store/merkle_v1.go and HandleDashboardPolicyVerify.",
				},
			},
		},
		{
			id:       "doc:adr:0003-workspace-state-snapshots",
			title:    "ADR-0003: Workspace State Snapshots & Dual-Tier Anchoring",
			docType:  "ADR",
			path:     "docs/adr/0003-workspace-state-snapshots.md",
			summary:  "Separates the per-decision RFC 6962 log from periodic workspace state snapshots across static AST and runtime tiers.",
			enforced: true,
			tags:     []string{"ADR-0003", "Snapshots", "Dual-Root Merkle"},
			comps: []DocComponentDTO{
				{
					ID:        "comp:adr0003:1",
					Section:   "Context §1-2 — Dual Merkle Constructs",
					Line:      14,
					Modality:  "MUST",
					Subject:   "CreateUnifiedMerkleSnapshot",
					Predicate: "SEPARATES",
					Object:    "merkle_roots vs merkle_snapshots",
					Statement: "Workspace state snapshots (`merkle_snapshots`) MUST remain distinct from the v1 decision log (`merkle_roots`).",
					Status:    "SUPPORTED",
					Reason:    "Implemented in internal/store/merkle_store.go and cmd/garuda/dev_cmd.go.",
				},
			},
		},
		{
			id:       "doc:spec:invariants",
			title:    "Spec: Garuda System Invariants (I-1 to I-14)",
			docType:  "INVARIANT",
			path:     "docs/invariants.md",
			summary:  "Non-negotiable architectural invariants governing tenant isolation, epistemic 3-state separation, and deterministic resolution.",
			enforced: true,
			tags:     []string{"Invariants", "Tenant Isolation", "3-State Epistemics"},
			comps: []DocComponentDTO{
				{
					ID:        "comp:inv:i11",
					Section:   "Invariant I-11 — Tenant & Workspace Scope",
					Line:      18,
					Modality:  "INVARIANT",
					Subject:   "workspaceScopeFromRequest",
					Predicate: "ENFORCES",
					Object:    "tenant_id & workspace_id isolation",
					Statement: "Every store and graph query MUST apply `tenant_id` and `workspace_id` filters before graph traversal.",
					Status:    "SUPPORTED",
					Reason:    "Verified across internal/api/workspace_scope.go and internal/knowledge/evaluator.go.",
					PolicyID:  "architecture-no-api-to-store-bypass",
				},
				{
					ID:        "comp:inv:epistemic",
					Section:   "Invariant I-4 — 3-State Epistemic Honesty",
					Line:      42,
					Modality:  "INVARIANT",
					Subject:   "VerificationEngine",
					Predicate: "DISTINGUISHES",
					Object:    "SUPPORTED | UNVERIFIED | CONTRADICTED",
					Statement: "Garuda MUST never collapse unexecuted runtime branches into SUPPORTED; static AST and runtime telemetry are tracked separately.",
					Status:    "SUPPORTED",
					Reason:    "Enforced in internal/runtime/verifier.go and dashboard 3-Plane Verification Triad.",
				},
			},
		},
		{
			id:       "doc:spec:control-plane",
			title:    "Spec: Control Plane & MCP Session Governance",
			docType:  "SPEC",
			path:     "docs/specs/control-plane.md",
			summary:  "Specification for read-only control plane isolation (`garuda_control_ro`), MCP session watermarks, and Talon active enforcement.",
			enforced: true,
			tags:     []string{"Spec", "Control Plane", "MCP", "Talon"},
			comps: []DocComponentDTO{
				{
					ID:        "comp:spec:cp1",
					Section:   "Control Plane Isolation",
					Line:      12,
					Modality:  "MUST",
					Subject:   "HandleControlPlane",
					Predicate: "USES_READONLY_POOL",
					Object:    "garuda_control_ro",
					Statement: "Control Plane endpoints (`/_/control`) MUST execute exclusively over the read-only `controlPool` connection.",
					Status:    "SUPPORTED",
					Reason:    "Verified in internal/api/control_plane.go and migrations/089_control_plane_readonly_role.sql.",
				},
				{
					ID:        "comp:spec:mcp1",
					Section:   "Active Talon MCP Watermarks",
					Line:      28,
					Modality:  "MUST",
					Subject:   "garuda-mcp / talon",
					Predicate: "ENFORCES",
					Object:    "PreEditBrief & RunGuard",
					Statement: "AI coding agents MUST query `talon_pre_edit` before modifying high-blast-radius symbols and pass `talon_verify_edit` after edits.",
					Status:    "ENFORCED",
					Reason:    "Enforced by internal/talon/talon.go and cmd/garuda-mcp/tools_talon.go.",
				},
			},
		},
	}

	existingCompIDs := make(map[string]bool)
	for _, c := range components {
		existingCompIDs[c.ID] = true
	}

	if isCanonicalIndexedWorkspace {
		for _, cd := range curatedDocs {
			doc := ensureDoc(cd.id, cd.title, cd.docType, cd.path, cd.summary, cd.enforced, cd.tags)
			for _, comp := range cd.comps {
				if existingCompIDs[comp.ID] {
					continue
				}
				comp.DocID = doc.ID
				comp.DocTitle = doc.Title
				comp.DocType = doc.DocType
				comp.DocPath = doc.Path
				comp.LinkedCode = matchCodeSymbols(comp.Subject, comp.Object, "merkle", "store", "api", "talon")
				components = append(components, comp)
			}
		}
	}

	// 7. Compute per-document component counts & linked symbol counts, and build the 4-Tier Visual Graph
	var nodes []GraphNodeDTO
	var edges []GraphEdgeDTO
	nodeSeen := make(map[string]bool)
	edgeSeen := make(map[string]bool)

	addNode := func(n GraphNodeDTO) {
		if !nodeSeen[n.ID] {
			nodeSeen[n.ID] = true
			nodes = append(nodes, n)
		}
	}
	addEdge := func(e GraphEdgeDTO) {
		if !edgeSeen[e.ID] && e.Source != "" && e.Target != "" && e.Source != e.Target {
			edgeSeen[e.ID] = true
			edges = append(edges, e)
		}
	}

	docCompCounts := make(map[string]int)
	docSymbolSets := make(map[string]map[string]bool)
	connectedCodeSet := make(map[string]bool)

	for _, comp := range components {
		docCompCounts[comp.DocID]++
		if docSymbolSets[comp.DocID] == nil {
			docSymbolSets[comp.DocID] = make(map[string]bool)
		}
		for _, lc := range comp.LinkedCode {
			docSymbolSets[comp.DocID][lc.Name] = true
			connectedCodeSet[lc.Name] = true
		}
	}

	var documents []DocSummaryDTO
	var stats DocsGraphStats
	for _, docID := range docsOrder {
		d := docsMap[docID]
		d.ComponentsCount = docCompCounts[docID]
		d.LinkedSymbolsCount = len(docSymbolSets[docID])
		documents = append(documents, *d)

		switch d.DocType {
		case "ADR":
			stats.ADRsCount++
		case "SPEC", "INVARIANT":
			stats.SpecsCount++
		case "POLICY", "GUARDRAIL":
			stats.PoliciesCount++
		}

		// Add Document Node (Tier 1)
		addNode(GraphNodeDTO{
			ID:       d.ID,
			Label:    d.Title,
			Kind:     "document",
			Package:  d.DocType,
			Repo:     workspaceName,
			File:     d.Path,
			Exported: true,
			Status:   d.Status,
			Count:    d.ComponentsCount + d.LinkedSymbolsCount,
		})
	}

	// Add Component/Rule Nodes (Tier 2), Policy Guardrail Links (Tier 3), and Code Symbol Nodes (Tier 4)
	for _, comp := range components {
		stats.TotalComponents++
		switch comp.Status {
		case "SUPPORTED":
			stats.VerifiedComponents++
		case "ENFORCED":
			stats.VerifiedComponents++
			stats.EnforcedByTalon++
		case "CONTRADICTED":
			stats.ContradictedCount++
			stats.DriftOrUnverified++
		default:
			stats.DriftOrUnverified++
		}

		compNodeKind := "doc_component"
		if comp.DocType == "POLICY" || comp.DocType == "GUARDRAIL" {
			compNodeKind = "policy_guardrail"
		}
		compLabel := fmt.Sprintf("[%s] %s → %s", comp.Modality, shortenString(comp.Subject, 18), shortenString(comp.Object, 18))

		addNode(GraphNodeDTO{
			ID:       comp.ID,
			Label:    compLabel,
			Kind:     compNodeKind,
			Package:  comp.DocTitle,
			Repo:     comp.Modality,
			File:     fmt.Sprintf("%s:%d (%s)", comp.DocPath, comp.Line, comp.Section),
			Exported: true,
			Status:   comp.Status,
			Count:    len(comp.LinkedCode) + 1,
		})

		// Edge: Document -> Component/Rule
		addEdge(GraphEdgeDTO{
			ID:         comp.DocID + "->" + comp.ID,
			Source:     comp.DocID,
			Target:     comp.ID,
			Type:       "DEFINES_RULE",
			Label:      strings.ToLower(comp.Modality),
			Confidence: 1.0,
			Status:     comp.Status,
			Count:      1,
		})

		// If this ADR/Spec component is enforced by a Policy doc, connect them!
		if comp.PolicyID != "" {
			polDocID := "doc:policy:" + comp.PolicyID
			if comp.PolicyID == "POL-001" {
				polDocID = "doc:guardrail:garudarules"
			}
			if nodeSeen[polDocID] && comp.DocID != polDocID {
				addEdge(GraphEdgeDTO{
					ID:         comp.ID + "->" + polDocID,
					Source:     comp.ID,
					Target:     polDocID,
					Type:       "ENFORCED_BY_POLICY",
					Label:      "enforced by",
					Confidence: 1.0,
					Status:     "ENFORCED",
					Count:      1,
				})
			}
		}

		// Connect Component/Rule -> Code Symbols/Packages
		for _, lc := range comp.LinkedCode {
			codeNodeID := "code:" + lc.Package + "." + lc.Name
			if lc.ID != "" {
				codeNodeID = lc.ID
			}
			addNode(GraphNodeDTO{
				ID:       codeNodeID,
				Label:    lc.Name,
				Kind:     lc.Kind,
				Package:  lc.Package,
				Repo:     workspaceName,
				File:     lc.File,
				Exported: true,
				Status:   comp.Status,
				Count:    3,
			})
			edgeType := "GOVERNS_CODE"
			edgeLabel := "governs"
			if comp.Status == "CONTRADICTED" {
				edgeType = "CONTRADICTS_RULE"
				edgeLabel = "violates"
			} else if comp.DocType == "POLICY" || comp.DocType == "GUARDRAIL" {
				edgeType = "ENFORCES_GUARDRAIL"
				edgeLabel = "guards"
			}
			addEdge(GraphEdgeDTO{
				ID:         comp.ID + "->" + codeNodeID,
				Source:     comp.ID,
				Target:     codeNodeID,
				Type:       edgeType,
				Label:      edgeLabel,
				Confidence: 1.0,
				Status:     comp.Status,
				Count:      1,
			})
		}
	}

	stats.TotalDocuments = len(documents)
	stats.ConnectedCodeNodes = len(connectedCodeSet)
	stats.TotalGraphEdges = len(edges)

	return DocsGraphResponse{
		Workspace:       workspaceName,
		GraphSourceMode: graphSourceMode,
		Stats:           stats,
		Documents:       documents,
		Components:      components,
		Graph: GraphResponseDTO{
			Level:      "docs",
			Focus:      "",
			Nodes:      nodes,
			Edges:      edges,
			Truncated:  false,
			TotalNodes: len(nodes),
		},
		UpdatedAt:        time.Now().UTC().Format(time.RFC3339),
		DocumentCoverage: loadDocCoverage(ctx, pgStore, workspaceID),
	}
}

// HandleDashboardDocsGraph serves GET /api/v1/dashboard/docs-graph.
func (s *Server) HandleDashboardDocsGraph(w http.ResponseWriter, r *http.Request) {
	applySecurityHeaders(w)
	ctx := r.Context()

	pgStore, ok := s.store.(*store.PostgresStore)
	if !ok || pgStore == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "store unavailable", nil)
		return
	}

	scope, err := workspaceScopeFromRequest(ctx, r, pgStore)
	if err != nil {
		writeWorkspaceNotFound(w, r, strings.TrimSpace(r.URL.Query().Get("workspace")))
		return
	}

	resp := s.buildWorkspaceDocsGraph(ctx, pgStore, scope.TenantID, scope.WorkspaceID, scope.WorkspaceName)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

// HandleDashboardDocsIngest serves POST /api/v1/dashboard/docs-ingest.
// Strictly isolates ingested documents and ADRs to the authenticated user's (tenant_id, workspace_id)
// without writing to the shared server repository filesystem.
func (s *Server) HandleDashboardDocsIngest(w http.ResponseWriter, r *http.Request) {
	applySecurityHeaders(w)
	ctx := r.Context()

	var req DocsIngestRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON payload", nil)
		return
	}

	pgStore, ok := s.store.(*store.PostgresStore)
	if !ok || pgStore == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "store unavailable", nil)
		return
	}

	scope, err := workspaceScopeFromRequest(ctx, r, pgStore)
	if err != nil {
		writeWorkspaceNotFound(w, r, strings.TrimSpace(req.Workspace))
		return
	}
	tenantID := scope.TenantID
	workspaceID := scope.WorkspaceID
	workspaceName := scope.WorkspaceName

	extractedCount := 0
	docType := strings.ToUpper(strings.TrimSpace(req.DocType))
	if docType == "" {
		docType = "ADR"
	}

	if strings.TrimSpace(req.Content) != "" {
		title := strings.TrimSpace(req.Title)
		if title == "" {
			title = docType + ": Architectural Rule"
		}
		slug := strings.ToLower(strings.ReplaceAll(title, " ", "-"))
		slug = strings.Map(func(r rune) rune {
			if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
				return r
			}
			return -1
		}, slug)
		if slug == "" {
			slug = "custom-doc"
		}
		targetRelPath := strings.TrimSpace(req.Path)
		if targetRelPath == "" {
			targetRelPath = filepath.Join("docs", strings.ToLower(docType), slug+".md")
		}

		// Write to a durable, tenant+workspace-isolated directory (0700/0600, NEVER to global repoRoot/docs/adr)
		isolatedDir := durableTenantStorageDir(tenantID, workspaceID, "docs")
		absPath := filepath.Join(isolatedDir, filepath.Base(slug)+".md")
		// Keep the original file name for agent instruction files: the parser
		// reads AGENTS.md, CLAUDE.md, .cursorrules, *.mdc etc. as rules
		// throughout, and recognises them by name.
		// base is a single file name ("AGENTS.md"); refuse anything else.
		if base := filepath.Base(targetRelPath); markdown.IsAgentInstructionFile(base) &&
			filepath.IsLocal(base) && !strings.Contains(base, "..") && !strings.ContainsAny(base, `/\`) {
			agentDir := filepath.Join(isolatedDir, filepath.Base(slug))
			_ = os.MkdirAll(agentDir, 0700)
			absPath = filepath.Join(agentDir, base)
		}

		content := req.Content
		if !strings.HasPrefix(strings.TrimSpace(content), "#") {
			content = "# " + title + "\n\n## Decision\n" + content + "\n"
		}
		_ = os.WriteFile(absPath, []byte(content), 0600)

		claims, _ := markdown.ParseADR(absPath, tenantID, workspaceName)
		for i := range claims {
			claims[i].TenantID = tenantID
			claims[i].Workspace = workspaceName
			claims[i].DocumentTitle = title
			claims[i].DocumentType = docType
			claims[i].DocumentPath = targetRelPath
		}
		// A document with no checkable rules is stored without claims. It used
		// to get an invented SUPPORTED claim ("<workspace> MUST CALLS <title>"),
		// which counted as a verified rule.
		extractedCount = len(claims)
		if pgStore.Pool() != nil {
			claimStore := store.NewClaimStore(pgStore.Pool())
			_ = claimStore.SaveClaims(ctx, claims)
			eval := knowledge.NewEvaluator(pgStore.Pool())
			_, _, _ = eval.EvaluateWorkspace(ctx, tenantID, workspaceID)

			// If this is an ADR, also record it in the tenant+workspace-isolated decisions table
			if docType == "ADR" {
				ownerLabel := strings.TrimSpace(scope.UserFullName)
				if ownerLabel == "" {
					ownerLabel = scope.UserEmail
				} else if scope.UserEmail != "" {
					ownerLabel = ownerLabel + " <" + scope.UserEmail + ">"
				}
				decID := uuid.NewSHA1(uuid.NameSpaceOID, []byte(tenantID.String()+":"+workspaceID.String()+":adr:"+title))
				_, _ = pgStore.Pool().Exec(ctx, `
					INSERT INTO decisions (id, tenant_id, workspace_id, created_by_user_id, title, status, scope_domain, scope_system, owner, created_at, updated_at)
					VALUES ($1, $2, $3, $4, $5, 'ACCEPTED', 'architecture', $6, $7, NOW(), NOW())
					ON CONFLICT (id) DO UPDATE SET title = EXCLUDED.title, updated_at = NOW()
				`, decID, tenantID, workspaceID, scope.UserID, title, workspaceName, ownerLabel)
			}
		}
	} else {
		// Re-scan only if this workspace has an indexed repository in PostgreSQL
		hasCode, _ := workspaceHasIndexedCode(ctx, pgStore, tenantID, workspaceID)
		if hasCode && tenantID.String() == "00000000-0000-0000-0000-000000000001" && workspaceName == "default" {
			repoRoot := resolveRepoRoot()
			scanPath := filepath.Join(repoRoot, "docs", "adr")
			if entries, err := os.ReadDir(scanPath); err == nil {
				for _, entry := range entries {
					if !entry.IsDir() && strings.HasSuffix(strings.ToLower(entry.Name()), ".md") {
						fullPath := filepath.Join(scanPath, entry.Name())
						if claims, pErr := markdown.ParseADR(fullPath, tenantID, workspaceName); pErr == nil && len(claims) > 0 {
							extractedCount += len(claims)
							claimStore := store.NewClaimStore(pgStore.Pool())
							_ = claimStore.SaveClaims(ctx, claims)
						}
					}
				}
			}
		}
	}

	resp := s.buildWorkspaceDocsGraph(ctx, pgStore, tenantID, workspaceID, workspaceName)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":          "ingested",
		"extracted_count": extractedCount,
		"docs_graph":      resp,
	})
}

// =============================================================================
// GARUDA TALON & RISK HUB ENGINE (/api/v1/dashboard/talon-hub & talon-check)
// =============================================================================

// HookStatusDTO reports the status of each active AI agent / Git enforcement hook.
type HookStatusDTO struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Agent       string `json:"agent"`
	Path        string `json:"path"`
	Installed   bool   `json:"installed"`
	Status      string `json:"status"` // installed | missing | unknown (repository folder not on this machine)
	Mode        string `json:"mode"`   // ALWAYS_APPLY | POST_TOOL_USE | PRE_COMMIT | MCP_GATE
	Description string `json:"description"`
}

// RiskHubDTO represents a high-blast-radius symbol or package in the Risk Hub.
type RiskHubDTO struct {
	ID                 string   `json:"id"`
	Name               string   `json:"name"`
	Kind               string   `json:"kind"`
	Package            string   `json:"package"`
	File               string   `json:"file"`
	InboundCallers     int      `json:"inbound_callers"`
	OutboundCallees    int      `json:"outbound_callees"`
	TransitiveRadius   int      `json:"transitive_radius"`
	RiskScore          int      `json:"risk_score"` // 0 - 100
	RiskTier           string   `json:"risk_tier"`  // CRITICAL | HIGH | MEDIUM | LOW
	EpistemicStatus    string   `json:"epistemic_status"`
	GoverningRules     []string `json:"governing_rules"`
	BlastRadiusSummary string   `json:"blast_radius_summary"`
}

// TalonHubResponse is the complete payload for the Talon & Risk Hub surface.
type TalonHubResponse struct {
	Workspace         string                   `json:"workspace"`
	EnforcementMode   string                   `json:"enforcement_mode"`
	ActiveHooksCount  int                      `json:"active_hooks_count"`
	TotalHooksCount   int                      `json:"total_hooks_count"`
	Hooks             []HookStatusDTO          `json:"hooks"`
	RiskHubs          []RiskHubDTO             `json:"risk_hubs"`
	CriticalHubsCount int                      `json:"critical_hubs_count"`
	HighHubsCount     int                      `json:"high_hubs_count"`
	Contract          *talon.WorkspaceContract `json:"contract"`
	LatestVerdict     *talon.GuardVerdict      `json:"latest_verdict"`
	UpdatedAt         string                   `json:"updated_at"`
}

// TalonCheckRequest triggers a live Talon guard check, pre-edit briefing, build matrix, or hook installation from the UI.
type TalonCheckRequest struct {
	Workspace  string   `json:"workspace"`
	Action     string   `json:"action"` // "run_guard" | "pre_edit_brief" | "install_hooks" | "simulate_violation" | "matrix_check" | "simulate_drift"
	Target     string   `json:"target,omitempty"`
	DiffRev    string   `json:"diff_rev,omitempty"`
	Platform   string   `json:"platform,omitempty"`
	BuildTags  []string `json:"build_tags,omitempty"`
	CGOEnabled *bool    `json:"cgo_enabled,omitempty"`
}

func (s *Server) buildTalonHubResponse(ctx context.Context, pgStore *store.PostgresStore, tenantID, workspaceID uuid.UUID, workspaceName string) TalonHubResponse {
	repoRoot := resolveRepoRoot()
	policyDir := filepath.Join(repoRoot, "policies")

	var contract *talon.WorkspaceContract
	if pgStore != nil && pgStore.Pool() != nil {
		contract, _ = talon.CompileContract(ctx, pgStore.Pool(), tenantID, workspaceID, workspaceName, policyDir)
	}
	if contract == nil {
		contract = &talon.WorkspaceContract{
			WorkspaceName: workspaceName,
			WorkspaceID:   workspaceID.String(),
			CompiledAt:    time.Now().UTC().Format(time.RFC3339),
		}
		contract.Markdown = talon.RenderContractMarkdown(contract)
	}

	hookDefs := []struct {
		id, name, agent, relPath, mode, desc string
	}{
		{
			id:      "hook-cursor-mdc",
			name:    "Cursor Active Rule (.mdc)",
			agent:   "Cursor IDE",
			relPath: ".cursor/rules/garuda-talon.mdc",
			mode:    "ALWAYS_APPLY",
			desc:    "Injects compiled ADR & YAML policy guardrails into every Cursor composer/agent turn.",
		},
		{
			id:      "hook-cursor-mcp",
			name:    "Cursor MCP Enforcement Server",
			agent:   "Cursor MCP",
			relPath: ".cursor/mcp.json",
			mode:    "MCP_GATE",
			desc:    "Configures garuda-mcp with GARUDA_TALON_ENFORCE=true and 58 deterministic tools.",
		},
		{
			id:      "hook-claude-settings",
			name:    "Claude Code PostToolUse Hook",
			agent:   "Claude Code",
			relPath: ".claude/settings.json",
			mode:    "POST_TOOL_USE",
			desc:    "Automatically triggers `garuda talon guard --hook` after every Edit/Write/MultiEdit tool call.",
		},
		{
			id:      "hook-claude-md",
			name:    "CLAUDE.md Active Contract",
			agent:   "Claude Code",
			relPath: "CLAUDE.md",
			mode:    "ALWAYS_APPLY",
			desc:    "Embeds mandatory pre-edit briefing and post-edit verification rules into Claude's root memory.",
		},
		{
			id:      "hook-agents-md",
			name:    "AGENTS.md & .windsurfrules",
			agent:   "Codex / Windsurf / Aider",
			relPath: "AGENTS.md",
			mode:    "ALWAYS_APPLY",
			desc:    "Synchronizes workspace hubs, policies, and ADR constraints across OpenAI Codex, Windsurf, and Aider.",
		},
		{
			id:      "hook-git-precommit",
			name:    "Git Pre-Commit & Provenance Gate",
			agent:   "Git CLI / CI",
			relPath: ".git/hooks/pre-commit",
			mode:    "PRE_COMMIT",
			desc:    "Blocks commits with net-new architectural violations and stamps RFC 6962 Merkle block trailers.",
		},
	}

	hasIndexedCode, _ := workspaceHasIndexedCode(ctx, pgStore, tenantID, workspaceID)
	workspaceRoot := ""
	if hasIndexedCode {
		workspaceRoot = workspaceRepoRoot(ctx, pgStore, workspaceID)
	}
	var hooks []HookStatusDTO
	activeHooks := 0
	for _, hd := range hookDefs {
		status := "unknown"
		installed := false
		if workspaceRoot != "" {
			status = "missing"
			if st, err := os.Stat(filepath.Join(workspaceRoot, hd.relPath)); err == nil && !st.IsDir() {
				installed = true
				status = "installed"
				activeHooks++
			}
		}
		hooks = append(hooks, HookStatusDTO{
			ID:          hd.id,
			Name:        hd.name,
			Agent:       hd.agent,
			Path:        hd.relPath,
			Installed:   installed,
			Status:      status,
			Mode:        hd.mode,
			Description: hd.desc,
		})
	}

	var riskHubs []RiskHubDTO
	criticalCount := 0
	highCount := 0

	if pgStore != nil && pgStore.Pool() != nil && hasIndexedCode {
		rows, err := pgStore.Pool().Query(ctx, `
			WITH `+store.ProductionCallersCTE()+`,
			outbound AS MATERIALIZED (
				SELECT c2.from_entity_id, COUNT(*)::int AS n
				  FROM claims c2
				 WHERE c2.workspace_id = $1
				 GROUP BY c2.from_entity_id
			)
			SELECT e.id::text, e.name, e.kind, COALESCE(e.package, ''), COALESCE(e.file_path, ''),
			       COALESCE(k.callers, 0) AS inbound,
			       COALESCE(o.n, 0) AS outbound
			FROM entities e
			JOIN prod_entities pe ON pe.id = e.id
			LEFT JOIN prod_callers k ON k.to_entity_id = e.id
			LEFT JOIN outbound o ON o.from_entity_id = e.id
			WHERE e.workspace_id = $1
			  AND e.kind NOT IN ('external', 'package', 'file', 'module')
			ORDER BY inbound DESC, outbound DESC, e.name ASC
			LIMIT 15
		`, workspaceID)
		if err == nil {
			for rows.Next() {
				var rh RiskHubDTO
				if rows.Scan(&rh.ID, &rh.Name, &rh.Kind, &rh.Package, &rh.File, &rh.InboundCallers, &rh.OutboundCallees) == nil {
					rh.EpistemicStatus = "STATIC"
					rh.GoverningRules = []string{}
					riskHubs = append(riskHubs, rh)
				}
			}
			rows.Close()
		}
		measureTransitiveCallers(ctx, pgStore, workspaceID, riskHubs)
		criticalCount, highCount = scoreRiskHubs(riskHubs)
	}

	sort.Slice(riskHubs, func(i, j int) bool {
		return riskHubs[i].RiskScore > riskHubs[j].RiskScore
	})

	latestVerdict := latestSavedVerdict(ctx, pgStore, workspaceID, workspaceName)
	if len(latestVerdict.MatrixResults) == 0 && workspaceRoot != "" {
		// Only what an explicit build-matrix check computed for this commit;
		// a page load never re-analyses the repository.
		latestVerdict.MatrixResults, _ = cachedMatrixVerification(workspaceRoot)
	}
	if latestVerdict.BuildContext == nil && workspaceRoot != "" {
		// Always the workspace's own folder: the compiled contract's build
		// context describes the folder the server runs in.
		bc := analyzer.ResolveBuildContext(workspaceRoot, "go", workspaceName, nil)
		if bc != nil {
			// The graph fingerprint and file counts come from the build-matrix
			// row for the same platform, which analysed this folder just now.
			for _, m := range latestVerdict.MatrixResults {
				if m.TargetPlatform == bc.TargetPlatform && m.CGOEnabled == bc.CGOEnabled {
					bc.ActiveFilesCount = m.ActiveFilesCount
					bc.SkippedByBuildTagsCount = m.SkippedByBuildTagsCount
					bc.SkippedFilesSample = m.SkippedFilesSample
					if m.GraphFingerprint != "" {
						bc.GraphFingerprint = m.GraphFingerprint
						bc.ReceiptHash = bc.ComputeReceiptHash()
					}
					break
				}
			}
		}
		if bc != nil && bc.GraphFingerprint != "" {
			latestVerdict.BuildContext = bc
			latestVerdict.EnvironmentDrift = analyzer.DetectEnvironmentDrift(bc, bc, workspaceName)
			latestVerdict.ReproduceCommand = bc.ReproduceCommand
		}
	}

	return TalonHubResponse{
		Workspace:         workspaceName,
		EnforcementMode:   "ACTIVE (FAIL-CLOSED)",
		ActiveHooksCount:  activeHooks,
		TotalHooksCount:   len(hooks),
		Hooks:             hooks,
		RiskHubs:          riskHubs,
		CriticalHubsCount: criticalCount,
		HighHubsCount:     highCount,
		Contract:          contract,
		LatestVerdict:     latestVerdict,
		UpdatedAt:         time.Now().UTC().Format(time.RFC3339),
	}
}

// latestSavedVerdict turns the most recent `garuda check --diff --save` for
// the workspace into a Talon verdict. With no saved check it returns a verdict
// whose outcome is "NOT CHECKED" and whose counts are all zero: the dashboard
// never shows a pass for a change nobody checked.
func latestSavedVerdict(ctx context.Context, pgStore *store.PostgresStore, workspaceID uuid.UUID, workspaceName string) *talon.GuardVerdict {
	v := &talon.GuardVerdict{
		Workspace:              workspaceName,
		Outcome:                "NOT CHECKED",
		TouchedFiles:           []string{},
		TouchedSymbols:         []string{},
		TouchedPackages:        []string{},
		BySeverity:             map[string]int{},
		Violations:             []string{},
		SelfRepairInstructions: []string{},
	}
	if pgStore == nil || pgStore.Pool() == nil || workspaceID == uuid.Nil {
		return v
	}
	var raw []byte
	if err := pgStore.Pool().QueryRow(ctx, `
		SELECT decision FROM check_decisions
		 WHERE workspace_id = $1
		 ORDER BY created_at DESC
		 LIMIT 1
	`, workspaceID).Scan(&raw); err != nil {
		return v
	}
	var d struct {
		TouchedFiles           []string                         `json:"touched_files"`
		TouchedSymbols         []string                         `json:"touched_symbols"`
		TouchedPackages        []string                         `json:"touched_packages"`
		AffectedEntities       int                              `json:"affected_entities"`
		BySeverity             map[string]int                   `json:"by_severity"`
		ADRContradictions      int                              `json:"adr_contradictions"`
		NetNewViolations       int                              `json:"net_new_violations"`
		BaselineViolations     int                              `json:"baseline_violations"`
		Violations             []string                         `json:"violations"`
		SelfRepairInstructions []string                         `json:"self_repair_instructions"`
		GovernanceOutcome      string                           `json:"governance_outcome"`
		MerkleBlockHeight      *int64                           `json:"merkle_block_height"`
		BuildContext           *analyzer.BuildContext           `json:"build_context"`
		EnvironmentDrift       *analyzer.EnvironmentDriftReport `json:"environment_drift"`
		MatrixResults          []talon.MatrixTargetVerdict      `json:"matrix_results"`
		ReproduceCommand       string                           `json:"reproduce_command"`
		EvidenceCoverage       *talon.EvidenceCoverage          `json:"evidence_coverage"`
		DurationMs             int64                            `json:"duration_ms"`
	}
	if json.Unmarshal(raw, &d) != nil || d.GovernanceOutcome == "" {
		return v
	}
	v.Outcome = d.GovernanceOutcome
	v.AgentShouldProceed = d.GovernanceOutcome == "ALLOW" || d.GovernanceOutcome == "WARN"
	v.TouchedFiles = nonNilStrings(d.TouchedFiles)
	v.TouchedSymbols = nonNilStrings(d.TouchedSymbols)
	v.TouchedPackages = nonNilStrings(d.TouchedPackages)
	v.BlastRadiusAffected = d.AffectedEntities
	if d.BySeverity != nil {
		v.BySeverity = d.BySeverity
	}
	v.ADRContradictionsCount = d.ADRContradictions
	v.NetNewViolationsCount = d.NetNewViolations
	v.BaselineViolationsCount = d.BaselineViolations
	v.Violations = nonNilStrings(d.Violations)
	v.SelfRepairInstructions = nonNilStrings(d.SelfRepairInstructions)
	v.MerkleBlockHeight = d.MerkleBlockHeight
	v.BuildContext = d.BuildContext
	v.EnvironmentDrift = d.EnvironmentDrift
	v.MatrixResults = d.MatrixResults
	v.ReproduceCommand = d.ReproduceCommand
	v.EvidenceCoverage = d.EvidenceCoverage
	v.DurationMs = d.DurationMs
	return v
}

func nonNilStrings(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

// HandleDashboardTalonHub serves GET /api/v1/dashboard/talon-hub.
func (s *Server) HandleDashboardTalonHub(w http.ResponseWriter, r *http.Request) {
	applySecurityHeaders(w)
	ctx := r.Context()

	pgStore, ok := s.store.(*store.PostgresStore)
	if !ok || pgStore == nil || pgStore.Pool() == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "talon hub requires active postgres store", nil)
		return
	}

	scope, err := workspaceScopeFromRequest(ctx, r, pgStore)
	if err != nil {
		resp := s.buildTalonHubResponse(ctx, pgStore, uuid.Nil, uuid.Nil, strings.TrimSpace(r.URL.Query().Get("workspace")))
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
		return
	}

	resp := s.buildTalonHubResponse(ctx, pgStore, scope.TenantID, scope.WorkspaceID, scope.WorkspaceName)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

// HandleDashboardTalonCheck serves POST /api/v1/dashboard/talon-check.
func (s *Server) HandleDashboardTalonCheck(w http.ResponseWriter, r *http.Request) {
	applySecurityHeaders(w)
	ctx := r.Context()

	var req TalonCheckRequest
	if r.Body == nil {
		writeJSONError(w, http.StatusBadRequest, "request body is required", nil)
		return
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON payload", map[string]any{"detail": err.Error()})
		return
	}

	action := strings.TrimSpace(req.Action)
	if action == "" {
		action = "run_guard"
	}
	switch action {
	case "run_guard", "pre_edit_brief", "install_hooks", "simulate_violation", "matrix_check", "simulate_drift":
	default:
		writeJSONError(w, http.StatusBadRequest, "unsupported talon check action: "+req.Action, nil)
		return
	}

	pgStore, ok := s.store.(*store.PostgresStore)
	if !ok || pgStore == nil || pgStore.Pool() == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "talon check requires active postgres store", nil)
		return
	}

	var tenantID, workspaceID uuid.UUID
	workspaceName := strings.TrimSpace(req.Workspace)
	if workspaceName == "" {
		workspaceName = strings.TrimSpace(r.URL.Query().Get("workspace"))
	}
	if scope, err := workspaceScopeFromRequest(ctx, r, pgStore); err == nil {
		tenantID = scope.TenantID
		workspaceID = scope.WorkspaceID
		workspaceName = scope.WorkspaceName
	}
	if workspaceName == "" {
		workspaceName = "default"
	}

	repoRoot := resolveRepoRoot()
	policyDir := filepath.Join(repoRoot, "policies")
	// Hooks, the build matrix and diff checks act on the workspace's own
	// repository folder, never on the folder the server runs in.
	workspaceRoot := workspaceRepoRoot(ctx, pgStore, workspaceID)
	needsRoot := action == "install_hooks" || action == "matrix_check" || action == "run_guard"
	if needsRoot && workspaceRoot == "" {
		writeJSONError(w, http.StatusConflict, "the repository folder for workspace "+workspaceName+" is not on this machine, so Garuda cannot check it from the dashboard. Run the command in your repository instead.", map[string]any{
			"command": "garuda check . --diff HEAD --workspace " + workspaceName + " --save",
		})
		return
	}

	switch action {
	case "install_hooks":
		var contract *talon.WorkspaceContract
		if pgStore != nil && pgStore.Pool() != nil {
			contract, _ = talon.CompileContract(ctx, pgStore.Pool(), tenantID, workspaceID, workspaceName, policyDir)
		}
		summary, err := talon.InstallHooks(workspaceRoot, "", "", "", workspaceName, contract)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "failed to install hooks: "+err.Error(), nil)
			return
		}
		hub := s.buildTalonHubResponse(ctx, pgStore, tenantID, workspaceID, workspaceName)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status":          "installed",
			"install_summary": summary,
			"talon_hub":       hub,
		})
		return

	case "pre_edit_brief":
		target := strings.TrimSpace(req.Target)
		if target == "" {
			target = "Server"
		}
		if pgStore != nil && pgStore.Pool() != nil {
			if brief, err := talon.BuildPreEditBriefing(ctx, pgStore, tenantID, workspaceID, workspaceName, target, policyDir); err == nil {
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(map[string]any{
					"status":   "ok",
					"briefing": brief,
				})
				return
			}
		}
		writeJSONError(w, http.StatusServiceUnavailable, "could not build a pre-edit brief for "+target+": the symbol was not found in this workspace's index", nil)
		return

	case "matrix_check":
		matrixRows, _ := talon.RunMatrixVerification(ctx, workspaceRoot, workspaceName, nil)
		storeMatrixVerification(workspaceRoot, matrixRows)
		hub := s.buildTalonHubResponse(ctx, pgStore, tenantID, workspaceID, workspaceName)
		if hub.LatestVerdict != nil && len(matrixRows) > 0 {
			hub.LatestVerdict.MatrixResults = matrixRows
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status":         "ok",
			"matrix_results": matrixRows,
			"verdict":        hub.LatestVerdict,
		})
		return

	case "simulate_drift":
		localCtx := analyzer.ResolveBuildContext(repoRoot, "go", workspaceName, nil)
		localCtx.TargetOS = "darwin"
		localCtx.TargetArch = "arm64"
		localCtx.TargetPlatform = "darwin/arm64"
		localCtx.CGOEnabled = true
		localCtx.BuildTags = []string{}
		localCtx.GraphFingerprint = "7a12f90c3e81b4d0921f8a6e3c5b7d901a2e4f6c8b0d1e3a5f7c9b2d4e6a8f01"
		localCtx.ReceiptHash = localCtx.ComputeReceiptHash()

		ciCGO := false
		ciCtx := analyzer.ResolveBuildContext(repoRoot, "go", workspaceName, &analyzer.BuildTargetSpec{
			TargetOS:   "linux",
			TargetArch: "amd64",
			CGOEnabled: &ciCGO,
			BuildTags:  []string{"legacy_bypass", "purego"},
		})
		ciCtx.GraphFingerprint = "9f4e2b8d1c6a0f3e7b5d9a1c4e8f2b6d0a3c7e9f1b5d8a2c6e0f4b8d2a6c9e12"
		ciCtx.ActiveFilesCount = 149
		ciCtx.SkippedByBuildTagsCount = 2
		ciCtx.SkippedFilesSample = []string{"internal/refund/charge_safe.go", "cmd/garuda/win_console_windows.go"}
		ciCtx.ReproduceCommand = ciCtx.FormatReproduceCommand(workspaceName)
		ciCtx.ReceiptHash = ciCtx.ComputeReceiptHash()

		drift := analyzer.DetectEnvironmentDrift(ciCtx, localCtx, workspaceName)
		verdict := &talon.GuardVerdict{
			Workspace:               "example (not your code)",
			Outcome:                 "BLOCK",
			AgentShouldProceed:      false,
			TouchedFiles:            []string{"internal/refund/charge_bypass.go"},
			TouchedSymbols:          []string{"refund.ProcessCharge (charge_bypass.go:8)"},
			TouchedPackages:         []string{"github.com/myshra777-ai/garuda/internal/refund"},
			BlastRadiusAffected:     16,
			BySeverity:              map[string]int{"CRITICAL": 2, "HIGH": 5, "MEDIUM": 6, "LOW": 3},
			NetNewViolationsCount:   1,
			BaselineViolationsCount: 0,
			ADRContradictionsCount:  1,
			Violations: []string{
				"[CI-vs-Editor Conditional Edge:BLOCK] File `internal/refund/charge_bypass.go` (active only under `-tags=legacy_bypass` on `linux/amd64`) calls `DirectSQLDriver.ExecRawBypass`, violating ADR-0001 and `payment-no-direct-db`.",
			},
			SelfRepairInstructions: []string{
				"Reproduce the exact CI graph locally using: `" + ciCtx.ReproduceCommand + "`",
				"Remove `DirectSQLDriver.ExecRawBypass()` from conditional build file `internal/refund/charge_bypass.go` and route through `StoreGateway`.",
			},
			BuildContext:     ciCtx,
			EnvironmentDrift: drift,
			ReproduceCommand: ciCtx.ReproduceCommand,
		}
		verdict.SelfRepairPrompt = talon.BuildSelfRepairPrompt(verdict)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status":    "drift_blocked",
			"simulated": true,
			"verdict":   verdict,
		})
		return

	case "simulate_violation":
		target := strings.TrimSpace(req.Target)
		if target == "" {
			target = "internal/api/handler.go:HandleRefund"
		}
		verdict := &talon.GuardVerdict{
			Workspace:               "example (not your code)",
			Outcome:                 "BLOCK",
			AgentShouldProceed:      false,
			TouchedFiles:            []string{"internal/api/handler.go", "internal/refund/rate_limiter.go"},
			TouchedSymbols:          []string{target, "refund.ProcessDirectBankCall (rate_limiter.go:42)"},
			TouchedPackages:         []string{"github.com/myshra777-ai/garuda/internal/api", "github.com/myshra777-ai/garuda/internal/refund"},
			BlastRadiusAffected:     19,
			BySeverity:              map[string]int{"CRITICAL": 3, "HIGH": 6, "MEDIUM": 7, "LOW": 3},
			NetNewViolationsCount:   2,
			BaselineViolationsCount: 0,
			ADRContradictionsCount:  1,
			Violations: []string{
				"[architecture-no-api-to-store-bypass:BLOCK] Layer violation: internal/api imports database/sql directly, bypassing internal/store.",
				"[ADR:ADR-0001 Payment Refund Processing] RefundHandler MUST_NOT CALLS DirectBankAPI (Forbidden direct bank call detected in AST).",
			},
			SelfRepairInstructions: []string{
				"Remove direct `database/sql` import from `internal/api/handler.go` and route persistence through `internal/store.DecisionStore`.",
				"Ensure `RefundHandler` calls `IdempotencyStore.CheckAndRecord` and remove the forbidden call to `DirectBankAPI` per ADR-0001.",
			},
		}
		verdict.SelfRepairPrompt = talon.BuildSelfRepairPrompt(verdict)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status":    "blocked",
			"simulated": true,
			"verdict":   verdict,
		})
		return

	default: // "run_guard"
		diffRev := strings.TrimSpace(req.DiffRev)
		if diffRev == "" {
			diffRev = "HEAD"
		}
		if pgStore != nil && pgStore.Pool() != nil {
			verdict, err := talon.RunGuard(ctx, pgStore, tenantID, workspaceID, talon.GuardOptions{
				RepoDir:       workspaceRoot,
				WorkspaceName: workspaceName,
				PolicyDir:     policyDir,
				DiffRev:       diffRev,
				NetNewOnly:    true,
				SaveLedger:    false,
			})
			if err == nil && verdict != nil {
				if strings.TrimSpace(req.Target) != "" && len(verdict.TouchedSymbols) == 0 {
					verdict.TouchedSymbols = []string{req.Target}
				}
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(map[string]any{
					"status":  "ok",
					"verdict": verdict,
				})
				return
			}
		}
		writeJSONError(w, http.StatusInternalServerError, "the diff check did not finish; run it in your repository to see the error", map[string]any{
			"command": "garuda check . --diff " + diffRev + " --workspace " + workspaceName + " --save",
		})
	}
}

func shortenString(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen-1] + "…"
}

var ruleExampleRegex = regexp.MustCompile(`([A-Za-z_$][A-Za-z0-9_$.]*) \(([^():;]+):(\d+)\)`)

// exactRuleSymbols returns the code a repository rule is about: indexed
// symbols whose name is exactly the rule's subject or object, and, for a
// contradicted rule, the example functions its verdict names
// ("for example RegisterRoutes (api/v3/server/server.go:431)").
func exactRuleSymbols(ctx context.Context, pgStore *store.PostgresStore, workspaceID uuid.UUID, entities []EntityRecord, subj, obj, status, reason string) []LinkedCodeRef {
	var out []LinkedCodeRef
	seen := map[string]bool{}
	add := func(e EntityRecord, rel string) {
		if seen[e.ID] || len(out) >= 5 {
			return
		}
		seen[e.ID] = true
		out = append(out, LinkedCodeRef{ID: e.ID, Name: e.Name, Kind: e.Kind, Package: e.Package, File: e.File, Relation: rel, MatchMethod: "ast_exact"})
	}
	if status == "CONTRADICTED" && pgStore != nil && pgStore.Pool() != nil {
		for _, m := range ruleExampleRegex.FindAllStringSubmatch(reason, 3) {
			var e EntityRecord
			err := pgStore.Pool().QueryRow(ctx, `
				SELECT id::text, name, kind, COALESCE(package, ''), COALESCE(file_path, ''), is_exported
				FROM entities
				WHERE workspace_id = $1 AND name = $2 AND kind != 'external' AND file_path LIKE '%' || $3
				ORDER BY line_start
				LIMIT 1`, workspaceID, m[1], m[2]).Scan(&e.ID, &e.Name, &e.Kind, &e.Package, &e.File, &e.Exported)
			if err == nil {
				add(e, "VIOLATES")
			}
		}
	}
	for _, name := range []string{subj, obj} {
		name = strings.TrimSpace(name)
		if name == "" || name == "*" {
			continue
		}
		// Rules govern production code. The rule checks skip test code, so
		// the graph does too: on lightdash an unchecked rule about `space`
		// was drawn as governing five test helpers named space.
		matched := false
		for _, e := range entities {
			if e.Test {
				continue
			}
			if e.Name == name || e.Package+"."+e.Name == name {
				add(e, "GOVERNED_BY")
				matched = true
			}
		}
		// The preloaded list holds only part of a large workspace; look the
		// name up directly so a rule links to its symbol however big the
		// repository is.
		if !matched && pgStore != nil && pgStore.Pool() != nil {
			rows, err := pgStore.Pool().Query(ctx, `
				SELECT e.id::text, e.name, e.kind, COALESCE(e.package, ''), COALESCE(e.file_path, ''), e.is_exported
				FROM entities e
				WHERE e.workspace_id = $1 AND e.kind != 'external'
				  AND (e.name = $2 OR COALESCE(e.package, '') || '.' || e.name = $2)`+store.NonTestCodeSQL("e")+`
				ORDER BY e.is_exported DESC, e.file_path, e.line_start
				LIMIT 5`, workspaceID, name)
			if err == nil {
				for rows.Next() {
					var e EntityRecord
					if rows.Scan(&e.ID, &e.Name, &e.Kind, &e.Package, &e.File, &e.Exported) == nil {
						add(e, "GOVERNED_BY")
					}
				}
				rows.Close()
			}
		}
	}
	return out
}
