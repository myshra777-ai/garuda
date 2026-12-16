// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package analyzer

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// Calls inside closures assigned to package-level variables (the cobra
// command pattern) belong to the package. Before the fix, one declared above
// every function was dropped and one declared below a function was credited
// to that function.
func TestCallsInPackageVarInitializersBelongToPackage(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"go.mod": "module example.com/pv\n\ngo 1.22\n",
		"pv.go": `package pv

type command struct{ Run func() }

var before = command{Run: func() { early() }}

func helper() {}

var after = command{Run: func() { late() }}

func early() {}
func late()  {}

func local() {
	var x = command{Run: func() { helper() }}
	_ = x
}
`,
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ws, err := DiscoverWorkspace(dir)
	if err != nil {
		t.Fatalf("DiscoverWorkspace: %v", err)
	}
	res, err := AnalyzeWorkspace(context.Background(), ws)
	if err != nil {
		t.Fatalf("AnalyzeWorkspace: %v", err)
	}

	calls := map[[2]string]bool{}
	for _, r := range res.Relationships {
		if r.Type == string(RelCalls) {
			calls[[2]string{r.From, r.To}] = true
		}
	}
	const pkg = "example.com/pv"
	for _, want := range [][2]string{
		{pkg, pkg + ".early"},
		{pkg, pkg + ".late"},
		{pkg + ".local", pkg + ".helper"},
	} {
		if !calls[want] {
			t.Errorf("missing CALLS %s -> %s", want[0], want[1])
		}
	}
	if calls[[2]string{pkg + ".helper", pkg + ".late"}] {
		t.Errorf("call in package-level var credited to the preceding function helper")
	}
}
