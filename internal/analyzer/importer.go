// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package analyzer

import (
	"fmt"
	"go/ast"
	"go/build"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
)

// MultiModuleImporter implements types.Importer and types.ImporterFrom.
// It resolves package imports across multiple modules indexed in WorkspaceContext
// (including module-local vendor/, local replace directives, and offline GOMODCACHE
// packages), falling back to stdlib/installed packages via default toolchain importer.
// Any package that cannot be resolved offline is recorded explicitly rather than stubbed.
type MultiModuleImporter struct {
	mu              sync.RWMutex
	fset            *token.FileSet
	ws              *WorkspaceContext
	buildCtx        *build.Context
	packages        map[string]*types.Package
	inProgress      map[string]bool
	failed          map[string]error
	unresolved      map[string]string
	externalErrors  int
	fallback        types.Importer
	manifestDigest  []byte
	localCompHashes map[string]string
}

// NewMultiModuleImporter creates an authoritative cross-module type importer.
func NewMultiModuleImporter(fset *token.FileSet, ws *WorkspaceContext) *MultiModuleImporter {
	return &MultiModuleImporter{
		fset:       fset,
		ws:         ws,
		packages:   make(map[string]*types.Package),
		inProgress: make(map[string]bool),
		failed:     make(map[string]error),
		unresolved: make(map[string]string),
		fallback:   importer.Default(),
	}
}

