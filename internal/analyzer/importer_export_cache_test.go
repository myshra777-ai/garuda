// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package analyzer

import (
	"context"
	"go/build"
	"go/token"
	"os"
	"path/filepath"
	"testing"
)

func TestMultiModuleImporter_ExportCacheHitIsolationAndInvalidation(t *testing.T) {
	tmp := t.TempDir()
	cacheDir := filepath.Join(tmp, "cache")
	t.Setenv("GARUDA_CACHE_DIR", cacheDir)
	t.Setenv("GARUDA_DISABLE_CACHE", "")

	repoDir := filepath.Join(tmp, "repo")
	write := func(rel, content string) {
		t.Helper()
		full := filepath.Join(repoDir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	write("go.mod", "module example.com/testmod\n\ngo 1.24\n")
	write("pkgb/b.go", "package pkgb\n\nfunc Value() int { return 7 }\n")
	write("pkga/a.go", "package pkga\n\nimport \"example.com/testmod/pkgb\"\n\nfunc Call() int { return pkgb.Value() }\n")

	ws, err := DiscoverWorkspace(repoDir)
	if err != nil {
		t.Fatal(err)
	}
	compHashes := map[string][]byte{
		"example.com/testmod/pkga": []byte("hash-a-v1"),
		"example.com/testmod/pkgb": []byte("hash-b-v1"),
	}

	// 1. Cold importer populates gcexportdata cache on disk.
	imp1 := NewMultiModuleImporter(token.NewFileSet(), ws)
	imp1.SetLocalCompositeHashes([]byte("manifest-v1"), compHashes)
	pkgA1, err := imp1.Import("example.com/testmod/pkga")
	if err != nil || pkgA1 == nil || !pkgA1.Complete() {
		t.Fatalf("cold Import failed: pkg=%v err=%v", pkgA1, err)
	}
	if pkgA1.Scope().Lookup("Call") == nil {
		t.Fatalf("expected Call symbol in pkga")
	}

	// 2. Warm second importer loads directly via gcexportdata.Read without re-parsing source.
	imp2 := NewMultiModuleImporter(token.NewFileSet(), ws)
	imp2.SetLocalCompositeHashes([]byte("manifest-v1"), compHashes)
	k2, ok := imp2.computeExportCacheKey("example.com/testmod/pkga", ws.PackageRoots["example.com/testmod/pkga"], false)
	if !ok {
		t.Fatalf("expected export cache key")
	}
	if _, _, hit := imp2.tryLoadExportCache(k2, "example.com/testmod/pkga", ws.PackageRoots["example.com/testmod/pkga"]); !hit {
		t.Fatalf("expected warm export cache hit")
	}

	// 3. Build tag change produces distinct cache key (cache miss, never cross-pollinates).
	bctxTagged := build.Default
	bctxTagged.BuildTags = []string{"customtag"}
	imp2.SetBuildContext(bctxTagged)
	kTag, _ := imp2.computeExportCacheKey("example.com/testmod/pkga", ws.PackageRoots["example.com/testmod/pkga"], false)
	if kTag == k2 {
		t.Fatalf("expected different export cache key when build tags change")
	}

	// 4. Composite dependency / go.mod manifest change invalidates cache key cleanly.
	imp3 := NewMultiModuleImporter(token.NewFileSet(), ws)
	imp3.SetLocalCompositeHashes([]byte("manifest-v2-replace"), compHashes)
	kMan, _ := imp3.computeExportCacheKey("example.com/testmod/pkga", ws.PackageRoots["example.com/testmod/pkga"], false)
	if kMan == k2 {
		t.Fatalf("expected different export cache key on go.mod/go.work manifest change")
	}

	// 5. AnalyzeWorkspaceWithOptions still preserves identical entity/rel counts & fingerprint.
	cache := NewDiskPackageCache(filepath.Join(cacheDir, "pkg"))
	res1, err := AnalyzeWorkspaceWithOptions(context.Background(), ws, WorkspaceAnalysisOptions{Cache: cache})
	if err != nil {
		t.Fatal(err)
	}
	res2, err := AnalyzeWorkspaceWithOptions(context.Background(), ws, WorkspaceAnalysisOptions{Cache: NewDiskPackageCache(filepath.Join(cacheDir, "pkg"))})
	if err != nil {
		t.Fatal(err)
	}
	if res1.Fingerprint != res2.Fingerprint || len(res1.Entities) != len(res2.Entities) || len(res1.Relationships) != len(res2.Relationships) {
		t.Fatalf("warm mismatch: (%s,%d,%d) vs (%s,%d,%d)", res1.Fingerprint, len(res1.Entities), len(res1.Relationships), res2.Fingerprint, len(res2.Entities), len(res2.Relationships))
	}
}

func TestMultiModuleImporter_ExportCachePreservesImplementsAcrossStdlib(t *testing.T) {
	tmp := t.TempDir()
	cacheDir := filepath.Join(tmp, "cache")
	t.Setenv("GARUDA_CACHE_DIR", cacheDir)
	t.Setenv("GARUDA_DISABLE_CACHE", "")

	repoDir := filepath.Join(tmp, "repo")
	write := func(rel, content string) {
		t.Helper()
		full := filepath.Join(repoDir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	write("go.mod", "module example.com/implcache\n\ngo 1.24\n")
	write("auth/auth.go", "package auth\n\nimport (\n\t\"context\"\n\t\"time\"\n)\n\ntype User struct { CreatedAt time.Time }\ntype UserStore interface {\n\tCreate(ctx context.Context, u *User) error\n}\n")
	write("typespkg/types.go", "package typespkg\n\ntype ID string\n")
	write("store/store.go", "package store\n\nimport (\n\t\"context\"\n\t\"example.com/implcache/auth\"\n\t\"example.com/implcache/typespkg\"\n)\n\ntype PostgresStore struct{ Last typespkg.ID }\nfunc (p *PostgresStore) Create(ctx context.Context, u *auth.User) error { return nil }\nvar _ auth.UserStore = (*PostgresStore)(nil)\n")

	ws1, err := DiscoverWorkspace(repoDir)
	if err != nil {
		t.Fatal(err)
	}
	cache := NewDiskPackageCache(filepath.Join(cacheDir, "pkg"))
	resCold, err := AnalyzeWorkspaceWithOptions(context.Background(), ws1, WorkspaceAnalysisOptions{Cache: cache})
	if err != nil {
		t.Fatal(err)
	}

	// Mutate unrelated shared package (typespkg) so store re-checks while auth hits gcexportdata cache.
	write("typespkg/types.go", "package typespkg\n\ntype ID string\nfunc Helper() int { return 7 }\n")
	ws2, err := DiscoverWorkspace(repoDir)
	if err != nil {
		t.Fatal(err)
	}
	resWarm, err := AnalyzeWorkspaceWithOptions(context.Background(), ws2, WorkspaceAnalysisOptions{Cache: cache})
	if err != nil {
		t.Fatal(err)
	}

	hasImpl := func(r *Result) bool {
		for _, rel := range r.Relationships {
			if rel.Type == string(RelImplements) &&
				rel.From == "example.com/implcache/store.PostgresStore" &&
				rel.To == "example.com/implcache/auth.UserStore" {
				return true
			}
		}
		return false
	}
	if !hasImpl(resCold) {
		t.Fatalf("expected PostgresStore IMPLEMENTS UserStore in cold analysis")
	}
	if !hasImpl(resWarm) {
		t.Fatalf("expected PostgresStore IMPLEMENTS UserStore to be preserved when auth loads from gcexportdata cache")
	}
}
