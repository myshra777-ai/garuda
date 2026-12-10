// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package typescript

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/google/uuid"
)

// EntityRecord is the analyzer-agnostic shape consumed by the store layer.
type EntityRecord struct {
	ID         string
	Name       string
	Kind       string // class | interface | function | method | import | module
	Package    string
	FilePath   string
	LineStart  int
	LineEnd    int
	IsExported bool
	Signature  string
	Language   string
	Hash       string
}

type RelationRecord struct {
	FromID           string
	ToID             string
	ClaimType        string // IMPORTS | INHERITS | IMPLEMENTS | CALLS
	IsTypeOnly       bool
	Confidence       float64
	ResolutionStatus string // RESOLVED | AMBIGUOUS
	ResolutionMethod string // TS_IMPORT | TS_TYPE_ONLY | AST_EXACT | HEURISTIC
	FilePath         string
	Line             int
}

type Result struct {
	Entities      []EntityRecord
	Relationships []RelationRecord
	Fingerprint   string
	Stats         Stats
	Diagnostics   []string
}

type Stats struct {
	Files            int
	CachedFiles      int
	ParsedFiles      int
	InvalidatedFiles []string
	Classes          int
	Interfaces       int
	Functions        int
	Methods          int
	Imports          int
}

type tsConfigPaths struct {
	CompilerOptions struct {
		BaseURL string              `json:"baseUrl"`
		Paths   map[string][]string `json:"paths"`
		AllowJS *bool               `json:"allowJs"`
	} `json:"compilerOptions"`
}

