// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

// Package diff parses unified git diffs (working tree, staged index, revision
// ranges, or explicit file lists) into file paths and modified line spans, and
// maps those line spans to exact AST entities and packages in the Garuda graph.
package diff

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/myshra777-ai/garuda/internal/analyzer"
)

// LineRange represents a 1-indexed inclusive [Start, End] span of modified lines
// in the new version of a file.
type LineRange struct {
	Start int `json:"start"`
	End   int `json:"end"`
}

// Overlaps returns true if [r.Start, r.End] overlaps [lineStart, lineEnd].
func (r LineRange) Overlaps(lineStart, lineEnd int) bool {
	if lineEnd < lineStart {
		lineEnd = lineStart
	}
	return r.Start <= lineEnd && r.End >= lineStart
}

// FileDelta represents a modified file and its changed line spans.
type FileDelta struct {
	FilePath     string      `json:"file_path"`
	OldFilePath  string      `json:"old_file_path,omitempty"`
	Status       string      `json:"status"` // "M", "A", "D", "R", "U"
	AddedLines   int         `json:"added_lines"`
	DeletedLines int         `json:"deleted_lines"`
	Hunks        []LineRange `json:"hunks"`
	// AddedImports are the import paths written on lines this diff adds
	// (Go, Python, TypeScript/JavaScript), so an import violation can be
	// told apart from an import that was already there.
	AddedImports []string `json:"added_imports,omitempty"`
}

// TouchedEntity represents an AST entity whose source span overlaps a diff hunk
// or resides in a modified file.
type TouchedEntity struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Kind      string    `json:"kind"`
	Package   string    `json:"package"`
	FilePath  string    `json:"file_path"`
	LineStart int       `json:"line_start"`
	LineEnd   int       `json:"line_end"`
	ExactHunk bool      `json:"exact_hunk"` // true if overlapped a modified line hunk directly
}

// TargetResolution holds the complete set of files, entities, and packages
// affected by a git diff or file list.
// TouchedScope is an alias for TargetResolution for compatibility with Talon guard gates.
type TouchedScope = TargetResolution

type TargetResolution struct {
	Mode            string          `json:"mode"` // "staged", "diff", "working_tree", "files"
	Revision        string          `json:"revision,omitempty"`
	Deltas          []FileDelta     `json:"deltas"`
	TouchedEntities []TouchedEntity `json:"touched_entities"`
	TouchedPackages []string        `json:"touched_packages"`
	TouchedFiles    []string        `json:"touched_files"`
	// ResolvedFiles lists the changed files that matched at least one entity
	// in the indexed graph. A changed source file missing from this list was
	// not analyzed (new since the last index, or outside the indexed tree).
	ResolvedFiles []string `json:"resolved_files"`
	// AddedImports is the union of the deltas' AddedImports, sorted. It is
	// nil when the target came from a file list rather than a diff.
	AddedImports []string `json:"added_imports,omitempty"`
}

var hunkHeaderRe = regexp.MustCompile(`^@@\s+-[0-9]+(?:,[0-9]+)?\s+\+([0-9]+)(?:,([0-9]+))?\s+@@`)

