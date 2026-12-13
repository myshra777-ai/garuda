// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/myshra777-ai/garuda/internal/knowledge"
	"github.com/myshra777-ai/garuda/internal/knowledge/markdown"

	"github.com/myshra777-ai/garuda/internal/store"
	"github.com/myshra777-ai/garuda/internal/talon"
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
	return ingestDocs(cmd, getDocsWorkspace(), []string{targetPath})
}

func ingestDocs(cmd *cobra.Command, workspace string, paths []string) error {
	ctx := cmd.Context()
	st, err := store.NewPostgresStore(getDocsDBURL())
	if err != nil {
		return err
	}
	defer st.Close()
	tenantID := getTenantID()
	workspaceID, err := store.ResolveWorkspaceID(ctx, st.Pool(), tenantID, workspace)
	if err != nil {
		return err
	}
	var files []string
	for _, path := range paths {
		found, err := collectFiles(path)
		if err != nil {
			return err
		}
		files = append(files, found...)
	}
	type issue struct {
		Path  string `json:"path"`
		Error string `json:"error"`
	}
	var issues []issue
	var claims, facts, processed, empty int
	for _, file := range files {
		c, k, err := talon.IngestRepositoryDocument(ctx, st, tenantID, workspaceID, workspace, file)
		if err != nil {
			issues = append(issues, issue{Path: file, Error: err.Error()})
			continue
		}
		if c+k == 0 {
			empty++
		} else {
			processed++
		}
		claims += c
		facts += k
	}
	status := "INGESTED"
	switch {
	case len(issues) > 0 && len(issues) == len(files):
		status = "FAILED"
	case len(issues) > 0:
		status = "PARTIAL"
	case processed == 0:
		status = "EMPTY"
	}
	if docsJSONFlag {
		err := json.NewEncoder(cmd.OutOrStdout()).Encode(map[string]interface{}{
			"workspace": workspace, "status": status, "files_discovered": len(files), "files_processed": processed,
			"files_empty": empty, "files_skipped": len(issues), "claims_extracted": claims,
			"knowledge_facts_extracted": facts, "errors": issues,
		})
		if err != nil {
			return err
		}
	} else {
		fmt.Fprintf(cmd.OutOrStdout(), "%s — %d document(s), %d normative claims, %d structured facts\n", status, processed, claims, facts)
		for _, issue := range issues {
			fmt.Fprintf(cmd.ErrOrStderr(), "%s: %s\n", issue.Path, issue.Error)
		}
	}
	if len(issues) > 0 {
		return fmt.Errorf("document ingestion %s for %d of %d files", strings.ToLower(status), len(issues), len(files))
	}
	return nil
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
				return err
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
		return err
	}
	cfg, err := knowledge.LoadWorkspaceConfig(configPath)
	if err != nil {
		return err
	}
	files, err := cfg.ResolveDocPaths()
	if err != nil {
		return err
	}
	return ingestDocs(cmd, cfg.Workspace, files)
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

	tenant := getTenantID()
	wsID, err := store.ResolveWorkspaceID(ctx, pool, tenant, cfg.Workspace)
	if err != nil {
		return err
	}
	var claimCount, knowledgeCount int
	if err := pool.QueryRow(ctx, `
		SELECT (SELECT COUNT(*) FROM document_claims WHERE tenant_id=$1 AND workspace_id=$2),
		       (SELECT COUNT(*) FROM document_knowledge WHERE tenant_id=$1 AND workspace_id=$2)
	`, tenant, wsID).Scan(&claimCount, &knowledgeCount); err != nil {
		return fmt.Errorf("read document status: %w", err)
	}

	if docsJSONFlag {
		enc, _ := json.MarshalIndent(map[string]any{
			"config_path":        configPath,
			"workspace":          cfg.Workspace,
			"tenant_id":          cfg.TenantID,
			"configured_sources": len(cfg.Documents),
			"claims_in_db":       claimCount,
			"knowledge_in_db":    knowledgeCount,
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
	ctx := cmd.Context()
	st, err := store.NewPostgresStore(getDocsDBURL())
	if err != nil {
		return fmt.Errorf("connect documentation store: %w", err)
	}
	defer st.Close()
	pool := st.Pool()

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

	release, err := st.LockTalonGraph(ctx, tenantID, workspaceID, false)
	if err != nil {
		return err
	}
	defer release()
	revision, err := talon.VerifyDocumentationCheckout(ctx, st, tenantID, workspaceID, workspaceName, ".")
	if err != nil {
		return fmt.Errorf("verify document provenance: %w", err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	evaluator := knowledge.NewTransactionalEvaluator(tx).WithDocumentVerificationRevision(revision)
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
	rows, err := tx.Query(ctx, `
		SELECT subject, modality, predicate, object, status, COALESCE(contradiction_reason,'')
		FROM document_claims
		WHERE tenant_id = $1 AND workspace_id = $2 AND status != 'SUPPORTED'
		ORDER BY line_start ASC
	`, tenantID, workspaceID)
	if err != nil {
		return fmt.Errorf("read documentation drift: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var d driftEntry
		if err := rows.Scan(&d.Subject, &d.Modality, &d.Predicate, &d.Object, &d.Status, &d.Reason); err != nil {
			return err
		}
		driftEntries = append(driftEntries, d)
	}
	if err := rows.Err(); err != nil {
		return err
	}

	endRevision, err := talon.VerifyDocumentationCheckout(ctx, st, tenantID, workspaceID, workspaceName, ".")
	if err != nil || endRevision != revision {
		return fmt.Errorf("document or graph evidence changed during verification")
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("persist documentation verification: %w", err)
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
		DocumentPath   string `json:"document_path"`
		SectionTitle   string `json:"section_title"`
		Modality       string `json:"modality"`
		Subject        string `json:"subject"`
		Predicate      string `json:"predicate"`
		Object         string `json:"object"`
		Status         string `json:"status"`
		RecordedStatus string `json:"recorded_status"`
		Provenance     string `json:"provenance"`
		LineStart      int    `json:"line_start"`
		Normative      bool   `json:"normative"`
	}
	var claims []normativeHit
	rows, cErr := pool.Query(ctx, `
		SELECT document_path, COALESCE(section_title, ''), modality, subject, predicate, object, status, line_start,
		       CASE WHEN document_version_id IS NULL THEN 'UNRESOLVED' ELSE 'REPOSITORY_BOUND' END
		FROM document_claims
		WHERE tenant_id = $1 AND workspace_id = $2
		  AND ($3 = '' OR document_path ILIKE '%' || $3 || '%')
		  AND ($4 = '' OR subject ILIKE '%' || $4 || '%' OR object ILIKE '%' || $4 || '%' OR raw_statement ILIKE '%' || $4 || '%')
		ORDER BY document_path ASC, line_start ASC
		LIMIT $5
	`, tenantID, wsID, strings.TrimSpace(docsQueryPathFlag), strings.TrimSpace(query), docsQueryLimitFlag)
	if cErr != nil {
		return fmt.Errorf("read normative claims: %w", cErr)
	}
	defer rows.Close()
	for rows.Next() {
		var h normativeHit
		if err := rows.Scan(&h.DocumentPath, &h.SectionTitle, &h.Modality, &h.Subject, &h.Predicate, &h.Object, &h.RecordedStatus, &h.LineStart, &h.Provenance); err != nil {
			return fmt.Errorf("decode normative claim: %w", err)
		}
		h.Normative = true
		h.Status = "UNVERIFIED"
		claims = append(claims, h)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate normative claims: %w", err)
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
	Short: "Report observed document, claim and policy evidence in a workspace",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		ctx := cmd.Context()
		workspace := getDocsWorkspace()
		st, err := store.NewPostgresStore(getDocsDBURL())
		if err != nil {
			return err
		}
		defer st.Close()
		tenant := getTenantID()
		wsID, err := store.ResolveWorkspaceID(ctx, st.Pool(), tenant, workspace)
		if err != nil {
			return err
		}
		report, err := talon.ReadKnowledgeGraph(ctx, st, tenant, wsID, workspace,
			talon.SelectPolicySource(".", ""), "", "", true)
		if err != nil {
			return err
		}
		if docsJSONFlag {
			return json.NewEncoder(cmd.OutOrStdout()).Encode(report)
		}
		fmt.Fprintf(cmd.OutOrStdout(), "%s — %d observed documents, %d components. Verified lineage unavailable.\n",
			report["status"], report["total_documents"], report["components_count"])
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