// AnalyzeDirectory parses TypeScript and JavaScript files under rootPath and resolves
// cross-file imports (including tsconfig/jsconfig paths, workspace package.json exports,
// CommonJS require, dynamic import literals, and barrel re-exports), interface
// implementations, class inheritance, constructor/field types, return-type propagation,
// and method/function calls.
func AnalyzeDirectory(rootPath string) (*Result, error) {
	result := &Result{}
	parser := NewParser()
	defer parser.Close()

	var tsCfg *tsConfigPaths
	hasRootTSConfig := false
	hasJSConfig := false
	for _, cfgName := range []string{"tsconfig.json", "jsconfig.json"} {
		if rawCfg, err := os.ReadFile(filepath.Join(rootPath, cfgName)); err == nil {
			if cfgName == "tsconfig.json" {
				hasRootTSConfig = true
			} else {
				hasJSConfig = true
			}
			var parsedCfg tsConfigPaths
			if parseJSONC(rawCfg, &parsedCfg) == nil && tsCfg == nil {
				tsCfg = &parsedCfg
			}
		}
	}

	var tsFiles []string
	var jsFiles []string
	err := filepath.Walk(rootPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if info.IsDir() {
			base := info.Name()
			if path == rootPath {
				return nil // never skip the directory being analyzed, even "." or a hidden one
			}
			if strings.HasPrefix(base, ".") ||
				base == "node_modules" || base == "dist" ||
				base == "build" || base == "out" || base == "coverage" ||
				base == ".next" || base == ".nuxt" || base == ".turbo" {
				return filepath.SkipDir
			}
			return nil
		}
		ext := filepath.Ext(path)
		if IsTSExtension(ext) {
			tsFiles = append(tsFiles, path)
		} else if IsJSExtension(ext) {
			jsFiles = append(jsFiles, path)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	includeJS := len(tsFiles) == 0 || hasJSConfig || !hasRootTSConfig || (tsCfg != nil && tsCfg.CompilerOptions.AllowJS != nil && *tsCfg.CompilerOptions.AllowJS)
	if hasRootTSConfig && tsCfg != nil && tsCfg.CompilerOptions.AllowJS != nil && !*tsCfg.CompilerOptions.AllowJS && len(tsFiles) > 0 {
		includeJS = false
	}
	files := make([]string, 0, len(tsFiles)+len(jsFiles))
	files = append(files, tsFiles...)
	if includeJS {
		files = append(files, jsFiles...)
	}
	sort.Strings(files)

	moduleIDs := make(map[string]string)       // moduleName → moduleEntityID
	qualifiedIDs := make(map[string]string)    // fullyQualified → entityID
	classIDs := make(map[string]string)        // bare class name → entityID
	classModule := make(map[string]string)     // bare class name → moduleName
	ifaceIDs := make(map[string]string)        // bare interface name → entityID
	moduleByPath := make(map[string]string)    // absolute file path → module name
	funcReturnTypes := make(map[string]string) // qualified fn/method → unwrapped ReturnType

	ctx := context.Background()
	parsedModules := make(map[string]*Module, len(files))
	var parsedFiles []string // parsedModules' keys in walk (sorted) order

	type parsedFileSlot struct {
		filePath   string
		moduleName string
		lang       string
		src        []byte
		mod        *Module
		hit        bool
		ok         bool
	}
	slots := make([]parsedFileSlot, len(files))
	if len(files) > 0 {
		var nextIdx atomic.Int64
		workers := runtime.NumCPU()
		if workers < 2 {
			workers = 2
		}
		if workers > len(files) {
			workers = len(files)
		}
		var wg sync.WaitGroup
		for w := 0; w < workers; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				var wp *Parser
				defer func() {
					if wp != nil {
						wp.Close()
					}
				}()
				for {
					idx := int(nextIdx.Add(1) - 1)
					if idx >= len(files) {
						return
					}
					fp := files[idx]
					src, rErr := os.ReadFile(fp)
					if rErr != nil {
						continue
					}
					modName := deriveModuleName(rootPath, fp)
					lang := LanguageForFile(fp)
					m, hit, _ := ReadCachedModule(rootPath, fp, modName, src)
					if !hit || m == nil {
						if wp == nil {
							wp = NewParser()
						}
						var pErr error
						m, hit, pErr = wp.ParseCached(ctx, rootPath, fp, modName, src)
						if pErr != nil || m == nil {
							continue
						}
					}
					slots[idx] = parsedFileSlot{
						filePath: fp, moduleName: modName, lang: lang, src: src, mod: m, hit: hit, ok: true,
					}
				}
			}()
		}
		wg.Wait()
	}

	for _, sl := range slots {
		if !sl.ok {
			continue
		}
		filePath := sl.filePath
		moduleName := sl.moduleName
		lang := sl.lang
		src := sl.src
		m := sl.mod
		if sl.hit {
			result.Stats.CachedFiles++
		} else {
			result.Stats.ParsedFiles++
			result.Stats.InvalidatedFiles = append(result.Stats.InvalidatedFiles, filePath)
		}
		parsedModules[filePath] = m
		parsedFiles = append(parsedFiles, filePath)
		moduleByPath[filePath] = moduleName
		result.Stats.Files++

		// IDs name the file relative to the repository, so the same
		// repository gives the same IDs wherever it is checked out.
		idFile := repoRelativeFile(rootPath, filePath)
		modID := deterministicID("typescript", "module", moduleName, idFile, 0)
		moduleIDs[moduleName] = modID
		result.Entities = append(result.Entities, EntityRecord{
			ID:         modID,
			Name:       moduleName,
			Kind:       "module",
			Package:    moduleName,
			FilePath:   filePath,
			LineStart:  1,
			LineEnd:    strings.Count(string(src), "\n") + 1,
			IsExported: !strings.HasPrefix(filepath.Base(filePath), "_"),
			Language:   lang,
			Hash:       hashOf(src),
		})

		for _, cls := range m.Classes {
			classID := deterministicID("typescript", "class", moduleName+"."+cls.Name, idFile, cls.LineStart)
			qualifiedIDs[moduleName+"."+cls.Name] = classID
			classIDs[cls.Name] = classID
			classModule[cls.Name] = moduleName
			result.Entities = append(result.Entities, EntityRecord{
				ID:         classID,
				Name:       cls.Name,
				Kind:       "class",
				Package:    moduleName,
				FilePath:   filePath,
				LineStart:  cls.LineStart,
				LineEnd:    cls.LineEnd,
				IsExported: cls.IsExported,
				Signature:  classSignature(cls),
				Language:   lang,
			})
			result.Stats.Classes++

			for _, mth := range cls.Methods {
				methodID := deterministicID("typescript", "method", moduleName+"."+cls.Name+"."+mth.Name, idFile, mth.LineStart)
				qMethod := moduleName + "." + cls.Name + "." + mth.Name
				qualifiedIDs[qMethod] = methodID
				if mth.ReturnType != "" {
					funcReturnTypes[qMethod] = mth.ReturnType
					funcReturnTypes[cls.Name+"."+mth.Name] = mth.ReturnType
				}
				result.Entities = append(result.Entities, EntityRecord{
					ID:         methodID,
					Name:       mth.Name,
					Kind:       "method",
					Package:    moduleName,
					FilePath:   filePath,
					LineStart:  mth.LineStart,
					LineEnd:    mth.LineEnd,
					IsExported: mth.IsExported,
					Signature:  functionSignature(mth),
					Language:   lang,
				})
				result.Stats.Methods++
			}
		}

		for _, iface := range m.Interfaces {
			ifaceID := deterministicID("typescript", "interface", moduleName+"."+iface.Name, idFile, iface.LineStart)
			qualifiedIDs[moduleName+"."+iface.Name] = ifaceID
			ifaceIDs[iface.Name] = ifaceID
			result.Entities = append(result.Entities, EntityRecord{
				ID:         ifaceID,
				Name:       iface.Name,
				Kind:       "interface",
				Package:    moduleName,
				FilePath:   filePath,
				LineStart:  iface.LineStart,
				LineEnd:    iface.LineEnd,
				IsExported: iface.IsExported,
				Signature:  interfaceSignature(iface),
				Language:   lang,
			})
			result.Stats.Interfaces++
		}

		for _, fn := range m.Functions {
			fnID := deterministicID("typescript", "function", moduleName+"."+fn.Name, idFile, fn.LineStart)
			qFn := moduleName + "." + fn.Name
			qualifiedIDs[qFn] = fnID
			if fn.ReturnType != "" {
				funcReturnTypes[qFn] = fn.ReturnType
				funcReturnTypes[fn.Name] = fn.ReturnType
			}
			result.Entities = append(result.Entities, EntityRecord{
				ID:         fnID,
				Name:       fn.Name,
				Kind:       "function",
				Package:    moduleName,
				FilePath:   filePath,
				LineStart:  fn.LineStart,
				LineEnd:    fn.LineEnd,
				IsExported: fn.IsExported,
				Signature:  functionSignature(fn),
				Language:   lang,
			})
			result.Stats.Functions++
		}

		for _, imp := range m.Imports {
			impID := deterministicID("typescript", "import", moduleName+"::"+imp.Source, idFile, imp.Line)
			result.Entities = append(result.Entities, EntityRecord{
				ID:        impID,
				Name:      imp.Source,
				Kind:      "import",
				Package:   moduleName,
				FilePath:  filePath,
				LineStart: imp.Line,
				LineEnd:   imp.Line,
				Language:  lang,
			})
			result.Stats.Imports++
		}
	}

	resolver := newTSResolver(rootPath, moduleByPath, moduleIDs, tsCfg)

	// exportsOf indexes qualifiedIDs by module: module → exported suffix
	// ("Repo", "Repo.fetch") → entity ID.
	//
	// Two files can share a module name (data-table.tsx next to
	// data-table/index.ts). Their exports are merged into one map. This
	// loop used to range over parsedModules and let the last file replace
	// the other's map, so which file's symbols the module exposed changed
	// from run to run (medusa's loyalty plugin gained or lost 9 links).
	exportsOf := make(map[string]map[string]string, len(moduleIDs))
	for _, filePath := range parsedFiles {
		m := parsedModules[filePath]
		prefix := m.Module + "."
		exp := exportsOf[m.Module]
		if exp == nil {
			exp = make(map[string]string)
		}
		for _, cls := range m.Classes {
			exp[cls.Name] = qualifiedIDs[prefix+cls.Name]
			for _, mth := range cls.Methods {
				exp[cls.Name+"."+mth.Name] = qualifiedIDs[prefix+cls.Name+"."+mth.Name]
			}
		}
		for _, iface := range m.Interfaces {
			exp[iface.Name] = qualifiedIDs[prefix+iface.Name]
		}
		for _, fn := range m.Functions {
			exp[fn.Name] = qualifiedIDs[prefix+fn.Name]
		}
		exportsOf[m.Module] = exp
	}

	// Pass 1.5: Propagate barrel re-exports (`export * from './repo'`,
	// `export { OrderRepo as Repo } from './repo'`), repeating until nothing
	// changes so a barrel of barrels (a package index re-exporting folder
	// indexes) exposes everything beneath it.
	type reExportEdge struct {
		module, target string
		exp            Import
	}
	var reEdges []reExportEdge
	for _, filePath := range parsedFiles {
		m := parsedModules[filePath]
		for _, reExp := range m.ReExports {
			targetMod := resolver.resolve(filepath.Dir(filePath), reExp.Source)
			if targetMod == "" {
				if strings.HasPrefix(reExp.Source, ".") || resolver.matchesConfiguredAlias(filepath.Dir(filePath), reExp.Source) {
					result.Diagnostics = append(result.Diagnostics,
						fmt.Sprintf("UNRESOLVED_REEXPORT: %s:%d -> %s", repoRelativeFile(rootPath, filePath), reExp.Line, reExp.Source))
				}
				continue
			}
			if modID, ok := moduleIDs[m.Module]; ok {
				if targetModID, ok2 := moduleIDs[targetMod]; ok2 {
					result.Relationships = append(result.Relationships, RelationRecord{
						FromID:           modID,
						ToID:             targetModID,
						ClaimType:        "IMPORTS",
						Confidence:       1.0,
						ResolutionStatus: "RESOLVED",
						ResolutionMethod: "TS_IMPORT",
						FilePath:         filePath,
						Line:             reExp.Line,
					})
				}
			}
			reEdges = append(reEdges, reExportEdge{module: m.Module, target: targetMod, exp: reExp})
		}
	}
	// A fixed order: when two barrels offer the same name, the first one
	// wins, and map iteration used to decide which was first.
	sort.SliceStable(reEdges, func(i, j int) bool {
		a, b := reEdges[i], reEdges[j]
		if a.module != b.module {
			return a.module < b.module
		}
		if a.target != b.target {
			return a.target < b.target
		}
		return a.exp.Line < b.exp.Line
	})
	for pass := 0; pass < 8; pass++ {
		changed := false
		for _, e := range reEdges {
			dst := exportsOf[e.module]
			if dst == nil {
				dst = make(map[string]string)
				exportsOf[e.module] = dst
			}
			src := exportsOf[e.target]
			if e.exp.Namespace == "*" {
				for suffix, id := range src {
					if _, exists := dst[suffix]; !exists && id != "" {
						dst[suffix] = id
						qualifiedIDs[e.module+"."+suffix] = id
						changed = true
					}
				}
				continue
			}
			for localAlias, origName := range e.exp.NameAliases {
				id, ok := src[origName]
				if !ok || id == "" {
					continue
				}
				if _, exists := dst[localAlias]; !exists {
					dst[localAlias] = id
					qualifiedIDs[e.module+"."+localAlias] = id
					changed = true
				}
				prefix := origName + "."
				for suffix, mID := range src {
					if strings.HasPrefix(suffix, prefix) {
						k := localAlias + "." + strings.TrimPrefix(suffix, prefix)
						if _, exists := dst[k]; !exists {
							dst[k] = mID
							qualifiedIDs[e.module+"."+k] = mID
							changed = true
						}
					}
				}
			}
		}
		if !changed {
			break
		}
	}

	// Pass 2: Extract relationships
	for _, filePath := range parsedFiles {
		m := parsedModules[filePath]
		moduleName := m.Module
		moduleID := moduleIDs[moduleName]

		importedNamespaces := make(map[string]string) // localNS → targetModule
		importedSymbols := make(map[string]string)    // localAlias → targetModule + "." + exportedName

		for _, dyn := range m.UnresolvedDynamic {
			result.Diagnostics = append(result.Diagnostics,
				fmt.Sprintf("UNRESOLVABLE_DYNAMIC_%s: %s:%d -> %s", strings.ToUpper(dyn.Kind), repoRelativeFile(rootPath, filePath), dyn.Line, dyn.Expr))
		}

		importEdgeIdx := make(map[string]int) // moduleID + "|" + targetID -> index in result.Relationships
		for _, imp := range m.Imports {
			targetModule := resolver.resolve(filepath.Dir(filePath), imp.Source)

			resolvedInternal := false
			if targetModule != "" {
				if targetID, ok := moduleIDs[targetModule]; ok {
					resolvedInternal = true
					method := "TS_IMPORT"
					if imp.IsTypeOnly {
						method = "TS_TYPE_ONLY"
					}
					key := moduleID + "|" + targetID
					if idx, exists := importEdgeIdx[key]; exists {
						if result.Relationships[idx].IsTypeOnly && !imp.IsTypeOnly {
							result.Relationships[idx].IsTypeOnly = false
							result.Relationships[idx].ResolutionMethod = "TS_IMPORT"
							result.Relationships[idx].Line = imp.Line
						}
					} else {
						importEdgeIdx[key] = len(result.Relationships)
						result.Relationships = append(result.Relationships, RelationRecord{
							FromID:           moduleID,
							ToID:             targetID,
							ClaimType:        "IMPORTS",
							IsTypeOnly:       imp.IsTypeOnly,
							Confidence:       1.0,
							ResolutionStatus: "RESOLVED",
							ResolutionMethod: method,
							FilePath:         filePath,
							Line:             imp.Line,
						})
					}
				}
			}
			// Cross-extension fallback: when a TypeScript file imports an unindexed
			// on-disk JS/MJS/CJS target (e.g. `../db/legacy.mjs` without allowJs),
			// resolve it to a deterministic module entity without distorting Stats.Files.
			if !resolvedInternal && strings.HasPrefix(imp.Source, ".") {
				if diskPath := resolveRelativeDiskTarget(filepath.Dir(filePath), imp.Source); diskPath != "" {
					if relCheck, rErr := filepath.Rel(rootPath, diskPath); rErr == nil && !strings.HasPrefix(relCheck, "..") {
						diskMod := deriveModuleName(rootPath, diskPath)
						targetID, ok := moduleIDs[diskMod]
						if !ok {
							idDiskFile := repoRelativeFile(rootPath, diskPath)
							targetID = deterministicID("typescript", "module", diskMod, idDiskFile, 0)
							moduleIDs[diskMod] = targetID
							moduleByPath[diskPath] = diskMod
							result.Entities = append(result.Entities, EntityRecord{
								ID:        targetID,
								Name:      diskMod,
								Kind:      "module",
								Package:   diskMod,
								FilePath:  diskPath,
								LineStart: 1,
								LineEnd:   1,
								Language:  LanguageForFile(diskPath),
							})
						}
						targetModule = diskMod
						resolvedInternal = true
						method := "TS_IMPORT"
						if imp.IsTypeOnly {
							method = "TS_TYPE_ONLY"
						}
						key := moduleID + "|" + targetID
						if _, exists := importEdgeIdx[key]; !exists {
							importEdgeIdx[key] = len(result.Relationships)
							result.Relationships = append(result.Relationships, RelationRecord{
								FromID:           moduleID,
								ToID:             targetID,
								ClaimType:        "IMPORTS",
								IsTypeOnly:       imp.IsTypeOnly,
								Confidence:       1.0,
								ResolutionStatus: "RESOLVED",
								ResolutionMethod: method,
								FilePath:         filePath,
								Line:             imp.Line,
							})
						}
					}
				}
			}
			if resolvedInternal && targetModule != "" {
				if imp.Namespace != "" {
					importedNamespaces[imp.Namespace] = targetModule
				}
				if imp.Default != "" {
					importedNamespaces[imp.Default] = targetModule
					importedSymbols[imp.Default] = targetModule + "." + imp.Default
				}
				for localAlias, origName := range imp.NameAliases {
					importedSymbols[localAlias] = targetModule + "." + origName
				}
				for _, origName := range imp.Names {
					if _, exists := importedSymbols[origName]; !exists {
						importedSymbols[origName] = targetModule + "." + origName
					}
				}
			}
			if !resolvedInternal {
				if strings.HasPrefix(imp.Source, ".") {
					result.Diagnostics = append(result.Diagnostics,
						fmt.Sprintf("UNRESOLVED_RELATIVE_IMPORT: %s:%d -> %s", repoRelativeFile(rootPath, filePath), imp.Line, imp.Source))
				} else if resolver.matchesConfiguredAlias(filepath.Dir(filePath), imp.Source) {
					result.Diagnostics = append(result.Diagnostics,
						fmt.Sprintf("UNRESOLVED_ALIAS_IMPORT: %s:%d -> %s", repoRelativeFile(rootPath, filePath), imp.Line, imp.Source))
				}
			}
		}

		resolveTypeBinding := func(callerClass, rawRHS string) string {
			if rawRHS == "" {
				return ""
			}
			if strings.HasPrefix(rawRHS, "this.") && callerClass != "" {
				mName := strings.TrimPrefix(rawRHS, "this.")
				if rt, ok := funcReturnTypes[moduleName+"."+callerClass+"."+mName]; ok && rt != "" {
					return rt
				}
			}
			if qSym, ok := importedSymbols[rawRHS]; ok {
				if rt, hasRT := funcReturnTypes[qSym]; hasRT && rt != "" {
					return rt
				}
			}
			if rt, ok := funcReturnTypes[moduleName+"."+rawRHS]; ok && rt != "" {
				return rt
			}
			if rt, ok := funcReturnTypes[rawRHS]; ok && rt != "" {
				return rt
			}
			return rawRHS
		}

		classFieldTypes := make(map[string]map[string]string)
		classResolvedExtends := make(map[string]string) // cls.Name → qualified base class (e.g. "db.BaseRepo")
		for _, cls := range m.Classes {
			ft := make(map[string]string)
			for _, prop := range cls.Properties {
				if prop.Name != "" && prop.Type != "" {
					ft["this."+prop.Name] = prop.Type
				}
			}
			for _, mth := range cls.Methods {
				for k, v := range mth.LocalTypes {
					if strings.HasPrefix(k, "this.") {
						ft[k] = resolveTypeBinding(cls.Name, v)
					}
				}
			}
			classFieldTypes[cls.Name] = ft

			classID := qualifiedIDs[moduleName+"."+cls.Name]
			if cls.Extends != "" {
				if qSym, ok := importedSymbols[cls.Extends]; ok {
					classResolvedExtends[cls.Name] = qSym
					if baseID, ok := qualifiedIDs[qSym]; ok {
						result.Relationships = append(result.Relationships, RelationRecord{
							FromID:           classID,
							ToID:             baseID,
							ClaimType:        "INHERITS",
							Confidence:       0.95,
							ResolutionStatus: "RESOLVED",
							ResolutionMethod: "AST_EXACT",
							FilePath:         filePath,
							Line:             cls.LineStart,
						})
					}
				} else if baseID, ok := qualifiedIDs[moduleName+"."+cls.Extends]; ok {
					classResolvedExtends[cls.Name] = moduleName + "." + cls.Extends
					result.Relationships = append(result.Relationships, RelationRecord{
						FromID:           classID,
						ToID:             baseID,
						ClaimType:        "INHERITS",
						Confidence:       1.0,
						ResolutionStatus: "RESOLVED",
						ResolutionMethod: "AST_EXACT",
						FilePath:         filePath,
						Line:             cls.LineStart,
					})
				} else if baseID, ok := classIDs[cls.Extends]; ok {
					if cMod, ok := classModule[cls.Extends]; ok {
						classResolvedExtends[cls.Name] = cMod + "." + cls.Extends
					}
					result.Relationships = append(result.Relationships, RelationRecord{
						FromID:           classID,
						ToID:             baseID,
						ClaimType:        "INHERITS",
						Confidence:       0.90,
						ResolutionStatus: "RESOLVED",
						ResolutionMethod: "AST_EXACT",
						FilePath:         filePath,
						Line:             cls.LineStart,
					})
				}
			}
			for _, impl := range cls.Implements {
				if qSym, ok := importedSymbols[impl]; ok {
					if ifaceID, ok := qualifiedIDs[qSym]; ok {
						result.Relationships = append(result.Relationships, RelationRecord{
							FromID:           classID,
							ToID:             ifaceID,
							ClaimType:        "IMPLEMENTS",
							Confidence:       1.0,
							ResolutionStatus: "RESOLVED",
							ResolutionMethod: "AST_EXACT",
							FilePath:         filePath,
							Line:             cls.LineStart,
						})
						continue
					}
				}
				if ifaceID, ok := ifaceIDs[impl]; ok {
					result.Relationships = append(result.Relationships, RelationRecord{
						FromID:           classID,
						ToID:             ifaceID,
						ClaimType:        "IMPLEMENTS",
						Confidence:       1.0,
						ResolutionStatus: "RESOLVED",
						ResolutionMethod: "AST_EXACT",
						FilePath:         filePath,
						Line:             cls.LineStart,
					})
				}
			}
		}
		for _, iface := range m.Interfaces {
			ifaceID := qualifiedIDs[moduleName+"."+iface.Name]
			for _, base := range iface.Extends {
				if qSym, ok := importedSymbols[base]; ok {
					if baseID, ok := qualifiedIDs[qSym]; ok {
						result.Relationships = append(result.Relationships, RelationRecord{
							FromID:           ifaceID,
							ToID:             baseID,
							ClaimType:        "INHERITS",
							Confidence:       0.95,
							ResolutionStatus: "RESOLVED",
							ResolutionMethod: "AST_EXACT",
							FilePath:         filePath,
							Line:             iface.LineStart,
						})
						continue
					}
				}
				if baseID, ok := ifaceIDs[base]; ok {
					result.Relationships = append(result.Relationships, RelationRecord{
						FromID:           ifaceID,
						ToID:             baseID,
						ClaimType:        "INHERITS",
						Confidence:       0.90,
						ResolutionStatus: "RESOLVED",
						ResolutionMethod: "AST_EXACT",
						FilePath:         filePath,
						Line:             iface.LineStart,
					})
				}
			}
		}

		resolveMethodOnType := func(typeName, mName string) string {
			if typeName == "" || mName == "" {
				return ""
			}
			if qClass, ok := importedSymbols[typeName]; ok {
				if tid, ok := qualifiedIDs[qClass+"."+mName]; ok {
					return tid
				}
			}
			if dotT := strings.IndexByte(typeName, '.'); dotT > 0 {
				nsAlias := typeName[:dotT]
				clsName := typeName[dotT+1:]
				if targetMod, ok := importedNamespaces[nsAlias]; ok {
					if tid, ok := qualifiedIDs[targetMod+"."+clsName+"."+mName]; ok {
						return tid
					}
				}
			}
			if tid, ok := qualifiedIDs[moduleName+"."+typeName+"."+mName]; ok {
				return tid
			}
			if tid, ok := qualifiedIDs[typeName+"."+mName]; ok {
				return tid
			}
			if cMod, ok := classModule[typeName]; ok {
				if tid, ok := qualifiedIDs[cMod+"."+typeName+"."+mName]; ok {
					return tid
				}
			}
			return ""
		}

		resolveTSTarget := func(callerClass string, localTypes map[string]string, rawCallee string) (string, float64, string) {
			// 0. Chained call: `this.getRepo().fetchOrder` or `getRepo().fetchOrder`
			if strings.Contains(rawCallee, "().") {
				parts := strings.SplitN(rawCallee, "().", 2)
				producer := parts[0]
				mName := parts[1]
				retType := resolveTypeBinding(callerClass, producer)
				if tid := resolveMethodOnType(retType, mName); tid != "" {
					return tid, 0.95, "AST_EXACT"
				}
			}

			// 1. super.<method>() inside a subclass
			if strings.HasPrefix(rawCallee, "super.") && callerClass != "" {
				mName := strings.TrimPrefix(rawCallee, "super.")
				if qBase := classResolvedExtends[callerClass]; qBase != "" {
					if tid, ok := qualifiedIDs[qBase+"."+mName]; ok {
						return tid, 0.95, "AST_EXACT"
					}
				}
			}

			// 2. Direct this.<method>() or this.<field>.<method>()
			if strings.HasPrefix(rawCallee, "this.") && callerClass != "" {
				rest := strings.TrimPrefix(rawCallee, "this.")
				if !strings.Contains(rest, ".") {
					if tid, ok := qualifiedIDs[moduleName+"."+callerClass+"."+rest]; ok {
						return tid, 0.95, "AST_EXACT"
					}
					if qBase := classResolvedExtends[callerClass]; qBase != "" {
						if tid, ok := qualifiedIDs[qBase+"."+rest]; ok {
							return tid, 0.95, "AST_EXACT"
						}
					}
				} else {
					parts := strings.SplitN(rest, ".", 2)
					fieldKey := "this." + parts[0]
					mName := parts[1]
					typeName := resolveTypeBinding(callerClass, localTypes[fieldKey])
					if typeName == "" && classFieldTypes[callerClass] != nil {
						typeName = classFieldTypes[callerClass][fieldKey]
					}
					if tid := resolveMethodOnType(typeName, mName); tid != "" {
						return tid, 0.95, "AST_EXACT"
					}
				}
			}

			// 3. Dotted call: `ns.fn()`, `ClassAlias.staticFn()`, or `localInstance.method()`
			if dotIdx := strings.IndexByte(rawCallee, '.'); dotIdx > 0 {
				prefix := rawCallee[:dotIdx]
				member := rawCallee[dotIdx+1:]

				if rawVarType, ok := localTypes[prefix]; ok {
					varType := resolveTypeBinding(callerClass, rawVarType)
					if tid := resolveMethodOnType(varType, member); tid != "" {
						return tid, 0.95, "AST_EXACT"
					}
				}

				if targetMod, ok := importedNamespaces[prefix]; ok {
					if tid, ok := qualifiedIDs[targetMod+"."+member]; ok {
						return tid, 0.95, "AST_EXACT"
					}
					if tid, ok := qualifiedIDs[targetMod+"."+member+".constructor"]; ok {
						return tid, 0.95, "AST_EXACT"
					}
				}

				if targetSym, ok := importedSymbols[prefix]; ok {
					if tid, ok := qualifiedIDs[targetSym+"."+member]; ok {
						return tid, 0.95, "AST_EXACT"
					}
				}
			}

			// 4. Named import or alias call: `import { foo as bar } from './mod'; bar()`
			if targetSym, ok := importedSymbols[rawCallee]; ok {
				if tid, ok := qualifiedIDs[targetSym]; ok {
					return tid, 0.95, "AST_EXACT"
				}
				if tid, ok := qualifiedIDs[targetSym+".constructor"]; ok {
					return tid, 0.95, "AST_EXACT"
				}
			}

			// 5. Same-module function/class
			if tid, ok := qualifiedIDs[moduleName+"."+rawCallee]; ok {
				return tid, 0.95, "AST_EXACT"
			}
			if tid, ok := qualifiedIDs[rawCallee]; ok {
				return tid, 0.95, "AST_EXACT"
			}
			return "", 0, ""
		}

		// REFERENCES: a function's declared parameter and return types, and
		// a class's or interface's property types, are uses of those types.
		// Without them a request type such as medusa's SelectParams counted
		// only the interfaces that extend it.
		resolveTypeRef := func(t string) string {
			t = strings.TrimSpace(t)
			if t == "" {
				return ""
			}
			if dot := strings.IndexByte(t, '.'); dot > 0 {
				if targetMod, ok := importedNamespaces[t[:dot]]; ok {
					return qualifiedIDs[targetMod+"."+t[dot+1:]]
				}
				return ""
			}
			if qSym, ok := importedSymbols[t]; ok {
				return qualifiedIDs[qSym]
			}
			return qualifiedIDs[moduleName+"."+t]
		}
		emitTypeRefs := func(fromID string, types []string, line int) {
			if fromID == "" {
				return
			}
			seen := map[string]bool{}
			for _, t := range types {
				tid := resolveTypeRef(t)
				if tid == "" || tid == fromID || seen[tid] {
					continue
				}
				seen[tid] = true
				result.Relationships = append(result.Relationships, RelationRecord{
					FromID:           fromID,
					ToID:             tid,
					ClaimType:        "REFERENCES",
					Confidence:       0.95,
					ResolutionStatus: "RESOLVED",
					ResolutionMethod: "AST_EXACT",
					FilePath:         filePath,
					Line:             line,
				})
			}
		}
		for _, fn := range m.Functions {
			emitTypeRefs(qualifiedIDs[moduleName+"."+fn.Name], append(append([]string{}, fn.ParamTypes...), fn.ReturnType), fn.LineStart)
		}
		for _, cls := range m.Classes {
			var props []string
			for _, p := range cls.Properties {
				props = append(props, p.Type)
			}
			emitTypeRefs(qualifiedIDs[moduleName+"."+cls.Name], props, cls.LineStart)
			for _, mth := range cls.Methods {
				emitTypeRefs(qualifiedIDs[moduleName+"."+cls.Name+"."+mth.Name], append(append([]string{}, mth.ParamTypes...), mth.ReturnType), mth.LineStart)
			}
		}
		for _, iface := range m.Interfaces {
			var props []string
			for _, p := range iface.Properties {
				props = append(props, p.Type)
			}
			emitTypeRefs(qualifiedIDs[moduleName+"."+iface.Name], props, iface.LineStart)
		}

		for _, fn := range m.Functions {
			fromID := qualifiedIDs[moduleName+"."+fn.Name]
			seen := make(map[string]bool)
			for idx, callee := range fn.Calls {
				callLine := fn.LineStart
				if idx < len(fn.CallSites) && fn.CallSites[idx].Line > 0 {
					callLine = fn.CallSites[idx].Line
				}
				if tid, conf, method := resolveTSTarget("", fn.LocalTypes, callee); tid != "" && !seen[tid] {
					seen[tid] = true
					result.Relationships = append(result.Relationships, RelationRecord{
						FromID:           fromID,
						ToID:             tid,
						ClaimType:        "CALLS",
						Confidence:       conf,
						ResolutionStatus: "RESOLVED",
						ResolutionMethod: method,
						FilePath:         filePath,
						Line:             callLine,
					})
				}
			}
		}
		for _, cls := range m.Classes {
			for _, mth := range cls.Methods {
				fromID := qualifiedIDs[moduleName+"."+cls.Name+"."+mth.Name]
				seen := make(map[string]bool)
				for idx, callee := range mth.Calls {
					callLine := mth.LineStart
					if idx < len(mth.CallSites) && mth.CallSites[idx].Line > 0 {
						callLine = mth.CallSites[idx].Line
					}
					if tid, conf, method := resolveTSTarget(cls.Name, mth.LocalTypes, callee); tid != "" && !seen[tid] {
						seen[tid] = true
						result.Relationships = append(result.Relationships, RelationRecord{
							FromID:           fromID,
							ToID:             tid,
							ClaimType:        "CALLS",
							Confidence:       conf,
							ResolutionStatus: "RESOLVED",
							ResolutionMethod: method,
							FilePath:         filePath,
							Line:             callLine,
						})
					}
				}
			}
		}
	}

	sort.Slice(result.Entities, func(i, j int) bool { return result.Entities[i].ID < result.Entities[j].ID })
	sort.Slice(result.Relationships, func(i, j int) bool {
		a, b := result.Relationships[i], result.Relationships[j]
		if a.FromID != b.FromID {
			return a.FromID < b.FromID
		}
		if a.ToID != b.ToID {
			return a.ToID < b.ToID
		}
		return a.ClaimType < b.ClaimType
	})
	sort.Strings(result.Diagnostics)

	result.Fingerprint = computeFingerprint(result)
	return result, nil
}

