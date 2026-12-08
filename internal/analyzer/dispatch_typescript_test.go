// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package analyzer

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestProjectDetection_PureJS_Markerless_NonJS(t *testing.T) {
	// 1. Pure JS with package.json -> IsTypeScriptProject = true
	jsPkg := t.TempDir()
	_ = os.WriteFile(filepath.Join(jsPkg, "package.json"), []byte(`{"name":"pure-js"}`), 0o644)
	_ = os.WriteFile(filepath.Join(jsPkg, "index.mjs"), []byte(`export const x = 1;`), 0o644)
	if !IsTypeScriptProject(jsPkg) {
		t.Fatalf("expected IsTypeScriptProject=true for package.json with .mjs")
	}

	// 2. Non-JS repo with package.json and 0 JS/TS files (like saleor) -> false
	nonJS := t.TempDir()
	_ = os.WriteFile(filepath.Join(nonJS, "package.json"), []byte(`{"name":"tools-only"}`), 0o644)
	_ = os.WriteFile(filepath.Join(nonJS, "app.py"), []byte(`def main(): pass`), 0o644)
	if IsTypeScriptProject(nonJS) {
		t.Fatalf("expected IsTypeScriptProject=false when package.json has zero JS/TS files")
	}

	// 3. Markerless JS directory -> IsJavaScriptProject = true & AnalyzeDirectory succeeds
	markerless := t.TempDir()
	_ = os.WriteFile(filepath.Join(markerless, "a.js"), []byte(`import './b.js'; export function run() {}`), 0o644)
	_ = os.WriteFile(filepath.Join(markerless, "b.js"), []byte(`export const ok = true;`), 0o644)
	if !IsJavaScriptProject(markerless) {
		t.Fatalf("expected IsJavaScriptProject=true for markerless .js dir")
	}
	res, err := AnalyzeDirectory(context.Background(), markerless)
	if err != nil {
		t.Fatalf("AnalyzeDirectory(markerless): %v", err)
	}
	if res.BuildContext == nil || res.BuildContext.Language != "javascript" {
		t.Fatalf("expected BuildContext.Language=javascript, got %+v", res.BuildContext)
	}
	if len(res.Entities) == 0 || len(res.Relationships) == 0 {
		t.Fatalf("expected non-empty entities and relationships for markerless JS, got %d / %d", len(res.Entities), len(res.Relationships))
	}
}
