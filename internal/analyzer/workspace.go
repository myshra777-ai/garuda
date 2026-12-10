//Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package analyzer

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"
)

// ModuleDescriptor records the identity, filesystem location, and Go version of a Go module.
type ModuleDescriptor struct {
	ModulePath string `json:"module_path"`
	RootPath   string `json:"root_path"`
	GoVersion  string `json:"go_version"`
}

// WorkspaceContext indexes all modules and resolvable package import paths across the workspace.
type WorkspaceContext struct {
	RootPath      string                       `json:"root_path"`
	IsGoWork      bool                         `json:"is_go_work"`
	Modules       map[string]*ModuleDescriptor `json:"modules"`                  // Key: ModulePath -> ModuleDescriptor
	PackageRoots  map[string]string            `json:"package_roots"`            // Key: Fully-Qualified Import Path -> Directory Path
	ExternalRoots map[string]string            `json:"external_roots,omitempty"` // Key: External ModulePath -> Local Replace / Offline GOMODCACHE Dir
}

// DiscoverWorkspace scans the given root directory for `go.work` or standalone `go.mod` files
// and builds a unified index mapping every package import path to its filesystem directory.
func DiscoverWorkspace(rootDir string) (*WorkspaceContext, error) {
	absRoot, err := filepath.Abs(rootDir)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve workspace absolute path: %w", err)
	}

	info, err := os.Stat(absRoot)
	if err != nil {
		return nil, fmt.Errorf("workspace root does not exist: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("workspace root is not a directory: %s", absRoot)
	}

	ws := &WorkspaceContext{
		RootPath:      absRoot,
		Modules:       make(map[string]*ModuleDescriptor),
		PackageRoots:  make(map[string]string),
		ExternalRoots: make(map[string]string),
	}

	workFilePath := filepath.Join(absRoot, "go.work")
	if data, err := os.ReadFile(workFilePath); err == nil {
		ws.IsGoWork = true
		if err := parseGoWork(absRoot, data, ws); err != nil {
			return nil, fmt.Errorf("failed to parse go.work: %w", err)
		}
	} else {
		if err := scanForGoMods(absRoot, ws); err != nil {
			return nil, fmt.Errorf("failed to scan go.mod files: %w", err)
		}
	}

	if len(ws.Modules) == 0 {
		return nil, fmt.Errorf("no Go modules found in workspace root: %s", absRoot)
	}

	if err := indexWorkspacePackages(ws); err != nil {
		return nil, fmt.Errorf("failed to index workspace packages: %w", err)
	}

	indexOfflineExternalModules(ws)

	return ws, nil
}

// parseGoWork extracts all active module directories declared in `go.work`.
func parseGoWork(workDir string, data []byte, ws *WorkspaceContext) error {
	f, err := modfile.ParseWork("go.work", data, nil)
	if err != nil {
		return err
	}

	for _, use := range f.Use {
		modRelPath := filepath.FromSlash(use.Path)
		modDir := filepath.Join(workDir, modRelPath)

		modFilePath := filepath.Join(modDir, "go.mod")
		modBytes, err := os.ReadFile(modFilePath)
		if err != nil {
			continue // Skip unreadable or missing nested module directories
		}

		mf, err := modfile.Parse("go.mod", modBytes, nil)
		if err != nil || mf.Module == nil {
			continue
		}

		goVersion := ""
		if mf.Go != nil {
			goVersion = mf.Go.Version
		}

		ws.Modules[mf.Module.Mod.Path] = &ModuleDescriptor{
			ModulePath: mf.Module.Mod.Path,
			RootPath:   modDir,
			GoVersion:  goVersion,
		}
	}
	return nil
}