func resolveTSImportTarget(rootPath, currentDir, importPath string, moduleByPath, moduleIDs map[string]string, tsCfg *tsConfigPaths) string {
	if strings.HasPrefix(importPath, ".") {
		return resolveRelativeImport(currentDir, importPath, moduleByPath)
	}
	if tsCfg != nil {
		baseDir := rootPath
		if tsCfg.CompilerOptions.BaseURL != "" {
			baseDir = filepath.Join(rootPath, tsCfg.CompilerOptions.BaseURL)
		}
		for _, pattern := range SortedPathPatterns(tsCfg.CompilerOptions.Paths) {
			targets := tsCfg.CompilerOptions.Paths[pattern]
			if strings.Contains(pattern, "*") {
				prefix := strings.TrimSuffix(pattern, "*")
				if strings.HasPrefix(importPath, prefix) {
					rest := strings.TrimPrefix(importPath, prefix)
					for _, t := range targets {
						resolved := strings.ReplaceAll(t, "*", rest)
						if mod := resolveRelativeImport(baseDir, "./"+resolved, moduleByPath); mod != "" {
							return mod
						}
					}
				}
			} else if pattern == importPath {
				for _, t := range targets {
					if mod := resolveRelativeImport(baseDir, "./"+t, moduleByPath); mod != "" {
						return mod
					}
				}
			}
		}
		if tsCfg.CompilerOptions.BaseURL != "" {
			if mod := resolveRelativeImport(baseDir, "./"+importPath, moduleByPath); mod != "" {
				return mod
			}
		}
	}
	// Fallback check against workspace modules
	dotted := strings.ReplaceAll(strings.TrimPrefix(importPath, "@/"), "/", ".")
	if _, ok := moduleIDs[dotted]; ok {
		return dotted
	}
	if _, ok := moduleIDs["src."+dotted]; ok {
		return "src." + dotted
	}
	return importPath
}

