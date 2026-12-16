// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package analyzer

import (
	"context"
	"crypto/sha256"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

// WorkspaceAnalysisOptions configures workspace analysis parameters.
type WorkspaceAnalysisOptions struct {
	TenantID      uuid.UUID
	WorkspaceName string
	Cache         PackageCache
	BuildTarget   *BuildTargetSpec
}

// AnalyzeWorkspace orchestrates analysis with default options.
func AnalyzeWorkspace(ctx context.Context, ws *WorkspaceContext) (*Result, error) {
	return AnalyzeWorkspaceWithOptions(ctx, ws, WorkspaceAnalysisOptions{})
}

// AnalyzeWorkspaceWithOptions orchestrates full AST parsing, go/build constraint filtering,
// cross-module type checking, and semantic relationship extraction with incremental caching support.
func AnalyzeWorkspaceWithOptions(ctx context.Context, ws *WorkspaceContext, opts WorkspaceAnalysisOptions) (*Result, error) {
	if ws == nil || len(ws.Modules) == 0 {
		return nil, fmt.Errorf("cannot analyze empty workspace context")
	}

	buildCtx := ResolveBuildContext(ws.RootPath, "go", opts.WorkspaceName, opts.BuildTarget)
	goBuildCtx := buildCtx.NewGoBuildContext()

	fset := token.NewFileSet()
	imp := NewMultiModuleImporter(fset, ws)
	imp.SetBuildContext(goBuildCtx)

	result := &Result{
		Source:        ws.RootPath,
		AnalyzedAt:    time.Now().UTC(),
		Entities:      make([]Entity, 0),
		Relationships: make([]Relationship, 0),
		Stats:         Stats{},
		BuildContext:  buildCtx,
	}

	packageFiles := make(map[string][]*ast.File)
	packageHashes := make(map[string][]byte)
	repoHasher := sha256.New()
	// Bind target platform, CGO state, and build tags into the graph fingerprint
	// so two builds of the same repo with different build constraints produce distinct fingerprints.
	repoHasher.Write(fmt.Appendf(nil, "build:%s/%s:cgo=%t:tags=%s:",
		buildCtx.TargetOS, buildCtx.TargetArch, buildCtx.CGOEnabled, strings.Join(buildCtx.BuildTags, ",")))

	var sortedPkgPaths []string
	for pkgPath := range ws.PackageRoots {
		sortedPkgPaths = append(sortedPkgPaths, pkgPath)
	}
	sort.Strings(sortedPkgPaths)

	rawHashes := make(map[string][]byte, len(sortedPkgPaths))
	rawImports := make(map[string][]string, len(sortedPkgPaths))
	manifestDigest := computeWorkspaceManifestHash(ws)
	buildSuffix := fmt.Sprintf("|%s/%s|cgo=%t|tags=%s",
		buildCtx.TargetOS, buildCtx.TargetArch, buildCtx.CGOEnabled, strings.Join(buildCtx.BuildTags, ","))
	// Cached package data carries absolute file paths, so cache entries stay
	// bound to this checkout's root; the graph fingerprint must not be.
	rootSalt := []byte("|root=" + filepath.Clean(ws.RootPath))
	packageCacheKey := func(compositeHash []byte) []byte {
		sum := sha256.Sum256(append(append([]byte(nil), compositeHash...), rootSalt...))
		return sum[:]
	}

	for _, pkgPath := range sortedPkgPaths {
		dirPath := ws.PackageRoots[pkgPath]
		rawTreeHash, err := ComputePackageTreeHash(dirPath)
		if err != nil {
			return nil, fmt.Errorf("failed to compute tree hash for %s: %w", pkgPath, err)
		}
		rawHashes[pkgPath] = rawTreeHash
		rawImports[pkgPath] = scanLocalGoPackageImports(dirPath, &goBuildCtx, ws)
	}

	// Compute deterministic, dependency-aware composite hashes so editing package B
	// automatically invalidates every package A importing B (handles signatures,
	// shared interfaces, moved symbols, and changed imports).
	compositeMemo := make(map[string][]byte, len(sortedPkgPaths))
	visiting := make(map[string]bool, len(sortedPkgPaths))
	var computeCompositeHash func(pkgPath string) []byte
	computeCompositeHash = func(pkgPath string) []byte {
		if h, ok := compositeMemo[pkgPath]; ok {
			return h
		}
		if visiting[pkgPath] {
			return rawHashes[pkgPath]
		}
		visiting[pkgPath] = true
		defer delete(visiting, pkgPath)

		h := sha256.New()
		h.Write(rawHashes[pkgPath])
		h.Write(manifestDigest)
		h.Write([]byte(buildSuffix))
		deps := append([]string(nil), rawImports[pkgPath]...)
		sort.Strings(deps)
		for _, dep := range deps {
			h.Write([]byte("|dep:" + dep + ":"))
			if _, exists := rawHashes[dep]; exists {
				h.Write(computeCompositeHash(dep))
			}
		}
		sum := h.Sum(nil)
		compositeMemo[pkgPath] = sum
		return sum
	}

	var packagesToParse []string
	cachedActiveFiles := 0
	cachedPackages := 0
	parsedPackages := 0
	cachedPkgImports := make(map[string]map[string]bool)
	cachedTyped := make(map[string]bool)
	var cachedUnresolved []string
	var invalidatedFiles []string
	// Type and syntax errors are recorded, not fatal: the graph is built
	// from what parsed, and AnalysisComplete reports that it is partial.
	typeErrors := 0
	var typeDiagnostics []string
	const maxRecordedDiagnostics = 25

	skippedCount := 0
	var skippedSample []string
	generatedFiles := make(map[string]bool)
	const maxSkippedSample = 12

	for _, pkgPath := range sortedPkgPaths {
		treeHash := computeCompositeHash(pkgPath)
		packageHashes[pkgPath] = treeHash

		repoHasher.Write(fmt.Appendf(nil, "%s:%x:", pkgPath, treeHash))

		var cacheHit bool
		if opts.Cache != nil {
			cached, hit, err := opts.Cache.GetPackage(ctx, opts.TenantID, pkgPath, packageCacheKey(treeHash))
			if err == nil && hit && cached != nil && cached.ActiveFiles > 0 {
				cachedPackages++
				cachedActiveFiles += cached.ActiveFiles
				result.Entities = append(result.Entities, cached.Entities...)
				result.Relationships = append(result.Relationships, cached.Relationships...)
				if len(cached.PackageImports) > 0 {
					impSet := make(map[string]bool, len(cached.PackageImports))
					for _, im := range cached.PackageImports {
						impSet[im] = true
					}
					cachedPkgImports[pkgPath] = impSet
				}
				if cached.Typed {
					cachedTyped[pkgPath] = true
				}
				typeErrors += cached.TypeErrors
				for _, td := range cached.TypeDiagnostics {
					if len(typeDiagnostics) < maxRecordedDiagnostics {
						typeDiagnostics = append(typeDiagnostics, td)
					}
				}
				cachedUnresolved = append(cachedUnresolved, cached.UnresolvedImports...)
				for _, gf := range cached.GeneratedFiles {
					generatedFiles[gf] = true
				}
				cacheHit = true
			}
		}

		if !cacheHit {
			parsedPackages++
			packagesToParse = append(packagesToParse, pkgPath)
		}
	}

	// Bind exact manifest and transitive workspace hashes into MultiModuleImporter
	// so gcexportdata caching invalidates accurately across edits and go.mod/go.work updates.
	imp.SetLocalCompositeHashes(manifestDigest, packageHashes)

	for _, pkgPath := range packagesToParse {
		dirPath := ws.PackageRoots[pkgPath]
		entries, err := os.ReadDir(dirPath)
		if err != nil {
			return nil, fmt.Errorf("failed to read package dir %s: %w", dirPath, err)
		}

		var goFileNames []string
		for _, entry := range entries {
			if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".go") && !strings.HasSuffix(entry.Name(), "_test.go") {
				// Enforce go/build constraints (//go:build, // +build, GOOS/GOARCH filename suffixes, cgo)
				match, matchErr := goBuildCtx.MatchFile(dirPath, entry.Name())
				if matchErr == nil && !match {
					skippedCount++
					if len(skippedSample) < maxSkippedSample {
						relPath := entry.Name()
						if rel, rErr := filepath.Rel(ws.RootPath, filepath.Join(dirPath, entry.Name())); rErr == nil {
							relPath = filepath.ToSlash(rel)
						}
						skippedSample = append(skippedSample, relPath)
					}
					continue
				}
				goFileNames = append(goFileNames, entry.Name())
			}
		}
		sort.Strings(goFileNames)

		var parsedFiles []*ast.File
		for _, name := range goFileNames {
			filePath := filepath.Join(dirPath, name)
			content, err := os.ReadFile(filePath)
			if err != nil {
				return nil, fmt.Errorf("failed to read source file %s: %w", filePath, err)
			}

			fileAst, err := parser.ParseFile(fset, filePath, content, parser.ParseComments)
			if err != nil {
				// One file the parser rejects (for example syntax newer than
				// the Go version Garuda was built with, such as methods with
				// type parameters) must not stop the whole repository. The
				// parser recovers and returns the rest of the file; keep it
				// and record the error. A file it cannot recover is skipped.
				typeErrors++
				if len(typeDiagnostics) < maxRecordedDiagnostics {
					typeDiagnostics = append(typeDiagnostics, "syntax: "+err.Error())
				}
				if fileAst == nil || fileAst.Name == nil {
					continue
				}
			}
			parsedFiles = append(parsedFiles, fileAst)
			invalidatedFiles = append(invalidatedFiles, filePath)
			if ast.IsGenerated(fileAst) || IsGeneratedPath(filePath) {
				generatedFiles[filePath] = true
			}
			result.Stats.Files++
		}

		if len(parsedFiles) > 0 {
			packageFiles[pkgPath] = parsedFiles
		}
	}

	// Graph fingerprint is derived deterministically from build context and package tree hashes (identical across cold & warm cached runs)
	result.Fingerprint = fmt.Sprintf("%x", repoHasher.Sum(nil))
	buildCtx.ActiveFilesCount = result.Stats.Files + cachedActiveFiles
	buildCtx.SkippedByBuildTagsCount = skippedCount
	buildCtx.SkippedFilesSample = skippedSample
	buildCtx.GraphFingerprint = result.Fingerprint
	buildCtx.ReceiptHash = buildCtx.ComputeReceiptHash()
	buildCtx.ReproduceCommand = buildCtx.FormatReproduceCommand(opts.WorkspaceName)

	type checkedPkg struct {
		pkgPath  string
		files    []*ast.File
		pkg      *types.Package
		info     *types.Info
		entities []Entity
	}
	var checkedPkgs []checkedPkg

	// Pass 1: Type-check all packages and collect all workspace entities first
	// so cross-module interface satisfaction sees every interface regardless of lexical package order.
	for _, pkgPath := range packagesToParse {
		files, exists := packageFiles[pkgPath]
		if !exists || len(files) == 0 {
			continue
		}

		pkg := types.NewPackage(pkgPath, files[0].Name.Name)
		conf := types.Config{
			Importer: imp,
			Error: func(err error) {
				typeErrors++
				if len(typeDiagnostics) < maxRecordedDiagnostics {
					typeDiagnostics = append(typeDiagnostics, err.Error())
				}
			},
		}

		info := &types.Info{
			Types: make(map[ast.Expr]types.TypeAndValue),
			Defs:  make(map[*ast.Ident]types.Object),
			Uses:  make(map[*ast.Ident]types.Object),
		}

		checker := types.NewChecker(&conf, fset, pkg, info)
		_ = checker.Files(files)

		pkgEntities := extractWorkspaceEntities(fset, pkgPath, files, pkg, info)
		result.Entities = append(result.Entities, pkgEntities...)

		checkedPkgs = append(checkedPkgs, checkedPkg{
			pkgPath:  pkgPath,
			files:    files,
			pkg:      pkg,
			info:     info,
			entities: pkgEntities,
		})
	}

	// Pass 2: Extract relationships across all packages now that result.Entities is complete
	methodKeys := workspaceMethodKeys(result.Entities)
	parsedPkgImports := packageImports(packageFiles)
	for _, cp := range checkedPkgs {
		prevErrs := typeErrors
		prevDiagLen := len(typeDiagnostics)
		pkgRels := extractWorkspaceRelationships(fset, cp.pkgPath, cp.files, cp.pkg, cp.info, result.Entities, methodKeys)
		result.Relationships = append(result.Relationships, pkgRels...)

		if opts.Cache != nil {
			var impList []string
			for impPath := range parsedPkgImports[cp.pkgPath] {
				impList = append(impList, impPath)
			}
			sort.Strings(impList)
			var genList []string
			for _, f := range cp.files {
				fname := fset.File(f.Pos()).Name()
				if generatedFiles[fname] {
					genList = append(genList, fname)
				}
			}
			_ = opts.Cache.PutPackage(ctx, opts.TenantID, cp.pkgPath, packageCacheKey(packageHashes[cp.pkgPath]), CachedPackageData{
				ActiveFiles:     len(cp.files),
				Entities:        cp.entities,
				Relationships:   pkgRels,
				PackageImports:  impList,
				GeneratedFiles:  genList,
				Typed:           cp.info != nil,
				TypeErrors:      typeErrors - prevErrs,
				TypeDiagnostics: append([]string(nil), typeDiagnostics[prevDiagLen:]...),
			})
		}
	}

	// Pass 3: Cross-package structural interface & struct embedding satisfaction fallback (deduplicated against existing edges)
	mergedPkgImports := make(map[string]map[string]bool, len(cachedPkgImports)+len(parsedPkgImports))
	for k, v := range cachedPkgImports {
		mergedPkgImports[k] = v
	}
	for k, v := range parsedPkgImports {
		mergedPkgImports[k] = v
	}
	typedPkgs := make(map[string]bool, len(checkedPkgs)+len(cachedTyped))
	for k, v := range cachedTyped {
		typedPkgs[k] = v
	}
	for _, cp := range checkedPkgs {
		if cp.info != nil {
			typedPkgs[cp.pkgPath] = true
		}
	}
	implRels := deriveWorkspaceInterfaceImplementations(result.Entities, result.Relationships, mergedPkgImports, typedPkgs)
	result.Relationships = append(result.Relationships, implRels...)
	embedRels := deriveWorkspaceStructEmbeddings(result.Entities, result.Relationships)
	result.Relationships = DeduplicateRelationships(append(result.Relationships, embedRels...))

	for i := range result.Entities {
		if generatedFiles[result.Entities[i].File] || IsGeneratedPath(result.Entities[i].File) {
			result.Entities[i].Generated = true
		}
	}

	result.Stats.Packages = len(sortedPkgPaths)
	for _, e := range result.Entities {
		switch e.Kind {
		case KindStruct:
			result.Stats.Structs++
		case KindInterface:
			result.Stats.Interfaces++
		case KindFunction, KindMethod:
			result.Stats.Functions++
		}
	}
	unresolvedSet := map[string]bool{}
	for _, u := range imp.UnresolvedImports() {
		unresolvedSet[u] = true
	}
	for _, u := range cachedUnresolved {
		unresolvedSet[u] = true
	}
	unresolved := make([]string, 0, len(unresolvedSet))
	for u := range unresolvedSet {
		unresolved = append(unresolved, u)
	}
	sort.Strings(unresolved)
	typeErrors += imp.ExternalTypeErrors()
	result.Stats.TypeErrors = typeErrors
	result.Stats.AnalysisComplete = (typeErrors == 0 && len(unresolved) == 0)
	result.TypeDiagnostics = typeDiagnostics
	result.UnresolvedImports = unresolved
	result.IncrementalStats = &IncrementalStats{
		CachedPackages:   cachedPackages,
		ParsedPackages:   parsedPackages,
		CachedFiles:      cachedActiveFiles,
		ParsedFiles:      result.Stats.Files,
		InvalidatedFiles: invalidatedFiles,
	}

	return result, nil
}

