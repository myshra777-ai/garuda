// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package hygiene

import (
	"reflect"
	"strings"
	"testing"

	"github.com/myshra777-ai/garuda/internal/analyzer"
)

func TestAnalyzeClassifiesAdvisoryFindings(t *testing.T) {
	entities := []analyzer.Entity{
		{ID: "referenced", Name: "Referenced", Kind: analyzer.KindFunction, Package: "pkg", File: "pkg.go"},
		{ID: "candidate", Name: "Candidate", Kind: analyzer.KindFunction, Package: "pkg", File: "pkg.go"},
		{ID: "package", Name: "pkg", Kind: analyzer.KindPackage, Package: "pkg", File: ""},
		{ID: "contains", Name: "ContainsItems", Kind: analyzer.KindFunction, Package: "pkg", File: "pkg.go"},
		{ID: "duplicate-a", Name: "Shared", Kind: analyzer.KindFunction, Package: "one", File: "one.go"},
		{ID: "duplicate-b", Name: "Shared", Kind: analyzer.KindFunction, Package: "two", File: "two.go"},
	}
	relationships := []analyzer.Relationship{{From: "caller", To: "referenced", Type: string(analyzer.RelCalls)}}

	report := Analyze(entities, relationships)

	if report.EntityCount != len(entities) || report.RelationCount != len(relationships) {
		t.Fatalf("unexpected report counts: %+v", report)
	}
	if report.Summary.StaticUnreferencedCandidates == 0 {
		t.Fatal("expected static unreferenced candidate")
	}
	if report.Summary.DuplicateSymbolNames == 0 {
		t.Fatal("expected duplicate symbol-name candidate")
	}
	if report.Summary.DuplicateSymbolNames != 1 {
		t.Fatalf("expected one duplicate-name finding, got %d", report.Summary.DuplicateSymbolNames)
	}

	var duplicateFound bool
	for _, finding := range report.Findings {
		if finding.Kind != FindingDuplicateSymbolName {
			continue
		}
		duplicateFound = true
		if !reflect.DeepEqual(finding.Packages, []string{"one", "two"}) {
			t.Fatalf("unexpected duplicate packages: %v", finding.Packages)
		}
	}
	if !duplicateFound {
		t.Fatal("duplicate-name finding not found")
	}
	if report.Summary.StandardLibraryAlternatives == 0 {
		t.Fatal("expected standard-library alternative")
	}
	for _, finding := range report.Findings {
		if !finding.Advisory {
			t.Fatalf("finding is not advisory: %+v", finding)
		}
		if finding.Kind == FindingStaticUnreferencedCandidate && finding.Name == "Referenced" {
			t.Fatal("referenced entity was classified as unreferenced")
		}
	}
}

func TestAnalyzeIsDeterministic(t *testing.T) {
	entities := []analyzer.Entity{
		{ID: "b", Name: "BContains", Kind: analyzer.KindFunction, Package: "pkg", File: "b.go"},
		{ID: "a", Name: "A", Kind: analyzer.KindFunction, Package: "pkg", File: "a.go"},
	}
	relationships := []analyzer.Relationship(nil)
	first := Analyze(entities, relationships)
	second := Analyze(entities, relationships)
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("analysis is not deterministic:\nfirst=%+v\nsecond=%+v", first, second)
	}
}

func TestAnalyzeDoesNotMutateInputs(t *testing.T) {
	entities := []analyzer.Entity{{ID: "a", Name: "A", Kind: analyzer.KindFunction, Package: "pkg"}}
	relationships := []analyzer.Relationship{{From: "x", To: "a", Type: string(analyzer.RelCalls)}}
	entitiesBefore := append([]analyzer.Entity(nil), entities...)
	relationshipsBefore := append([]analyzer.Relationship(nil), relationships...)

	_ = Analyze(entities, relationships)

	if !reflect.DeepEqual(entities, entitiesBefore) {
		t.Fatal("Analyze mutated entities")
	}
	if !reflect.DeepEqual(relationships, relationshipsBefore) {
		t.Fatal("Analyze mutated relationships")
	}
}

func TestAnalyzeEmptyInput(t *testing.T) {
	report := Analyze(nil, nil)

	if len(report.Findings) != 0 {
		t.Fatalf("findings = %d, want 0", len(report.Findings))
	}
	if report.EntityCount != 0 {
		t.Fatalf("entity count = %d, want 0", report.EntityCount)
	}
	if report.RelationCount != 0 {
		t.Fatalf("relationship count = %d, want 0", report.RelationCount)
	}
	if report.Summary != (Summary{}) {
		t.Fatalf("summary = %+v, want zero summary", report.Summary)
	}
}