func resolveRelativeImport(currentDir, importPath string, moduleByPath map[string]string) string {
	exact := filepath.Clean(filepath.Join(currentDir, importPath))
	if mod, ok := moduleByPath[exact]; ok {
		return mod
	}
	stem := filepath.Clean(filepath.Join(currentDir, TrimJSOrTSExtension(importPath)))
	for _, ext := range jstsFileExts {
		if mod, ok := moduleByPath[stem+ext]; ok {
			return mod
		}
	}
	for _, ext := range jstsFileExts {
		if mod, ok := moduleByPath[filepath.Join(stem, "index"+ext)]; ok {
			return mod
		}
	}
	return ""
}

func resolveRelativeDiskTarget(currentDir, importPath string) string {
	exact := filepath.Clean(filepath.Join(currentDir, importPath))
	if st, err := os.Stat(exact); err == nil && !st.IsDir() && IsJSOrTSExtension(filepath.Ext(exact)) {
		return exact
	}
	stem := filepath.Clean(filepath.Join(currentDir, TrimJSOrTSExtension(importPath)))
	for _, ext := range jstsFileExts {
		cand := stem + ext
		if st, err := os.Stat(cand); err == nil && !st.IsDir() {
			return cand
		}
	}
	for _, ext := range jstsFileExts {
		cand := filepath.Join(stem, "index"+ext)
		if st, err := os.Stat(cand); err == nil && !st.IsDir() {
			return cand
		}
	}
	return ""
}