func computeWorkspaceManifestHash(ws *WorkspaceContext) []byte {
	h := sha256.New()
	var modPaths []string
	if ws != nil {
		for p := range ws.Modules {
			modPaths = append(modPaths, p)
		}
	}
	sort.Strings(modPaths)
	for _, mp := range modPaths {
		desc := ws.Modules[mp]
		if desc == nil {
			continue
		}
		if b, err := os.ReadFile(filepath.Join(desc.RootPath, "go.mod")); err == nil {
			h.Write([]byte("go.mod:" + mp + ":"))
			h.Write(b)
		}
	}
	if ws != nil && ws.IsGoWork {
		if b, err := os.ReadFile(filepath.Join(ws.RootPath, "go.work")); err == nil {
			h.Write([]byte("go.work:"))
			h.Write(b)
		}
	}
	return h.Sum(nil)
}

func scanLocalGoPackageImports(dirPath string, goBuildCtx interface {
	MatchFile(string, string) (bool, error)
}, ws *WorkspaceContext) []string {
	entries, err := os.ReadDir(dirPath)
	if err != nil || ws == nil {
		return nil
	}
	seen := map[string]bool{}
	fset := token.NewFileSet()
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		if match, mErr := goBuildCtx.MatchFile(dirPath, entry.Name()); mErr == nil && !match {
			continue
		}
		f, pErr := parser.ParseFile(fset, filepath.Join(dirPath, entry.Name()), nil, parser.ImportsOnly)
		if pErr != nil || f == nil {
			continue
		}
		for _, impSpec := range f.Imports {
			p := strings.Trim(impSpec.Path.Value, `"`)
			if _, ok := ws.PackageRoots[p]; ok {
				seen[p] = true
			}
		}
	}
	out := make([]string, 0, len(seen))
	for k := range seen {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// signatureUsesPackage reports whether any method of iface takes or returns
// a named type declared in pkgPath.
func signatureUsesPackage(iface *types.Interface, pkgPath string) bool {
	var mentions func(t types.Type, depth int) bool
	mentions = func(t types.Type, depth int) bool {
		if t == nil || depth > 4 {
			return false
		}
		switch x := t.(type) {
		case *types.Named:
			if x.Obj().Pkg() != nil && x.Obj().Pkg().Path() == pkgPath {
				return true
			}
			if args := x.TypeArgs(); args != nil {
				for i := 0; i < args.Len(); i++ {
					if mentions(args.At(i), depth+1) {
						return true
					}
				}
			}
		case *types.Alias:
			return mentions(types.Unalias(x), depth+1)
		case *types.Pointer:
			return mentions(x.Elem(), depth+1)
		case *types.Slice:
			return mentions(x.Elem(), depth+1)
		case *types.Array:
			return mentions(x.Elem(), depth+1)
		case *types.Map:
			return mentions(x.Key(), depth+1) || mentions(x.Elem(), depth+1)
		case *types.Chan:
			return mentions(x.Elem(), depth+1)
		case *types.Signature:
			for _, tup := range []*types.Tuple{x.Params(), x.Results()} {
				for i := 0; i < tup.Len(); i++ {
					if mentions(tup.At(i).Type(), depth+1) {
						return true
					}
				}
			}
		}
		return false
	}
	for i := 0; i < iface.NumMethods(); i++ {
		if mentions(iface.Method(i).Type(), 0) {
			return true
		}
	}
	return false
}

// packageImports maps each parsed package to the import paths its files use.
func packageImports(packageFiles map[string][]*ast.File) map[string]map[string]bool {
	out := make(map[string]map[string]bool, len(packageFiles))
	for pkgPath, files := range packageFiles {
		set := make(map[string]bool)
		for _, f := range files {
			for _, im := range f.Imports {
				if p, err := strconv.Unquote(im.Path.Value); err == nil {
					set[p] = true
				}
			}
		}
		out[pkgPath] = set
	}
	return out
}

// deriveWorkspaceInterfaceImplementations computes structural IMPLEMENTS edges
// across workspace structs and interfaces when not already emitted by go/types.
//
// It matches method names only, so it pairs a struct with an interface only
// when the struct's package is the interface's package or imports it, as the
// go/types pass does. Without that, every type with a Validate method
// "implemented" every one-method Validate interface in the module: on
// openmeter an unexported interface in api/v3/filters had 1,070 implementers
// across the repository and ranked among its riskiest code. A package whose
// imports are unknown (served from the cache) keeps the old behaviour.
//
// Packages the type checker handled (typed) are skipped: the go/types pass
// has already decided for them, including leaving out interfaces the
// package never names.
func deriveWorkspaceInterfaceImplementations(allEntities []Entity, existing []Relationship, imports map[string]map[string]bool, typed map[string]bool) []Relationship {
	var interfaces []Entity
	var structs []Entity
	methodsByStruct := make(map[string]map[string]bool)

	for _, e := range allEntities {
		switch e.Kind {
		case KindInterface:
			if len(e.Methods) > 0 {
				interfaces = append(interfaces, e)
			}
		case KindStruct:
			structs = append(structs, e)
		case KindMethod:
			recvClean := strings.TrimPrefix(e.ReceiverType, "*")
			if recvClean != "" {
				key := e.Package + "." + recvClean
				if methodsByStruct[key] == nil {
					methodsByStruct[key] = make(map[string]bool)
				}
				methodsByStruct[key][e.Name] = true
			}
		}
	}

	seen := make(map[string]bool)
	for _, r := range existing {
		if r.Type == string(RelImplements) {
			seen[r.From+"|"+r.To] = true
		}
	}

	var rels []Relationship
	for _, st := range structs {
		stKey := st.Package + "." + st.Name
		stMethods := methodsByStruct[stKey]
		if len(stMethods) == 0 {
			continue
		}
		for _, iface := range interfaces {
			if st.Name == iface.Name && st.Package == iface.Package {
				continue
			}
			if typed[st.Package] {
				continue
			}
			if st.Package != iface.Package {
				if imps, known := imports[st.Package]; known && !imps[iface.Package] {
					continue
				}
			}
			allMatch := true
			for _, m := range iface.Methods {
				if !stMethods[m.Name] {
					allMatch = false
					break
				}
			}
			if allMatch {
				fromQ := stKey
				toQ := iface.Package + "." + iface.Name
				edgeKey := fromQ + "|" + toQ
				if seen[edgeKey] {
					continue
				}
				seen[edgeKey] = true
				rels = append(rels, Relationship{
					From:             fromQ,
					To:               toQ,
					Type:             string(RelImplements),
					Confidence:       0.9,
					ResolutionStatus: "RESOLVED",
					ResolutionMethod: "HEURISTIC",
					EpistemicClass:   "OBSERVATION",
					Evidence: Evidence{
						File:      st.File,
						Line:      st.Line,
						LineStart: st.LineStart,
						LineEnd:   st.LineEnd,
						Analyzer:  "workspace_analyzer",
					},
				})
			}
		}
	}
	return rels
}

// deriveWorkspaceStructEmbeddings computes deterministic EMBEDS edges from AST struct
// anonymous fields (where Field.Name == Field.Type) across workspace entities when
// go/types could not resolve third-party imports in the containing package.
func deriveWorkspaceStructEmbeddings(allEntities []Entity, existing []Relationship) []Relationship {
	byPkgAndName := make(map[string]Entity, len(allEntities))
	byShortName := make(map[string][]Entity)
	for _, e := range allEntities {
		if e.Kind == KindStruct || e.Kind == KindInterface || e.Kind == KindType {
			byPkgAndName[e.Package+"."+e.Name] = e
			byShortName[e.Name] = append(byShortName[e.Name], e)
		}
	}

	seen := make(map[string]bool)
	for _, r := range existing {
		if r.Type == string(RelEmbeds) {
			seen[r.From+"|"+r.To] = true
		}
	}

	var rels []Relationship
	for _, st := range allEntities {
		if st.Kind != KindStruct || len(st.Fields) == 0 {
			continue
		}
		fromQ := st.Package + "." + st.Name
		for _, f := range st.Fields {
			if f.Name == "" || f.Name != f.Type {
				continue
			}
			clean := strings.TrimPrefix(strings.TrimSpace(f.Type), "*")
			if clean == "" {
				continue
			}
			var targetQ string
			if strings.Contains(clean, ".") {
				parts := strings.Split(clean, ".")
				shortName := parts[len(parts)-1]
				pkgAlias := parts[len(parts)-2]
				for _, cand := range byShortName[shortName] {
					if cand.Package == pkgAlias || strings.HasSuffix(cand.Package, "/"+pkgAlias) {
						targetQ = cand.Package + "." + cand.Name
						break
					}
				}
			} else {
				if samePkg, ok := byPkgAndName[st.Package+"."+clean]; ok {
					targetQ = samePkg.Package + "." + samePkg.Name
				} else if cands := byShortName[clean]; len(cands) == 1 {
					targetQ = cands[0].Package + "." + cands[0].Name
				}
			}
			if targetQ == "" || targetQ == fromQ {
				continue
			}
			edgeKey := fromQ + "|" + targetQ
			if seen[edgeKey] {
				continue
			}
			seen[edgeKey] = true
			rels = append(rels, Relationship{
				From:             fromQ,
				To:               targetQ,
				Type:             string(RelEmbeds),
				Confidence:       0.95,
				ResolutionStatus: "RESOLVED",
				ResolutionMethod: "AST_EXACT",
				EpistemicClass:   "OBSERVATION",
				Evidence: Evidence{
					File:      st.File,
					Line:      st.Line,
					LineStart: st.LineStart,
					LineEnd:   st.LineEnd,
					Analyzer:  "workspace_analyzer",
				},
			})
		}
	}
	return rels
}

type evidenceIndex struct {
	positions map[types.Object]Evidence
}

func buildEvidenceIndex(fset *token.FileSet, files []*ast.File, info *types.Info) *evidenceIndex {
	idx := &evidenceIndex{
		positions: make(map[types.Object]Evidence),
	}
	if info == nil || info.Defs == nil {
		return idx
	}
	for ident, obj := range info.Defs {
		if obj == nil || ident == nil {
			continue
		}
		pos := fset.Position(ident.Pos())
		end := fset.Position(ident.End())
		idx.positions[obj] = Evidence{
			File:      pos.Filename,
			Line:      pos.Line,
			LineStart: pos.Line,
			LineEnd:   end.Line,
			Analyzer:  "workspace_analyzer",
		}
	}
	return idx
}

func (idx *evidenceIndex) lookup(obj types.Object) Evidence {
	if idx == nil || obj == nil {
		return Evidence{}
	}
	if ev, ok := idx.positions[obj]; ok {
		return ev
	}
	return Evidence{}
}

func evidenceAt(fset *token.FileSet, pos, end token.Pos) Evidence {
	start := fset.Position(pos)
	finish := fset.Position(end)
	return Evidence{
		File:      start.Filename,
		Line:      start.Line,
		LineStart: start.Line,
		LineEnd:   finish.Line,
		Analyzer:  "workspace_analyzer",
	}
}

func extractWorkspaceEntities(fset *token.FileSet, pkgPath string, files []*ast.File, pkg *types.Package, info *types.Info) []Entity {
	var entities []Entity
	initNames := buildInitNames(fset, files)

	for _, file := range files {
		for _, decl := range file.Decls {
			switch d := decl.(type) {
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					typeSpec, ok := spec.(*ast.TypeSpec)
					if !ok {
						continue
					}

					name := typeSpec.Name.Name
					canonicalID := uuid.NewSHA1(uuid.NameSpaceURL, fmt.Appendf(nil, "%s:%s", pkgPath, name))
					startPos := fset.Position(typeSpec.Pos())
					endPos := fset.Position(typeSpec.End())

					switch t := typeSpec.Type.(type) {
					case *ast.StructType:
						var fields []Field
						if t.Fields != nil {
							for _, f := range t.Fields.List {
								fieldType := types.ExprString(f.Type)
								if len(f.Names) == 0 {
									fields = append(fields, Field{
										Name: fieldType,
										Type: fieldType,
									})
								} else {
									for _, fieldName := range f.Names {
										fields = append(fields, Field{
											Name: fieldName.Name,
											Type: fieldType,
										})
									}
								}
							}
						}

						entities = append(entities, Entity{
							ID:        canonicalID.String(),
							Name:      name,
							Kind:      KindStruct,
							Package:   pkgPath,
							File:      startPos.Filename,
							Line:      startPos.Line,
							LineStart: startPos.Line,
							LineEnd:   endPos.Line,
							Exported:  ast.IsExported(name),
							Fields:    fields,
						})

					case *ast.InterfaceType:
						var methods []Method
						if t.Methods != nil {
							for _, m := range t.Methods.List {
								if len(m.Names) > 0 {
									methods = append(methods, Method{
										Name:      m.Names[0].Name,
										Signature: types.ExprString(m.Type),
									})
								}
							}
						}

						entities = append(entities, Entity{
							ID:        canonicalID.String(),
							Name:      name,
							Kind:      KindInterface,
							Package:   pkgPath,
							File:      startPos.Filename,
							Line:      startPos.Line,
							LineStart: startPos.Line,
							LineEnd:   endPos.Line,
							Exported:  ast.IsExported(name),
							Methods:   methods,
						})

					default:
						kind := KindType
						if typeSpec.Assign != 0 {
							kind = KindAlias
						}
						entities = append(entities, Entity{
							ID:        canonicalID.String(),
							Name:      name,
							Kind:      kind,
							Package:   pkgPath,
							File:      startPos.Filename,
							Line:      startPos.Line,
							LineStart: startPos.Line,
							LineEnd:   endPos.Line,
							Exported:  ast.IsExported(name),
						})
					}
				}

			case *ast.FuncDecl:
				funcName := goFuncEntityName(fset, d, initNames)
				var receiver string
				kind := KindFunction

				if d.Recv != nil && len(d.Recv.List) > 0 {
					kind = KindMethod
					receiver = types.ExprString(d.Recv.List[0].Type)
				}

				canonicalID := uuid.NewSHA1(uuid.NameSpaceURL, fmt.Appendf(nil, "%s:%s:%s", pkgPath, receiver, funcName))
				sig := types.ExprString(d.Type)
				startPos := fset.Position(d.Pos())
				endPos := fset.Position(d.End())

				entities = append(entities, Entity{
					ID:           canonicalID.String(),
					Name:         funcName,
					Kind:         kind,
					Package:      pkgPath,
					ReceiverType: receiver,
					Signature:    sig,
					File:         startPos.Filename,
					Line:         startPos.Line,
					LineStart:    startPos.Line,
					LineEnd:      endPos.Line,
					Exported:     ast.IsExported(funcName),
				})
			}
		}
	}

	return entities
}