// ParseUnifiedDiff parses the output of `git diff --unified=0` into FileDeltas.
func ParseUnifiedDiff(raw string) []FileDelta {
	var deltas []FileDelta
	var current *FileDelta

	scanner := bufio.NewScanner(strings.NewReader(raw))
	scanner.Buffer(make([]byte, 1024*1024), 4*1024*1024)

	flush := func() {
		if current != nil && current.FilePath != "" {
			deltas = append(deltas, *current)
		}
		current = nil
	}

	for scanner.Scan() {
		line := scanner.Text()
		switch {
		case strings.HasPrefix(line, "diff --git "):
			flush()
			current = &FileDelta{Status: "M"}
		case strings.HasPrefix(line, "new file mode"):
			if current != nil {
				current.Status = "A"
			}
		case strings.HasPrefix(line, "deleted file mode"):
			if current != nil {
				current.Status = "D"
			}
		case strings.HasPrefix(line, "rename from "):
			if current == nil {
				current = &FileDelta{Status: "R"}
			} else {
				current.Status = "R"
			}
			oldP := filepath.ToSlash(strings.TrimSpace(strings.TrimPrefix(line, "rename from ")))
			current.OldFilePath = oldP
			if current.FilePath == "" {
				current.FilePath = oldP
			}
		case strings.HasPrefix(line, "rename to "):
			if current == nil {
				current = &FileDelta{Status: "R"}
			} else {
				current.Status = "R"
			}
			current.FilePath = filepath.ToSlash(strings.TrimSpace(strings.TrimPrefix(line, "rename to ")))
		case strings.HasPrefix(line, "+++ "):
			if current == nil {
				current = &FileDelta{Status: "M"}
			}
			target := strings.TrimSpace(strings.TrimPrefix(line, "+++ "))
			if target == "/dev/null" {
				current.Status = "D"
				continue
			}
			target = strings.TrimPrefix(target, "b/")
			current.FilePath = filepath.ToSlash(target)
		case strings.HasPrefix(line, "--- "):
			if current != nil && current.FilePath == "" {
				src := strings.TrimSpace(strings.TrimPrefix(line, "--- "))
				if src != "/dev/null" {
					current.FilePath = filepath.ToSlash(strings.TrimPrefix(src, "a/"))
				}
			}
		case strings.HasPrefix(line, "@@ "):
			if current == nil {
				continue
			}
			if m := hunkHeaderRe.FindStringSubmatch(line); m != nil {
				start, _ := strconv.Atoi(m[1])
				count := 1
				if m[2] != "" {
					count, _ = strconv.Atoi(m[2])
				}
				if count <= 0 {
					// Pure deletion at line `start` — anchor a 1-line span at start
					if start <= 0 {
						start = 1
					}
					current.Hunks = append(current.Hunks, LineRange{Start: start, End: start})
				} else {
					current.Hunks = append(current.Hunks, LineRange{
						Start: start,
						End:   start + count - 1,
					})
				}
			}
		case strings.HasPrefix(line, "+") && !strings.HasPrefix(line, "+++"):
			if current != nil {
				current.AddedLines++
				if imp := importPathOnLine(current.FilePath, line[1:]); imp != "" {
					current.AddedImports = append(current.AddedImports, imp)
				}
			}
		case strings.HasPrefix(line, "-") && !strings.HasPrefix(line, "---"):
			if current != nil {
				current.DeletedLines++
			}
		}
	}
	flush()
	return deltas
}

// ErrInvalidPath is returned when a diff or explicit file path escapes or
// cannot be confined within the repository root.
var ErrInvalidPath = errors.New("invalid repository path")

