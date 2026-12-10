// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package analyzer

import (
	"bytes"
	"crypto/sha256"
	"encoding/gob"
	"encoding/hex"
	"fmt"
	"go/build"
	"go/types"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"golang.org/x/tools/go/gcexportdata"
)

const goExportCacheSchemaVersion = "go_export_v1_wave6"

type cachedExportPackage struct {
	SchemaVersion  string
	GoVersion      string
	PkgPath        string
	Imports        []string
	ExportData     []byte
	ExternalErrors int
}

// SetLocalCompositeHashes provides workspace manifest and composite dependency hashes
// so cached workspace packages invalidate cleanly when transitive dependencies,
// go.mod replace directives, or go.work configuration change.
func (imp *MultiModuleImporter) SetLocalCompositeHashes(manifestDigest []byte, compHashes map[string][]byte) {
	imp.mu.Lock()
	defer imp.mu.Unlock()
	if len(manifestDigest) > 0 {
		imp.manifestDigest = append([]byte(nil), manifestDigest...)
	}
	if len(compHashes) > 0 {
		imp.localCompHashes = make(map[string]string, len(compHashes))
		for k, v := range compHashes {
			imp.localCompHashes[k] = hex.EncodeToString(v)
		}
	}
}

func (imp *MultiModuleImporter) computeExportCacheKey(pkgPath, dirPath string, isExternal bool) (string, bool) {
	if CacheDisabled() {
		return "", false
	}
	dirHash, err := ComputePackageTreeHash(dirPath)
	if err != nil {
		return "", false
	}

	imp.mu.RLock()
	bctx := build.Default
	if imp.buildCtx != nil {
		bctx = *imp.buildCtx
	}
	manifestHex := hex.EncodeToString(imp.manifestDigest)
	compHex := imp.localCompHashes[pkgPath]
	rootPath := ""
	if imp.ws != nil {
		rootPath = filepath.Clean(imp.ws.RootPath)
	}
	imp.mu.RUnlock()

	tags := append([]string(nil), bctx.BuildTags...)
	sort.Strings(tags)

	h := sha256.New()
	h.Write([]byte(goExportCacheSchemaVersion))
	h.Write([]byte("|"))
	h.Write([]byte(runtime.Version()))
	h.Write([]byte(fmt.Sprintf("|%s/%s|cgo=%t|tags=%s", bctx.GOOS, bctx.GOARCH, bctx.CgoEnabled, strings.Join(tags, ","))))
	h.Write([]byte("|pkg=" + pkgPath))
	if isExternal {
		h.Write([]byte("|extDir=" + filepath.Clean(dirPath)))
	} else {
		h.Write([]byte("|wsRoot=" + rootPath))
		h.Write([]byte("|comp=" + compHex))
	}
	h.Write([]byte("|manifest=" + manifestHex))
	h.Write([]byte("|dirHash="))
	h.Write(dirHash)
	return hex.EncodeToString(h.Sum(nil)), true
}

func exportCacheBlobPath(cacheKey string) string {
	dir := DefaultDiskCacheDir("go_export_v1")
	return filepath.Join(dir, cacheKey[:2], cacheKey+".gob")
}

func collectPkgImportPaths(root *types.Package) []string {
	seen := make(map[string]bool)
	var out []string
	var walk func(p *types.Package)
	walk = func(p *types.Package) {
		for _, dep := range p.Imports() {
			dp := dep.Path()
			if dp == "" || dp == "unsafe" || seen[dp] {
				continue
			}
			seen[dp] = true
			walk(dep)
			out = append(out, dp)
		}
	}
	walk(root)
	return out
}

func (imp *MultiModuleImporter) tryLoadExportCache(cacheKey, pkgPath, dirPath string) (*types.Package, int, bool) {
	if cacheKey == "" || CacheDisabled() {
		return nil, 0, false
	}
	blobPath := exportCacheBlobPath(cacheKey)
	raw, err := os.ReadFile(blobPath)
	if err != nil {
		return nil, 0, false
	}
	var entry cachedExportPackage
	if err := gob.NewDecoder(bytes.NewReader(raw)).Decode(&entry); err != nil {
		_ = os.Remove(blobPath)
		return nil, 0, false
	}
	if entry.SchemaVersion != goExportCacheSchemaVersion ||
		entry.GoVersion != runtime.Version() ||
		entry.PkgPath != pkgPath ||
		len(entry.ExportData) == 0 {
		_ = os.Remove(blobPath)
		return nil, 0, false
	}

	for _, depPath := range entry.Imports {
		if depPath == "" || depPath == "unsafe" || depPath == pkgPath {
			continue
		}
		imp.mu.RLock()
		loaded, ok := imp.packages[depPath]
		imp.mu.RUnlock()
		if ok && loaded != nil && loaded.Complete() {
			continue
		}
		if _, impErr := imp.ImportFrom(depPath, dirPath, 0); impErr != nil {
			// Transitive dependency no longer resolves cleanly; fall back to source check.
			return nil, 0, false
		}
	}

	imp.mu.RLock()
	importsSnap := make(map[string]*types.Package, len(imp.packages)+1)
	for k, v := range imp.packages {
		if v != nil && v.Complete() {
			importsSnap[k] = v
		}
	}
	importsSnap["unsafe"] = types.Unsafe
	imp.mu.RUnlock()

	pkg, err := gcexportdata.Read(bytes.NewReader(entry.ExportData), imp.fset, importsSnap, pkgPath)
	if err != nil || pkg == nil || !pkg.Complete() {
		_ = os.Remove(blobPath)
		return nil, 0, false
	}
	imp.mu.Lock()
	for k, v := range importsSnap {
		if k != "" && v != nil && v.Complete() {
			if _, exists := imp.packages[k]; !exists {
				imp.packages[k] = v
			}
		}
	}
	imp.mu.Unlock()
	return pkg, entry.ExternalErrors, true
}

func (imp *MultiModuleImporter) saveExportCache(cacheKey, pkgPath string, pkg *types.Package, extErrCount int) {
	if cacheKey == "" || CacheDisabled() || pkg == nil || !pkg.Complete() || extErrCount > 0 {
		return
	}
	var exportBuf bytes.Buffer
	if err := gcexportdata.Write(&exportBuf, imp.fset, pkg); err != nil || exportBuf.Len() == 0 {
		return
	}
	entry := cachedExportPackage{
		SchemaVersion:  goExportCacheSchemaVersion,
		GoVersion:      runtime.Version(),
		PkgPath:        pkgPath,
		Imports:        collectPkgImportPaths(pkg),
		ExportData:     exportBuf.Bytes(),
		ExternalErrors: extErrCount,
	}
	var gobBuf bytes.Buffer
	if err := gob.NewEncoder(&gobBuf).Encode(&entry); err != nil {
		return
	}
	blobPath := exportCacheBlobPath(cacheKey)
	if err := os.MkdirAll(filepath.Dir(blobPath), 0o755); err != nil {
		return
	}
	tmp, err := os.CreateTemp(filepath.Dir(blobPath), "goexp-*.tmp")
	if err != nil {
		return
	}
	tmpName := tmp.Name()
	_, wErr := tmp.Write(gobBuf.Bytes())
	cErr := tmp.Close()
	if wErr != nil || cErr != nil {
		_ = os.Remove(tmpName)
		return
	}
	_ = os.Rename(tmpName, blobPath)
}