func extractWorkspaceRelationships(fset *token.FileSet, pkgPath string, files []*ast.File, pkg *types.Package, info *types.Info, allEntities []Entity, methodKeys map[string]bool) []Relationship {
	var rels []Relationship
	initNames := buildInitNames(fset, files)

	idx := buildEvidenceIndex(fset, files, info)

	// Type names this package refers to. A type implements an interface of
	// another package for the purposes of the graph only when its package
	// names that interface (`var _ models.Validator = (*X)(nil)`, a field, a
	// parameter), or when the interface's methods take or return that
	// package's own types (Process(tx contracts.Transaction), which nothing
	// matches by accident). Go satisfies interfaces structurally, so on
	// openmeter every type with a Validate() error method "implemented" each
	// of five one-method Validate interfaces, 330 to 1,236 types apiece.
	usedTypeNames := make(map[*types.TypeName]bool)
	if info != nil {
		for _, obj := range info.Uses {
			if tn, ok := obj.(*types.TypeName); ok {
				usedTypeNames[tn] = true
			}
		}
	}

	// ─── 1. IMPORTS edges ───
	for _, file := range files {
		for _, imp := range file.Imports {
			importPath := strings.Trim(imp.Path.Value, `"`)
			rels = append(rels, Relationship{
				From:             pkgPath,
				To:               importPath,
				Type:             string(RelImports),
				Confidence:       0.95,
				ResolutionStatus: "RESOLVED",
				ResolutionMethod: "IMPORT_RESOLUTION",
				EpistemicClass:   "OBSERVATION",
				Evidence:         evidenceAt(fset, imp.Pos(), imp.End()),
			})
		}
	}

	// ─── 2. CALLS edges ───
	for _, file := range files {
		var currentCaller string
		topLevel := make(map[ast.Decl]bool, len(file.Decls))
		for _, d := range file.Decls {
			topLevel[d] = true
		}

		ast.Inspect(file, func(n ast.Node) bool {
			switch node := n.(type) {
			case *ast.GenDecl:
				// A call inside a package-level var or const initializer
				// (cobra's `var cmd = &cobra.Command{RunE: func(...) {...}}`)
				// belongs to the package, as its REFERENCES do. Without this
				// reset such calls were dropped before the first function in
				// the file and credited to the preceding function after it.
				if topLevel[node] {
					currentCaller = ""
					if node.Tok == token.VAR || node.Tok == token.CONST {
						currentCaller = pkgPath
					}
				}
				return true

			case *ast.FuncDecl:
				if node.Recv != nil && len(node.Recv.List) > 0 {
					recv := types.ExprString(node.Recv.List[0].Type)
					currentCaller = fmt.Sprintf("%s.%s.%s", pkgPath, recv, node.Name.Name)
				} else {
					currentCaller = fmt.Sprintf("%s.%s", pkgPath, goFuncEntityName(fset, node, initNames))
				}
				return true

			case *ast.CallExpr:
				if currentCaller == "" {
					return true
				}
				switch fun := node.Fun.(type) {
				case *ast.SelectorExpr:
					obj, exists := info.Uses[fun.Sel]
					if !exists || obj == nil || obj.Pkg() == nil {
						return true
					}
					rels = append(rels, Relationship{
						From:             currentCaller,
						To:               callTarget(obj, methodKeys),
						Type:             string(RelCalls),
						Confidence:       1.0,
						ResolutionStatus: "RESOLVED",
						ResolutionMethod: "GO_TYPES",
						EpistemicClass:   "OBSERVATION",
						Evidence:         evidenceAt(fset, node.Pos(), node.End()),
					})
				case *ast.Ident:
					obj, exists := info.Uses[fun]
					if !exists || obj == nil {
						return true
					}
					// panic and recover are builtins (no package), so they were
					// never recorded and a rule like "never use panic in
					// non-test code" could not be checked. Record them as calls
					// to builtin.panic / builtin.recover.
					if b, isBuiltin := obj.(*types.Builtin); isBuiltin {
						if name := b.Name(); name == "panic" || name == "recover" {
							rels = append(rels, Relationship{
								From:             currentCaller,
								To:               "builtin." + name,
								Type:             string(RelCalls),
								Confidence:       1.0,
								ResolutionStatus: "RESOLVED",
								ResolutionMethod: "GO_TYPES",
								EpistemicClass:   "OBSERVATION",
								Evidence:         evidenceAt(fset, node.Pos(), node.End()),
							})
						}
						return true
					}
					if obj.Pkg() == nil {
						return true
					}
					if _, isFunc := obj.(*types.Func); !isFunc {
						return true
					}
					rels = append(rels, Relationship{
						From:             currentCaller,
						To:               fmt.Sprintf("%s.%s", obj.Pkg().Path(), obj.Name()),
						Type:             string(RelCalls),
						Confidence:       1.0,
						ResolutionStatus: "RESOLVED",
						ResolutionMethod: "GO_TYPES",
						EpistemicClass:   "OBSERVATION",
						Evidence:         evidenceAt(fset, node.Pos(), node.End()),
					})
				}
				return true
			}
			return true
		})
	}

	// ─── 3. Type-level edges via go/types ───
	if pkg != nil && pkg.Scope() != nil {
		scope := pkg.Scope()
		for _, name := range scope.Names() {
			// Only type declarations. A constant or variable of a named type
			// (const ActionTypeStartStepRun ActionType = ...) has the type's
			// methods too, and was recorded as defining them and implementing
			// its interfaces: hatchet's unexported enums.validator interface
			// showed 397 "implementers", 330 of them constants.
			obj, isType := scope.Lookup(name).(*types.TypeName)
			if !isType || obj == nil {
				continue
			}
			namedType, ok := obj.Type().(*types.Named)
			if !ok {
				continue
			}

			srcEvidence := idx.lookup(namedType.Obj())
			if srcEvidence.File == "" {
				srcEvidence = Evidence{Analyzer: "workspace_analyzer"}
			}

			// 3a. DEFINES
			for i := 0; i < namedType.NumMethods(); i++ {
				m := namedType.Method(i)
				methodEv := idx.lookup(m)
				if methodEv.File == "" {
					methodEv = srcEvidence
				}
				rels = append(rels, Relationship{
					From:             fmt.Sprintf("%s.%s", pkgPath, name),
					To:               callTarget(m, methodKeys),
					Type:             string(RelDefines),
					Confidence:       0.90,
					ResolutionStatus: "RESOLVED",
					ResolutionMethod: "AST_EXACT",
					EpistemicClass:   "OBSERVATION",
					Evidence:         methodEv,
				})
			}

			// 3b. EMBEDS
			if st, ok := namedType.Underlying().(*types.Struct); ok {
				for i := 0; i < st.NumFields(); i++ {
					f := st.Field(i)
					if !f.Embedded() {
						continue
					}
					ft := f.Type()
					if ptr, ok := ft.(*types.Pointer); ok {
						ft = ptr.Elem()
					}
					inner, ok := ft.(*types.Named)
					if !ok || inner.Obj().Pkg() == nil {
						continue
					}
					fieldEv := idx.lookup(f)
					if fieldEv.File == "" {
						fieldEv = srcEvidence
					}
					rels = append(rels, Relationship{
						From:             fmt.Sprintf("%s.%s", pkgPath, name),
						To:               fmt.Sprintf("%s.%s", inner.Obj().Pkg().Path(), inner.Obj().Name()),
						Type:             string(RelEmbeds),
						Confidence:       0.90,
						ResolutionStatus: "RESOLVED",
						ResolutionMethod: "AST_EXACT",
						EpistemicClass:   "OBSERVATION",
						Evidence:         fieldEv,
					})
				}
			}

			// 3c. IMPLEMENTS
			for _, target := range allEntities {
				if target.Kind != KindInterface {
					continue
				}
				if name == target.Name && pkgPath == target.Package {
					continue
				}
				var ifaceNamed *types.Named
				if target.Package == "" || target.Package == pkgPath {
					if tn, ok := scope.Lookup(target.Name).(*types.TypeName); ok {
						ifaceNamed, _ = tn.Type().(*types.Named)
					}
				} else {
					for _, imp := range pkg.Imports() {
						if imp.Path() == target.Package {
							if tn, ok := imp.Scope().Lookup(target.Name).(*types.TypeName); ok {
								ifaceNamed, _ = tn.Type().(*types.Named)
							}
							break
						}
					}
				}
				if ifaceNamed == nil {
					continue
				}
				iface, ok := ifaceNamed.Underlying().(*types.Interface)
				if ok && target.Package != "" && target.Package != pkgPath && info != nil &&
					!usedTypeNames[ifaceNamed.Obj()] && !signatureUsesPackage(iface, target.Package) {
					continue
				}
				if !ok {
					continue
				}
				iface.Complete()
				// An interface whose method set is empty, or that embeds a type
				// the type checker could not resolve, says nothing about who
				// implements it.
				if iface.NumMethods() == 0 || interfaceEmbedsInvalid(iface) {
					continue
				}

				implements := false
				method := "GO_TYPES"
				confidence := 1.0
				if structEmbedsInvalid(namedType) {
					// go/types treats an unresolved embedded field (a dependency
					// it could not import) as satisfying every interface, so a
					// gRPC stream wrapper "implemented" a Pebble reader. Count
					// only methods the type declares itself.
					implements = declaresAllMethods(namedType, iface)
					// A name match on declared methods, not a type check:
					// HEURISTIC is the honest (and schema-allowed) label.
					method = "HEURISTIC"
					confidence = 0.9
				} else {
					implements = types.Implements(namedType, iface) || types.Implements(types.NewPointer(namedType), iface)
				}
				if implements {
					rels = append(rels, Relationship{
						From:             fmt.Sprintf("%s.%s", pkgPath, name),
						To:               fmt.Sprintf("%s.%s", target.Package, target.Name),
						Type:             string(RelImplements),
						Confidence:       confidence,
						ResolutionStatus: "RESOLVED",
						ResolutionMethod: method,
						EpistemicClass:   "OBSERVATION",
						Evidence:         srcEvidence,
					})
				}
			}
		}
	}

	// ─── 4. REFERENCES via function signatures ───
	if pkg != nil && pkg.Scope() != nil {
		scope := pkg.Scope()
		for _, name := range scope.Names() {
			obj := scope.Lookup(name)
			if obj == nil {
				continue
			}
			fn, ok := obj.(*types.Func)
			if !ok {
				continue
			}
			sig, _ := fn.Type().(*types.Signature)
			if sig == nil {
				continue
			}
			fnEvidence := idx.lookup(fn)
			if fnEvidence.File == "" {
				fnEvidence = Evidence{Analyzer: "workspace_analyzer"}
			}
			seen := map[string]bool{}
			for i := 0; i < sig.Params().Len(); i++ {
				emitReferencesForType(pkgPath, name, sig.Params().At(i).Type(), fnEvidence, seen, &rels)
			}
			for i := 0; i < sig.Results().Len(); i++ {
				emitReferencesForType(pkgPath, name, sig.Results().At(i).Type(), fnEvidence, seen, &rels)
			}
		}
	}

	// ─── 5. REFERENCES via composite literals ───
	for _, file := range files {
		ast.Inspect(file, func(n ast.Node) bool {
			fd, ok := n.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				return true
			}
			from := declKey(fset, pkgPath, fd, initNames)
			ast.Inspect(fd.Body, func(inner ast.Node) bool {
				cl, ok := inner.(*ast.CompositeLit)
				if !ok || cl.Type == nil {
					return true
				}
				qname := extractCompositeLitTypeName(cl.Type, info)
				if qname == "" {
					return true
				}
				rels = append(rels, Relationship{
					From:             from,
					To:               qname,
					Type:             string(RelReferences),
					Confidence:       0.90,
					ResolutionStatus: "RESOLVED",
					ResolutionMethod: "AST_EXACT",
					EpistemicClass:   "OBSERVATION",
					Evidence:         evidenceAt(fset, cl.Pos(), cl.End()),
				})
				return true
			})
			return true
		})
	}

	// ─── 5b. REFERENCES from uses that are not calls ───
	// A function passed as a value (router.GET("/health", healthCheckHandler)),
	// a method value (go p.run), a type named in a method signature, a
	// conversion or a variable declaration, and package-level variables
	// (var registry = []handler{...}) are uses too. Without them such code
	// was listed as unreferenced.
	for _, file := range files {
		for _, decl := range file.Decls {
			for _, u := range refUnits(fset, pkgPath, decl, initNames) {
				from, roots := u.from, u.roots
				callFuns := map[*ast.Ident]bool{}
				for _, root := range roots {
					ast.Inspect(root, func(n ast.Node) bool {
						if call, ok := n.(*ast.CallExpr); ok {
							switch fun := call.Fun.(type) {
							case *ast.Ident:
								callFuns[fun] = true
							case *ast.SelectorExpr:
								callFuns[fun.Sel] = true
							}
						}
						return true
					})
				}
				for _, root := range roots {
					ast.Inspect(root, func(n ast.Node) bool {
						id, ok := n.(*ast.Ident)
						if !ok || callFuns[id] {
							return true
						}
						obj := info.Uses[id]
						// Only uses of the workspace's own code: library types such
						// as context.Context would add an edge to most functions.
						if obj == nil || obj.Pkg() == nil || !methodKeys["pkg:"+obj.Pkg().Path()] {
							return true
						}
						var to string
						switch o := obj.(type) {
						case *types.TypeName:
							if _, isParam := o.Type().(*types.TypeParam); isParam {
								return true
							}
							to = o.Pkg().Path() + "." + o.Name()
						case *types.Func:
							to = callTarget(o, methodKeys)
						default:
							return true
						}
						if to == from {
							return true
						}
						rels = append(rels, Relationship{
							From:             from,
							To:               to,
							Type:             string(RelReferences),
							Confidence:       1.0,
							ResolutionStatus: "RESOLVED",
							ResolutionMethod: "GO_TYPES",
							EpistemicClass:   "OBSERVATION",
							Evidence:         evidenceAt(fset, id.Pos(), id.End()),
						})
						return true
					})
				}
			}
		}
	}

	// ─── 6. Deduplicate by (From, To, Type) ───
	seen := map[string]bool{}
	deduped := rels[:0]
	for _, r := range rels {
		key := r.From + "|" + r.To + "|" + r.Type
		if seen[key] {
			continue
		}
		seen[key] = true
		deduped = append(deduped, r)
	}
	return deduped
}

