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

// Two types in one package with a method of the same name must each get
// their own callers. Seen on blnkfinance/blnk: LineageOutboxProcessor.run,
// HashChainProcessor.run and QueuedTransactionRecoveryProcessor.run all
// share a package; every p.run(ctx) call was stored against the last one,
// so the other two showed 0 callers and were listed as unreferenced.
func TestMethodCallsNameTheReceiver(t *testing.T) {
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
	write("w/w.go", `package w

type A struct{}

func (a *A) Start() { go func() { a.run() }() }
func (a *A) run()   { a.batch() }
func (a *A) batch() {}

type B struct{}

func (b B) Start() { b.run() }
func (b B) run()   {}

type Box[T any] struct{ v T }

func (x *Box[T]) Get() T { return x.v }

func Use() int {
	var a A
	a.Start()
	bx := &Box[int]{}
	return bx.Get()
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
	calls := map[string]int{}
	for _, r := range res.Relationships {
		if r.Type == string(analyzer.RelCalls) {
			calls[r.From+" -> "+r.To]++
		}
	}
	for _, want := range []string{
		"example.com/m/w.*A.Start -> example.com/m/w.*A.run",
		"example.com/m/w.*A.run -> example.com/m/w.*A.batch",
		"example.com/m/w.B.Start -> example.com/m/w.B.run",
		"example.com/m/w.Use -> example.com/m/w.*A.Start",
		"example.com/m/w.Use -> example.com/m/w.*Box[T].Get",
	} {
		if calls[want] == 0 {
			t.Errorf("missing call edge %s; have %v", want, calls)
		}
	}
	for edge := range calls {
		if edge == "example.com/m/w.B.Start -> example.com/m/w.run" || edge == "example.com/m/w.*A.Start -> example.com/m/w.run" {
			t.Errorf("call stored without its receiver: %s", edge)
		}
	}
}

// Uses that are not calls are references. Seen on blnkfinance/blnk, where
// these were listed as unreferenced: a handler passed to a router
// (healthCheckHandler), a method value (f := p.loop), a type used
// only in method signatures (queuedCoalescingScope), and types used only in
// package-level variables (messagePattern, reindexManager).
func TestNonCallUsesAreReferences(t *testing.T) {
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
	write("w/w.go", `package w

type scope string

type pattern struct{ s string }

var patterns = []pattern{{s: "a"}}

type manager struct{}

var global = &manager{}

type Unused struct{}

func (Unused) Touch() {}

type P struct{}

func (p *P) Start() { f := p.loop; go f() }
func (p *P) loop()  {}

func (p *P) pick(s scope) scope { return s }

func health() {}

func register(f func()) {}

func Routes() { register(health) }
`)

	ws, err := analyzer.DiscoverWorkspace(root)
	if err != nil {
		t.Fatal(err)
	}
	res, err := analyzer.AnalyzeWorkspace(context.Background(), ws)
	if err != nil {
		t.Fatal(err)
	}
	refs := map[string]bool{}
	to := map[string]bool{}
	for _, r := range res.Relationships {
		if r.Type == string(analyzer.RelReferences) {
			refs[r.From+" -> "+r.To] = true
			to[r.To] = true
		}
	}
	for _, want := range []string{
		"example.com/m/w.Routes -> example.com/m/w.health",
		"example.com/m/w.*P.Start -> example.com/m/w.*P.loop",
		"example.com/m/w.*P.pick -> example.com/m/w.scope",
		"example.com/m/w -> example.com/m/w.pattern",
		"example.com/m/w -> example.com/m/w.manager",
	} {
		if !refs[want] {
			t.Errorf("missing reference %s; have %v", want, refs)
		}
	}
	if to["example.com/m/w.Unused"] {
		t.Errorf("a method's own receiver counted as a use of Unused: %v", refs)
	}
}

// A struct field or an interface method that names a type is a use of it.
// Seen on blnkfinance/blnk: the database.balance interface and the
// model.Account struct use model.Balance but were not counted.
func TestTypeDeclarationsReferenceTypes(t *testing.T) {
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
	write("w/w.go", `package w

type Balance struct{ v int }

type Account struct {
	Main    *Balance
	History []Balance
}

type store interface {
	Get(id string) (*Balance, error)
}

type node struct{ next *node }
`)
	ws, err := analyzer.DiscoverWorkspace(root)
	if err != nil {
		t.Fatal(err)
	}
	res, err := analyzer.AnalyzeWorkspace(context.Background(), ws)
	if err != nil {
		t.Fatal(err)
	}
	refs := map[string]bool{}
	for _, r := range res.Relationships {
		if r.Type == string(analyzer.RelReferences) {
			refs[r.From+" -> "+r.To] = true
		}
	}
	for _, want := range []string{
		"example.com/m/w.Account -> example.com/m/w.Balance",
		"example.com/m/w.store -> example.com/m/w.Balance",
	} {
		if !refs[want] {
			t.Errorf("missing reference %s; have %v", want, refs)
		}
	}
	if refs["example.com/m/w.node -> example.com/m/w.node"] {
		t.Errorf("a type referring to itself was recorded as a use")
	}
}

// A constant of a named type is not a type: it must not be recorded as
// implementing an interface or defining methods. Seen on hatchet: 330
// enum constants were listed as implementers of enums.validator.
func TestConstantsDoNotImplementInterfaces(t *testing.T) {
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
	write("w/w.go", `package w

type validator interface{ Valid() bool }

type Kind string

func (k Kind) Valid() bool { return k != "" }

const (
	KindA Kind = "a"
	KindB Kind = "b"
)

var Default = KindA
`)
	ws, err := analyzer.DiscoverWorkspace(root)
	if err != nil {
		t.Fatal(err)
	}
	res, err := analyzer.AnalyzeWorkspace(context.Background(), ws)
	if err != nil {
		t.Fatal(err)
	}
	impl := map[string]bool{}
	for _, r := range res.Relationships {
		if r.Type == string(analyzer.RelImplements) || r.Type == string(analyzer.RelDefines) {
			impl[r.From] = true
		}
	}
	if !impl["example.com/m/w.Kind"] {
		t.Errorf("the type Kind should implement validator and define Valid: %v", impl)
	}
	for _, c := range []string{"example.com/m/w.KindA", "example.com/m/w.KindB", "example.com/m/w.Default"} {
		if impl[c] {
			t.Errorf("%s is a value, not a type, but was recorded as implementing or defining", c)
		}
	}
}