// validateRepoRelativePath ensures rawPath resolves to a clean, slash-separated
// path strictly local to repoRoot (rejecting empty values, NUL bytes, leading
// slashes, backslash traversal, and ".." path elements).
func validateRepoRelativePath(repoRoot, rawPath string) (string, error) {
	p := strings.TrimSpace(rawPath)
	if p == "" {
		return "", fmt.Errorf("%w: empty path", ErrInvalidPath)
	}
	if strings.ContainsRune(p, 0) {
		return "", fmt.Errorf("%w: NUL byte in %q", ErrInvalidPath, rawPath)
	}
	slashed := strings.ReplaceAll(p, "\\", "/")
	if filepath.IsAbs(p) {
		if strings.TrimSpace(repoRoot) == "" {
			return "", fmt.Errorf("%w: absolute path %q without repository root", ErrInvalidPath, rawPath)
		}
		absRoot, err := filepath.Abs(repoRoot)
		if err != nil {
			return "", fmt.Errorf("%w: resolve repository root: %v", ErrInvalidPath, err)
		}
		absRoot = filepath.Clean(absRoot)
		rel, relErr := filepath.Rel(absRoot, filepath.Clean(p))
		if relErr != nil || !filepath.IsLocal(rel) || strings.Contains(rel, "..") {
			if realRoot, rErr := filepath.EvalSymlinks(absRoot); rErr == nil && realRoot != absRoot {
				relReal, relRealErr := filepath.Rel(realRoot, filepath.Clean(p))
				if relRealErr == nil && filepath.IsLocal(relReal) && !strings.Contains(relReal, "..") {
					rel = relReal
					relErr = nil
				}
			}
			if relErr != nil || !filepath.IsLocal(rel) || strings.Contains(rel, "..") {
				return "", fmt.Errorf("%w: %q escapes repository root", ErrInvalidPath, rawPath)
			}
		}
		slashed = filepath.ToSlash(rel)
	}
	if strings.HasPrefix(slashed, "/") {
		return "", fmt.Errorf("%w: %q escapes repository root", ErrInvalidPath, rawPath)
	}
	for _, seg := range strings.Split(slashed, "/") {
		if seg == ".." {
			return "", fmt.Errorf("%w: %q contains parent traversal", ErrInvalidPath, rawPath)
		}
	}
	clean := filepath.ToSlash(filepath.Clean(filepath.FromSlash(strings.TrimPrefix(slashed, "./"))))
	if clean == "." || clean == "" {
		return "", fmt.Errorf("%w: %q does not name a file", ErrInvalidPath, rawPath)
	}
	osRel := filepath.FromSlash(clean)
	if !filepath.IsLocal(osRel) || strings.Contains(clean, "..") {
		return "", fmt.Errorf("%w: %q is not local to repository root", ErrInvalidPath, rawPath)
	}
	return clean, nil
}

// verifyDeletedFileAbsent checks whether cleanRel (already validated as a
// repository-local path) is absent within rootFS. Symlink escapes and non-ENOENT
// filesystem errors return ErrInvalidPath rather than reporting absence.
func verifyDeletedFileAbsent(rootFS *os.Root, cleanRel string) (bool, error) {
	osRel := filepath.FromSlash(cleanRel)
	if !filepath.IsLocal(osRel) || strings.Contains(cleanRel, "..") {
		return false, fmt.Errorf("%w: %q escapes repository root", ErrInvalidPath, cleanRel)
	}
	if _, statErr := rootFS.Stat(osRel); statErr != nil {
		if errors.Is(statErr, os.ErrNotExist) {
			return true, nil
		}
		return false, fmt.Errorf("%w: verify deleted file %q within repository root: %v", ErrInvalidPath, cleanRel, statErr)
	}
	return false, nil
}