// refUnit is one declaration whose non-call uses are recorded: the entity
// key they come from and the syntax to scan.
type refUnit struct {
	from  string
	roots []ast.Node
}

// refUnits splits a declaration into the parts whose uses are recorded. A
// function or method is scanned without its receiver (a method naming its
// own type is not a use). Each type declaration is its own source, so a
// struct field or interface method that names a type counts as a use of it
// (blnk: the database.balance interface and model.Account's fields use
// model.Balance). Package-level var/const come from the package.
func refUnits(fset *token.FileSet, pkgPath string, decl ast.Decl, initNames map[*ast.FuncDecl]string) []refUnit {
	switch d := decl.(type) {
	case *ast.FuncDecl:
		u := refUnit{from: declKey(fset, pkgPath, d, initNames), roots: []ast.Node{d.Type}}
		if d.Body != nil {
			u.roots = append(u.roots, d.Body)
		}
		return []refUnit{u}
	case *ast.GenDecl:
		switch d.Tok {
		case token.VAR, token.CONST:
			return []refUnit{{from: pkgPath, roots: []ast.Node{d}}}
		case token.TYPE:
			var units []refUnit
			for _, spec := range d.Specs {
				if ts, ok := spec.(*ast.TypeSpec); ok {
					units = append(units, refUnit{from: pkgPath + "." + ts.Name.Name, roots: []ast.Node{ts.Type}})
				}
			}
			return units
		}
	}
	return nil
}

