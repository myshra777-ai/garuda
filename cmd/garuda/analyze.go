// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/spf13/cobra"

	"github.com/myshra777-ai/garuda/internal/analyzer"
	"github.com/myshra777-ai/garuda/internal/diff"
	"github.com/myshra777-ai/garuda/internal/store"
)

var (
	outputFlag            string
	outputFileFlag        string
	jsonFlag              bool
	jsonOutputFlag        bool
	saveFlag              bool
	workspaceFlag         string
	repoFlag              string
	modulePathFlag        string
	failOnBreakingFlag    bool
	incrementalFlag       bool
	analyzeFilesFlag      string
	analyzeTagsFlag       string
	analyzeTargetFlag     string
	analyzeCGOFlag        bool
	analyzeCGOExplicit    bool
	analyzeCommitOverride string
)

var analyzeCmd = &cobra.Command{
	Use:   "analyze [path...]",
	Short: "Analyze a Go, Python, or TypeScript codebase, extract semantic schema, and persist to ledger",
	Long:  `Analyzes a single repository or local path with deterministic build-context awareness (GOOS/GOARCH, CGO_ENABLED, build tags, and exact git commit SHA). Use --save to persist the analysis into the cryptographic ledger, or --incremental to synchronize uncommitted working-tree modifications before running checks.`,
	Args:  cobra.ArbitraryArgs,
	Run: func(cmd *cobra.Command, args []string) {
		path := "."
		if len(args) == 1 {
			path = args[0]
		}
		analyzeCGOExplicit = cmd.Flags().Changed("cgo")
		handleAnalyze(path)
	},
}

var diffCmd = &cobra.Command{
	Use:   "diff [json1] [json2]",
	Short: "Compare two analysis JSON snapshots",
	Args:  cobra.ExactArgs(2),
	Run: func(cmd *cobra.Command, args []string) {
		handleDiff(args[0], args[1])
	},
}

func init() {
	analyzeCmd.Flags().StringVarP(&outputFlag, "output", "o", "", "Write JSON report to file")
	analyzeCmd.Flags().BoolVar(&jsonFlag, "json", false, "Output report in JSON format")
	analyzeCmd.Flags().BoolVarP(&saveFlag, "save", "s", false, "Save analysis snapshot into PostgreSQL ledger")
	analyzeCmd.Flags().StringVar(&workspaceFlag, "workspace", "", "Workspace name (for provenance)")
	analyzeCmd.Flags().StringVar(&repoFlag, "repo", "", "Repository URL (for provenance)")
	analyzeCmd.Flags().StringVar(&analyzeCommitOverride, "commit", "", "Commit SHA (auto-detected if not provided)")
	analyzeCmd.Flags().StringVar(&modulePathFlag, "module-path", "", "Go module path (auto-detected if not provided)")
	analyzeCmd.Flags().BoolVar(&incrementalFlag, "incremental", false, "Fast working-tree incremental sync for dirty files (git status / --files)")
	analyzeCmd.Flags().StringVar(&analyzeFilesFlag, "files", "", "Comma-separated list of modified files for incremental sync")
	analyzeCmd.Flags().StringVar(&analyzeTagsFlag, "tags", "", "Comma-separated build tags / environment markers (e.g. integration,purego)")
	analyzeCmd.Flags().StringVar(&analyzeTargetFlag, "target", "", "Target platform in os/arch format (e.g. linux/amd64, darwin/arm64, windows/amd64)")
	analyzeCmd.Flags().BoolVar(&analyzeCGOFlag, "cgo", false, "Enable CGO when evaluating Go //go:build cgo constraints")

	diffCmd.Flags().BoolVar(&jsonOutputFlag, "json", false, "Output diff in JSON format")
	diffCmd.Flags().StringVarP(&outputFileFlag, "output", "o", "", "Write diff to file")
	diffCmd.Flags().BoolVar(&failOnBreakingFlag, "fail-on-breaking", false, "Exit with code 1 if breaking changes are detected (CI Gate)")

	rootCmd.AddCommand(analyzeCmd)
	rootCmd.AddCommand(diffCmd)
}

