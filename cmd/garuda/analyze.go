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
	"github.com/myshra777-ai/garuda/internal/talon"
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
	analyzeNoCacheFlag    bool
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
	analyzeCmd.Flags().BoolVar(&analyzeNoCacheFlag, "no-cache", false, "Disable persistent AST/governance disk cache for cold analysis")

	diffCmd.Flags().BoolVar(&jsonOutputFlag, "json", false, "Output diff in JSON format")
	diffCmd.Flags().StringVarP(&outputFileFlag, "output", "o", "", "Write diff to file")
	diffCmd.Flags().BoolVar(&failOnBreakingFlag, "fail-on-breaking", false, "Exit with code 1 if breaking changes are detected (CI Gate)")

	rootCmd.AddCommand(analyzeCmd)
	rootCmd.AddCommand(diffCmd)
}

// sharedMemAnalysisCache keeps an in-process package AST cache across incremental runs.
var sharedMemAnalysisCache = analyzer.NewMemoryPackageCache()

func newAnalysisCache() analyzer.PackageCache {
	if analyzeNoCacheFlag || analyzer.CacheDisabled() {
		return nil
	}
	diskCache := analyzer.NewDiskPackageCache(analyzer.DefaultDiskCacheDir("pkg_ast_v1"))
	if diskCache == nil {
		return sharedMemAnalysisCache
	}
	return analyzer.NewLayeredPackageCache(sharedMemAnalysisCache, diskCache)
}

func resolveAnalyzeRepoURL(path, absPath string) string {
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
	return sanitizeGitURL(repoURL)
}

type incrementalSyncPlan struct {
	noOp            bool
	forceFullSync   bool
	changedAndAdded []string
	deletedFiles    []string
	dbDependents    []string
	previouslyDirty []string
	headSHA         string
	prevCommit      string
}