func TestAnalyzeExcludesPackageAndFileCandidates(t *testing.T) {
	entities := []analyzer.Entity{
		{
			ID:   "package",
			Name: "pkg",
			Kind: analyzer.KindPackage,
		},
		{
			ID:   "file",
			Name: "pkg.go",
			Kind: analyzer.KindFile,
		},
	}

	report := Analyze(entities, nil)

	if report.Summary.StaticUnreferencedCandidates != 0 {
		t.Fatalf("static candidates = %d, want 0", report.Summary.StaticUnreferencedCandidates)
	}
}

func TestAnalyzeIgnoresEmptyDuplicateNames(t *testing.T) {
	entities := []analyzer.Entity{
		{
			ID:      "one",
			Name:    "",
			Package: "one",
			Kind:    analyzer.KindFunction,
		},
		{
			ID:      "two",
			Name:    "",
			Package: "two",
			Kind:    analyzer.KindFunction,
		},
	}

	report := Analyze(entities, nil)

	if report.Summary.DuplicateSymbolNames != 0 {
		t.Fatalf("duplicate findings = %d, want 0", report.Summary.DuplicateSymbolNames)
	}
}

func TestAnalyzeDuplicateNameIsAggregated(t *testing.T) {
	entities := []analyzer.Entity{
		{
			ID:      "one",
			Name:    "Shared",
			Package: "zeta",
			Kind:    analyzer.KindFunction,
		},
		{
			ID:      "two",
			Name:    "Shared",
			Package: "alpha",
			Kind:    analyzer.KindFunction,
		},
		{
			ID:      "three",
			Name:    "Shared",
			Package: "alpha",
			Kind:    analyzer.KindMethod,
		},
	}

	report := Analyze(entities, nil)

	if report.Summary.DuplicateSymbolNames != 1 {
		t.Fatalf("duplicate findings = %d, want 1", report.Summary.DuplicateSymbolNames)
	}

	var finding Finding
	for _, candidate := range report.Findings {
		if candidate.Kind == FindingDuplicateSymbolName {
			finding = candidate
			break
		}
	}

	if finding.Name != "Shared" {
		t.Fatalf("duplicate name = %q, want Shared", finding.Name)
	}
	if !reflect.DeepEqual(finding.Packages, []string{"alpha", "zeta"}) {
		t.Fatalf("packages = %v, want [alpha zeta]", finding.Packages)
	}
}

func TestAnalyzeIsIndependentOfInputOrder(t *testing.T) {
	firstEntities := []analyzer.Entity{
		{ID: "z", Name: "Shared", Kind: analyzer.KindFunction, Package: "zeta", File: "z.go"},
		{ID: "a", Name: "Shared", Kind: analyzer.KindFunction, Package: "alpha", File: "a.go"},
		{ID: "c", Name: "ContainsItems", Kind: analyzer.KindFunction, Package: "pkg", File: "c.go"},
	}

	secondEntities := []analyzer.Entity{
		firstEntities[2],
		firstEntities[0],
		firstEntities[1],
	}

	first := Analyze(firstEntities, nil)
	second := Analyze(secondEntities, nil)

	if !reflect.DeepEqual(first, second) {
		t.Fatalf("analysis depends on input order:\nfirst=%+v\nsecond=%+v", first, second)
	}
}

// Shapes seen auditing blnkfinance/blnk: entry points reported as
// unreferenced, mocks reported as duplicates, and types or names that only
// contain "Sort" reported as reimplementing slices.Sort.
func TestAnalyzeAvoidsKnownFalsePositives(t *testing.T) {
	entities := []analyzer.Entity{
		{ID: "init", Name: "init", Kind: analyzer.KindFunction, Package: "search", File: "search.go"},
		{ID: "main", Name: "main", Kind: analyzer.KindFunction, Package: "main", File: "main.go"},
		{ID: "real", Name: "ChainPendingTransactions", Kind: analyzer.KindMethod, Package: "github.com/x/database", File: "chain.go"},
		{ID: "mock", Name: "ChainPendingTransactions", Kind: analyzer.KindMethod, Package: "github.com/x/database/mocks", File: "mocks.go"},
		{ID: "type", Name: "SortOrder", Kind: analyzer.KindStruct, Package: "filter", File: "types.go"},
		{ID: "getter", Name: "GetSortableFields", Kind: analyzer.KindFunction, Package: "filter", File: "v.go"},
		{ID: "sorter", Name: "SortByDate", Kind: analyzer.KindFunction, Package: "filter", File: "s.go"},
	}
	report := Analyze(entities, nil)
	for _, f := range report.Findings {
		switch {
		case f.Kind == FindingStaticUnreferencedCandidate && (f.Name == "init" || f.Name == "main"):
			t.Errorf("entry point %s reported as unreferenced", f.Name)
		case f.Kind == FindingDuplicateSymbolName && f.Name == "ChainPendingTransactions":
			t.Errorf("mock reported as a duplicate: %s", f.Message)
		case f.Kind == FindingStandardLibraryAlternative && f.Name != "SortByDate":
			t.Errorf("%s should not get a stdlib suggestion", f.Name)
		}
	}
	found := false
	for _, f := range report.Findings {
		if f.Kind == FindingStandardLibraryAlternative && f.Name == "SortByDate" {
			found = true
		}
	}
	if !found {
		t.Error("SortByDate should still get a slices.Sort suggestion")
	}
}