// sharedAnalysisCache keeps an in-process package AST cache across incremental runs.
var sharedAnalysisCache = analyzer.NewMemoryPackageCache()

func buildTargetFromFlags(targetFlag, tagsFlag string, cgoChanged, cgoVal bool) *analyzer.BuildTargetSpec {
	osStr, archStr := analyzer.ParseTargetFlag(targetFlag)
	tags := analyzer.SplitBuildTagsFlag(tagsFlag)
	if osStr == "" && archStr == "" && len(tags) == 0 && !cgoChanged {
		return nil
	}
	spec := &analyzer.BuildTargetSpec{
		TargetOS:   osStr,
		TargetArch: archStr,
		BuildTags:  tags,
	}
	if cgoChanged {
		c := cgoVal
		spec.CGOEnabled = &c
	}
	return spec
}

func handleAnalyze(path string) {
	info, err := os.Stat(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "❌ Path '%s' does not exist: %v\n", path, err)
		os.Exit(1)
	}
	if !info.IsDir() {
		fmt.Fprintf(os.Stderr, "❌ Path '%s' is not a directory\n", path)
		os.Exit(1)
	}

	absPath, err := filepath.Abs(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "❌ Invalid path '%s': %v\n", path, err)
		os.Exit(1)
	}

	if incrementalFlag {
		var explicit []string
		if analyzeFilesFlag != "" {
			for _, f := range strings.Split(analyzeFilesFlag, ",") {
				if trimmed := strings.TrimSpace(f); trimmed != "" {
					explicit = append(explicit, trimmed)
				}
			}
		}
		_, deltas, _ := diff.CollectGitDeltas(absPath, false, "", explicit)
		if !diff.HasSourceFileDeltas(deltas) && len(explicit) == 0 {
			fmt.Printf("⚡ Incremental sync: 0 modified source code files in %s (skipping AST re-parse)\n", absPath)
			return
		}
		fmt.Printf("⚡ Incremental AST sync: %d modified file(s) detected in %s\n", len(deltas), absPath)
		saveFlag = true
	}

	ctx := context.Background()
	cgoChanged := analyzeCGOExplicit || os.Getenv("CGO_ENABLED") != ""
	cgoVal := analyzeCGOFlag
	if !analyzeCGOExplicit && os.Getenv("CGO_ENABLED") != "" {
		cgoVal = os.Getenv("CGO_ENABLED") == "1" || strings.EqualFold(os.Getenv("CGO_ENABLED"), "true")
	}
	targetSpec := buildTargetFromFlags(analyzeTargetFlag, analyzeTagsFlag, cgoChanged, cgoVal)

	// ─────────────────────────────────────────────────────────────
	// Language dispatch: Go vs TypeScript vs Python
	// ─────────────────────────────────────────────────────────────
	var result *analyzer.Result
	var language string

	goModPresent := false
	if _, err := os.Stat(filepath.Join(absPath, "go.mod")); err == nil {
		goModPresent = true
	}

	switch {
	case goModPresent:
		fmt.Printf("🔍 Analyzing Go workspace %s...\n", absPath)
		wsMeta, err := analyzer.DiscoverWorkspace(absPath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "❌ Workspace discovery failed: %v\n", err)
			os.Exit(1)
		}

		wsName := workspaceFlag
		if wsName == "" {
			wsName = getWorkspaceName()
		}
		opts := analyzer.WorkspaceAnalysisOptions{
			Cache:         sharedAnalysisCache,
			WorkspaceName: wsName,
			BuildTarget:   targetSpec,
		}
		if saveFlag || workspaceFlag != "" || repoFlag != "" {
			if tidStr := os.Getenv("GARUDA_TENANT_ID"); tidStr != "" {
				if tid, err := uuid.Parse(tidStr); err == nil {
					opts.TenantID = tid
				}
			}
		}

		goResult, err := analyzer.AnalyzeWorkspaceWithOptions(ctx, wsMeta, opts)
		if err != nil {
			fmt.Fprintf(os.Stderr, "❌ Analysis failed: %v\n", err)
			os.Exit(1)
		}
		if goResult.BuildContext.ActiveFilesCount == 0 && len(goResult.Entities) == 0 {
			fmt.Fprintf(os.Stderr, "❌ No Go files found in '%s'. Aborting.\n", path)
			os.Exit(1)
		}
		result = goResult
		language = "go"

	case analyzer.IsTypeScriptProject(absPath):
		fmt.Printf("🟦 Analyzing TypeScript/JavaScript project %s...\n", absPath)
		tsResult, err := analyzer.AnalyzeTypeScriptWorkspace(ctx, absPath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "❌ TypeScript/JavaScript analysis failed: %v\n", err)
			os.Exit(1)
		}
		if len(tsResult.Entities) == 0 {
			fmt.Fprintf(os.Stderr, "❌ No TypeScript/JavaScript entities extracted from '%s'. Aborting.\n", path)
			os.Exit(1)
		}
		result = tsResult
		language = "typescript"
		if result.BuildContext != nil && result.BuildContext.Language == "javascript" {
			language = "javascript"
		}
		fmt.Printf("✓ %d entities, %d relationships extracted\n",
			len(result.Entities), len(result.Relationships))
		// A TypeScript monorepo can keep its backend in Python (server/).
		if analyzer.IsPythonProject(absPath) {
			if pyResult, err := analyzer.AnalyzePythonWorkspace(ctx, absPath); err == nil && len(pyResult.Entities) > 0 {
				fmt.Printf("🐍 Also analysed Python code: %d entities, %d relationships\n", len(pyResult.Entities), len(pyResult.Relationships))
				if len(pyResult.Entities) > len(tsResult.Entities) {
					language = "python"
				}
				result = analyzer.MergeResults(result, pyResult)
			}
		}

	case analyzer.IsPythonProject(absPath):
		fmt.Printf("🐍 Analyzing Python project %s...\n", absPath)
		pyResult, err := analyzer.AnalyzePythonWorkspace(ctx, absPath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "❌ Python analysis failed: %v\n", err)
			os.Exit(1)
		}
		if len(pyResult.Entities) == 0 {
			fmt.Fprintf(os.Stderr, "❌ No Python entities extracted from '%s'. Aborting.\n", path)
			os.Exit(1)
		}
		result = pyResult
		language = "python"
		fmt.Printf("✓ %d entities, %d relationships extracted\n",
			len(result.Entities), len(result.Relationships))
		// A Python project can ship its frontend in the same repository.
		if analyzer.IsTypeScriptProject(absPath) {
			if tsResult, err := analyzer.AnalyzeTypeScriptWorkspace(ctx, absPath); err == nil && len(tsResult.Entities) > 0 {
				fmt.Printf("🟦 Also analysed TypeScript code: %d entities, %d relationships\n", len(tsResult.Entities), len(tsResult.Relationships))
				result = analyzer.MergeResults(result, tsResult)
			}
		}

	case analyzer.IsJavaProject(absPath):
		fmt.Printf("☕ Analyzing Java project %s...\n", absPath)
		javaResult, err := analyzer.AnalyzeJavaWorkspace(ctx, absPath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "❌ Java analysis failed: %v\n", err)
			os.Exit(1)
		}
		if len(javaResult.Entities) == 0 {
			fmt.Fprintf(os.Stderr, "❌ No Java entities extracted from '%s'. Aborting.\n", path)
			os.Exit(1)
		}
		result = javaResult
		language = "java"
		fmt.Printf("✓ %d entities, %d relationships extracted\n",
			len(result.Entities), len(result.Relationships))

	case analyzer.IsJavaScriptProject(absPath):
		fmt.Printf("🟨 Analyzing JavaScript project %s...\n", absPath)
		jsResult, err := analyzer.AnalyzeTypeScriptWorkspace(ctx, absPath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "❌ JavaScript analysis failed: %v\n", err)
			os.Exit(1)
		}
		if len(jsResult.Entities) == 0 {
			fmt.Fprintf(os.Stderr, "❌ No JavaScript entities extracted from '%s'. Aborting.\n", path)
			os.Exit(1)
		}
		result = jsResult
		language = "javascript"
		fmt.Printf("✓ %d entities, %d relationships extracted\n",
			len(result.Entities), len(result.Relationships))

	default:
		fmt.Fprintf(os.Stderr, "❌ No supported project marker or JavaScript/TypeScript source found in '%s'.\n", absPath)
		fmt.Fprintf(os.Stderr, "   Expected one of: go.mod, tsconfig.json, jsconfig.json, package.json (with TS/JS sources), pyproject.toml, setup.py, pom.xml, build.gradle, build.gradle.kts\n")
		fmt.Fprintf(os.Stderr, "   (requirements.txt alone is not sufficient — it can appear in non-Python projects.)\n")
		os.Exit(1)
	}

	if n := analyzer.MarkLinguistGenerated(absPath, result); n > 0 {
		fmt.Printf("   🏭 %d entities in files .gitattributes marks linguist-generated are treated as generated code\n", n)
	}

	if result.BuildContext != nil {
		if analyzeCommitOverride != "" {
			result.BuildContext.CommitSHA = analyzeCommitOverride
			result.BuildContext.CommitShort = analyzeCommitOverride[:min(12, len(analyzeCommitOverride))]
			result.BuildContext.ReceiptHash = result.BuildContext.ComputeReceiptHash()
		}
		fmt.Printf("   🧭 Build Receipt: %s\n", result.BuildContext.SummaryLine())
		if result.BuildContext.SkippedByBuildTagsCount > 0 {
			fmt.Printf("   🏷️  Conditional Build: %d active file(s), %d file(s) excluded by build tags/platform\n",
				result.BuildContext.ActiveFilesCount, result.BuildContext.SkippedByBuildTagsCount)
		}
	}
	if !result.Stats.AnalysisComplete {
		fmt.Printf("   ⚠️  Incomplete Analysis: %d type error(s), %d unresolved external import(s) (dependencies missing/uncached offline)\n",
			result.Stats.TypeErrors, len(result.UnresolvedImports))
	}

	// ─────────────────────────────────────────────────────────────
	// JSON output
	// ─────────────────────────────────────────────────────────────
	isJSONRequested := jsonFlag || jsonOutputFlag
	if outputFlag != "" || isJSONRequested {
		analyzer.CanonicalOrder(result)
		data, err := json.MarshalIndent(result, "", "  ")
		if err != nil {
			fmt.Fprintf(os.Stderr, "⚠️ Failed to marshal JSON snapshot: %v\n", err)
		} else {
			if outputFlag != "" {
				if err := os.WriteFile(outputFlag, data, 0644); err != nil {
					fmt.Fprintf(os.Stderr, "⚠️ Failed to write JSON: %v\n", err)
				} else {
					fmt.Printf("📄 JSON report saved to %s (Fingerprint: %s)\n", outputFlag, result.Fingerprint)
				}
			}
			if isJSONRequested && outputFlag == "" {
				fmt.Println(string(data))
			}
		}
	}

	// ─────────────────────────────────────────────────────────────
	// Persist to ledger
	// ─────────────────────────────────────────────────────────────
	if saveFlag || workspaceFlag != "" || repoFlag != "" {
		dbURL := getDBURL()
		tenantIDStr := getTenantIDString()
		tenantUUID, err := uuid.Parse(tenantIDStr)
		if err != nil {
			fmt.Fprintf(os.Stderr, "❌ Invalid tenant UUID '%s': %v\n", tenantIDStr, err)
			os.Exit(1)
		}

		persistCtx, cancel := context.WithTimeout(context.Background(), persistTimeout())
		defer cancel()

		if err := store.Migrate(dbURL, "migrations"); err != nil {
			fmt.Fprintf(os.Stderr, "warning: database migration failed: %v\n", err)
		}
		st, err := store.NewPostgresStore(dbURL)
		if err != nil {
			fmt.Fprintf(os.Stderr, "❌ Failed to connect to DB: %v\n", err)
			os.Exit(1)
		}
		defer st.Close()

		wsHint := workspaceFlag
		if wsHint == "" {
			wsHint = getWorkspaceName()
		}
		tenantUUID = store.ResolveTenantForWorkspace(persistCtx, st.Pool(), tenantUUID, strings.TrimSpace(os.Getenv("GARUDA_TENANT_ID")) != "", wsHint)
		tenantIDStr = tenantUUID.String()

		decisionID, revisionID, rev, err := st.SaveAnalysisDecision(persistCtx, tenantIDStr, result)
		if err != nil {
			fmt.Fprintf(os.Stderr, "❌ Failed to log decision to ledger: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("\n🔒 Cryptographic Ledger Update:\n")
		fmt.Printf("   Decision ID: %s\n", decisionID)
		fmt.Printf("   Revision ID: %s\n", revisionID)
		fmt.Printf("   Revision:    #%d\n", rev)
		if result.BuildContext != nil {
			fmt.Printf("   Receipt SHA: %s\n", result.BuildContext.ReceiptHash[:min(16, len(result.BuildContext.ReceiptHash))])
			// Always show the workspace this run actually used (--workspace wins over
			// GARUDA_WORKSPACE); the stored command may carry an ambient env value.
			reproWs := workspaceFlag
			if reproWs == "" {
				reproWs = getWorkspaceName()
			}
			fmt.Printf("   Reproduce:   %s\n", result.BuildContext.FormatReproduceCommand(reproWs))
		}
		fmt.Printf("   Status:      COMMITTED ✓\n")
		fmt.Printf("   🔗 Run `./garuda explain %s` to inspect.\n", decisionID)

		wsName := workspaceFlag
		if wsName == "" {
			wsName = getWorkspaceName()
		}

		repoURL := repoFlag
		if repoURL == "" {
			cmd := exec.Command("git", "-C", path, "remote", "get-url", "origin")
			if out, err := cmd.Output(); err == nil {
				repoURL = strings.TrimSpace(string(out))
			}
			if repoURL == "" {
				repoURL = "file://" + absPath
			}
		}
		repoURL = sanitizeGitURL(repoURL)

		modulePath := modulePathFlag
		if modulePath == "" {
			switch language {
			case "go":
				goModPath := filepath.Join(path, "go.mod")
				if modData, err := os.ReadFile(goModPath); err == nil {
					for _, line := range strings.Split(string(modData), "\n") {
						line = strings.TrimSpace(line)
						if strings.HasPrefix(line, "module ") {
							modulePath = strings.TrimSpace(strings.TrimPrefix(line, "module "))
							break
						}
					}
				}
			case "python":
				pyprojectPath := filepath.Join(path, "pyproject.toml")
				if data, err := os.ReadFile(pyprojectPath); err == nil {
					for _, line := range strings.Split(string(data), "\n") {
						line = strings.TrimSpace(line)
						if strings.HasPrefix(line, "name") && strings.Contains(line, "=") {
							parts := strings.SplitN(line, "=", 2)
							if len(parts) == 2 {
								v := strings.TrimSpace(parts[1])
								v = strings.Trim(v, `"'`)
								if v != "" {
									modulePath = v
									break
								}
							}
						}
					}
				}
				if modulePath == "" {
					modulePath = filepath.Base(absPath)
				}
			case "typescript", "javascript":
				pkgJSONPath := filepath.Join(path, "package.json")
				if data, err := os.ReadFile(pkgJSONPath); err == nil {
					var pkgMeta struct {
						Name string `json:"name"`
					}
					if json.Unmarshal(data, &pkgMeta) == nil && pkgMeta.Name != "" {
						modulePath = pkgMeta.Name
					}
				}
				if modulePath == "" {
					modulePath = filepath.Base(absPath)
				}
			}
		}

		var workspaceID uuid.UUID
		wsRecord, err := st.GetWorkspaceByName(persistCtx, tenantIDStr, wsName)
		if err != nil {
			newWs, createErr := st.CreateWorkspace(persistCtx, tenantIDStr, wsName, "")
			if createErr != nil && !errors.Is(createErr, store.ErrWorkspaceExists) {
				fmt.Fprintf(os.Stderr, "⚠️ Failed to create workspace '%s': %v\n", wsName, createErr)
				return
			}
			if newWs != nil {
				workspaceID = newWs.ID
			} else if resolvedID, rErr := store.ResolveWorkspaceID(persistCtx, st.Pool(), tenantUUID, wsName); rErr == nil {
				workspaceID = resolvedID
			}
			if createErr == nil {
				fmt.Printf("   Created workspace: %s\n", wsName)
			}
		} else {
			workspaceID = wsRecord.ID
		}
		if workspaceID != uuid.Nil && absPath != "" {
			_, _ = st.Pool().Exec(persistCtx, `
				UPDATE workspaces
				   SET root_path = $1, updated_at = NOW()
				 WHERE id = $2
				   AND (root_path IS NULL OR BTRIM(root_path) = '' OR root_path = '.')
			`, absPath, workspaceID)
		}

		var repoID uuid.UUID
		repoRecord, err := st.GetRepositoryByURL(persistCtx, workspaceID, repoURL)
		if err != nil {
			provider := "local"
			if strings.Contains(repoURL, "github.com") {
				provider = "github"
			} else if strings.Contains(repoURL, "gitlab.com") {
				provider = "gitlab"
			} else if strings.Contains(repoURL, "bitbucket") {
				provider = "bitbucket"
			}
			newRepo, err := st.AddRepository(persistCtx, workspaceID, provider, repoURL, "main", language, modulePath)
			if err != nil {
				fmt.Fprintf(os.Stderr, "⚠️ Failed to create repository: %v\n", err)
				return
			}
			repoID = newRepo.ID
			fmt.Printf("   Created repository: %s (%s)\n", repoURL, language)
		} else {
			repoID = repoRecord.ID
		}

		if modulePath != "" {
			_ = st.UpdateRepositoryModulePath(persistCtx, repoID, modulePath)
			fmt.Printf("   Module path: %s\n", modulePath)
		}

		commitSHA := analyzeCommitOverride
		if commitSHA == "" {
			commitSHA = "local-uncommitted"
			gitCmd := exec.Command("git", "-C", path, "rev-parse", "HEAD")
			if out, err := gitCmd.Output(); err == nil {
				commitSHA = strings.TrimSpace(string(out))
			}
			if commitSHA != "" {
				if _, wtDeltas, wtErr := diff.CollectGitDeltas(absPath, false, "", nil); wtErr == nil && len(wtDeltas) > 0 {
					commitSHA = commitSHA[:min(8, len(commitSHA))] + "-dirty"
				}
			}
		}

		err = st.SaveSemanticGraph(persistCtx, tenantUUID, workspaceID, repoID, revisionID, result, commitSHA)
		if err != nil {
			// A graph that was not saved is a failed analysis: exit non-zero
			// so callers (the dashboard's repository indexing, CI) report the
			// failure instead of a successful scan with no code in it.
			fmt.Fprintf(os.Stderr, "❌ Failed to save semantic graph: %v\n", err)
			if errors.Is(err, context.DeadlineExceeded) {
				fmt.Fprintf(os.Stderr, "   Saving took longer than %s. Set GARUDA_PERSIST_TIMEOUT (for example 30m) and run again.\n", persistTimeout())
			}
			os.Exit(1)
		} else {
			fmt.Printf("   🧠 Semantic graph saved (%d entities, %d relationships, commit: %s)\n",
				len(result.Entities), len(result.Relationships), commitSHA[:min(14, len(commitSHA))])
			// Every analysis, the incremental sync included, re-reads the
			// whole tree, so the result is the whole graph of the repository:
			// drop the edges and symbols an earlier analysis saved that this
			// one did not find. Without this a file an earlier uncommitted
			// change added stays in the graph after the change is gone.
			{
				if nc, ne, pErr := st.PruneStaleGraph(persistCtx, workspaceID, repoID, revisionID); pErr != nil {
					fmt.Fprintf(os.Stderr, "⚠️ Could not remove outdated graph entries: %v\n", pErr)
				} else if nc > 0 || ne > 0 {
					fmt.Printf("   🧹 Removed %d relationship(s) and %d symbol(s) the previous analysis saved and this one no longer finds\n", nc, ne)
				}
			}
			_ = st.UpdateRepositorySyncStatus(persistCtx, tenantIDStr, repoID, commitSHA, "synced")
		}
	}
}

func handleDiff(file1, file2 string) {
	before, err := analyzer.LoadResult(file1)
	if err != nil {
		fmt.Printf("❌ Failed to load base snapshot: %v\n", err)
		os.Exit(1)
	}
	after, err := analyzer.LoadResult(file2)
	if err != nil {
		fmt.Printf("❌ Failed to load new snapshot: %v\n", err)
		os.Exit(1)
	}

	report := analyzer.Diff(before, after)
	if jsonOutputFlag {
		data, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			fmt.Printf("❌ Failed to marshal JSON: %v\n", err)
			return
		}
		if outputFileFlag != "" {
			if err := os.WriteFile(outputFileFlag, data, 0644); err != nil {
				fmt.Printf("❌ Failed to write diff JSON: %v\n", err)
			} else {
				fmt.Printf("📄 JSON diff written to %s\n", outputFileFlag)
			}
		} else {
			fmt.Println(string(data))
		}
	} else {
		printDiffReport(report)
	}

	if failOnBreakingFlag && report.HasBreakingChanges() {
		fmt.Fprintf(os.Stderr, "\n[POLICY VIOLATION] %d breaking change(s) detected. CI Gate FAILED.\n", report.Summary.BreakingChanges)
		os.Exit(1)
	}
}