// declKey is the entity key of a function or method declaration, the same
// "<package>.<name>" / "<package>.<receiver>.<name>" the CALLS pass uses.
// Package-level init() functions use goFuncEntityName, exactly as the entity
// and CALLS passes do; otherwise their REFERENCES hang off "<pkg>.init",
// which no longer names an entity, and are dropped on save.
func declKey(fset *token.FileSet, pkgPath string, fd *ast.FuncDecl, initNames map[*ast.FuncDecl]string) string {
	if fd.Recv != nil && len(fd.Recv.List) > 0 {
		return fmt.Sprintf("%s.%s.%s", pkgPath, types.ExprString(fd.Recv.List[0].Type), fd.Name.Name)
	}
	return fmt.Sprintf("%s.%s", pkgPath, goFuncEntityName(fset, fd, initNames))
}

// workspaceMethodKeys indexes the workspace's methods as
// "<package>.<receiver>.<name>", the key the caller side and the store use.
// It also holds "pkg:<package>" for every analysed package.
func workspaceMethodKeys(entities []Entity) map[string]bool {
	keys := make(map[string]bool)
	for _, e := range entities {
		if e.Package != "" {
			keys["pkg:"+e.Package] = true
		}
		if e.Kind == KindMethod && e.ReceiverType != "" {
			keys[e.Package+"."+e.ReceiverType+"."+e.Name] = true
		}
	}
	return keys
}