// A method whose only incoming edge is its type's DEFINES edge is
// unreferenced: the owner defining a method is not a use of it.
func TestAnalyze_DefinesIsNotAUse(t *testing.T) {
	entities := []analyzer.Entity{
		{ID: "t", Name: "Worker", Kind: analyzer.KindStruct, File: "w.go", Line: 1},
		{ID: "m", Name: "flush", Kind: analyzer.KindMethod, File: "w.go", Line: 5},
		{ID: "c", Name: "Run", Kind: analyzer.KindFunction, File: "main.go", Line: 1, Exported: true},
	}
	rels := []analyzer.Relationship{
		{From: "t", To: "m", Type: string(analyzer.RelDefines)},
		{From: "c", To: "t", Type: string(analyzer.RelReferences)},
	}
	report := Analyze(entities, rels)
	found := false
	for _, f := range report.Findings {
		if f.Name == "flush" {
			found = true
		}
	}
	if !found {
		t.Errorf("flush is only defined, never used, and should be listed: %+v", report.Findings)
	}
}

func TestAnalyze_ExcludesTestSuitesWithoutSuppressingProduction(t *testing.T) {
	entities := []analyzer.Entity{
		{ID: "prod-handler", Name: "Handler", Kind: analyzer.KindClass, Package: "harness.server", File: "harness/server.py", Line: 10},
		{ID: "test-handler", Name: "Handler", Kind: analyzer.KindClass, Package: "tests.test_adapters", File: "tests/test_adapters.py", Line: 46},
		{ID: "prod-dup-a", Name: "BudgetExceeded", Kind: analyzer.KindClass, Package: "harness.budgets", File: "harness/budgets.py", Line: 15},
		{ID: "prod-dup-b", Name: "BudgetExceeded", Kind: analyzer.KindClass, Package: "harness.errors", File: "harness/errors.py", Line: 26},
		{ID: "test-fn", Name: "test_something", Kind: analyzer.KindFunction, Package: "tests.test_adapters", File: "tests/test_adapters.py", Line: 80},
		{ID: "prod-tested", Name: "helper_called_by_test", Kind: analyzer.KindFunction, Package: "harness.server", File: "harness/server.py", Line: 30},
		{ID: "prod-dead", Name: "unused_prod_helper", Kind: analyzer.KindFunction, Package: "harness.server", File: "harness/server.py", Line: 50},
	}
	rels := []analyzer.Relationship{
		{From: "test-fn", To: "prod-tested", Type: string(analyzer.RelCalls)},
		{From: "prod-handler", To: "prod-dup-a", Type: string(analyzer.RelReferences)},
		{From: "prod-handler", To: "prod-dup-b", Type: string(analyzer.RelReferences)},
	}

	report := Analyze(entities, rels)

	var dupNames []string
	var unrefNames []string
	for _, f := range report.Findings {
		switch f.Kind {
		case FindingDuplicateSymbolName:
			dupNames = append(dupNames, f.Name)
		case FindingStaticUnreferencedCandidate:
			unrefNames = append(unrefNames, f.Name)
		}
	}

	if !reflect.DeepEqual(dupNames, []string{"BudgetExceeded"}) {
		t.Fatalf("duplicate names = %v, want [BudgetExceeded] only (test Handler must be excluded, prod BudgetExceeded preserved)", dupNames)
	}
	if !reflect.DeepEqual(unrefNames, []string{"Handler", "unused_prod_helper"}) {
		t.Fatalf("unreferenced names = %v, want [Handler unused_prod_helper] (test Handler & test_something excluded, prod preserved)", unrefNames)
	}
	for _, f := range report.Findings {
		if f.Kind == FindingStaticUnreferencedCandidate && strings.Contains(f.File, "tests/") {
			t.Fatalf("test entity leaked into StaticUnreferencedCandidate: %+v", f)
		}
	}
}
