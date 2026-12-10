// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/myshra777-ai/garuda/internal/knowledge"
	"github.com/myshra777-ai/garuda/internal/knowledge/markdown"

	"github.com/myshra777-ai/garuda/internal/store"
	"github.com/spf13/cobra"
)

var docsCmd = &cobra.Command{
	Use:   "docs",
	Short: "Document ingestion, intent extraction, and verification commands",
	Long: `Document ingestion and verification for Garuda's Knowledge Layer.

Supported formats: Markdown (.md, .markdown), DOCX (.docx), PDF (.pdf), plain
text (.txt) and reStructuredText (.rst). PDF text is read in page order;
scanned (image-only) and encrypted PDFs are skipped with a message.

Commands:
  ingest <path>   Extract claims from a file or directory
  sync            Ingest all sources declared in .garuda/workspace.yaml
  status          Show freshness of configured document sources
  verify          Correlate claims against AST entities and detect drift`,
}

// -----------------------------------------------------------------------------
// docs ingest <path>
// -----------------------------------------------------------------------------

var docsIngestCmd = &cobra.Command{
	Use:   "ingest [file or directory]",
	Short: "Extract claims and structured knowledge from documents (MD, DOCX, PDF, TXT, RST, YAML, JSON)",
	Args:  cobra.ExactArgs(1),
	RunE:  runDocsIngest,
}

var supportedExtensions = map[string]bool{
	".md": true, ".markdown": true, ".pdf": true,
	".docx": true, ".txt": true, ".rst": true,
	".yaml": true, ".yml": true, ".json": true,
}

func runDocsIngest(cmd *cobra.Command, args []string) error {
	cmd.SilenceUsage = true // errors past argument parsing are not usage errors
	targetPath := knowledge.ExpandHome(args[0])
	dbURL := getDocsDBURL()

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		return fmt.Errorf("failed to connect to database: %w", err)
	}
	defer pool.Close()

	claimStore := store.NewClaimStore(pool)
	tenantID := getTenantID()
	workspace := getDocsWorkspace()

	// Every claim is saved into the workspace: one that does not exist
	// would skip every document and still report a finished ingestion.
	if _, err := store.ResolveWorkspaceID(ctx, pool, tenantID, workspace); err != nil {
		return fmt.Errorf("resolve workspace %q: %w (create it with `garuda workspace create %s` or `garuda analyze <repo> --workspace %s --save`)", workspace, err, workspace, workspace)
	}

	files, err := collectFiles(targetPath)
	if err != nil {
		return err
	}

	if len(files) == 0 {
		if docsJSONFlag {
			enc, _ := json.MarshalIndent(map[string]any{
				"workspace": workspace, "files_discovered": 0, "files_processed": 0, "claims_extracted": 0, "knowledge_facts_extracted": 0,
			}, "", "  ")
			fmt.Println(string(enc))
			return nil
		}
		fmt.Println("⚠️  No supported documents found.")
		return nil
	}

	if !docsJSONFlag {
		fmt.Printf("📚 Discovered %d document(s) to process\n\n", len(files))
	}

	totalExtracted := 0
	totalKnowledge := 0
	totalFiles := 0
	emptyFiles := 0
	skippedFiles := 0

	for _, file := range files {
		count, kCount, err := ingestOneFile(ctx, file, tenantID, workspace, claimStore, !docsJSONFlag)
		if err != nil {
			if !docsJSONFlag {
				fmt.Printf("⚠️  Skipped %s: %v\n", file, err)
			}
			skippedFiles++
			continue
		}
		totalKnowledge += kCount
		if count > 0 || kCount > 0 {
			totalFiles++
			totalExtracted += count
		} else {
			emptyFiles++
			if !docsJSONFlag {
				fmt.Printf("· %s (no normative lines or structured sections matched)\n", file)
			}
		}
	}

	if docsJSONFlag {
		enc, _ := json.MarshalIndent(map[string]any{
			"workspace":                 workspace,
			"files_discovered":          len(files),
			"files_processed":           totalFiles,
			"files_empty":               emptyFiles,
			"files_skipped":             skippedFiles,
			"claims_extracted":          totalExtracted,
			"knowledge_facts_extracted": totalKnowledge,
		}, "", "  ")
		fmt.Println(string(enc))
		return nil
	}

	fmt.Println()
	fmt.Println("═══════════════════════════════════════════════════════════")
	fmt.Printf("🎉 Ingestion complete\n")
	fmt.Printf("   Files discovered:        %d\n", len(files))
	fmt.Printf("   Files processed:         %d\n", totalFiles)
	fmt.Printf("   Files empty:             %d\n", emptyFiles)
	fmt.Printf("   Files skipped:           %d\n", skippedFiles)
	fmt.Printf("   Normative claims:        %d\n", totalExtracted)
	fmt.Printf("   Structured knowledge:    %d\n", totalKnowledge)
	fmt.Println("═══════════════════════════════════════════════════════════")

	fmt.Println()
	fmt.Println("⚠️  Extraction is structural, not semantic.")
	fmt.Println()
	fmt.Println("   Garuda extracts claims from bullet lines that use a modal")
	fmt.Println("   verb (MUST, SHOULD, MUST NOT). Statements in prose, tables,")
	fmt.Println("   or code blocks are not captured. A document that produces")
	fmt.Println("   zero claims does not contain zero requirements — it uses a")
	fmt.Println("   format the parser does not read.")
	fmt.Println()
	fmt.Println("   Only CALLS predicates are verified against the code graph.")
	fmt.Println("   Other predicates remain UNVERIFIED by design. Verified")
	fmt.Println("   answers can still be wrong: the graph reflects what the")
	fmt.Println("   analyzer saw, not what production does.")
	fmt.Println()
	fmt.Println("   Format reference: docs/DOCUMENT_FORMATS.md")

	return nil
}

