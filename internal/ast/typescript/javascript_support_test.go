// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package typescript

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeJSFiles(t *testing.T, root string, files map[string]string) {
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

func TestPureJavaScriptESMAndMJS(t *testing.T) {
	tmp := t.TempDir()
	writeJSFiles(t, tmp, map[string]string{
		"package.json": `{"name":"js-esm-fixture","private":true,"type":"module"}`,
		"internal.mjs": `export const secret = 1;
export function hiddenOp() { return secret; }
`,
		"public.mjs": `export function publicOp() { return 42; }
`,
		"blocked.mjs": `import './internal.mjs';
import { hiddenOp } from './internal.mjs';
export function runBlocked() { return hiddenOp(); }
`,
		"control.mjs": `import './public.mjs';
export { publicOp as apiOp } from './public.mjs';
`,
	})

	res, err := AnalyzeDirectory(tmp)
	if err != nil {
		t.Fatalf("AnalyzeDirectory: %v", err)
	}
	if res.Stats.Files != 4 {
		t.Fatalf("expected 4 parsed files, got %d", res.Stats.Files)
	}

	modIDs := map[string]string{}
	fnIDs := map[string]string{}
	for _, e := range res.Entities {
		if e.Language != "javascript" {
			t.Errorf("expected language=javascript for %s, got %q", e.Name, e.Language)
		}
		if e.Kind == "module" {
			modIDs[e.Name] = e.ID
		} else if e.Kind == "function" {
			fnIDs[e.Package+"."+e.Name] = e.ID
		}
	}

	hasEdge := func(from, to, typ string) bool {
		for _, r := range res.Relationships {
			if r.FromID == from && r.ToID == to && r.ClaimType == typ {
				return true
			}
		}
		return false
	}

	if !hasEdge(modIDs["blocked"], modIDs["internal"], "IMPORTS") {
		t.Fatalf("missing blocked -> internal IMPORTS edge (mods=%v)", modIDs)
	}
	if !hasEdge(modIDs["control"], modIDs["public"], "IMPORTS") {
		t.Fatalf("missing control -> public IMPORTS edge")
	}
	if hasEdge(modIDs["control"], modIDs["internal"], "IMPORTS") {
		t.Fatalf("unexpected control -> internal IMPORTS edge")
	}
	if !hasEdge(fnIDs["blocked.runBlocked"], fnIDs["internal.hiddenOp"], "CALLS") {
		t.Fatalf("missing runBlocked -> hiddenOp CALLS edge")
	}
}

func TestCommonJSAndDynamicImportsAndDiagnostics(t *testing.T) {
	tmp := t.TempDir()
	writeJSFiles(t, tmp, map[string]string{
		"jsconfig.json": `{
  "compilerOptions": {
    "baseUrl": ".",
    "paths": { "@lib/*": ["lib/*"] }
  }
}`,
		"lib/store.cjs": `function queryDB(sql) {
  return sql;
}
class Repo {
  find() { return queryDB("SELECT 1"); }
}
module.exports = { queryDB, Repo };
`,
		"lib/dyn.mjs": `export function loadPlugin() { return true; }
`,
		"app.cjs": `const { queryDB } = require('@lib/store.cjs');
const missing = require('./does-not-exist.cjs');
const brokenAlias = require('@lib/missing');
exports.handle = async function handleReq(name) {
  queryDB('SELECT 2');
  const dyn = await import('./lib/dyn.mjs');
  await import(name);
  require('./runtime/' + name);
  return dyn.loadPlugin();
};
`,
	})

	res, err := AnalyzeDirectory(tmp)
	if err != nil {
		t.Fatalf("AnalyzeDirectory: %v", err)
	}

	modIDs := map[string]string{}
	fnIDs := map[string]string{}
	exportedFns := map[string]bool{}
	for _, e := range res.Entities {
		if e.Kind == "module" {
			modIDs[e.Name] = e.ID
		} else if e.Kind == "function" {
			fnIDs[e.Package+"."+e.Name] = e.ID
			if e.IsExported {
				exportedFns[e.Package+"."+e.Name] = true
			}
		}
	}

	if !exportedFns["lib.store.queryDB"] {
		t.Errorf("expected CJS module.exports function queryDB to be exported")
	}
	if !exportedFns["app.handle"] {
		t.Errorf("expected exports.handle to be extracted and exported (fns=%v)", fnIDs)
	}

	hasRel := func(from, to, typ string) bool {
		for _, r := range res.Relationships {
			if r.FromID == from && r.ToID == to && r.ClaimType == typ {
				return true
			}
		}
		return false
	}

	if !hasRel(modIDs["app"], modIDs["lib.store"], "IMPORTS") {
		t.Errorf("expected app -> lib.store IMPORTS edge via CJS alias require")
	}
	if !hasRel(modIDs["app"], modIDs["lib.dyn"], "IMPORTS") {
		t.Errorf("expected app -> lib.dyn IMPORTS edge via static dynamic import()")
	}
	if !hasRel(fnIDs["app.handle"], fnIDs["lib.store.queryDB"], "CALLS") {
		t.Errorf("expected app.handle -> lib.store.queryDB CALLS edge")
	}

	diagJoined := strings.Join(res.Diagnostics, "\n")
	for _, want := range []string{
		"UNRESOLVED_RELATIVE_IMPORT: app.cjs:2 -> ./does-not-exist.cjs",
		"UNRESOLVED_ALIAS_IMPORT: app.cjs:3 -> @lib/missing",
		"UNRESOLVABLE_DYNAMIC_DYNAMIC_IMPORT: app.cjs:7 -> name",
		"UNRESOLVABLE_DYNAMIC_REQUIRE: app.cjs:8 -> './runtime/' + name",
	} {
		if !strings.Contains(diagJoined, want) {
			t.Errorf("missing diagnostic %q in:\n%s", want, diagJoined)
		}
	}
}

func TestAllowJSAndMixedJS_TSSelection(t *testing.T) {
	baseFiles := map[string]string{
		"package.json":  `{"name":"mixed"}`,
		"src/app.ts":    `import { legacyFn } from './legacy'; export function main() { return legacyFn(); }`,
		"src/legacy.js": `export function legacyFn() { return 1; }`,
		"src/view.jsx":  `export function View() { return null; }`,
	}

	// 1. Mixed with tsconfig allowJs=true includes both TS and JS/JSX.
	withAllow := t.TempDir()
	writeJSFiles(t, withAllow, baseFiles)
	if err := os.WriteFile(filepath.Join(withAllow, "tsconfig.json"), []byte(`{"compilerOptions":{"allowJs":true}}`), 0644); err != nil {
		t.Fatal(err)
	}
	resAllow, err := AnalyzeDirectory(withAllow)
	if err != nil {
		t.Fatal(err)
	}
	if resAllow.Stats.Files != 3 {
		t.Fatalf("allowJs=true: expected 3 files (.ts, .js, .jsx), got %d", resAllow.Stats.Files)
	}

	// 2. Mixed with tsconfig allowJs omitted excludes .js/.jsx to preserve strict TS graphs.
	withoutAllow := t.TempDir()
	writeJSFiles(t, withoutAllow, baseFiles)
	if err := os.WriteFile(filepath.Join(withoutAllow, "tsconfig.json"), []byte(`{"compilerOptions":{"strict":true}}`), 0644); err != nil {
		t.Fatal(err)
	}
	resStrict, err := AnalyzeDirectory(withoutAllow)
	if err != nil {
		t.Fatal(err)
	}
	if resStrict.Stats.Files != 1 {
		t.Fatalf("tsconfig without allowJs: expected 1 TS file, got %d", resStrict.Stats.Files)
	}

	// 3. Mixed without tsconfig includes both TS and JS/JSX.
	noTSConfig := t.TempDir()
	writeJSFiles(t, noTSConfig, baseFiles)
	resNoTSC, err := AnalyzeDirectory(noTSConfig)
	if err != nil {
		t.Fatal(err)
	}
	if resNoTSC.Stats.Files != 3 {
		t.Fatalf("no tsconfig mixed repo: expected 3 files, got %d", resNoTSC.Stats.Files)
	}
}

func TestDynamicImportAndRequireIgnoreNonCodeLiterals(t *testing.T) {
	tmp := t.TempDir()
	writeJSFiles(t, tmp, map[string]string{
		"package.json": `{"name":"string-literal-guard","private":true}`,
		"real.mjs":     `export const ok = 1;`,
		"interpolated.mjs": `export const dyn = 2;
`,
		"spec.ts": `import { describe } from 'vitest';
export function verifyCSP() {
  describe('CSP: dbt/validation must not generate code at import (#21276)', () => {});
  const pgErr = 'Connect with sslmode=require (or verify-full)';
  const dbl = "avoid calling import(untrusted) or require(dynamicPath) here";
  const multi = ` + "`" + `
    const fake = require('./nonexistent');
    await import(fakeExpr);
    exports.fakeFn = notReal;
  ` + "`" + `;
  const re = /import\(([^)]+)\)|require\(([^)]+)\)/g;
  const member = { import(x: string) { return x; }, require(y: string) { return y; } };
  member.import(pgErr);
  member.require(dbl);
  // Real interpolated dynamic import inside a template literal must still resolve:
  const interpolated = ` + "`prefix ${await import('./interpolated.mjs')}`" + `;
  // Real block-commented dynamic import must still resolve statically:
  const staticCall = import(/* webpackChunkName: "real" */ './real.mjs');
  // Real unresolvable nested-paren dynamic import must report full expression cleanly:
  const nestedDyn = import(resolvePath(baseDir).href);
  return { pgErr, dbl, multi, re, interpolated, staticCall, nestedDyn };
}
`,
	})

	res, err := AnalyzeDirectory(tmp)
	if err != nil {
		t.Fatalf("AnalyzeDirectory: %v", err)
	}

	modIDs := map[string]string{}
	for _, e := range res.Entities {
		if e.Kind == "module" {
			modIDs[e.Name] = e.ID
		}
	}
	hasImport := func(to string) bool {
		for _, r := range res.Relationships {
			if r.FromID == modIDs["spec"] && r.ToID == modIDs[to] && r.ClaimType == "IMPORTS" {
				return true
			}
		}
		return false
	}
	if !hasImport("real") {
		t.Errorf("expected spec -> real IMPORTS edge through webpack block comment")
	}
	if !hasImport("interpolated") {
		t.Errorf("expected spec -> interpolated IMPORTS edge inside template interpolation")
	}

	diagJoined := strings.Join(res.Diagnostics, "\n")
	for _, forbidden := range []string{"#21276", "or verify-full", "untrusted", "dynamicPath", "nonexistent", "fakeExpr", "pgErr", "dbl", "[^)]+"} {
		if strings.Contains(diagJoined, forbidden) {
			t.Errorf("unexpected string/regex/member false-positive diagnostic containing %q:\n%s", forbidden, diagJoined)
		}
	}
	wantDyn := "UNRESOLVABLE_DYNAMIC_DYNAMIC_IMPORT: spec.ts:20 -> resolvePath(baseDir).href"
	if !strings.Contains(diagJoined, wantDyn) {
		t.Errorf("expected full balanced dynamic import diagnostic %q, got:\n%s", wantDyn, diagJoined)
	}
}