// CollectGitDeltas runs git in repoDir to collect FileDeltas according to options:
//   - staged=true: `git diff --cached --unified=0`
//   - rev!="":     `git diff --unified=0 <rev>`
//   - files!=nil:  explicit file list (whole-file line ranges)
//   - default:     working tree (`git diff HEAD --unified=0` + untracked files)
func CollectGitDeltas(repoDir string, staged bool, rev string, explicitFiles []string) (string, []FileDelta, error) {
	if len(explicitFiles) > 0 {
		deltas := make([]FileDelta, 0, len(explicitFiles))
		for _, f := range explicitFiles {
			if strings.TrimSpace(f) == "" {
				continue
			}
			clean, err := validateRepoRelativePath(repoDir, f)
			if err != nil {
				return "files", nil, err
			}
			deltas = append(deltas, FileDelta{
				FilePath: clean,
				Status:   "M",
				Hunks:    []LineRange{{Start: 1, End: 1_000_000}},
			})
		}
		return "files", deltas, nil
	}

	if staged {
		out, err := exec.Command("git", "-C", repoDir, "diff", "--cached", "--unified=0", "--no-color", "--no-ext-diff", "--").Output()
		if err != nil {
			return "staged", nil, fmt.Errorf("git diff --cached: %w", err)
		}
		return "staged", ParseUnifiedDiff(string(out)), nil
	}

	if rev != "" {
		if strings.HasPrefix(rev, "-") {
			return "diff", nil, fmt.Errorf("invalid Git revision %q", rev)
		}
		out, err := exec.Command("git", "-C", repoDir, "diff", "--unified=0", "--no-color", "--no-ext-diff", rev, "--").Output()
		if err != nil {
			return "diff", nil, fmt.Errorf("git diff %s: %w", rev, err)
		}
		return "diff", ParseUnifiedDiff(string(out)), nil
	}

	// Verify repoDir is inside a valid Git working tree (fails closed outside a repository,
	// while succeeding in both committed and unborn `git init` repositories).
	if revOut, revErr := exec.Command("git", "-C", repoDir, "rev-parse", "--is-inside-work-tree").CombinedOutput(); revErr != nil || strings.TrimSpace(string(revOut)) != "true" {
		return "working_tree", nil, fmt.Errorf("git rev-parse --is-inside-work-tree in %s: %w (%s)", repoDir, revErr, strings.TrimSpace(string(revOut)))
	}

	// Default: working tree relative to HEAD (plus untracked source files)
	out, err := exec.Command("git", "-C", repoDir, "diff", "HEAD", "--unified=0", "--no-color", "--no-ext-diff", "--").Output()
	if err != nil {
		// Fallback when repo has no commits yet (unborn HEAD)
		var fallbackErr error
		out, fallbackErr = exec.Command("git", "-C", repoDir, "diff", "--unified=0", "--no-color", "--no-ext-diff", "--").Output()
		if fallbackErr != nil {
			return "working_tree", nil, fmt.Errorf("git diff working tree: %w", fallbackErr)
		}
	}
	deltas := ParseUnifiedDiff(string(out))
	seen := make(map[string]bool, len(deltas))
	for _, d := range deltas {
		seen[d.FilePath] = true
	}

	// Also include untracked source files from `git ls-files --others --exclude-standard`
	if untrackedOut, uErr := exec.Command("git", "-C", repoDir, "ls-files", "--others", "--exclude-standard").Output(); uErr == nil {
		for _, line := range strings.Split(string(untrackedOut), "\n") {
			p := filepath.ToSlash(strings.TrimSpace(line))
			if p == "" || seen[p] || !isSupportedSourceFile(p) {
				continue
			}
			seen[p] = true
			deltas = append(deltas, FileDelta{
				FilePath: p,
				Status:   "A",
				Hunks:    []LineRange{{Start: 1, End: 1_000_000}},
			})
		}
	}

	return "working_tree", deltas, nil
}

// HasSourceFileDeltas returns true if at least one FileDelta touches a supported
// source code file (.go, .py, .ts, .tsx, .js, .jsx, .mjs, .cjs).
func HasSourceFileDeltas(deltas []FileDelta) bool {
	for _, d := range deltas {
		if isSupportedSourceFile(d.FilePath) {
			return true
		}
	}
	return false
}

func isSupportedSourceFile(p string) bool {
	ext := strings.ToLower(filepath.Ext(p))
	switch ext {
	case ".go", ".py", ".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs":
		return true
	default:
		return false
	}
}

// HasConfigOrDependencyDeltas reports whether deltas modify a language manifest,
// workspace config, lockfile, or build/policy configuration that can alter global resolution.
func HasConfigOrDependencyDeltas(deltas []FileDelta) bool {
	for _, d := range deltas {
		for _, p := range []string{d.FilePath, d.OldFilePath} {
			if p == "" {
				continue
			}
			norm := filepath.ToSlash(p)
			base := strings.ToLower(filepath.Base(norm))
			switch base {
			case "go.mod", "go.sum", "go.work", "go.work.sum",
				"pyproject.toml", "setup.py", "setup.cfg", "poetry.lock",
				"package.json", "tsconfig.json", "jsconfig.json",
				"pnpm-lock.yaml", "yarn.lock", "package-lock.json",
				".garudarules":
				return true
			}
			if strings.HasPrefix(base, "requirements") && strings.HasSuffix(base, ".txt") {
				return true
			}
			if strings.HasPrefix(norm, "policies/") && (strings.HasSuffix(base, ".yaml") || strings.HasSuffix(base, ".yml")) {
				return true
			}
		}
	}
	return false
}

