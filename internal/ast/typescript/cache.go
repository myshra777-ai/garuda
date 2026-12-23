// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package typescript

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/gob"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const tsParserCacheVersion = "ts_mod_v1_wave4"

func astCacheDir() string {
	if v := strings.TrimSpace(os.Getenv("GARUDA_DISABLE_CACHE")); v == "1" || strings.EqualFold(v, "true") {
		return ""
	}
	if env := strings.TrimSpace(os.Getenv("GARUDA_CACHE_DIR")); env != "" {
		return filepath.Join(env, "ast_ts_v1")
	}
	if xdg := strings.TrimSpace(os.Getenv("XDG_CACHE_HOME")); xdg != "" {
		return filepath.Join(xdg, "garuda", "ast_ts_v1")
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, ".garuda", "cache", "ast_ts_v1")
	}
	return filepath.Join(os.TempDir(), "garuda-cache", "ast_ts_v1")
}

func moduleCachePath(cacheDir, rootPath, relPath, moduleName string, src []byte) string {
	return moduleCachePathFor(tsParserBackend, cacheDir, rootPath, relPath, moduleName, src)
}

// moduleCachePathFor keys an entry by the parser backend that produced it. A
// CGO build (tree-sitter, which `go test` uses by default) once cached a
// module without an arrow function that the shipped fallback parser finds,
// and every later fallback run served that entry.
func moduleCachePathFor(backend, cacheDir, rootPath, relPath, moduleName string, src []byte) string {
	h := sha256.New()
	h.Write([]byte(tsParserCacheVersion))
	h.Write([]byte("|"))
	h.Write([]byte(backend))
	h.Write([]byte("|"))
	h.Write([]byte(filepath.Clean(rootPath)))
	h.Write([]byte("|"))
	h.Write([]byte(relPath))
	h.Write([]byte("|"))
	h.Write([]byte(moduleName))
	h.Write([]byte("|"))
	h.Write(src)
	hexDigest := fmt.Sprintf("%x", h.Sum(nil))
	return filepath.Join(cacheDir, hexDigest[:2], hexDigest+".gob")
}

// ReadCachedModule attempts to load a parsed *Module from the persistent disk cache
// without allocating a Tree-sitter parser on cache hit.
func ReadCachedModule(rootPath, filePath, moduleName string, src []byte) (*Module, bool, error) {
	dir := astCacheDir()
	if dir == "" {
		return nil, false, nil
	}
	rel := repoRelativeFile(rootPath, filePath)
	cp := moduleCachePath(dir, rootPath, rel, moduleName, src)
	raw, err := os.ReadFile(cp)
	if err != nil {
		return nil, false, nil
	}
	var mod Module
	if gob.NewDecoder(bytes.NewReader(raw)).Decode(&mod) != nil {
		_ = os.Remove(cp)
		return nil, false, nil
	}
	mod.Path = filePath
	return &mod, true, nil
}

// ParseCached loads a parsed TS/JS *Module from persistent disk cache when unchanged,
// falling back to parser.Parse and atomically caching the result.
func (p *Parser) ParseCached(ctx context.Context, rootPath, filePath, moduleName string, src []byte) (*Module, bool, error) {
	if mod, hit, _ := ReadCachedModule(rootPath, filePath, moduleName, src); hit && mod != nil {
		return mod, true, nil
	}

	dir := astCacheDir()
	rel := repoRelativeFile(rootPath, filePath)
	m, err := p.Parse(ctx, src, filePath, moduleName)
	if err != nil {
		return nil, false, err
	}

	if dir != "" && m != nil {
		cp := moduleCachePath(dir, rootPath, rel, moduleName, src)
		_ = os.MkdirAll(filepath.Dir(cp), 0o755)
		var buf bytes.Buffer
		if gob.NewEncoder(&buf).Encode(m) == nil {
			if tmp, tErr := os.CreateTemp(filepath.Dir(cp), "tsm-*.tmp"); tErr == nil {
				name := tmp.Name()
				_, wErr := tmp.Write(buf.Bytes())
				cErr := tmp.Close()
				if wErr == nil && cErr == nil {
					_ = os.Rename(name, cp)
				} else {
					_ = os.Remove(name)
				}
			}
		}
	}
	return m, false, nil
}