func planIncrementalSync(path, absPath string) *incrementalSyncPlan {
	plan := &incrementalSyncPlan{}
	var explicit []string
	if analyzeFilesFlag != "" {
		for _, f := range strings.Split(analyzeFilesFlag, ",") {
			if trimmed := strings.TrimSpace(f); trimmed != "" {
				explicit = append(explicit, trimmed)
			}
		}
	}

	_, wtDeltas, _ := diff.CollectGitDeltas(absPath, false, "", explicit)
	if out, err := exec.Command("git", "-C", path, "rev-parse", "HEAD").Output(); err == nil {
		plan.headSHA = strings.TrimSpace(string(out))
	}

	dbURL := getDBURL()
	st, dbErr := store.NewPostgresStore(dbURL)
	if dbErr != nil {
		// No DB available: preserve legacy fast-exit behavior on empty explicit/wt deltas.
		if !diff.HasSourceFileDeltas(wtDeltas) && len(explicit) == 0 {
			plan.noOp = true
			return plan
		}
		plan.forceFullSync = true
		return plan
	}
	defer st.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	tenantIDStr := getTenantIDString()
	tenantUUID, err := uuid.Parse(tenantIDStr)
	if err != nil {
		plan.forceFullSync = true
		return plan
	}
	wsHint := workspaceFlag
	if wsHint == "" {
		wsHint = getWorkspaceName()
	}
	tenantUUID = store.ResolveTenantForWorkspace(ctx, st.Pool(), tenantUUID, strings.TrimSpace(os.Getenv("GARUDA_TENANT_ID")) != "", wsHint)
	wsRecord, wsErr := st.GetWorkspaceByName(ctx, tenantUUID.String(), wsHint)
	if wsErr != nil || wsRecord == nil {
		plan.forceFullSync = true
		return plan
	}
	repoURL := resolveAnalyzeRepoURL(path, absPath)
	repoRecord, repoErr := st.GetRepositoryByURL(ctx, wsRecord.ID, repoURL)
	if repoErr != nil || repoRecord == nil {
		plan.forceFullSync = true
		return plan
	}
	existingCount, _, cErr := st.GetRepoGraphCounts(ctx, wsRecord.ID, repoRecord.ID)
	if cErr != nil || existingCount == 0 {
		plan.forceFullSync = true
		return plan
	}
	if repoRecord.CurrentCommit != nil {
		plan.prevCommit = strings.TrimSpace(*repoRecord.CurrentCommit)
	}

	// Query files written under a previous -dirty commit so cleanups/reverts
	// after an uncommitted edit still refresh those files even when wt is clean.
	if strings.HasSuffix(plan.prevCommit, "-dirty") {
		rows, qErr := st.Pool().Query(ctx, `
			SELECT DISTINCT file_path FROM entities
			 WHERE workspace_id = $1 AND repository_id = $2 AND commit_sha = $3 AND file_path <> ''
		`, wsRecord.ID, repoRecord.ID, plan.prevCommit)
		if qErr == nil {
			for rows.Next() {
				var fp string
				if rows.Scan(&fp) == nil && fp != "" {
					plan.previouslyDirty = append(plan.previouslyDirty, fp)
				}
			}
			rows.Close()
		}
	}

	allDeltas := make([]diff.FileDelta, 0, len(wtDeltas))
	allDeltas = append(allDeltas, wtDeltas...)

	commitRangeFailed := false
	if plan.prevCommit != "" && !strings.HasSuffix(plan.prevCommit, "-dirty") && plan.headSHA != "" && plan.prevCommit != plan.headSHA && len(explicit) == 0 {
		_, cDeltas, cErr := diff.CollectGitDeltas(absPath, false, plan.prevCommit+"..HEAD", nil)
		if cErr != nil {
			commitRangeFailed = true
		} else {
			allDeltas = append(allDeltas, cDeltas...)
		}
	} else if strings.HasSuffix(plan.prevCommit, "-dirty") && plan.headSHA != "" && !strings.HasPrefix(plan.headSHA, strings.TrimSuffix(plan.prevCommit, "-dirty")) && len(explicit) == 0 {
		// HEAD advanced since the last dirty snapshot; we cannot rely on base commit SHA equality.
		commitRangeFailed = true
	}

	if !diff.HasSourceFileDeltas(allDeltas) && len(explicit) == 0 && len(plan.previouslyDirty) == 0 && !commitRangeFailed && !diff.HasConfigOrDependencyDeltas(allDeltas) {
		if plan.prevCommit == "" || plan.prevCommit == plan.headSHA || strings.HasPrefix(plan.headSHA, strings.TrimSuffix(plan.prevCommit, "-dirty")) {
			if !diff.HasSourceFileDeltas(wtDeltas) && (len(wtDeltas) == 0 || !diff.HasConfigOrDependencyDeltas(wtDeltas)) {
				plan.noOp = true
				return plan
			}
		}
	}

	if commitRangeFailed || diff.HasConfigOrDependencyDeltas(allDeltas) {
		plan.forceFullSync = true
	}

	changedSet := make(map[string]bool)
	deletedSet := make(map[string]bool)
	for _, d := range allDeltas {
		if d.OldFilePath != "" && d.OldFilePath != d.FilePath {
			deletedSet[d.OldFilePath] = true
		}
		if d.Status == "D" {
			deletedSet[d.FilePath] = true
			delete(changedSet, d.FilePath)
		} else if d.FilePath != "" {
			changedSet[d.FilePath] = true
			delete(deletedSet, d.FilePath)
		}
	}
	for _, fp := range plan.previouslyDirty {
		relFP := fp
		if filepath.IsAbs(relFP) {
			if r, rErr := filepath.Rel(absPath, relFP); rErr == nil && !strings.HasPrefix(r, "..") && r != "." {
				relFP = r
			}
		}
		relFP = strings.TrimPrefix(filepath.ToSlash(filepath.Clean(relFP)), "./")
		if relFP == "" || relFP == "." {
			continue
		}
		if _, err := os.Stat(filepath.Join(absPath, filepath.FromSlash(relFP))); err == nil {
			changedSet[relFP] = true
		} else if os.IsNotExist(err) {
			deletedSet[relFP] = true
		} else {
			changedSet[relFP] = true
		}
	}

	for f := range changedSet {
		plan.changedAndAdded = append(plan.changedAndAdded, f)
	}
	for f := range deletedSet {
		plan.deletedFiles = append(plan.deletedFiles, f)
	}

	if !plan.forceFullSync {
		queryTargets := make([]string, 0, len(plan.changedAndAdded)+len(plan.deletedFiles))
		queryTargets = append(queryTargets, plan.changedAndAdded...)
		queryTargets = append(queryTargets, plan.deletedFiles...)
		if len(queryTargets) > 0 {
			deps, dErr := st.FindDependentFiles(ctx, wsRecord.ID, repoRecord.ID, absPath, queryTargets)
			if dErr == nil {
				plan.dbDependents = deps
			}
		}
	}
	return plan
}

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