// ResolveTouchedEntities maps FileDeltas to persisted entities and packages in PostgreSQL.
func ResolveTouchedEntities(
	ctx context.Context,
	pool *pgxpool.Pool,
	workspaceID uuid.UUID,
	repoRoot string,
	mode, rev string,
	deltas []FileDelta,
) (*TargetResolution, error) {
	return resolveTouchedEntities(ctx, pool, uuid.Nil, workspaceID, uuid.Nil, repoRoot, mode, rev, deltas)
}

// ResolveRepositoryTouchedEntities resolves changes within an already validated
// repository publication. Indexed paths outside that checkout are never matched.
func ResolveRepositoryTouchedEntities(
	ctx context.Context, pool *pgxpool.Pool, tenantID, workspaceID, repositoryID uuid.UUID,
	repoRoot, mode, rev string, deltas []FileDelta,
) (*TargetResolution, error) {
	if tenantID == uuid.Nil || workspaceID == uuid.Nil || repositoryID == uuid.Nil {
		return nil, fmt.Errorf("repository evidence scope is incomplete")
	}
	return resolveTouchedEntities(ctx, pool, tenantID, workspaceID, repositoryID, repoRoot, mode, rev, deltas)
}

func resolveTouchedEntities(
	ctx context.Context, pool *pgxpool.Pool, tenantID, workspaceID, repositoryID uuid.UUID,
	repoRoot, mode, rev string, deltas []FileDelta,
) (*TargetResolution, error) {
	res := &TargetResolution{
		Mode:     mode,
		Revision: rev,
		Deltas:   deltas,
	}
	if len(deltas) == 0 {
		return res, nil
	}

	fileSet := make(map[string]FileDelta, len(deltas))
	normalizedDeltas := make([]FileDelta, len(deltas))
	for i, d := range deltas {
		clean, pErr := validateRepoRelativePath(repoRoot, d.FilePath)
		if pErr != nil {
			return nil, pErr
		}
		d.FilePath = clean
		if d.OldFilePath != "" {
			cleanOld, oldErr := validateRepoRelativePath(repoRoot, d.OldFilePath)
			if oldErr != nil {
				return nil, oldErr
			}
			d.OldFilePath = cleanOld
		}
		normalizedDeltas[i] = d
		fileSet[clean] = d
		res.TouchedFiles = append(res.TouchedFiles, clean)
	}
	deltas = normalizedDeltas
	res.Deltas = deltas
	sort.Strings(res.TouchedFiles)

	query := `
		SELECT id, name, kind, COALESCE(package, ''), COALESCE(file_path, ''),
		       COALESCE(line_start, COALESCE(line, 0)),
		       COALESCE(line_end, COALESCE(line, 0))
		FROM entities
		WHERE workspace_id = $1
		  AND kind != 'external'
		  AND file_path IS NOT NULL
		  AND file_path != ''`
	args := []any{workspaceID}
	if repositoryID != uuid.Nil {
		query += " AND tenant_id = $2 AND repository_id = $3"
		args = append(args, tenantID, repositoryID)
	}
	rows, err := pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query workspace entities for diff mapping: %w", err)
	}
	defer rows.Close()

	pkgSet := make(map[string]bool)
	resolvedSet := make(map[string]bool)
	var exactMatches []TouchedEntity
	var fileMatches []TouchedEntity

	absRoot, _ := filepath.Abs(repoRoot)

	for rows.Next() {
		var id uuid.UUID
		var name, kind, pkg, fp string
		var lStart, lEnd int
		if err := rows.Scan(&id, &name, &kind, &pkg, &fp, &lStart, &lEnd); err != nil {
			return nil, fmt.Errorf("scan indexed diff entity: %w", err)
		}

		var delta FileDelta
		var matchedFile bool
		if repositoryID == uuid.Nil {
			delta, matchedFile = matchFileDelta(fp, absRoot, fileSet)
		} else {
			relative := fp
			if filepath.IsAbs(relative) {
				relative, err = filepath.Rel(absRoot, relative)
			}
			if err == nil && filepath.IsLocal(relative) {
				delta, matchedFile = fileSet[filepath.ToSlash(filepath.Clean(relative))]
			}
		}
		if !matchedFile {
			continue
		}
		resolvedSet[filepath.ToSlash(strings.TrimPrefix(delta.FilePath, "./"))] = true
		if pkg != "" {
			pkgSet[pkg] = true
		}
		if lEnd < lStart {
			lEnd = lStart
		}

		overlapsHunk := false
		if len(delta.Hunks) == 0 {
			overlapsHunk = true
		} else {
			for _, h := range delta.Hunks {
				if h.Overlaps(lStart, lEnd) {
					overlapsHunk = true
					break
				}
			}
		}

		te := TouchedEntity{
			ID:        id,
			Name:      name,
			Kind:      kind,
			Package:   pkg,
			FilePath:  fp,
			LineStart: lStart,
			LineEnd:   lEnd,
			ExactHunk: overlapsHunk,
		}
		if overlapsHunk && kind != "package" && kind != "file" && kind != "module" {
			exactMatches = append(exactMatches, te)
		} else {
			fileMatches = append(fileMatches, te)
		}
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read indexed diff entities: %w", err)
	}

	// Prefer exact hunk-overlapping symbols; if a diff modified top-level imports
	// or comments outside any function span, fall back to all symbols in the touched file.
	if len(exactMatches) > 0 {
		res.TouchedEntities = exactMatches
	} else {
		res.TouchedEntities = fileMatches
	}

	sort.Slice(res.TouchedEntities, func(i, j int) bool {
		if res.TouchedEntities[i].FilePath != res.TouchedEntities[j].FilePath {
			return res.TouchedEntities[i].FilePath < res.TouchedEntities[j].FilePath
		}
		return res.TouchedEntities[i].LineStart < res.TouchedEntities[j].LineStart
	})

	// Include package directories for touched source files that declare no
	// functions/types (e.g. import-only files), so package-level IMPORTS
	// violations in that directory are always classified as Net-New.
	for _, tf := range res.TouchedFiles {
		switch strings.ToLower(filepath.Ext(tf)) {
		case ".go", ".py", ".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs", ".java":
			dir := filepath.ToSlash(filepath.Dir(strings.TrimPrefix(tf, "./")))
			if dir != "" && dir != "." {
				pkgSet[dir] = true
				if base := filepath.Base(dir); base != "" && base != "." {
					pkgSet[base] = true
				}
			}
		}
	}

	for pkg := range pkgSet {
		res.TouchedPackages = append(res.TouchedPackages, pkg)
	}
	sort.Strings(res.TouchedPackages)

	if res.Mode != "files" {
		added := map[string]bool{}
		for _, d := range res.Deltas {
			for _, imp := range d.AddedImports {
				added[imp] = true
			}
		}
		res.AddedImports = make([]string, 0, len(added))
		for imp := range added {
			res.AddedImports = append(res.AddedImports, imp)
		}
		sort.Strings(res.AddedImports)
	}

	for f := range resolvedSet {
		res.ResolvedFiles = append(res.ResolvedFiles, f)
	}
	// A cleanly deleted source file has 0 remaining entities after PruneStaleGraph;
	// if it is absent on disk and has no stale DB entities left, count it as resolved.
	// Use os.OpenRoot so filesystem checks remain strictly contained within absRoot
	// (including rejecting symlinks escaping the repository root).
	var rootFS *os.Root
	defer func() {
		if rootFS != nil {
			_ = rootFS.Close()
		}
	}()
	for _, d := range deltas {
		if d.Status != "D" || !isSupportedSourceFile(d.FilePath) {
			continue
		}
		clean := d.FilePath
		if resolvedSet[clean] {
			continue
		}
		if absRoot != "" {
			if rootFS == nil {
				var rootErr error
				rootFS, rootErr = os.OpenRoot(absRoot)
				if rootErr != nil {
					return nil, fmt.Errorf("open repository root %q: %w", repoRoot, rootErr)
				}
			}
			absent, checkErr := verifyDeletedFileAbsent(rootFS, clean)
			if checkErr != nil {
				return nil, checkErr
			}
			if absent {
				resolvedSet[clean] = true
				res.ResolvedFiles = append(res.ResolvedFiles, clean)
			}
		}
	}
	sort.Strings(res.ResolvedFiles)

	return res, nil
}