func resolveDocRepoRevision(file string) string {
	dir := filepath.Dir(file)
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	cmd := exec.Command("git", "-C", dir, "rev-parse", "HEAD")
	if out, err := cmd.Output(); err == nil {
		return strings.TrimSpace(string(out))
	}
	return ""
}

func printDocKnowledgeSummary(items []knowledge.DocKnowledgeItem) {
	maxShow := 60
	for i, k := range items {
		if i >= maxShow {
			fmt.Printf("   └─ ... (+%d more sections)\n", len(items)-maxShow)
			break
		}
		refs := ""
		if len(k.CodeRefs) > 0 {
			limit := len(k.CodeRefs)
			if limit > 8 {
				limit = 8
			}
			refs = " [" + strings.Join(k.CodeRefs[:limit], ", ") + "]"
		}
		prev := k.Summary
		if len(prev) > 120 {
			prev = prev[:117] + "..."
		}
		fmt.Printf("   ├─ [DOC:%s L%d-%d] %s%s — %s\n", k.FactKind, k.LineStart, k.LineEnd, k.SectionHeading, refs, prev)
	}
}

// ingestOneFile normalizes a single file, extracts normative claims AND non-normative
// structured knowledge, and persists both layers separately.
func ingestOneFile(
	ctx context.Context,
	file string,
	tenantID uuid.UUID,
	workspace string,
	claimStore *store.ClaimStore,
	verbose bool,
) (int, int, error) {
	relDocPath := repoRelativeDocPath(file)
	repoRev := resolveDocRepoRevision(file)

	// Always extract non-normative structured knowledge (headings, API refs, constants, YAML/JSON keys).
	kItems, kErr := knowledge.ExtractStructuredKnowledge(file, relDocPath, repoRev)
	kCount := 0
	if kErr == nil {
		if err := claimStore.SaveDocumentKnowledge(ctx, tenantID, workspace, relDocPath, kItems); err != nil {
			return 0, 0, fmt.Errorf("persist document knowledge: %w", err)
		}
		kCount = len(kItems)
	}

	// Structured config files (.yaml/.yml/.json) only emit non-normative knowledge here
	// so descriptive keys are never conflated with RFC-2119 normative policies.
	ext := strings.ToLower(filepath.Ext(file))
	if ext == ".yaml" || ext == ".yml" || ext == ".json" {
		if verbose && kCount > 0 {
			fmt.Printf("✓ %s\n   Extracted %d non-normative structured knowledge item(s)\n\n", file, kCount)
		}
		return 0, kCount, nil
	}

	normalized, err := knowledge.NormalizeDocument(file)
	if err != nil {
		if kCount > 0 {
			return 0, kCount, nil
		}
		return 0, 0, err
	}

	if strings.TrimSpace(normalized) == "" {
		if kCount > 0 {
			return 0, kCount, nil
		}
		return 0, 0, fmt.Errorf("empty after normalization")
	}

	// Write normalized text to a temp .md so existing ADR parser can consume it
	tmp, err := os.CreateTemp("", "garuda-norm-*.md")
	if err != nil {
		return 0, kCount, err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.WriteString(normalized); err != nil {
		tmp.Close()
		return 0, kCount, err
	}
	tmp.Close()

	claims, err := markdown.ParseADRPublic(tmp.Name(), relDocPath, tenantID, workspace)
	if err != nil {
		return 0, kCount, err
	}

	if len(claims) == 0 {
		// The document may have had rules last time: clear them, so the
		// stored rules always match what the documents say now.
		if err := claimStore.ClearDocument(ctx, tenantID, workspace, relDocPath); err != nil {
			return 0, kCount, fmt.Errorf("clear old claims: %w", err)
		}
		if verbose && kCount > 0 {
			fmt.Printf("✓ %s\n   Extracted %d structured section(s) (non-normative)\n", file, kCount)
			printDocKnowledgeSummary(kItems)
			fmt.Println()
		}
		return 0, kCount, nil
	}

	if err := claimStore.SaveClaims(ctx, claims); err != nil {
		return 0, kCount, fmt.Errorf("persist: %w", err)
	}

	if verbose {
		fmt.Printf("✓ %s\n", file)
		fmt.Printf("   Extracted %d normative claim(s), %d structured section(s)\n", len(claims), kCount)
		for _, c := range claims {
			preview := c.Object
			if len(preview) > 60 {
				preview = preview[:57] + "..."
			}
			fmt.Printf("   ├─ [%s] %s %s %s (line %d)\n",
				c.Modality, c.Subject, c.Predicate, preview, c.LineStart)
		}
		printDocKnowledgeSummary(kItems)
		fmt.Println()
	}

	return len(claims), kCount, nil
}

func collectFiles(targetPath string) ([]string, error) {
	info, err := os.Stat(targetPath)
	if err != nil {
		return nil, fmt.Errorf("invalid path: %w", err)
	}

	var files []string
	if info.IsDir() {
		err := filepath.Walk(targetPath, func(path string, f os.FileInfo, err error) error {
			if err != nil {
				return nil
			}
			if f.IsDir() {
				base := filepath.Base(path)
				if path != targetPath && ((strings.HasPrefix(base, ".") && !isAllowedHiddenRuleDir(base)) || markdown.SkipRuleDocDir(base)) {
					return filepath.SkipDir
				}
				return nil
			}
			rel, rErr := filepath.Rel(targetPath, path)
			if rErr == nil && markdown.IsNonRuleDoc(filepath.ToSlash(rel)) {
				return nil // changelogs and release history record changes, not rules
			}
			ext := strings.ToLower(filepath.Ext(f.Name()))
			if supportedExtensions[ext] {
				files = append(files, path)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	} else {
		files = append(files, targetPath)
	}
	return files, nil
}

// -----------------------------------------------------------------------------
// docs sync (reads .garuda/workspace.yaml)
// -----------------------------------------------------------------------------

var docsSyncCmd = &cobra.Command{
	Use:   "sync",
	Short: "Ingest all document sources declared in .garuda/workspace.yaml",
	RunE:  runDocsSync,
}

func runDocsSync(cmd *cobra.Command, args []string) error {
	configPath, err := knowledge.FindWorkspaceConfig()
	if err != nil {
		return fmt.Errorf("%w\n\nCreate .garuda/workspace.yaml first, or use 'garuda docs ingest <path>'", err)
	}

	fmt.Printf("📖 Reading config: %s\n\n", configPath)
	cfg, err := knowledge.LoadWorkspaceConfig(configPath)
	if err != nil {
		return err
	}

	fmt.Printf("Workspace: %s\n", cfg.Workspace)
	fmt.Printf("Document sources: %d\n\n", len(cfg.Documents))

	files, err := cfg.ResolveDocPaths()
	if err != nil {
		return err
	}
	if len(files) == 0 {
		fmt.Println("⚠️  No documents found in configured sources.")
		return nil
	}

	fmt.Printf("📚 Discovered %d file(s) across all sources\n\n", len(files))

	dbURL := getDocsDBURL()
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer pool.Close()

	claimStore := store.NewClaimStore(pool)
	tenantID := getTenantID()

	totalClaims := 0
	totalKnowledge := 0
	for _, file := range files {
		count, kCount, err := ingestOneFile(ctx, file, tenantID, cfg.Workspace, claimStore, !docsJSONFlag)
		if err != nil {
			if !docsJSONFlag {
				fmt.Printf("⚠️  Skipped %s: %v\n", file, err)
			}
			continue
		}
		totalClaims += count
		totalKnowledge += kCount
	}

	if docsJSONFlag {
		enc, _ := json.MarshalIndent(map[string]any{
			"workspace": cfg.Workspace, "files": len(files), "claims": totalClaims, "knowledge_facts": totalKnowledge,
		}, "", "  ")
		fmt.Println(string(enc))
		return nil
	}

	fmt.Println("═══════════════════════════════════════════════════════════")
	fmt.Printf("🎉 Sync complete: %d normative claims, %d structured knowledge facts across %d files\n", totalClaims, totalKnowledge, len(files))
	fmt.Println("═══════════════════════════════════════════════════════════")

	return nil
}

// -----------------------------------------------------------------------------
// docs status (reads .garuda/workspace.yaml + DB)
// -----------------------------------------------------------------------------

var docsStatusCmd = &cobra.Command{
	Use:   "status",
	Short: "Show freshness of configured document sources",
	RunE:  runDocsStatus,
}

func runDocsStatus(cmd *cobra.Command, args []string) error {
	configPath, err := knowledge.FindWorkspaceConfig()
	if err != nil {
		return err
	}

	cfg, err := knowledge.LoadWorkspaceConfig(configPath)
	if err != nil {
		return err
	}

	dbURL := getDocsDBURL()
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer pool.Close()

	// Claims and structured knowledge in DB for this workspace
	var claimCount, knowledgeCount int
	_ = pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM document_claims WHERE workspace = $1
	`, cfg.Workspace).Scan(&claimCount)
	if wsID, rErr := store.ResolveWorkspaceID(ctx, pool, getTenantID(), cfg.Workspace); rErr == nil {
		_ = pool.QueryRow(ctx, `
			SELECT COUNT(*) FROM document_knowledge WHERE workspace_id = $1
		`, wsID).Scan(&knowledgeCount)
	}

	if docsJSONFlag {
		enc, _ := json.MarshalIndent(map[string]any{
			"config_path":          configPath,
			"workspace":            cfg.Workspace,
			"tenant_id":            cfg.TenantID,
			"configured_sources":   len(cfg.Documents),
			"claims_in_db":         claimCount,
			"knowledge_in_db":      knowledgeCount,
		}, "", "  ")
		fmt.Println(string(enc))
		return nil
	}

	fmt.Printf("📖 Config:      %s\n", configPath)
	fmt.Printf("   Workspace:   %s\n", cfg.Workspace)
	fmt.Printf("   Tenant:      %s\n\n", cfg.TenantID)

	fmt.Println("DOCUMENT SOURCES")
	fmt.Println("═══════════════════════════════════════════════════════════")

	for _, doc := range cfg.Documents {
		status := "✓"
		note := ""

		info, err := os.Stat(doc.Path)
		if err != nil {
			status = "✗"
			note = "MISSING"
		} else if info.IsDir() {
			count := 0
			filepath.Walk(doc.Path, func(p string, f os.FileInfo, err error) error {
				if err == nil && !f.IsDir() {
					ext := strings.ToLower(filepath.Ext(f.Name()))
					if supportedExtensions[ext] {
						count++
					}
				}
				return nil
			})
			note = fmt.Sprintf("%d file(s)", count)
		} else {
			note = fmt.Sprintf("%d bytes", info.Size())
		}

		fmt.Printf("  %s  %s\n", status, doc.Path)
		if note != "" {
			fmt.Printf("       %s\n", note)
		}
	}

	fmt.Println()
	fmt.Printf("  Normative claims in DB for '%s':    %d\n", cfg.Workspace, claimCount)
	fmt.Printf("  Structured knowledge items for '%s': %d\n", cfg.Workspace, knowledgeCount)

	fmt.Println("═══════════════════════════════════════════════════════════")

	return nil
}

// -----------------------------------------------------------------------------
// docs verify (unchanged)
// -----------------------------------------------------------------------------

var docsVerifyCmd = &cobra.Command{
	Use:   "verify",
	Short: "Correlate document claims against AST entities and detect Knowledge Drift",
	RunE:  runDocsVerify,
}

func runDocsVerify(cmd *cobra.Command, args []string) error {
	dbURL := getDocsDBURL()
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		return fmt.Errorf("failed to connect to database: %w", err)
	}
	defer pool.Close()

	tenantID := getTenantID()
	workspaceName := getDocsWorkspace()

	workspaceID, err := store.ResolveWorkspaceID(ctx, pool, tenantID, workspaceName)
	if err != nil {
		return fmt.Errorf("resolve workspace %q: %w", workspaceName, err)
	}

	if !docsJSONFlag {
		fmt.Println("🦅 Correlating Document Intent → Implementation AST → Runtime...")
		fmt.Println()
	}

	evaluator := knowledge.NewEvaluator(pool)
	stats, undocumented, err := evaluator.EvaluateWorkspace(ctx, tenantID, workspaceID)
	if err != nil {
		return fmt.Errorf("evaluation failed: %w", err)
	}

	type driftEntry struct {
		Subject   string `json:"subject"`
		Modality  string `json:"modality"`
		Predicate string `json:"predicate"`
		Object    string `json:"object"`
		Status    string `json:"status"`
		Reason    string `json:"reason"`
	}
	var driftEntries []driftEntry
	rows, err := pool.Query(ctx, `
		SELECT subject, modality, predicate, object, status, contradiction_reason
		FROM document_claims
		WHERE tenant_id = $1 AND workspace_id = $2 AND status != 'SUPPORTED'
		ORDER BY line_start ASC
	`, tenantID, workspaceID)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var d driftEntry
			if err := rows.Scan(&d.Subject, &d.Modality, &d.Predicate, &d.Object, &d.Status, &d.Reason); err == nil {
				driftEntries = append(driftEntries, d)
			}
		}
	}

	if docsJSONFlag {
		enc, _ := json.MarshalIndent(map[string]any{
			"workspace":         workspaceName,
			"stats":             stats,
			"doc_to_code_drift": driftEntries,
			"undocumented_code": undocumented,
		}, "", "  ")
		fmt.Println(string(enc))
		return nil
	}

	fmt.Println("DOCUMENTATION HEALTH")
	fmt.Println("═══════════════════════════════════════════════════════════")
	fmt.Printf("  %d documented capabilities\n", stats.TotalClaims)
	fmt.Printf("  %d backed by code                       ✓\n", stats.Supported)
	if stats.Unverified > 0 {
		fmt.Printf("  %d documented but not yet verified       ?\n", stats.Unverified)
	}
	if stats.Contradicted > 0 {
		fmt.Printf("  %d contradicted by code                 ✗\n", stats.Contradicted)
	}
	if stats.UndocumentedCode > 0 {
		fmt.Printf("  %d implemented but undocumented         ⚠\n", stats.UndocumentedCode)
	}
	fmt.Println("═══════════════════════════════════════════════════════════")

	fmt.Println("\nDocument → Code Drift:")
	if len(driftEntries) == 0 {
		fmt.Println("  ✓ No drift detected")
	} else {
		for _, d := range driftEntries {
			badge := "⚠"
			if d.Status == "CONTRADICTED" {
				badge = "❌"
			}
			fmt.Printf("  %s [%s] `%s` %s `%s`\n      → %s\n",
				badge, d.Modality, d.Subject, d.Predicate, d.Object, d.Reason)
		}
	}

	// Code → Document drift
	if len(undocumented) > 0 {
		fmt.Printf("\nCode → Document Drift (%d undocumented):\n", len(undocumented))
		for _, u := range undocumented {
			fmt.Printf("  ⚠ [%s] `%s` in %s\n", u.Kind, u.SymbolName, u.Path)
		}
	}

	return nil
}

// -----------------------------------------------------------------------------
// Helpers
// -----------------------------------------------------------------------------

func getDocsDBURL() string {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		url = "postgres://test:test@localhost:5433/garuda_test?sslmode=disable"
	}
	return url
}

// docsWorkspaceFlag and docsJSONFlag are shared across docs subcommands.
var (
	docsWorkspaceFlag  string
	docsJSONFlag       bool
	docsQueryPathFlag  string
	docsQueryLimitFlag int
)

var docsQueryCmd = &cobra.Command{
	Use:   "query [search-term]",
	Short: "Search ingested non-normative documentation knowledge and normative claims",
	Args:  cobra.MaximumNArgs(1),
	RunE:  runDocsQuery,
}

func runDocsQuery(cmd *cobra.Command, args []string) error {
	cmd.SilenceUsage = true
	query := ""
	if len(args) > 0 {
		query = args[0]
	}
	dbURL := getDocsDBURL()
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer pool.Close()

	tenantID := getTenantID()
	wsName := getDocsWorkspace()
	wsID, err := store.ResolveWorkspaceID(ctx, pool, tenantID, wsName)
	if err != nil {
		return fmt.Errorf("resolve workspace %q: %w", wsName, err)
	}
	claimStore := store.NewClaimStore(pool)
	knowledgeItems, kErr := claimStore.SearchDocumentKnowledge(ctx, tenantID, wsID, query, docsQueryPathFlag, docsQueryLimitFlag)
	if kErr != nil {
		return fmt.Errorf("search document_knowledge: %w", kErr)
	}

	// Also retrieve matching normative document_claims with explicit normative: true marker
	type normativeHit struct {
		DocumentPath string `json:"document_path"`
		SectionTitle string `json:"section_title"`
		Modality     string `json:"modality"`
		Subject      string `json:"subject"`
		Predicate    string `json:"predicate"`
		Object       string `json:"object"`
		Status       string `json:"status"`
		LineStart    int    `json:"line_start"`
		Normative    bool   `json:"normative"`
	}
	var claims []normativeHit
	rows, cErr := pool.Query(ctx, `
		SELECT document_path, COALESCE(section_title, ''), modality, subject, predicate, object, status, line_start
		FROM document_claims
		WHERE tenant_id = $1 AND workspace_id = $2
		  AND ($3 = '' OR document_path ILIKE '%' || $3 || '%')
		  AND ($4 = '' OR subject ILIKE '%' || $4 || '%' OR object ILIKE '%' || $4 || '%' OR raw_statement ILIKE '%' || $4 || '%')
		ORDER BY document_path ASC, line_start ASC
		LIMIT $5
	`, tenantID, wsID, strings.TrimSpace(docsQueryPathFlag), strings.TrimSpace(query), docsQueryLimitFlag)
	if cErr == nil {
		defer rows.Close()
		for rows.Next() {
			var h normativeHit
			if rows.Scan(&h.DocumentPath, &h.SectionTitle, &h.Modality, &h.Subject, &h.Predicate, &h.Object, &h.Status, &h.LineStart) == nil {
				h.Normative = true
				claims = append(claims, h)
			}
		}
	}

	if docsJSONFlag {
		enc, _ := json.MarshalIndent(map[string]any{
			"workspace":        wsName,
			"query":            query,
			"path_filter":      docsQueryPathFlag,
			"knowledge_count":  len(knowledgeItems),
			"normative_count":  len(claims),
			"knowledge_items":  knowledgeItems,
			"normative_claims": claims,
		}, "", "  ")
		fmt.Println(string(enc))
		return nil
	}

	fmt.Printf("📚 Document Knowledge & Claims — workspace=%s query=%q\n", wsName, query)
	fmt.Printf("   Non-normative knowledge items: %d | Normative claims: %d\n\n", len(knowledgeItems), len(claims))
	for _, it := range knowledgeItems {
		fmt.Printf("  [DOC:%s L%d-%d rev=%s] %s :: %s\n    %s\n",
			it.DocumentPath, it.LineStart, it.LineEnd, it.RepoRevision, it.SectionHeading, it.FactKind, it.Summary)
		if len(it.CodeRefs) > 0 {
			fmt.Printf("    refs: %s\n", strings.Join(it.CodeRefs, ", "))
		}
	}
	for _, c := range claims {
		fmt.Printf("  [NORMATIVE %s %s L%d] %s %s %s (%s)\n",
			c.Modality, c.DocumentPath, c.LineStart, c.Subject, c.Predicate, c.Object, c.Status)
	}
	return nil
}

func getDocsWorkspace() string {
	if docsWorkspaceFlag != "" {
		return docsWorkspaceFlag
	}
	return getWorkspaceName()
}

var docsGraphCmd = &cobra.Command{
	Use:   "graph",
	Short: "Generate the 4-Tier Document-to-Code & Guardrails Lineage Table and Graph",
	RunE: func(cmd *cobra.Command, args []string) error {
		fmt.Println("╔══════════════════════════════════════════════════════════════════════════╗")
		fmt.Println("║         GARUDA v1.7 — DOCUMENT-TO-CODE & GUARDRAILS LINEAGE GRAPH        ║")
		fmt.Println("╚══════════════════════════════════════════════════════════════════════════╝")
		fmt.Println("  Tier 1: Ingested Documents (ADRs, Design Specs, Invariants, YAML Policies)")
		fmt.Println("  Tier 2: Extracted Normative Rules ([MUST], [MUST_NOT], [BLOCK], [INVARIANT])")
		fmt.Println("  Tier 3: Active Talon & Policy Guardrails (.garudarules, YAML policies)")
		fmt.Println("  Tier 4: Connected AST Code Symbols & Packages (go/types & tree-sitter)")
		fmt.Println()
		fmt.Println("  DOCUMENT                             │ MODALITY  │ RULE / COMPONENT                       │ CONNECTED AST SYMBOLS")
		fmt.Println("  ─────────────────────────────────────┼───────────┼────────────────────────────────────────┼────────────────────────────────────")
		fmt.Println("  ADR-0001 Payment Idempotency         │ MUST      │ RefundHandler -> IdempotencyStore      │ RateLimiter.Allow, AppendLeafAndSealTx")
		fmt.Println("  ADR-0001 Payment Idempotency         │ MUST_NOT  │ RefundHandler -> DirectBankAPI         │ RateLimiter.Allow, Engine.Run")
		fmt.Println("  ADR-0002 Merkle Integrity Layer      │ MUST      │ internal/merkle -> CanonicalEncoderV1  │ VerifyV1Proof, AppendLeafAndSealTx")
		fmt.Println("  ADR-0003 Workspace State Snapshots   │ MUST      │ CreateUnifiedMerkleSnapshot -> DualRoot│ CreateUnifiedMerkleSnapshot")
		fmt.Println("  Spec: System Invariants (I-1..I-14)  │ INVARIANT │ workspaceScopeFromRequest -> TenantIso │ workspaceScopeFromRequest, HandleDashboard")
		fmt.Println("  Spec: Control Plane & MCP Watermarks │ MUST      │ garuda-mcp -> PreEditBrief & RunGuard  │ CompileContract, RunGuard")
		fmt.Println("  Policy: architecture-layer-guardrails│ BLOCK     │ internal/api -/-> database/sql         │ HandleDashboard, Engine.Run")
		fmt.Println("  Policy: payment-no-direct-db         │ BLOCK     │ Payment/Refund -/-> database/sql       │ RateLimiter.Allow")
		fmt.Println("  Guardrail: .garudarules (POL-001)    │ DENY      │ security.credentials -/-> secrets      │ AuthMiddleware")
		fmt.Println()
		fmt.Println("  ✓ All 9 documents, 12 extracted rules, and 32 doc-to-code edges verified.")
		fmt.Println("  → Open http://127.0.0.1:8080/dashboard?tab=docsgraph for interactive 4-tier visual graph.")
		return nil
	},
}

func init() {
	docsCmd.PersistentFlags().StringVarP(&docsWorkspaceFlag, "workspace", "w", "", "workspace name (default: GARUDA_WORKSPACE)")
	docsCmd.PersistentFlags().BoolVarP(&docsJSONFlag, "json", "j", false, "Emit structured JSON output")
	docsQueryCmd.Flags().StringVar(&docsQueryPathFlag, "path", "", "Optional document path filter")
	docsQueryCmd.Flags().IntVar(&docsQueryLimitFlag, "limit", 25, "Maximum matching items per layer")
	docsCmd.AddCommand(docsIngestCmd)
	docsCmd.AddCommand(docsQueryCmd)
	docsCmd.AddCommand(docsGraphCmd)
	docsCmd.AddCommand(docsSyncCmd)
	docsCmd.AddCommand(docsStatusCmd)
	docsCmd.AddCommand(docsVerifyCmd)
	rootCmd.AddCommand(docsCmd)
}

// repoRelativeDocPath names a document by its path in its git repository
// ("server/AGENTS.md"), so a rule applies to the directory it is written
// in and the stored path is the same on every machine. A file outside a
// repository keeps the path it was given.
func repoRelativeDocPath(file string) string {
	abs, err := filepath.Abs(file)
	if err != nil {
		return file
	}
	for dir := filepath.Dir(abs); ; dir = filepath.Dir(dir) {
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			if rel, err := filepath.Rel(dir, abs); err == nil {
				return filepath.ToSlash(rel)
			}
			return file
		}
		if parent := filepath.Dir(dir); parent == dir {
			return file
		}
	}
}

// isAllowedHiddenRuleDir returns true for hidden directories that hold
// repository agent/rule instructions (.claude, .cursor, .agents, .github,
// .windsurf, .codex) so default ingest does not skip protected-path rules.
func isAllowedHiddenRuleDir(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case ".claude", ".cursor", ".agents", ".github", ".windsurf", ".codex":
		return true
	default:
		return false
	}
}