// scanForGoMods recursively walks directories to locate all `go.mod` declarations.
func scanForGoMods(rootDir string, ws *WorkspaceContext) error {
	return filepath.WalkDir(rootDir, func(filePath string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() {
			return nil
		}

		name := d.Name()
		if isIgnoredDir(name) && filePath != rootDir {
			return filepath.SkipDir
		}

		modFilePath := filepath.Join(filePath, "go.mod")
		modBytes, err := os.ReadFile(modFilePath)
		if err != nil {
			return nil
		}

		mf, err := modfile.Parse("go.mod", modBytes, nil)
		if err != nil || mf.Module == nil {
			return nil
		}

		goVersion := ""
		if mf.Go != nil {
			goVersion = mf.Go.Version
		}

		ws.Modules[mf.Module.Mod.Path] = &ModuleDescriptor{
			ModulePath: mf.Module.Mod.Path,
			RootPath:   filePath,
			GoVersion:  goVersion,
		}
		return nil
	})
}

// indexWorkspacePackages walks each discovered module root to map import paths to filesystem folders.
func indexWorkspacePackages(ws *WorkspaceContext) error {
	for modPath, modDesc := range ws.Modules {
		err := filepath.WalkDir(modDesc.RootPath, func(dirPath string, d fs.DirEntry, err error) error {
			if err != nil || !d.IsDir() {
				return nil
			}

			name := d.Name()
			if isIgnoredDir(name) && dirPath != modDesc.RootPath {
				return filepath.SkipDir
			}

			// Exclude sub-modules embedded inside this directory tree (they are indexed by their own descriptor)
			if dirPath != modDesc.RootPath {
				if _, err := os.Stat(filepath.Join(dirPath, "go.mod")); err == nil {
					return filepath.SkipDir
				}
			}

			// Only index directories that contain at least one .go file
			if !hasGoSourceFiles(dirPath) {
				return nil
			}

			rel, err := filepath.Rel(modDesc.RootPath, dirPath)
			if err != nil {
				return nil
			}

			var pkgImportPath string
			if rel == "." {
				pkgImportPath = modPath
			} else {
				pkgImportPath = path.Join(modPath, filepath.ToSlash(rel))
			}

			ws.PackageRoots[pkgImportPath] = dirPath
			return nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func hasGoSourceFiles(dirPath string) bool {
	entries, err := os.ReadDir(dirPath)
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".go") {
			return true
		}
	}
	return false
}

func isIgnoredDir(name string) bool {
	if name == ".git" || name == "vendor" || name == "node_modules" || name == "testdata" || name == "garuda_video_build" || name == "dist" || name == "bin" {
		return true
	}
	if len(name) > 1 && strings.HasPrefix(name, ".") {
		return true
	}
	return false
}

func resolveGoModCacheDir() string {
	if c := strings.TrimSpace(os.Getenv("GOMODCACHE")); c != "" {
		if strings.EqualFold(c, "off") {
			return ""
		}
		return c
	}
	if gp := strings.TrimSpace(os.Getenv("GOPATH")); gp != "" {
		return filepath.Join(filepath.SplitList(gp)[0], "pkg", "mod")
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, "go", "pkg", "mod")
	}
	return ""
}

func resolveCachedModuleDir(modCache, modPath, version string) string {
	if modCache == "" || modPath == "" || version == "" {
		return ""
	}
	escPath, err := module.EscapePath(modPath)
	if err != nil {
		return ""
	}
	escVer, err := module.EscapeVersion(version)
	if err != nil {
		return ""
	}
	cand := filepath.Join(modCache, filepath.FromSlash(escPath)+"@"+escVer)
	if info, err := os.Stat(cand); err == nil && info.IsDir() {
		return cand
	}
	return ""
}

// indexOfflineExternalModules records existing offline replace targets and
// exact GOMODCACHE directories declared in each module's go.mod (plus go.work).
// Missing or uncached dependencies are never fabricated; they remain absent
// so incomplete type resolution stays explicitly reported.
func indexOfflineExternalModules(ws *WorkspaceContext) {
	if ws == nil {
		return
	}
	if ws.ExternalRoots == nil {
		ws.ExternalRoots = make(map[string]string)
	}
	modCache := resolveGoModCacheDir()

	applyGoMod := func(modDir string, mf *modfile.File) {
		if mf == nil {
			return
		}
		replaced := make(map[string]bool)
		for _, rep := range mf.Replace {
			if rep == nil {
				continue
			}
			oldPath := rep.Old.Path
			if _, isInternal := ws.Modules[oldPath]; isInternal {
				continue
			}
			if rep.New.Version == "" {
				cand := filepath.FromSlash(rep.New.Path)
				if !filepath.IsAbs(cand) {
					cand = filepath.Join(modDir, cand)
				}
				cand = filepath.Clean(cand)
				if info, err := os.Stat(cand); err == nil && info.IsDir() {
					ws.ExternalRoots[oldPath] = cand
					replaced[oldPath] = true
				}
			} else if cand := resolveCachedModuleDir(modCache, rep.New.Path, rep.New.Version); cand != "" {
				ws.ExternalRoots[oldPath] = cand
				replaced[oldPath] = true
			}
		}
		for _, req := range mf.Require {
			if req == nil {
				continue
			}
			modPath := req.Mod.Path
			if _, isInternal := ws.Modules[modPath]; isInternal || replaced[modPath] {
				continue
			}
			if _, exists := ws.ExternalRoots[modPath]; exists {
				continue
			}
			if cand := resolveCachedModuleDir(modCache, modPath, req.Mod.Version); cand != "" {
				ws.ExternalRoots[modPath] = cand
			}
		}
	}

	if ws.IsGoWork {
		if workData, err := os.ReadFile(filepath.Join(ws.RootPath, "go.work")); err == nil {
			if wf, err := modfile.ParseWork("go.work", workData, nil); err == nil {
				for _, rep := range wf.Replace {
					if rep == nil {
						continue
					}
					if _, isInternal := ws.Modules[rep.Old.Path]; isInternal {
						continue
					}
					if rep.New.Version == "" {
						cand := filepath.FromSlash(rep.New.Path)
						if !filepath.IsAbs(cand) {
							cand = filepath.Join(ws.RootPath, cand)
						}
						cand = filepath.Clean(cand)
						if info, err := os.Stat(cand); err == nil && info.IsDir() {
							ws.ExternalRoots[rep.Old.Path] = cand
						}
					} else if cand := resolveCachedModuleDir(modCache, rep.New.Path, rep.New.Version); cand != "" {
						ws.ExternalRoots[rep.Old.Path] = cand
					}
				}
			}
		}
	}

	// Process modules in deterministic root-first order (shallower RootPath and
	// root module first, then lexicographical module path) so root go.mod
	// dependency versions always deterministically win over nested example modules.
	modNames := make([]string, 0, len(ws.Modules))
	for name, desc := range ws.Modules {
		if desc != nil {
			modNames = append(modNames, name)
		}
	}
	sort.Slice(modNames, func(i, j int) bool {
		di := ws.Modules[modNames[i]]
		dj := ws.Modules[modNames[j]]
		ri := filepath.Clean(di.RootPath) == filepath.Clean(ws.RootPath)
		rj := filepath.Clean(dj.RootPath) == filepath.Clean(ws.RootPath)
		if ri != rj {
			return ri
		}
		li := strings.Count(filepath.ToSlash(di.RootPath), "/")
		lj := strings.Count(filepath.ToSlash(dj.RootPath), "/")
		if li != lj {
			return li < lj
		}
		return modNames[i] < modNames[j]
	})

	for _, modName := range modNames {
		desc := ws.Modules[modName]
		modBytes, err := os.ReadFile(filepath.Join(desc.RootPath, "go.mod"))
		if err != nil {
			continue
		}
		if mf, err := modfile.Parse("go.mod", modBytes, nil); err == nil {
			applyGoMod(desc.RootPath, mf)
		}
	}
}