// MatchAnalyzerEntities filters an in-memory analyzer.Result against FileDeltas.
func MatchAnalyzerEntities(entities []analyzer.Entity, repoRoot string, deltas []FileDelta) []analyzer.Entity {
	if len(deltas) == 0 {
		return nil
	}
	fileSet := make(map[string]FileDelta, len(deltas))
	for _, d := range deltas {
		clean := filepath.ToSlash(strings.TrimPrefix(d.FilePath, "./"))
		fileSet[clean] = d
	}
	absRoot, _ := filepath.Abs(repoRoot)

	var matched []analyzer.Entity
	for _, e := range entities {
		delta, ok := matchFileDelta(e.File, absRoot, fileSet)
		if !ok {
			continue
		}
		lStart := e.LineStart
		if lStart == 0 {
			lStart = e.Line
		}
		lEnd := e.LineEnd
		if lEnd < lStart {
			lEnd = lStart
		}
		if len(delta.Hunks) == 0 {
			matched = append(matched, e)
			continue
		}
		for _, h := range delta.Hunks {
			if h.Overlaps(lStart, lEnd) {
				matched = append(matched, e)
				break
			}
		}
	}
	return matched
}

func matchFileDelta(entityFilePath, absRoot string, fileSet map[string]FileDelta) (FileDelta, bool) {
	norm := filepath.ToSlash(entityFilePath)
	if absRoot != "" {
		if rel, err := filepath.Rel(absRoot, entityFilePath); err == nil && !strings.HasPrefix(rel, "..") {
			norm = filepath.ToSlash(rel)
		}
	}
	norm = strings.TrimPrefix(norm, "./")
	if d, ok := fileSet[norm]; ok {
		return d, true
	}
	// Suffix match when entityFilePath is absolute and repoRoot differs
	for relPath, d := range fileSet {
		if strings.HasSuffix(norm, "/"+relPath) || norm == relPath {
			return d, true
		}
	}
	return FileDelta{}, false
}