// callTarget names the entity a call resolves to. A call to a method of a
// workspace type names the receiver too: two types in one package often
// have methods with the same name (Start, run, Close), and "<package>.run"
// sent every call to whichever was stored last. Functions, interface
// methods and methods outside the workspace keep "<package>.<name>".
func callTarget(obj types.Object, methodKeys map[string]bool) string {
	plain := fmt.Sprintf("%s.%s", obj.Pkg().Path(), obj.Name())
	fn, ok := obj.(*types.Func)
	if !ok {
		return plain
	}
	sig, ok := fn.Origin().Type().(*types.Signature)
	if !ok || sig.Recv() == nil {
		return plain
	}
	for _, recv := range receiverSpellings(sig.Recv().Type()) {
		key := obj.Pkg().Path() + "." + recv + "." + obj.Name()
		if methodKeys[key] {
			return key
		}
	}
	return plain
}

// receiverSpellings returns how a method's receiver may be written in its
// declaration ("*T", "T", "*T[K, V]"), matching types.ExprString of the
// receiver expression that names the method entity.
func receiverSpellings(t types.Type) []string {
	ptr := false
	if p, ok := t.(*types.Pointer); ok {
		ptr = true
		t = p.Elem()
	}
	named, ok := t.(*types.Named)
	if !ok {
		return nil
	}
	name := named.Obj().Name()
	if tps := named.TypeParams(); tps != nil && tps.Len() > 0 {
		params := make([]string, tps.Len())
		for i := range params {
			params[i] = tps.At(i).Obj().Name()
		}
		name += "[" + strings.Join(params, ", ") + "]"
	}
	if ptr {
		return []string{"*" + name, name}
	}
	return []string{name, "*" + name}
}

