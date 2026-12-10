// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package analyzer

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIsProductionPath_Wave2Classification(t *testing.T) {
	// Differently named parent directories including "tests", "garuda-bench", "fixtures"
	// must NOT classify repo-relative production code as non-production.
	prodCases := []struct {
		root string
		file string
		pkg  string
	}{
		{"/tmp/tests/garuda-bench/fixtures/my-app", "/tmp/tests/garuda-bench/fixtures/my-app/src/api/handler.ts", "src.api.handler"},
		{"/repo", "/repo/src/backtest/engine.go", "backtest"},
		{"/repo", "/repo/src/benchmark_runner.py", "src.benchmark_runner"},
		{"/repo", "/repo/src/garuda-bench-client/api.ts", "src.garuda-bench-client.api"},
		{"/repo", "/repo/harness/runner.go", "harness"},
		{`C:\work\tests\repo`, `C:\work\tests\repo\src\billing\invoice.ts`, "src.billing.invoice"},
		// Nested repository inside parent checkout
		{"/work/monorepo/services/payments", "/work/monorepo/services/payments/api/charge.go", "api"},
	}
	for _, tc := range prodCases {
		if !IsProductionPath(tc.root, tc.file, tc.pkg) {
			t.Errorf("IsProductionPath(%q, %q, %q) = false, want true", tc.root, tc.file, tc.pkg)
		}
	}

	nonProdCases := []struct {
		root string
		file string
		pkg  string
	}{
		{"/repo", "/repo/tests/test_api.py", "tests.test_api"},
		{"/repo", "/repo/tests/api.test.mjs", "tests.api"},
		{"/repo", "/repo/src/api/handler_test.go", "api"},
		{"/repo", "/repo/src/components/Button.spec.tsx", "src.components"},
		{"/repo", "/repo/fixtures/sample.ts", "fixtures.sample"},
		{"/repo", "/repo/testdata/input.py", "testdata.input"},
		{"/repo", "/repo/src/types/global.d.ts", "src.types"},
		{"/repo", "/repo/src/types/esm.d.mts", "src.types"},
		{"/repo", "/repo/proto/ledger.pb.go", "proto"},
		{"/repo", "/repo/src/__generated__/graphql.ts", "src.__generated__"},
		{`C:\repo`, `C:\repo\tests\api.test.ts`, "tests.api"},
	}
	for _, tc := range nonProdCases {
		if IsProductionPath(tc.root, tc.file, tc.pkg) {
			t.Errorf("IsProductionPath(%q, %q, %q) = true, want false", tc.root, tc.file, tc.pkg)
		}
	}

	// Symlink boundary: repo checked out under a symlinked directory still strips root accurately.
	tmp := t.TempDir()
	realRoot := filepath.Join(tmp, "fixtures", "real-repo")
	if err := os.MkdirAll(filepath.Join(realRoot, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	prodFile := filepath.Join(realRoot, "src", "core.ts")
	if err := os.WriteFile(prodFile, []byte("export const x = 1;"), 0o644); err != nil {
		t.Fatal(err)
	}
	linkRoot := filepath.Join(tmp, "link-repo")
	if err := os.Symlink(realRoot, linkRoot); err == nil {
		if !IsProductionPath(linkRoot, prodFile, "src.core") {
			t.Errorf("expected symlinked repo root %q and resolved file %q to classify as production", linkRoot, prodFile)
		}
	}
}

func TestDeduplicateRelationships_PreservesRuntimeAndDeterminism(t *testing.T) {
	inA := []Relationship{
		{From: "a", To: "b", Type: "IMPORTS", IsTypeOnly: true, Confidence: 0.9, ResolutionStatus: "RESOLVED", ResolutionMethod: "TS_TYPE_ONLY", Evidence: Evidence{File: "a.ts", Line: 1}},
		{From: "a", To: "b", Type: "IMPORTS", IsTypeOnly: false, Confidence: 1.0, ResolutionStatus: "RESOLVED", ResolutionMethod: "TS_IMPORT", Evidence: Evidence{File: "a.ts", Line: 2}},
		{From: "c", To: "d", Type: "CALLS", Confidence: 0.6, ResolutionStatus: "INFERRED", ResolutionMethod: "HEURISTIC", Evidence: Evidence{File: "c.py", Line: 5}},
		{From: "c", To: "d", Type: "CALLS", Confidence: 0.95, ResolutionStatus: "RESOLVED", ResolutionMethod: "AST_EXACT", Evidence: Evidence{File: "c.py", Line: 5}},
	}
	inB := []Relationship{inA[3], inA[1], inA[2], inA[0]}

	outA := DeduplicateRelationships(inA)
	outB := DeduplicateRelationships(inB)
	if len(outA) != 2 || len(outB) != 2 {
		t.Fatalf("expected 2 deduplicated edges, got %d and %d", len(outA), len(outB))
	}
	if outA[0].IsTypeOnly || outA[0].ResolutionMethod != "TS_IMPORT" {
		t.Errorf("expected runtime TS_IMPORT to supersede TS_TYPE_ONLY, got %+v", outA[0])
	}
	if outA[1].ResolutionStatus != "RESOLVED" || outA[1].Confidence != 0.95 {
		t.Errorf("expected RESOLVED edge with confidence 0.95 to win, got %+v", outA[1])
	}
	for i := range outA {
		if outA[i].From != outB[i].From || outA[i].To != outB[i].To || outA[i].IsTypeOnly != outB[i].IsTypeOnly {
			t.Errorf("non-deterministic dedup ordering at %d: %+v vs %+v", i, outA[i], outB[i])
		}
	}
}
