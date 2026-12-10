// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package analyzer

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
)

func TestDiskCache_DependencyAwareInvalidationAndColdEquivalence(t *testing.T) {
	repoDir := t.TempDir()
	cacheDir := filepath.Join(t.TempDir(), "pkg_ast_v1")

	writeFile := func(rel, content string) {
		t.Helper()
		full := filepath.Join(repoDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
			t.Fatalf("mkdir %s: %v", full, err)
		}
		if err := os.WriteFile(full, []byte(content), 0644); err != nil {
			t.Fatalf("write %s: %v", full, err)
		}
	}

	writeFile("go.mod", "module example.com/w4cache\n\ngo 1.22\n")
	writeFile("pkgb/b.go", "package pkgb\n\nfunc Helper() string { return \"ok\" }\nfunc RemovedSoon() {}\n")
	writeFile("pkga/a.go", "package pkga\n\nimport \"example.com/w4cache/pkgb\"\n\nfunc CallHelper() string { return pkgb.Helper() }\n")
	writeFile("pkgc/c.go", "package pkgc\n\ntype Standalone struct{ ID int }\nfunc Ping() int { return 1 }\n")

	ws, err := DiscoverWorkspace(repoDir)
	if err != nil {
		t.Fatalf("DiscoverWorkspace: %v", err)
	}
	tenantID := uuid.New()

	// 1. Cold run populates persistent disk cache.
	disk1 := NewDiskPackageCache(cacheDir)
	cache1 := NewLayeredPackageCache(NewMemoryPackageCache(), disk1)
	resCold, err := AnalyzeWorkspaceWithOptions(context.Background(), ws, WorkspaceAnalysisOptions{
		TenantID: tenantID,
		Cache:    cache1,
	})
	if err != nil {
		t.Fatalf("cold analyze: %v", err)
	}
	if resCold.IncrementalStats == nil || resCold.IncrementalStats.ParsedPackages != 3 || resCold.IncrementalStats.CachedPackages != 0 {
		t.Fatalf("expected 3 parsed / 0 cached on cold run, got %+v", resCold.IncrementalStats)
	}

	// 2. Fresh process simulation (new MemoryPackageCache + same DiskPackageCache) -> 100% cache hit.
	cache2 := NewLayeredPackageCache(NewMemoryPackageCache(), NewDiskPackageCache(cacheDir))
	resWarm, err := AnalyzeWorkspaceWithOptions(context.Background(), ws, WorkspaceAnalysisOptions{
		TenantID: tenantID,
		Cache:    cache2,
	})
	if err != nil {
		t.Fatalf("warm analyze: %v", err)
	}
	if resWarm.IncrementalStats == nil || resWarm.IncrementalStats.ParsedPackages != 0 || resWarm.IncrementalStats.CachedPackages != 3 {
		t.Fatalf("expected 0 parsed / 3 cached on warm disk run, got %+v", resWarm.IncrementalStats)
	}
	if resWarm.Fingerprint != resCold.Fingerprint {
		t.Fatalf("warm disk fingerprint mismatch: cold=%s warm=%s", resCold.Fingerprint, resWarm.Fingerprint)
	}
	if len(resWarm.Entities) != len(resCold.Entities) || len(resWarm.Relationships) != len(resCold.Relationships) {
		t.Fatalf("warm disk count mismatch: cold=(%d,%d) warm=(%d,%d)",
			len(resCold.Entities), len(resCold.Relationships), len(resWarm.Entities), len(resWarm.Relationships))
	}

	// 3. Edit pkgb: must invalidate pkgb AND importing pkga, while pkgc hits disk cache.
	writeFile("pkgb/b.go", "package pkgb\n\nfunc Helper() string { return \"updated\" }\nfunc AddedNow() int { return 42 }\n")

	ws2, err := DiscoverWorkspace(repoDir)
	if err != nil {
		t.Fatalf("DiscoverWorkspace after edit: %v", err)
	}
	cache3 := NewLayeredPackageCache(NewMemoryPackageCache(), NewDiskPackageCache(cacheDir))
	resIncr, err := AnalyzeWorkspaceWithOptions(context.Background(), ws2, WorkspaceAnalysisOptions{
		TenantID: tenantID,
		Cache:    cache3,
	})
	if err != nil {
		t.Fatalf("incremental analyze after pkgb edit: %v", err)
	}
	if resIncr.IncrementalStats == nil {
		t.Fatalf("expected IncrementalStats after edit")
	}
	if resIncr.IncrementalStats.ParsedPackages != 2 || resIncr.IncrementalStats.CachedPackages != 1 {
		t.Fatalf("expected 2 parsed (pkgb + importer pkga) and 1 cached (pkgc), got %+v", resIncr.IncrementalStats)
	}

	// 4. Compare incremental cached result against clean Cache=nil full analysis.
	resFull, err := AnalyzeWorkspaceWithOptions(context.Background(), ws2, WorkspaceAnalysisOptions{
		TenantID: tenantID,
		Cache:    nil,
	})
	if err != nil {
		t.Fatalf("full uncached analyze: %v", err)
	}
	if resIncr.Fingerprint != resFull.Fingerprint {
		t.Fatalf("incremental vs clean full fingerprint mismatch: incr=%s full=%s", resIncr.Fingerprint, resFull.Fingerprint)
	}
	if len(resIncr.Entities) != len(resFull.Entities) || len(resIncr.Relationships) != len(resFull.Relationships) {
		t.Fatalf("incremental vs clean full count mismatch: incr=(%d,%d) full=(%d,%d)",
			len(resIncr.Entities), len(resIncr.Relationships), len(resFull.Entities), len(resFull.Relationships))
	}
}
