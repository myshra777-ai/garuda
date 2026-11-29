// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package analyzer

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// The name-only fallback pairs a struct with an interface only when the
// struct's package is the interface's or imports it. On openmeter an
// unexported one-method Validate interface had 1,070 "implementers" across
// packages that never import it.
func TestStructuralImplementsNeedsImport(t *testing.T) {
	ents := []Entity{
		{Name: "validator", Kind: KindInterface, Package: "m/filters", Methods: []Method{{Name: "Validate"}}},
		{Name: "Same", Kind: KindStruct, Package: "m/filters"},
		{Name: "Validate", Kind: KindMethod, Package: "m/filters", ReceiverType: "Same"},
		{Name: "Importer", Kind: KindStruct, Package: "m/a"},
		{Name: "Validate", Kind: KindMethod, Package: "m/a", ReceiverType: "*Importer"},
		{Name: "Stranger", Kind: KindStruct, Package: "m/b"},
		{Name: "Validate", Kind: KindMethod, Package: "m/b", ReceiverType: "Stranger"},
		{Name: "Cached", Kind: KindStruct, Package: "m/c"},
		{Name: "Validate", Kind: KindMethod, Package: "m/c", ReceiverType: "Cached"},
	}
	imports := map[string]map[string]bool{
		"m/filters": {},
		"m/a":       {"m/filters": true},
		"m/b":       {"fmt": true},
	}
	got := map[string]bool{}
	for _, r := range deriveWorkspaceInterfaceImplementations(ents, nil, imports, nil) {
		got[r.From] = true
		if r.ResolutionMethod != "HEURISTIC" {
			t.Errorf("%s: a method-name match is labelled %s", r.From, r.ResolutionMethod)
		}
	}
	for _, want := range []string{"m/filters.Same", "m/a.Importer", "m/c.Cached"} {
		if !got[want] {
			t.Errorf("missing implementer %s (got %v)", want, got)
		}
	}
	typed := map[string]bool{"m/a": true}
	for _, r := range deriveWorkspaceInterfaceImplementations(ents, nil, imports, typed) {
		if r.From == "m/a.Importer" {
			t.Errorf("a type-checked package was matched by method name")
		}
	}
	if got["m/b.Stranger"] {
		t.Errorf("a struct in a package that does not import the interface's package was counted as an implementer")
	}
}

// The type-checked pass records a type in another package as implementing
// an interface only when that package names the interface. On openmeter
// five one-method `Validate() error` interfaces each gained 330 to 1,236
// "implementers" from packages that merely import their package.
func TestTypedImplementsNeedsTheInterfaceNamed(t *testing.T) {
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
	write("models/models.go", "package models\n\ntype Validator interface{ Validate() error }\n\ntype ID string\n\ntype Finder interface{ Find(id ID) error }\n\ntype Local struct{}\n\nfunc (Local) Validate() error { return nil }\n")
	write("a/a.go", "package a\n\nimport \"example.com/m/models\"\n\ntype Input struct{ ID models.ID }\n\nfunc (Input) Validate() error { return nil }\n\nfunc (Input) Find(id models.ID) error { return nil }\n")
	write("b/b.go", "package b\n\nimport \"example.com/m/models\"\n\nvar _ models.Validator = Order{}\n\ntype Order struct{}\n\nfunc (Order) Validate() error { return nil }\n")

	ws, err := DiscoverWorkspace(root)
	if err != nil {
		t.Fatal(err)
	}
	res, err := AnalyzeWorkspace(context.Background(), ws)
	if err != nil {
		t.Fatal(err)
	}
	impl := map[string]bool{}
	finders := map[string]bool{}
	for _, r := range res.Relationships {
		if r.Type == string(RelImplements) && r.To == "example.com/m/models.Validator" {
			impl[r.From] = true
		}
		if r.Type == string(RelImplements) && r.To == "example.com/m/models.Finder" {
			finders[r.From] = true
		}
	}
	if !finders["example.com/m/a.Input"] {
		t.Errorf("Find(id models.ID) takes the interface package's own type, so a.Input implements Finder: %v", finders)
	}
	if !impl["example.com/m/b.Order"] {
		t.Errorf("b.Order names models.Validator and implements it: %v", impl)
	}
	if !impl["example.com/m/models.Local"] {
		t.Errorf("a type in the interface's own package implements it: %v", impl)
	}
	if impl["example.com/m/a.Input"] {
		t.Errorf("a.Input never names models.Validator but was recorded as implementing it")
	}
}