var (
	goImportLineRe = regexp.MustCompile(`^\s*(?:import\s+)?(?:[A-Za-z_.][A-Za-z0-9_]*\s+)?"([^"\s]+)"\s*(?://.*)?$`)
	pyImportLineRe = regexp.MustCompile(`^\s*(?:from\s+([A-Za-z0-9_.]+)\s+import\b|import\s+([A-Za-z0-9_.]+))`)
	jsImportLineRe = regexp.MustCompile(`(?:\bfrom\s+|\bimport\s+|\brequire\(\s*|\bimport\(\s*)['"]([^'"]+)['"]`)
)

// importPathOnLine returns the import path an added source line declares, or
// "" when the line is not an import. Go import blocks put each path on its own
// line ("\t\"pkg/path\"" or "\talias \"pkg/path\""), which the Go pattern
// accepts only in .go files; a trailing comma (a string literal in a slice)
// does not match.
func importPathOnLine(filePath, line string) string {
	switch strings.ToLower(filepath.Ext(filePath)) {
	case ".go":
		if m := goImportLineRe.FindStringSubmatch(line); m != nil {
			return m[1]
		}
	case ".py":
		if m := pyImportLineRe.FindStringSubmatch(line); m != nil {
			if m[1] != "" {
				return m[1]
			}
			return m[2]
		}
	case ".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs":
		if m := jsImportLineRe.FindStringSubmatch(line); m != nil {
			return m[1]
		}
	}
	return ""
}

// AddedImportSet returns the diff's added imports as a set for a policy
// scope filter, or nil when imports were not tracked (nil resolution or a
// file list).
func AddedImportSet(res *TargetResolution) map[string]bool {
	if res == nil || res.AddedImports == nil {
		return nil
	}
	set := make(map[string]bool, len(res.AddedImports))
	for _, imp := range res.AddedImports {
		set[imp] = true
	}
	return set
}
