// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package analyzer

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/gob"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/google/uuid"
	"github.com/myshra777-ai/garuda/internal/version"
)

// DefaultDiskCacheDir resolves a persistent local cache directory under
// $GARUDA_CACHE_DIR, $XDG_CACHE_HOME/garuda, or ~/.garuda/cache/<subdir>.
func DefaultDiskCacheDir(subdir string) string {
	if env := strings.TrimSpace(os.Getenv("GARUDA_CACHE_DIR")); env != "" {
		return filepath.Join(env, subdir)
	}
	if xdg := strings.TrimSpace(os.Getenv("XDG_CACHE_HOME")); xdg != "" {
		return filepath.Join(xdg, "garuda", subdir)
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, ".garuda", "cache", subdir)
	}
	return filepath.Join(os.TempDir(), "garuda-cache", subdir)
}

// CacheDisabled reports whether GARUDA_DISABLE_CACHE=1 disables disk caching.
func CacheDisabled() bool {
	v := strings.TrimSpace(os.Getenv("GARUDA_DISABLE_CACHE"))
	return v == "1" || strings.EqualFold(v, "true")
}

// DiskPackageCache persists content-addressed Go CachedPackageData blobs locally using Gob.
type DiskPackageCache struct {
	dir string
}

// NewDiskPackageCache initializes a persistent disk-backed PackageCache.
func NewDiskPackageCache(dir string) *DiskPackageCache {
	if strings.TrimSpace(dir) == "" {
		dir = DefaultDiskCacheDir("pkg_ast_v1")
	}
	_ = os.MkdirAll(dir, 0o755)
	return &DiskPackageCache{dir: dir}
}

func (d *DiskPackageCache) filePath(tenantID uuid.UUID, pkgPath string, treeHash []byte) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("v3|%s|%s|%s|%s|%x", version.Version, runtime.Version(), tenantID.String(), pkgPath, treeHash)))
	hexDigest := fmt.Sprintf("%x", sum)
	return filepath.Join(d.dir, hexDigest[:2], hexDigest+".gob")
}

func (d *DiskPackageCache) GetPackage(_ context.Context, tenantID uuid.UUID, pkgPath string, treeHash []byte) (*CachedPackageData, bool, error) {
	if d == nil || CacheDisabled() {
		return nil, false, nil
	}
	p := d.filePath(tenantID, pkgPath, treeHash)
	raw, err := os.ReadFile(p)
	if err != nil {
		return nil, false, nil
	}
	var data CachedPackageData
	if err := gob.NewDecoder(bytes.NewReader(raw)).Decode(&data); err != nil {
		_ = os.Remove(p)
		return nil, false, nil
	}
	return &data, true, nil
}

func (d *DiskPackageCache) PutPackage(_ context.Context, tenantID uuid.UUID, pkgPath string, treeHash []byte, data CachedPackageData) error {
	if d == nil || CacheDisabled() {
		return nil
	}
	p := d.filePath(tenantID, pkgPath, treeHash)
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	var buf bytes.Buffer
	if err := gob.NewEncoder(&buf).Encode(&data); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(p), "pkg-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(buf.Bytes()); err != nil {
		tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return os.Rename(tmpName, p)
}

// LayeredPackageCache checks memory first and falls back to disk, promoting hits into memory.
type LayeredPackageCache struct {
	mem  PackageCache
	disk PackageCache
}

// NewLayeredPackageCache composes an in-memory L1 and persistent disk L2 PackageCache.
func NewLayeredPackageCache(mem, disk PackageCache) *LayeredPackageCache {
	return &LayeredPackageCache{mem: mem, disk: disk}
}

func (l *LayeredPackageCache) GetPackage(ctx context.Context, tenantID uuid.UUID, pkgPath string, treeHash []byte) (*CachedPackageData, bool, error) {
	if l.mem != nil {
		if data, ok, err := l.mem.GetPackage(ctx, tenantID, pkgPath, treeHash); err == nil && ok {
			return data, true, nil
		}
	}
	if l.disk != nil {
		if data, ok, err := l.disk.GetPackage(ctx, tenantID, pkgPath, treeHash); err == nil && ok {
			if l.mem != nil {
				_ = l.mem.PutPackage(ctx, tenantID, pkgPath, treeHash, *data)
			}
			return data, true, nil
		}
	}
	return nil, false, nil
}

func (l *LayeredPackageCache) PutPackage(ctx context.Context, tenantID uuid.UUID, pkgPath string, treeHash []byte, data CachedPackageData) error {
	if l.mem != nil {
		_ = l.mem.PutPackage(ctx, tenantID, pkgPath, treeHash, data)
	}
	if l.disk != nil {
		return l.disk.PutPackage(ctx, tenantID, pkgPath, treeHash, data)
	}
	return nil
}