// UnresolvedImports returns the sorted list of import paths that could not be
// resolved from workspace modules, vendor/, offline module cache, or stdlib.
func (imp *MultiModuleImporter) UnresolvedImports() []string {
	imp.mu.RLock()
	defer imp.mu.RUnlock()
	if len(imp.unresolved) == 0 {
		return nil
	}
	out := make([]string, 0, len(imp.unresolved))
	for k := range imp.unresolved {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// ExternalTypeErrors returns the number of type-checking errors encountered
// while loading external/cached packages.
func (imp *MultiModuleImporter) ExternalTypeErrors() int {
	imp.mu.RLock()
	defer imp.mu.RUnlock()
	return imp.externalErrors
}

// SetBuildContext configures the go/build.Context used to filter conditional
// files (//go:build, GOOS/GOARCH suffixes, cgo) when importing workspace packages.
func (imp *MultiModuleImporter) SetBuildContext(bctx build.Context) {
	imp.mu.Lock()
	cp := bctx
	imp.buildCtx = &cp
	imp.mu.Unlock()
}

// Import resolves a package import path.
func (imp *MultiModuleImporter) Import(path string) (*types.Package, error) {
	return imp.ImportFrom(path, "", 0)
}

func (imp *MultiModuleImporter) findExternalPackageDir(pkgPath string) (string, bool) {
	if imp.ws == nil || len(imp.ws.ExternalRoots) == 0 {
		return "", false
	}
	bestMod := ""
	bestRoot := ""
	for modPath, modRoot := range imp.ws.ExternalRoots {
		if pkgPath == modPath || strings.HasPrefix(pkgPath, modPath+"/") {
			if len(modPath) > len(bestMod) {
				bestMod = modPath
				bestRoot = modRoot
			}
		}
	}
	if bestMod == "" {
		return "", false
	}
	rel := strings.TrimPrefix(pkgPath, bestMod)
	rel = strings.TrimPrefix(rel, "/")
	candDir := bestRoot
	if rel != "" {
		candDir = filepath.Join(bestRoot, filepath.FromSlash(rel))
	}
	if info, err := os.Stat(candDir); err == nil && info.IsDir() && hasGoSourceFiles(candDir) {
		return candDir, true
	}
	return "", false
}

// ImportFrom resolves a package import path with contextual directory awareness.
func (imp *MultiModuleImporter) ImportFrom(path, srcDir string, mode types.ImportMode) (*types.Package, error) {
	imp.mu.Lock()

	// 1. Check if package is already fully resolved (or already failed) in cache
	if pkg, ok := imp.packages[path]; ok && pkg.Complete() {
		imp.mu.Unlock()
		return pkg, nil
	}
	if prevErr, ok := imp.failed[path]; ok {
		imp.mu.Unlock()
		return nil, prevErr
	}

	// 2. Cycle detection guard
	if imp.inProgress[path] {
		imp.mu.Unlock()
		return nil, fmt.Errorf("import cycle detected while loading package: %s", path)
	}

	// 3. Locate physical directory across workspace modules, vendor/, or offline replace/GOMODCACHE
	var dirPath string
	var found bool
	isExternal := false
	if imp.ws != nil {
		dirPath, found = imp.ws.PackageRoots[path]
		if !found {
			for _, mod := range imp.ws.Modules {
				vendorCandidate := filepath.Join(mod.RootPath, "vendor", filepath.FromSlash(path))
				if info, err := os.Stat(vendorCandidate); err == nil && info.IsDir() {
					dirPath = vendorCandidate
					found = true
					isExternal = true
					break
				}
			}
		}
		if !found {
			if extDir, ok := imp.findExternalPackageDir(path); ok {
				dirPath = extDir
				found = true
				isExternal = true
			}
		}
	}
	if !found {
		imp.mu.Unlock()
		// Fallback to stdlib / installed toolchain packages
		pkg, err := importFallbackSafely(imp.fallback, path)
		if err != nil {
			imp.mu.Lock()
			imp.unresolved[path] = err.Error()
			imp.failed[path] = err
			imp.mu.Unlock()
			return nil, err
		}
		if pkg != nil {
			imp.mu.Lock()
			imp.packages[path] = pkg
			imp.mu.Unlock()
		}
		return pkg, nil
	}

	imp.inProgress[path] = true
	imp.mu.Unlock()

	defer func() {
		imp.mu.Lock()
		delete(imp.inProgress, path)
		imp.mu.Unlock()
	}()

	// 3b. Try content-addressed gcexportdata disk cache (keyed by compiler version,
	// build constraints, go.mod/go.work manifest, and transitive hashes) before parsing source.
	cacheKey, cacheOK := imp.computeExportCacheKey(path, dirPath, isExternal)
	if cacheOK {
		if cachedPkg, cachedExtErrs, hit := imp.tryLoadExportCache(cacheKey, path, dirPath); hit {
			imp.mu.Lock()
			imp.packages[path] = cachedPkg
			if isExternal && cachedExtErrs > 0 {
				imp.externalErrors += cachedExtErrs
			}
			imp.mu.Unlock()
			return cachedPkg, nil
		}
	}

	// 4. Parse non-test Go source files in the target package directory
	files, pkgName, err := imp.parseWorkspacePackageFiles(dirPath)
	if err != nil {
		parseErr := fmt.Errorf("failed to parse workspace package %s at %s: %w", path, dirPath, err)
		imp.mu.Lock()
		if isExternal {
			imp.unresolved[path] = parseErr.Error()
		}
		imp.failed[path] = parseErr
		imp.mu.Unlock()
		return nil, parseErr
	}

	if len(files) == 0 {
		noFilesErr := fmt.Errorf("package %s at %s contains no buildable Go source files", path, dirPath)
		imp.mu.Lock()
		if isExternal {
			imp.unresolved[path] = noFilesErr.Error()
		}
		imp.failed[path] = noFilesErr
		imp.mu.Unlock()
		return nil, noFilesErr
	}

	// 5. Type-check package signatures & exports with multi-module importer.
	// Imported dependency packages only provide Scope/types/methods for callers;
	// skipping function bodies and intermediate AST info maps preserves full
	// exported type accuracy while avoiding redundant transitive body checking.
	pkg := types.NewPackage(path, pkgName)
	var extErrCount int
	var hasTypeErr bool
	conf := types.Config{
		Importer:         imp,
		IgnoreFuncBodies: true,
		Error: func(err error) {
			hasTypeErr = true
			if isExternal {
				extErrCount++
			}
		},
	}

	checker := types.NewChecker(&conf, imp.fset, pkg, nil)
	if err := checker.Files(files); err != nil {
		// Non-fatal: type errors during cross-module checking still produce partial types.Package,
		// while preserving incomplete external dependency error counts for AnalysisComplete.
		hasTypeErr = true
	}

	imp.mu.Lock()
	imp.packages[path] = pkg
	if isExternal && extErrCount > 0 {
		imp.externalErrors += extErrCount
	}
	imp.mu.Unlock()
	if cacheOK && !hasTypeErr {
		imp.saveExportCache(cacheKey, path, pkg, extErrCount)
	}

	return pkg, nil
}

// parseWorkspacePackageFiles reads and parses all non-test .go files in the directory
// that satisfy the active go/build.Context constraints.
func (imp *MultiModuleImporter) parseWorkspacePackageFiles(dirPath string) ([]*ast.File, string, error) {
	entries, err := os.ReadDir(dirPath)
	if err != nil {
		return nil, "", err
	}

	imp.mu.RLock()
	bctx := build.Default
	if imp.buildCtx != nil {
		bctx = *imp.buildCtx
	}
	imp.mu.RUnlock()

	var files []*ast.File
	var detectedPkgName string

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		if match, matchErr := bctx.MatchFile(dirPath, entry.Name()); matchErr == nil && !match {
			continue
		}

		filePath := filepath.Join(dirPath, entry.Name())
		src, err := os.ReadFile(filePath)
		if err != nil {
			return nil, "", err
		}

		fileAst, err := parser.ParseFile(imp.fset, filePath, src, 0)
		if err != nil {
			return nil, "", err
		}

		if detectedPkgName == "" {
			detectedPkgName = fileAst.Name.Name
		} else if fileAst.Name.Name != detectedPkgName {
			// Skip documentation or mismatching package names in the same directory
			continue
		}

		files = append(files, fileAst)
	}

	return files, detectedPkgName, nil
}

// importFallbackSafely calls the standard-library importer and converts a
// decoder panic into an error. The gc importer panics when the export data was
// written by a newer Go toolchain than the one Garuda was built with (for
// example a repository whose go.mod requires a newer Go). Analysis must fail
// closed for that package, not crash the whole run.
func importFallbackSafely(fallback types.Importer, path string) (pkg *types.Package, err error) {
	defer func() {
		if r := recover(); r != nil {
			pkg = nil
			err = fmt.Errorf("cannot load %q from the Go toolchain: %v (Garuda was built with %s; "+
				"build Garuda with the Go version this repository requires)", path, r, runtime.Version())
		}
	}()
	return fallback.Import(path)
}