func emitReferencesForType(pkgPath, funcName string, t types.Type, evidence Evidence, seen map[string]bool, rels *[]Relationship) {
	switch tt := t.(type) {
	case *types.Pointer:
		emitReferencesForType(pkgPath, funcName, tt.Elem(), evidence, seen, rels)
		return
	case *types.Slice:
		emitReferencesForType(pkgPath, funcName, tt.Elem(), evidence, seen, rels)
		return
	case *types.Chan:
		emitReferencesForType(pkgPath, funcName, tt.Elem(), evidence, seen, rels)
		return
	case *types.Map:
		emitReferencesForType(pkgPath, funcName, tt.Key(), evidence, seen, rels)
		emitReferencesForType(pkgPath, funcName, tt.Elem(), evidence, seen, rels)
		return
	case *types.Named:
		if tt.Obj().Pkg() == nil {
			return
		}
		qname := tt.Obj().Pkg().Path() + "." + tt.Obj().Name()
		if seen[qname] {
			return
		}
		seen[qname] = true
		*rels = append(*rels, Relationship{
			From:             fmt.Sprintf("%s.%s", pkgPath, funcName),
			To:               qname,
			Type:             string(RelReferences),
			Confidence:       1.0,
			ResolutionStatus: "RESOLVED",
			ResolutionMethod: "GO_TYPES",
			EpistemicClass:   "OBSERVATION",
			Evidence:         evidence,
		})

	case *types.Alias:
		if tt.Obj().Pkg() == nil {
			return
		}
		qname := tt.Obj().Pkg().Path() + "." + tt.Obj().Name()
		if seen[qname] {
			return
		}
		seen[qname] = true
		*rels = append(*rels, Relationship{
			From:             fmt.Sprintf("%s.%s", pkgPath, funcName),
			To:               qname,
			Type:             string(RelReferences),
			Confidence:       1.0,
			ResolutionStatus: "RESOLVED",
			ResolutionMethod: "GO_TYPES",
			EpistemicClass:   "OBSERVATION",
			Evidence:         evidence,
		})
	}
}

