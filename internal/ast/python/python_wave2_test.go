// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package python

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAnalyzeDirectory_Wave2PythonFeatures(t *testing.T) {
	tmp := t.TempDir()
	files := map[string]string{
		"pkg/__init__.py": "from .reexported import Exposed\n",
		"pkg/reexported.py": "class Exposed:\n    def ping(self):\n        return 1\n",
		"api/__init__.py": "",
		"api/handler.py": `import sqlite3
import typing
from typing import TYPE_CHECKING
import importlib
from importlib import import_module as load_mod

if TYPE_CHECKING:
    from infra.types import DbType

if typing.TYPE_CHECKING:
    import infra.more_types

def handle_local():
    import sqlite3 as db
    try:
        import json as j
    except ImportError:
        j = None
    return db, j

def static_dyn():
    m1 = importlib.import_module("internal.store")
    m2 = load_mod(".sub", package="api")
    return m1, m2

def unresolved_dyn(target_name):
    return importlib.import_module(target_name)
`,
		"api/sub.py": "VALUE = 42\n",
		"infra/__init__.py": "",
		"infra/types.py": "class DbType:\n    pass\n",
		"infra/more_types.py": "X = 1\n",
	}
	for rel, body := range files {
		full := filepath.Join(tmp, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	res1, err := AnalyzeDirectory(tmp, "repo", "ws")
	if err != nil {
		t.Fatalf("AnalyzeDirectory failed: %v", err)
	}
	res2, err := AnalyzeDirectory(tmp, "repo", "ws")
	if err != nil {
		t.Fatalf("AnalyzeDirectory repeat failed: %v", err)
	}
	if res1.Fingerprint != res2.Fingerprint || len(res1.Relationships) != len(res2.Relationships) {
		t.Fatalf("non-deterministic output: (%s, %d) vs (%s, %d)",
			res1.Fingerprint, len(res1.Relationships), res2.Fingerprint, len(res2.Relationships))
	}

	modIDByName := map[string]string{}
	for _, e := range res1.Entities {
		if e.Kind == "module" {
			modIDByName[e.Name] = e.ID
		}
	}
	handlerID := modIDByName["api.handler"]
	if handlerID == "" {
		t.Fatalf("missing module entity for api.handler")
	}

	findImport := func(to string) (RelationRecord, bool) {
		for _, r := range res1.Relationships {
			if r.ClaimType == "IMPORTS" && r.FromID == handlerID && r.ToID == to {
				return r, true
			}
		}
		return RelationRecord{}, false
	}

	if r, ok := findImport("sqlite3"); !ok || r.IsTypeOnly {
		t.Errorf("expected runtime IMPORTS edge api.handler -> sqlite3, got ok=%v rel=%+v", ok, r)
	}
	if r, ok := findImport("json"); !ok || r.IsTypeOnly {
		t.Errorf("expected conditional runtime IMPORTS edge api.handler -> json, got ok=%v rel=%+v", ok, r)
	}
	if r, ok := findImport("internal.store"); !ok || r.ResolutionMethod != "PYTHON_IMPORTLIB" || r.IsTypeOnly {
		t.Errorf("expected static importlib edge api.handler -> internal.store, got ok=%v rel=%+v", ok, r)
	}
	if subID := modIDByName["api.sub"]; subID == "" {
		t.Errorf("missing api.sub module")
	} else if r, ok := findImport(subID); !ok || r.ResolutionMethod != "PYTHON_IMPORTLIB" {
		t.Errorf("expected relative importlib edge api.handler -> api.sub (%s), got ok=%v rel=%+v", subID, ok, r)
	}

	if typesID := modIDByName["infra.types"]; typesID == "" {
		t.Errorf("missing infra.types module")
	} else if r, ok := findImport(typesID); !ok || !r.IsTypeOnly || r.ResolutionMethod != "PYTHON_TYPE_CHECKING" {
		t.Errorf("expected TYPE_CHECKING type-only edge to infra.types, got ok=%v rel=%+v", ok, r)
	}

	if moreID := modIDByName["infra.more_types"]; moreID == "" {
		t.Errorf("missing infra.more_types module")
	} else if r, ok := findImport(moreID); !ok || !r.IsTypeOnly {
		t.Errorf("expected typing.TYPE_CHECKING type-only edge to infra.more_types, got ok=%v rel=%+v", ok, r)
	}

	if _, fabricated := findImport("target_name"); fabricated {
		t.Errorf("unexpected fabricated IMPORTS edge for unresolved dynamic target_name")
	}
	if len(res1.UnresolvedImports) == 0 || !strings.Contains(res1.UnresolvedImports[0], "target_name") {
		t.Errorf("expected unresolved dynamic import diagnostic mentioning target_name, got %v", res1.UnresolvedImports)
	}
}
