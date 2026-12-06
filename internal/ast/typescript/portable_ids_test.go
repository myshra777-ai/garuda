// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package typescript

import (
	"os"
	"path/filepath"
	"sort"
	"testing"
)

// The same repository must get the same entity IDs wherever it is checked
// out; IDs built from absolute paths made two machines disagree on the graph.
func TestEntityIDsDoNotDependOnCheckoutPath(t *testing.T) {
	files := map[string]string{
		"src/a.ts":       "import { b } from './b'\nexport const a = () => b()\n",
		"src/b.ts":       "export function b() { return 1 }\n",
		"src/c/index.ts": "export class C { m() {} }\n",
	}
	ids := func(root string) []string {
		for name, body := range files {
			p := filepath.Join(root, name)
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		res, err := AnalyzeDirectory(root)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, e := range res.Entities {
			out = append(out, e.ID)
		}
		sort.Strings(out)
		return out
	}
	a := ids(filepath.Join(t.TempDir(), "one"))
	b := ids(filepath.Join(t.TempDir(), "somewhere", "else", "entirely"))
	if len(a) == 0 || len(a) != len(b) {
		t.Fatalf("entity counts differ: %d vs %d", len(a), len(b))
	}
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("entity IDs depend on the checkout path: %s vs %s", a[i], b[i])
		}
	}
}
