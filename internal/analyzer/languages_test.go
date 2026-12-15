// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package analyzer

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func writeLangFixture(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for rel, body := range files {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

const polyGoMod = "module example.com/poly\n\ngo 1.22\n"
const polyGoMain = "package main\n\nfunc Serve() int { return 1 }\n\nfunc main() { _ = Serve() }\n"

func TestDetectLanguageGroups(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		want  []string
	}{
		{
			name: "go with nested typescript and loose python scripts",
			files: map[string]string{
				"go.mod": polyGoMod, "main.go": polyGoMain,
				"web/src/app.ts":  "export function render(): number { return 1 }\n",
				"scripts/tool.py": "def run():\n    return 1\n",
			},
			want: []string{LanguageGroupGo, LanguageGroupTypeScript, LanguageGroupPython},
		},
		{
			name: "dependency, test-data and hidden directories are not searched",
			files: map[string]string{
				"go.mod": polyGoMod, "main.go": polyGoMain,
				"node_modules/lib/index.js": "module.exports = 1\n",
				"vendor/x/Y.java":           "class Y {}\n",
				"testdata/fixture.py":       "x = 1\n",
				".venv/lib/site.py":         "x = 1\n",
			},
			want: []string{LanguageGroupGo},
		},
		{
			name:  "nested project marker without sources",
			files: map[string]string{"services/api/pyproject.toml": "[project]\nname = \"api\"\n"},
			want:  []string{LanguageGroupPython},
		},
		{
			name:  "go sources without a root module are not a Go workspace",
			files: map[string]string{"tools/gen/main.go": polyGoMain, "app.ts": "export const a = 1\n"},
			want:  []string{LanguageGroupTypeScript},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			writeLangFixture(t, root, tc.files)
			if got := DetectLanguageGroups(root); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("DetectLanguageGroups = %v, want %v", got, tc.want)
			}
		})
	}
}

// A Go repository's TypeScript and Python code must reach the graph; before
// this, only the language of the first root marker was analysed.
func TestAnalyzeDirectory_MergesEveryLanguageInRepository(t *testing.T) {
	root := t.TempDir()
	writeLangFixture(t, root, map[string]string{
		"go.mod": polyGoMod, "main.go": polyGoMain,
		"web/src/app.ts":  "export function render(): number { return 1 }\n",
		"scripts/tool.py": "def run():\n    return 1\n",
	})
	res, err := AnalyzeDirectory(context.Background(), root)
	if err != nil {
		t.Fatalf("AnalyzeDirectory: %v", err)
	}
	files := map[string]bool{}
	for _, e := range res.Entities {
		files[filepath.ToSlash(e.File)] = true
	}
	for _, want := range []string{"main.go", "web/src/app.ts", "scripts/tool.py"} {
		found := false
		for f := range files {
			if f == want || strings.HasSuffix(f, "/"+want) {
				found = true
			}
		}
		if !found {
			t.Errorf("no entity from %s; entity files: %v", want, files)
		}
	}

	goOnly := t.TempDir()
	writeLangFixture(t, goOnly, map[string]string{"go.mod": polyGoMod, "main.go": polyGoMain})
	goRes, err := AnalyzeDirectory(context.Background(), goOnly)
	if err != nil {
		t.Fatalf("AnalyzeDirectory(go only): %v", err)
	}
	if res.Fingerprint == "" || res.Fingerprint == goRes.Fingerprint {
		t.Fatalf("merged graph fingerprint %q must differ from the Go-only graph %q", res.Fingerprint, goRes.Fingerprint)
	}
}

// A repository with one language must produce exactly the graph it produced
// before multi-language merging existed.
func TestAnalyzeDirectory_SingleLanguageGraphUnchanged(t *testing.T) {
	root := t.TempDir()
	writeLangFixture(t, root, map[string]string{"go.mod": polyGoMod, "main.go": polyGoMain})
	ws, err := DiscoverWorkspace(root)
	if err != nil {
		t.Fatal(err)
	}
	direct, err := AnalyzeWorkspaceWithOptions(context.Background(), ws, WorkspaceAnalysisOptions{Cache: NewMemoryPackageCache()})
	if err != nil {
		t.Fatal(err)
	}
	viaDir, err := AnalyzeDirectory(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if direct.Fingerprint != viaDir.Fingerprint || len(direct.Entities) != len(viaDir.Entities) || len(direct.Relationships) != len(viaDir.Relationships) {
		t.Fatalf("single-language graph changed: fingerprint %s vs %s, entities %d vs %d, relationships %d vs %d",
			direct.Fingerprint, viaDir.Fingerprint, len(direct.Entities), len(viaDir.Entities), len(direct.Relationships), len(viaDir.Relationships))
	}
}

// A language whose analysis yields nothing must not break the primary graph.
func TestMergeAdditionalLanguages_EmptyLanguageKeepsPrimary(t *testing.T) {
	root := t.TempDir()
	writeLangFixture(t, root, map[string]string{"go.mod": polyGoMod, "main.go": polyGoMain, "empty/blank.py": ""})
	primary, err := AnalyzeDirectory(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if len(primary.Entities) == 0 {
		t.Fatal("primary Go graph is empty")
	}
}
