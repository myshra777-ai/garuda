// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package python

import (
	"os"
	"path/filepath"
	"testing"
)

// The same repository must produce the same call graph every time it is
// indexed. A chain of package re-exports (app -> app.api -> app.api.v1 ->
// app.api.v1.handlers) used to resolve or not depending on map order.
func TestAnalyzeDirectoryIsDeterministic(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"app/__init__.py":        "from app.api import Handler\n",
		"app/api/__init__.py":    "from app.api.v1 import Handler\n",
		"app/api/v1/__init__.py": "from app.api.v1.handlers import Handler\n",
		"app/api/v1/handlers.py": "class Handler:\n    def run(self):\n        return 1\n",
		"app/service.py":         "from app import Handler\n\ndef serve():\n    h = Handler()\n    return h.run()\n",
		"app/schema.py":          "class Schema:\n    pass\n",
		"lib/schema.py":          "class Schema:\n    pass\n",
		"app/models/user.py":     "import schema\n\ndef load():\n    return schema.Schema()\n",
		"app/models/__init__.py": "",
	}
	for rel, body := range files {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	first, err := AnalyzeDirectory(root, "repo", "ws")
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 20; i++ {
		again, err := AnalyzeDirectory(root, "repo", "ws")
		if err != nil {
			t.Fatal(err)
		}
		if again.Fingerprint != first.Fingerprint || len(again.Relationships) != len(first.Relationships) {
			t.Fatalf("run %d produced a different graph: %d edges (fingerprint %s), first run %d (%s)",
				i, len(again.Relationships), again.Fingerprint, len(first.Relationships), first.Fingerprint)
		}
	}
}

// An import that matches several modules by its tail resolves to the one
// closest to the importing module, not to whichever came first.
func TestResolvePythonModuleNamePrefersTheClosestModule(t *testing.T) {
	modules := map[string]string{"app.schema": "1", "lib.schema": "2", "app.models.schema_extra": "3"}
	for i := 0; i < 50; i++ {
		if got := resolvePythonModuleName("app.models.user", "schema", modules); got != "app.schema" {
			t.Fatalf("resolved %q, want app.schema", got)
		}
		if got := resolvePythonModuleName("lib.loader", "schema", modules); got != "lib.schema" {
			t.Fatalf("resolved %q, want lib.schema", got)
		}
	}
}
