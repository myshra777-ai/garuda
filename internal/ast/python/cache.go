// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package python

import (
	"bytes"
	"crypto/sha256"
	"encoding/gob"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const pythonParserCacheVersion = "py_mod_v1_wave4"

func astCacheDir() string {
	if v := strings.TrimSpace(os.Getenv("GARUDA_DISABLE_CACHE")); v == "1" || strings.EqualFold(v, "true") {
		return ""
	}
	if env := strings.TrimSpace(os.Getenv("GARUDA_CACHE_DIR")); env != "" {
		return filepath.Join(env, "ast_py_v1")
	}
	if xdg := strings.TrimSpace(os.Getenv("XDG_CACHE_HOME")); xdg != "" {
		return filepath.Join(xdg, "garuda", "ast_py_v1")
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, ".garuda", "cache", "ast_py_v1")
	}
	return filepath.Join(os.TempDir(), "garuda-cache", "ast_py_v1")
}

func moduleCachePath(cacheDir, rootPath, relPath, moduleName string, src []byte) string {
	h := sha256.New()
	h.Write([]byte(pythonParserCacheVersion))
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

// ParseCached loads a parsed Python *Module from persistent disk cache when unchanged,
// falling back to Parse and atomically caching the result. Returns (module, cacheHit, err).
func ParseCached(rootPath, filePath, moduleName string, src []byte) (*Module, bool, error) {
	dir := astCacheDir()
	rel := repoRelativeFile(rootPath, filePath)
	if dir != "" {
		p := moduleCachePath(dir, rootPath, rel, moduleName, src)
		if raw, err := os.ReadFile(p); err == nil {
			var mod Module
			if gob.NewDecoder(bytes.NewReader(raw)).Decode(&mod) == nil {
				mod.Path = filePath
				return &mod, true, nil
			}
			_ = os.Remove(p)
		}
	}

	m, err := Parse(string(src), filePath, moduleName)
	if err != nil {
		return nil, false, err
	}

	if dir != "" && m != nil {
		p := moduleCachePath(dir, rootPath, rel, moduleName, src)
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		var buf bytes.Buffer
		if gob.NewEncoder(&buf).Encode(m) == nil {
			if tmp, tErr := os.CreateTemp(filepath.Dir(p), "pym-*.tmp"); tErr == nil {
				name := tmp.Name()
				_, wErr := tmp.Write(buf.Bytes())
				cErr := tmp.Close()
				if wErr == nil && cErr == nil {
					_ = os.Rename(name, p)
				} else {
					_ = os.Remove(name)
				}
			}
		}
	}
	return m, false, nil
}
