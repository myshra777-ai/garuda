// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package analyzer_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/myshra777-ai/garuda/internal/analyzer"
)

// A file using syntax the parser rejects (here a method with type
// parameters, accepted by newer Go releases) must not stop the analysis
// of the rest of the repository. The error is recorded and the analysis
// is marked incomplete.
func TestAnalyzeWorkspaceToleratesUnparseableFile(t *testing.T) {
	root := t.TempDir()
	write := func(rel, body string) {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module example.com/m\n\ngo 1.22\n")
	write("svc/svc.go", `package svc

type Resolver struct{}

func Helper() int { return 1 }

func (r Resolver) Resolve() int { return Helper() }
`)
	write("svc/lazy.go", `package svc

func (r Resolver) ResolveLazy[T any](v T) T { return v }

func Lazy() int { return Helper() }
`)

	ws, err := analyzer.DiscoverWorkspace(root)
	if err != nil {
		t.Fatal(err)
	}
	res, err := analyzer.AnalyzeWorkspace(context.Background(), ws)
	if err != nil {
		t.Fatalf("analysis stopped on one unparseable file: %v", err)
	}

	names := map[string]bool{}
	for _, e := range res.Entities {
		names[e.Name] = true
	}
	for _, want := range []string{"Helper", "Resolve", "Lazy"} {
		if !names[want] {
			t.Errorf("entity %s missing; entities: %v", want, names)
		}
	}
	if res.Stats.AnalysisComplete {
		t.Error("analysis with a syntax error must not be reported complete")
	}
	found := false
	for _, d := range res.TypeDiagnostics {
		if strings.HasPrefix(d, "syntax: ") && strings.Contains(d, "lazy.go") {
			found = true
		}
	}
	if !found {
		t.Errorf("syntax error not recorded; diagnostics: %v", res.TypeDiagnostics)
	}
}
