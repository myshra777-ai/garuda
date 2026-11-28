// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package analyzer_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/myshra777-ai/garuda/internal/analyzer"
)

// A struct that embeds a type from a dependency the analyzer cannot import
// must not "implement" every interface. Seen on formancehq/ledger: gRPC
// stream wrappers and an fx.Out result struct were listed as implementers
// of dal.PebbleReader.
func TestImplementsIgnoresUnresolvedEmbeds(t *testing.T) {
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
	write("store/store.go", `package store

import "go.uber.org/fx"

type Reader interface {
	Get(key []byte) ([]byte, error)
	NewIter() int
}

type handle struct{}

func (handle) Get(key []byte) ([]byte, error) { return nil, nil }
func (handle) NewIter() int                    { return 0 }

type result struct {
	fx.Out
	Name string
}
`)

	ws, err := analyzer.DiscoverWorkspace(root)
	if err != nil {
		t.Fatal(err)
	}
	res, err := analyzer.AnalyzeWorkspace(context.Background(), ws)
	if err != nil {
		t.Fatal(err)
	}
	implementers := map[string]bool{}
	for _, r := range res.Relationships {
		if r.Type == string(analyzer.RelImplements) && r.To == "example.com/m/store.Reader" {
			implementers[r.From] = true
		}
	}
	if !implementers["example.com/m/store.handle"] {
		t.Errorf("handle declares Get and NewIter and should implement Reader; got %v", implementers)
	}
	if implementers["example.com/m/store.result"] {
		t.Errorf("result only embeds an unresolved fx.Out and must not implement Reader")
	}
}