// analyzeTargetSpec resolves the build target from the analyze flags and
// CGO_ENABLED.
func analyzeTargetSpec() *analyzer.BuildTargetSpec {
	cgoChanged := analyzeCGOExplicit || os.Getenv("CGO_ENABLED") != ""
	cgoVal := analyzeCGOFlag
	if !analyzeCGOExplicit && os.Getenv("CGO_ENABLED") != "" {
		cgoVal = os.Getenv("CGO_ENABLED") == "1" || strings.EqualFold(os.Getenv("CGO_ENABLED"), "true")
	}
	return buildTargetFromFlags(analyzeTargetFlag, analyzeTagsFlag, cgoChanged, cgoVal)
}

// setAnalyzeBuildFlags hands a caller's resolved build target to
// handleAnalyze. cgoChanged must travel with cgoVal: without it an explicit
// --cgo=false is dropped and the graph is rebuilt with the default CGO.
func setAnalyzeBuildFlags(platform, tags string, cgoChanged, cgoVal bool) {
	analyzeTargetFlag = platform
	analyzeTagsFlag = tags
	analyzeCGOFlag = cgoVal
	analyzeCGOExplicit = cgoChanged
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

	if canonical, err := filepath.EvalSymlinks(absPath); err == nil {
		absPath = canonical
	}

	var incrPlan *incrementalSyncPlan
	if incrementalFlag {
		incrPlan = planIncrementalSync(path, absPath)
		if incrPlan.noOp && workspaceFlag == "" {
			fmt.Printf("⚡ Incremental sync: 0 modified source code files in %s (up-to-date, skipping AST re-parse)\n", absPath)
			return
		}
		if incrPlan.forceFullSync {
			fmt.Printf("⚡ Incremental sync: boundary/initial change detected in %s (running dependency-aware full sync)\n", absPath)
		} else {
			fmt.Printf("⚡ Incremental AST sync: %d changed, %d deleted, %d dependent file(s) in %s\n",
				len(incrPlan.changedAndAdded), len(incrPlan.deletedFiles), len(incrPlan.dbDependents), absPath)
		}
		saveFlag = true
	}

	if analyzeNoCacheFlag {
		prevDisableCache, hadDisableCache := os.LookupEnv("GARUDA_DISABLE_CACHE")
		_ = os.Setenv("GARUDA_DISABLE_CACHE", "1")
		defer func() {
			if hadDisableCache {
				_ = os.Setenv("GARUDA_DISABLE_CACHE", prevDisableCache)
			} else {
				_ = os.Unsetenv("GARUDA_DISABLE_CACHE")
			}
		}()
	}

	ctx := context.Background()
	targetSpec := analyzeTargetSpec()

	// ─────────────────────────────────────────────────────────────
	// Language dispatch: Go vs TypeScript vs Python
	// ─────────────────────────────────────────────────────────────
	var result *analyzer.Result
	var language string
	var checkout store.TalonCheckout
	var sourceDigest string

	// covered records the language groups the primary branch below has already
	// analysed; analyzer.MergeAdditionalLanguages adds every other one detected.
	covered := map[string]bool{}

	goModPresent := false
	if _, err := os.Stat(filepath.Join(absPath, "go.mod")); err == nil {
		goModPresent = true
	}

	// Bind the checkout and its source digest before analysis for every
	// language, so the Talon graph can be published for non-Go repositories too.
	if saveFlag || workspaceFlag != "" || repoFlag != "" {
		checkout, _ = talon.ResolveCheckout(ctx, absPath)
		if checkout.Root != "" {
			sourceDigest, err = talon.CheckoutSourceDigest(ctx, checkout.Root)
			if err != nil {
				fmt.Fprintf(os.Stderr, "Cannot bind analysis inputs: %v\n", err)
				os.Exit(1)
			}
		}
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
			Cache:         newAnalysisCache(),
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
		covered[analyzer.LanguageGroupGo] = true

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
		covered[analyzer.LanguageGroupTypeScript] = true
		if result.BuildContext != nil && result.BuildContext.Language == "javascript" {
			language = "javascript"
		}
		fmt.Printf("✓ %d entities, %d relationships extracted\n",
			len(result.Entities), len(result.Relationships))
		// A TypeScript monorepo can keep its backend in Python (server/).
		if analyzer.IsPythonProject(absPath) {
			covered[analyzer.LanguageGroupPython] = true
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
		covered[analyzer.LanguageGroupPython] = true
		fmt.Printf("✓ %d entities, %d relationships extracted\n",
			len(result.Entities), len(result.Relationships))
		// A Python project can ship its frontend in the same repository.
		if analyzer.IsTypeScriptProject(absPath) {
			covered[analyzer.LanguageGroupTypeScript] = true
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
		covered[analyzer.LanguageGroupJava] = true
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
		covered[analyzer.LanguageGroupTypeScript] = true
		fmt.Printf("✓ %d entities, %d relationships extracted\n",
			len(result.Entities), len(result.Relationships))

	default:
		fmt.Fprintf(os.Stderr, "❌ No supported project marker or JavaScript/TypeScript source found in '%s'.\n", absPath)
		fmt.Fprintf(os.Stderr, "   Expected one of: go.mod, tsconfig.json, jsconfig.json, package.json (with TS/JS sources), pyproject.toml, setup.py, pom.xml, build.gradle, build.gradle.kts\n")
		fmt.Fprintf(os.Stderr, "   (requirements.txt alone is not sufficient — it can appear in non-Python projects.)\n")
		os.Exit(1)
	}

	// Every other supported language in the repository joins the same graph;
	// otherwise its files would be reported as unresolved coverage gaps.
	var languageReports []analyzer.LanguageGroupReport
	result, languageReports = analyzer.MergeAdditionalLanguages(ctx, absPath, covered, result)
	for _, r := range languageReports {
		switch {
		case r.Err != nil:
			fmt.Fprintf(os.Stderr, "⚠️  %s analysis failed; its files stay unresolved coverage gaps: %v\n", r.Group, r.Err)
		case r.Entities == 0:
			fmt.Printf("   %s sources found but no entities extracted\n", r.Group)
		default:
			fmt.Printf("   ➕ Also analysed %s code: %d entities, %d relationships\n", r.Group, r.Entities, r.Relationships)
		}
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
	persisting := saveFlag || workspaceFlag != "" || repoFlag != ""
	// When persisting, the report is written when this function returns, after
	// the graph is published: a report written inside the checkout would
	// otherwise change the source digest being verified and fail the save.
	if outputFlag != "" || isJSONRequested {
		analyzer.CanonicalOrder(result)
		data, err := json.MarshalIndent(result, "", "  ")
		if err != nil {
			fmt.Fprintf(os.Stderr, "⚠️ Failed to marshal JSON snapshot: %v\n", err)
		} else {
			if outputFlag != "" {
				if persisting {
					defer writeAnalyzeReport(outputFlag, data, result.Fingerprint)
				} else {
					writeAnalyzeReport(outputFlag, data, result.Fingerprint)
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

		wsName := workspaceFlag
		if wsName == "" {
			wsName = getWorkspaceName()
		}

		repoURL := resolveAnalyzeRepoURL(path, absPath)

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
		release, err := st.LockTalonGraph(persistCtx, tenantUUID, workspaceID, true)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		defer release()
		enrolled, err := st.ReadTalonGraph(persistCtx, tenantUUID, workspaceID)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Cannot read the workspace graph enrollment: %v\n", err)
			os.Exit(1)
		}
		if enrolled.Checkout.Root != "" && enrolled.Checkout != checkout {
			fmt.Fprintf(os.Stderr, "Workspace %q is enrolled for checkout %s; each workspace holds one checkout's graph.\nAnalyze this checkout into a different workspace with --workspace <name>.\n", wsName, enrolled.Checkout.Root)
			os.Exit(1)
		}
		singleRepository := true
		if enrolled.RepositoryID == uuid.Nil {
			repos, err := st.ListRepositories(persistCtx, workspaceID)
			if err != nil {
				fmt.Fprintf(os.Stderr, "Cannot determine workspace repository scope: %v\n", err)
				os.Exit(1)
			}
			singleRepository = len(repos) == 0
		}
		var workspaceRoot string
		if err := st.Pool().QueryRow(persistCtx, `
			SELECT COALESCE(root_path,'') FROM workspaces WHERE tenant_id=$1 AND id=$2
		`, tenantUUID, workspaceID).Scan(&workspaceRoot); err != nil {
			fmt.Fprintf(os.Stderr, "Cannot verify workspace ownership: %v\n", err)
			os.Exit(1)
		}
		if enrolled.Checkout.Root == "" && workspaceRoot != "" && workspaceRoot != "." && workspaceRoot != checkout.Root {
			singleRepository = false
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
		if enrolled.RepositoryID != uuid.Nil && checkout.Root != "" {
			// Enrollment, not a mutable remote name, identifies an existing repository.
			repoID = enrolled.RepositoryID
		} else if err != nil {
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

		// Indexing can record a diagnostic receipt even when a graph cannot be
		// published. Authorization references only a completed scoped publication.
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

		publish := singleRepository && checkout.Root != "" && result.BuildContext != nil &&
			result.BuildContext.CommitSHA != "uncommitted" && !analyzeCommitOverrideConflicts(result.BuildContext, checkout.Root)
		if enrolled.Checkout.Root != "" || publish {
			if err := st.BeginTalonGraphRefresh(persistCtx, tenantUUID, workspaceID, repoID, checkout); err != nil {
				fmt.Fprintf(os.Stderr, "Refusing to replace the enrolled graph: %v\n", err)
				os.Exit(1)
			}
		}

		var saveErr error
		// The analyzer can still reuse its incremental package cache. Publish a
		// complete graph so omitted/untracked inputs cannot leave mixed evidence.
		if !publish && incrementalFlag && incrPlan != nil && !incrPlan.forceFullSync {
			invSet := make(map[string]bool)
			delSet := make(map[string]bool, len(incrPlan.deletedFiles))
			for _, d := range incrPlan.deletedFiles {
				delSet[d] = true
			}
			for _, f := range incrPlan.changedAndAdded {
				if !delSet[f] {
					invSet[f] = true
				}
			}
			if result.IncrementalStats != nil {
				for _, f := range result.IncrementalStats.InvalidatedFiles {
					if !delSet[f] {
						invSet[f] = true
					}
				}
			}
			var depCandidates []string
			for _, f := range incrPlan.dbDependents {
				if !delSet[f] && !invSet[f] {
					depCandidates = append(depCandidates, f)
				}
			}
			if len(depCandidates) > 0 {
				filteredDeps, fErr := st.FilterFilesNeedingSync(persistCtx, tenantUUID, workspaceID, repoID, absPath, result, depCandidates)
				if fErr != nil {
					filteredDeps = depCandidates
				}
				for _, f := range filteredDeps {
					invSet[f] = true
				}
			}
			invalidatedFiles := make([]string, 0, len(invSet))
			for f := range invSet {
				invalidatedFiles = append(invalidatedFiles, f)
			}
			if len(invalidatedFiles) == 0 && len(incrPlan.deletedFiles) == 0 {
				fmt.Printf("   ⚡ Semantic graph unchanged (0 affected files to update, commit: %s)\n",
					commitSHA[:min(14, len(commitSHA))])
				_ = st.UpdateRepositorySyncStatus(persistCtx, tenantIDStr, repoID, commitSHA, "synced")
			} else {
				incrStats, iErr := st.SaveIncrementalSemanticGraph(
					persistCtx, tenantUUID, workspaceID, repoID, revisionID, absPath,
					result, commitSHA, invalidatedFiles, incrPlan.deletedFiles,
				)
				if iErr != nil {
					saveErr = iErr
				} else {
					fmt.Printf("   ⚡ Incremental graph synced (+%d/-%d entities, +%d/-%d claims across %d invalidated file(s), unaffected preserved, commit: %s)\n",
						incrStats.EntitiesUpserted, incrStats.EntitiesDeleted,
						incrStats.ClaimsUpserted, incrStats.ClaimsDeleted,
						len(invalidatedFiles), commitSHA[:min(14, len(commitSHA))])
					_ = st.UpdateRepositorySyncStatus(persistCtx, tenantIDStr, repoID, commitSHA, "synced")
				}
			}
		} else {
			saveErr = st.SaveSemanticGraph(persistCtx, tenantUUID, workspaceID, repoID, revisionID, result, commitSHA)
			if saveErr == nil {
				fmt.Printf("   🧠 Semantic graph saved (%d entities, %d relationships, commit: %s)\n",
					len(result.Entities), len(result.Relationships), commitSHA[:min(14, len(commitSHA))])
				if nc, ne, pErr := st.PruneStaleGraph(persistCtx, workspaceID, repoID, revisionID); pErr != nil {
					saveErr = pErr
					fmt.Fprintf(os.Stderr, "⚠️ Could not remove outdated graph entries: %v\n", pErr)
				} else if nc > 0 || ne > 0 {
					fmt.Printf("   🧹 Removed %d relationship(s) and %d symbol(s) the previous analysis saved and this one no longer finds\n", nc, ne)
				}
				_ = st.UpdateRepositorySyncStatus(persistCtx, tenantIDStr, repoID, commitSHA, "synced")
			}
		}
		if saveErr == nil && publish {
			now, digestErr := talon.CheckoutSourceDigest(persistCtx, checkout.Root)
			currentCheckout, checkoutErr := talon.ResolveCheckout(persistCtx, checkout.Root)
			if digestErr != nil || checkoutErr != nil || currentCheckout != checkout || now != sourceDigest ||
				analyzeCommitOverrideConflicts(result.BuildContext, checkout.Root) {
				saveErr = fmt.Errorf("checkout inputs changed during indexing; retry analysis")
			} else {
				saveErr = st.PublishTalonGraph(persistCtx, tenantUUID, workspaceID, repoID, revisionID, sourceDigest)
			}
		}
		if saveErr != nil {
			// A graph that was not saved is a failed analysis: exit non-zero
			// so callers (the dashboard's repository indexing, CI) report the
			// failure instead of a successful scan with no code in it.
			fmt.Fprintf(os.Stderr, "❌ Failed to save semantic graph: %v\n", saveErr)
			if errors.Is(saveErr, context.DeadlineExceeded) {
				fmt.Fprintf(os.Stderr, "   Saving took longer than %s. Set GARUDA_PERSIST_TIMEOUT (for example 30m) and run again.\n", persistTimeout())
			}
			os.Exit(1)
		}
	}
}

func writeAnalyzeReport(path string, data []byte, fingerprint string) {
	if err := os.WriteFile(path, data, 0644); err != nil {
		fmt.Fprintf(os.Stderr, "⚠️ Failed to write JSON: %v\n", err)
		return
	}
	fmt.Printf("📄 JSON report saved to %s (Fingerprint: %s)\n", path, fingerprint)
}

func analyzeCommitOverrideConflicts(build *analyzer.BuildContext, root string) bool {
	head, err := exec.Command("git", "-C", root, "rev-parse", "HEAD").Output()
	return err != nil || strings.TrimSpace(string(head)) != build.CommitSHA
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
