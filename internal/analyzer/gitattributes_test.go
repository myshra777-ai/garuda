// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package analyzer

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMarkLinguistGenerated(t *testing.T) {
	root := t.TempDir()
	attrs := "# generated SDKs\n" +
		"clients/packages/client/src/v1.ts linguist-generated=true\n" +
		"sdk/python/** linguist-generated=true\n" +
		"*.pb.ts linguist-generated\n" +
		"sdk/python/polar/handwritten.py -linguist-generated\n" +
		"docs/** linguist-documentation\n"
	if err := os.WriteFile(filepath.Join(root, ".gitattributes"), []byte(attrs), 0o644); err != nil {
		t.Fatal(err)
	}
	r := &Result{Entities: []Entity{
		{Name: "a", File: filepath.Join(root, "sdk/python/polar/base.py")},
		{Name: "b", File: filepath.Join(root, "clients/packages/client/src/v1.ts")},
		{Name: "c", File: "web/src/api/x.pb.ts"},
		{Name: "d", File: filepath.Join(root, "server/polar/kit/schemas.py")},
		{Name: "e", File: filepath.Join(root, "sdk/python/polar/handwritten.py")},
		{Name: "f", File: filepath.Join(root, "sdk/pythonic/x.py")},
		{Name: "g", File: filepath.Join(root, "clients/packages/client/src/v1.tsx")},
	}}
	if n := MarkLinguistGenerated(root, r); n != 3 {
		t.Errorf("marked %d entities, want 3", n)
	}
	want := map[string]bool{"a": true, "b": true, "c": true}
	for _, e := range r.Entities {
		if e.Generated != want[e.Name] {
			t.Errorf("%s (%s): generated=%v, want %v", e.Name, e.File, e.Generated, want[e.Name])
		}
	}
}

func TestLinguistGeneratedMissingFile(t *testing.T) {
	if LinguistGenerated(t.TempDir()) != nil {
		t.Error("no .gitattributes should give no matcher")
	}
}