func extractCompositeLitTypeName(expr ast.Expr, info *types.Info) string {
	tv, ok := info.Types[expr]
	if !ok || tv.Type == nil {
		return ""
	}
	t := tv.Type
	// []T{...} and [n]T{...} construct values of T.
	switch c := t.(type) {
	case *types.Slice:
		t = c.Elem()
	case *types.Array:
		t = c.Elem()
	}
	if ptr, ok := t.(*types.Pointer); ok {
		t = ptr.Elem()
	}
	named, ok := t.(*types.Named)
	if !ok || named.Obj().Pkg() == nil {
		return ""
	}
	return named.Obj().Pkg().Path() + "." + named.Obj().Name()
}

// isInvalidType reports whether t is the type checker's placeholder for a
// type it could not resolve (for example from a dependency it could not
// import).
func isInvalidType(t types.Type) bool {
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	b, ok := t.(*types.Basic)
	return ok && b.Kind() == types.Invalid
}

// structEmbedsInvalid reports whether a named struct embeds a field whose
// type could not be resolved. Its full method set is then unknown.
func structEmbedsInvalid(named *types.Named) bool {
	st, ok := named.Underlying().(*types.Struct)
	if !ok {
		return false
	}
	for i := 0; i < st.NumFields(); i++ {
		f := st.Field(i)
		if f.Embedded() && isInvalidType(f.Type()) {
			return true
		}
	}
	return false
}

// interfaceEmbedsInvalid reports whether an interface embeds a type that
// could not be resolved, so its method set is incomplete.
func interfaceEmbedsInvalid(iface *types.Interface) bool {
	for i := 0; i < iface.NumEmbeddeds(); i++ {
		if isInvalidType(iface.EmbeddedType(i)) {
			return true
		}
	}
	return false
}

// declaresAllMethods reports whether named declares, on itself or its
// pointer, a method of every name in iface. Used when promoted methods are
// unknown; names only, since signatures may involve unresolved types.
func declaresAllMethods(named *types.Named, iface *types.Interface) bool {
	declared := make(map[string]bool, named.NumMethods())
	for i := 0; i < named.NumMethods(); i++ {
		declared[named.Method(i).Name()] = true
	}
	for i := 0; i < iface.NumMethods(); i++ {
		if !declared[iface.Method(i).Name()] {
			return false
		}
	}
	return true
}

// buildInitNames assigns a stable, line-independent name (`init@<file>#<N>`)
// to every package-level init() declaration across a package's AST files,
// numbered 1..N in declaration order within each file. Unlike line numbers,
// ordinal numbering does not churn when imports or comments above init() move.
func buildInitNames(fset *token.FileSet, files []*ast.File) map[*ast.FuncDecl]string {
	initNames := make(map[*ast.FuncDecl]string)
	countsByFile := make(map[string]int)
	for _, file := range files {
		if file == nil {
			continue
		}
		for _, decl := range file.Decls {
			fd, ok := decl.(*ast.FuncDecl)
			if !ok || fd == nil || fd.Name == nil {
				continue
			}
			if (fd.Recv == nil || len(fd.Recv.List) == 0) && fd.Name.Name == "init" {
				base := "init.go"
				if fset != nil {
					if pos := fset.Position(fd.Pos()); pos.Filename != "" {
						base = filepath.Base(pos.Filename)
					}
				}
				countsByFile[base]++
				initNames[fd] = fmt.Sprintf("init@%s#%d", base, countsByFile[base])
			}
		}
	}
	return initNames
}

// goFuncEntityName returns the canonical function name for a Go FuncDecl.
// Package-level init() functions are disambiguated by file basename + ordinal
// (`init@<file>#<N>`) via initNames so entity IDs stay stable across line edits.
func goFuncEntityName(fset *token.FileSet, fd *ast.FuncDecl, initNames map[*ast.FuncDecl]string) string {
	if fd == nil || fd.Name == nil {
		return ""
	}
	if (fd.Recv == nil || len(fd.Recv.List) == 0) && fd.Name.Name == "init" {
		if initNames != nil {
			if name, ok := initNames[fd]; ok && name != "" {
				return name
			}
		}
		if fset != nil {
			if pos := fset.Position(fd.Pos()); pos.Filename != "" {
				return fmt.Sprintf("init@%s#1", filepath.Base(pos.Filename))
			}
		}
	}
	return fd.Name.Name
}
