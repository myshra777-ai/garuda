// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package python

import (
	"strings"
	"testing"
)

// Python generates __init__ from annotated fields only for dataclass-like
// classes. A plain annotated class has none, and a class that writes its own
// must report exactly that one. Before the fix both got a phantom __init__ at
// the first annotation line: 540 across 6,171 stdlib and site-packages files.
func TestGeneratedInitOnlyForDataclassLikeClasses(t *testing.T) {
	src := strings.Join([]string{
		`from dataclasses import dataclass`,
		`from typing import NamedTuple`,
		``,
		`class Plain:`,
		`    repo: Repo`,
		``,
		`    def run(self):`,
		`        return self.repo.save()`,
		``,
		`class Explicit:`,
		`    name: str`,
		`    store: Store`,
		``,
		`    def __init__(self, store):`,
		`        self.store = store`,
		``,
		`@dataclass(frozen=True)`,
		`class Point:`,
		`    x: Coord`,
		`    y: Coord`,
		``,
		`class Pair(NamedTuple):`,
		`    left: Item`,
		``,
	}, "\n")
	m, err := Parse(src, "pkg/mod.py", "pkg.mod")
	if err != nil {
		t.Fatal(err)
	}
	inits := map[string][]int{}
	for _, c := range m.Classes {
		for _, f := range c.Methods {
			if f.Name == "__init__" {
				inits[c.Name] = append(inits[c.Name], f.LineStart)
			}
		}
	}
	want := map[string][]int{"Explicit": {14}, "Point": {19}, "Pair": {23}}
	for _, name := range []string{"Plain", "Explicit", "Point", "Pair"} {
		if got, exp := inits[name], want[name]; len(got) != len(exp) || (len(exp) == 1 && got[0] != exp[0]) {
			t.Errorf("%s: __init__ at lines %v, want %v", name, got, exp)
		}
	}
	for _, c := range m.Classes {
		if c.Name == "Plain" && c.FieldTypes["self.repo"] != "Repo" {
			t.Errorf("Plain lost its field type for call resolution: %v", c.FieldTypes)
		}
	}
}
