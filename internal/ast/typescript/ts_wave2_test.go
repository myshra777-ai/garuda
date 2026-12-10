// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package typescript

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAnalyzeDirectory_Wave2TypeScriptFixes(t *testing.T) {
	tmp := t.TempDir()
	files := map[string]string{
		"tsconfig.json": `{"compilerOptions":{"target":"ES2022","module":"NodeNext","moduleResolution":"NodeNext","strict":true}}`,
		"src/db/types.ts": `export type DbId = string;
export interface RepoPort { save(): void; }
`,
		"src/db/legacy.mjs": `export function legacy() { return "legacy"; }
`,
		"src/api/typed.ts": `import type { DbId } from '../db/types';
import { type RepoPort } from '../db/types';
export const id = (x: DbId, r: RepoPort) => x;
`,
		"src/api/bridge.ts": `import { legacy } from '../db/legacy.mjs';
export const b = () => legacy();
`,
		"src/api/literals.ts": `export const a = "const x = require('../db/legacy.mjs')";
export const b = ` + "`await import('../db/types')`" + `;
`,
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

	res, err := AnalyzeDirectory(tmp)
	if err != nil {
		t.Fatalf("AnalyzeDirectory failed: %v", err)
	}

	modByName := map[string]string{}
	for _, e := range res.Entities {
		if e.Kind == "module" {
			modByName[e.Name] = e.ID
		}
	}

	findImport := func(fromMod, toMod string) (RelationRecord, bool) {
		fID := modByName[fromMod]
		tID := modByName[toMod]
		for _, r := range res.Relationships {
			if r.ClaimType == "IMPORTS" && r.FromID == fID && r.ToID == tID {
				return r, true
			}
		}
		return RelationRecord{}, false
	}

	if r, ok := findImport("src.api.typed", "src.db.types"); !ok || !r.IsTypeOnly || r.ResolutionMethod != "TS_TYPE_ONLY" {
		t.Errorf("expected type-only import src.api.typed -> src.db.types, got ok=%v rel=%+v", ok, r)
	}
	if r, ok := findImport("src.api.bridge", "src.db.legacy"); !ok || r.IsTypeOnly {
		t.Errorf("expected cross-extension runtime import src.api.bridge -> src.db.legacy, got ok=%v rel=%+v", ok, r)
	}
	if r, ok := findImport("src.api.literals", "src.db.legacy"); ok {
		t.Errorf("unexpected false import from string literal in src.api.literals: %+v", r)
	}
	if r, ok := findImport("src.api.literals", "src.db.types"); ok {
		t.Errorf("unexpected false import from template literal in src.api.literals: %+v", r)
	}
}