func printDiffReport(report *analyzer.DiffReport) {
	fmt.Println("📊 SCHEMA DIFF")
	fmt.Println("-------------")
	fmt.Println()
	fmt.Printf("Stats:\n")
	fmt.Printf("  Files:      %+d\n", report.StatsDiff.Files)
	fmt.Printf("  Packages:   %+d\n", report.StatsDiff.Packages)
	fmt.Printf("  Structs:    %+d\n", report.StatsDiff.Structs)
	fmt.Printf("  Interfaces: %+d\n", report.StatsDiff.Interfaces)
	fmt.Printf("  Functions:  %+d\n", report.StatsDiff.Functions)
	fmt.Printf("  Imports:    %+d\n", report.StatsDiff.Imports)
	fmt.Println()
	fmt.Printf("Fingerprint Match: %t\n", report.FingerprintDiff.Match)
	fmt.Println()

	if len(report.EntityDiffs) > 0 {
		fmt.Println("Entities:")
		for _, ed := range report.EntityDiffs {
			fmt.Printf("  [%s] %s %s", ed.Status, ed.Kind, ed.Name)
			if ed.Status == "modified" {
				if ed.FieldsDiff != nil {
					fmt.Printf(" (fields: +%d -%d ~%d)", len(ed.FieldsDiff.Added), len(ed.FieldsDiff.Removed), len(ed.FieldsDiff.Modified))
				}
				if ed.MethodsDiff != nil {
					fmt.Printf(" (methods: +%d -%d)", len(ed.MethodsDiff.Added), len(ed.MethodsDiff.Removed))
				}
			}
			if ed.Impact > 0 {
				fmt.Printf(" (%d references)", ed.Impact)
			}
			fmt.Println()
		}
		fmt.Println()
	}

	if len(report.RelationshipDiffs) > 0 {
		fmt.Println("Relationships:")
		for _, rd := range report.RelationshipDiffs {
			fmt.Printf("  [%s] %s %s -> %s\n", rd.Status, rd.Type, rd.From, rd.To)
		}
		fmt.Println()
	}

	fmt.Println("Summary:")
	fmt.Printf("  Breaking changes: %d\n", report.Summary.BreakingChanges)
	fmt.Printf("  Warnings:         %d\n", report.Summary.Warnings)
	fmt.Printf("  Additions:        %d\n", report.Summary.Additions)
	fmt.Printf("  Removals:         %d\n", report.Summary.Removals)
	fmt.Printf("  Modified:         %d\n", report.Summary.Modified)
}

// persistTimeout bounds how long saving an analysis may take. Large
// repositories write hundreds of thousands of rows; the old fixed 60s
// failed on them. GARUDA_PERSIST_TIMEOUT accepts a Go duration ("30m").
func persistTimeout() time.Duration {
	if v := strings.TrimSpace(os.Getenv("GARUDA_PERSIST_TIMEOUT")); v != "" {
		if d, err := time.ParseDuration(v); err == nil && d > 0 {
			return d
		}
	}
	return 15 * time.Minute
}