func deriveModuleName(root, filePath string) string {
	rel, err := filepath.Rel(root, filePath)
	if err != nil {
		rel = filePath
	}
	rel = TrimJSOrTSExtension(rel)
	rel = strings.ReplaceAll(rel, string(filepath.Separator), ".")
	rel = strings.TrimSuffix(rel, ".index")
	if rel == "index" || rel == "" {
		return filepath.Base(root)
	}
	return rel
}

// repoRelativeFile is filePath relative to rootPath, with forward slashes.
func repoRelativeFile(rootPath, filePath string) string {
	if rel, err := filepath.Rel(rootPath, filePath); err == nil && !strings.HasPrefix(rel, "..") {
		return filepath.ToSlash(rel)
	}
	return filepath.ToSlash(filePath)
}

func deterministicID(lang, kind, qualified, file string, line int) string {
	data := fmt.Sprintf("%s|%s|%s|%s|%d", lang, kind, qualified, file, line)
	return uuid.NewSHA1(uuid.NameSpaceURL, []byte(data)).String()
}

func hashOf(data []byte) string {
	h := sha256.Sum256(data)
	return fmt.Sprintf("%x", h[:16])
}

func classSignature(c Class) string {
	parts := []string{}
	if c.IsAbstract {
		parts = append(parts, "abstract ")
	}
	sig := "class " + c.Name
	if c.Extends != "" {
		sig += " extends " + c.Extends
	}
	if len(c.Implements) > 0 {
		sig += " implements " + strings.Join(c.Implements, ", ")
	}
	return strings.Join(parts, "") + sig
}

func interfaceSignature(i Interface) string {
	sig := "interface " + i.Name
	if len(i.Extends) > 0 {
		sig += " extends " + strings.Join(i.Extends, ", ")
	}
	return sig
}

func functionSignature(f Function) string {
	prefix := ""
	if f.IsAsync {
		prefix = "async "
	}
	sig := prefix + "function " + f.Name + "(" + strings.Join(f.Params, ", ") + ")"
	if f.ReturnType != "" {
		sig += ": " + f.ReturnType
	}
	return sig
}

func computeFingerprint(r *Result) string {
	var b strings.Builder
	for _, e := range r.Entities {
		b.WriteString(e.ID)
		b.WriteByte('\n')
	}
	for _, rel := range r.Relationships {
		b.WriteString(rel.FromID)
		b.WriteByte('|')
		b.WriteString(rel.ToID)
		b.WriteByte('|')
		b.WriteString(rel.ClaimType)
		b.WriteByte('\n')
	}
	h := sha256.Sum256([]byte(b.String()))
	return fmt.Sprintf("%x", h[:16])
}
