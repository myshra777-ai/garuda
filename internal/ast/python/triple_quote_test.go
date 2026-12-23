// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package python

import (
	"strings"
	"testing"
)

// A triple-quoted string opened inside a call (`text("""` ... `""")`) is how
// raw SQL is usually written. It must not swallow the rest of the module: in
// polar's scripts every function after the first such call was missing.
func TestTripleQuotedStringInsideCall(t *testing.T) {
	src := strings.Join([]string{
		`async def show(session):`,
		`    result = await session.execute(`,
		`        text("""`,
		`            SELECT id FROM organizations`,
		`            WHERE status = :status`,
		`        """),`,
		`        {"status": "review"},`,
		`    )`,
		`    return result`,
		``,
		``,
		`def inline(text):`,
		`    return text("""SELECT 1""")`,
		``,
		``,
		`async def run(sessionmaker):`,
		`    async with sessionmaker() as session:`,
		`        await session.commit()`,
		``,
		``,
		`def doc():`,
		`    """A docstring`,
		`    over two lines."""`,
		`    return 1`,
		``,
	}, "\n")
	m, err := Parse(src, "scripts/snooze.py", "scripts.snooze")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int{}
	for _, f := range m.Functions {
		got[f.Name] = f.LineStart
	}
	for name, line := range map[string]int{"show": 1, "inline": 12, "run": 16, "doc": 21} {
		if got[name] != line {
			t.Fatalf("function %s: got line %d, want %d (all: %v)", name, got[name], line, got)
		}
	}
}

func TestOpenTripleQuote(t *testing.T) {
	cases := map[string]int{
		`    text("""`:                9,
		`x = '''abc`:                  4,
		`return text("""SELECT 1""")`: -1,
		`s = "say \"\"\" here"`:       -1,
		`y = 1  # """ in a comment`:   -1,
		`"""`:                         0,
	}
	for line, want := range cases {
		if got, _ := openTripleQuote(line); got != want {
			t.Errorf("openTripleQuote(%q) = %d, want %d", line, got, want)
		}
	}
}

// A triple-quoted string closed on the same line can hold the other quote
// character and brackets, as regexes do. Reduced from Graphify's extract.py,
// where every function after the first such regex was missing.
func TestInlineTripleQuotedStringWithQuotesAndBrackets(t *testing.T) {
	src := strings.Join([]string{
		`import re as _re`,
		``,
		`def astro(src):`,
		`    for m in _re.finditer(r"""import\(\s*['"]([^'"]+)['"]\s*\)""", src):`,
		`        pass`,
		`    return 2`,
		``,
		``,
		`def after():`,
		`    return 3`,
		``,
	}, "\n")
	m, err := Parse(src, "graphify/extract.py", "graphify.extract")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int{}
	for _, f := range m.Functions {
		got[f.Name] = f.LineStart
	}
	for name, line := range map[string]int{"astro": 3, "after": 9} {
		if got[name] != line {
			t.Fatalf("function %s: got line %d, want %d (all: %v)", name, got[name], line, got)
		}
	}
	if c := stripComment(`x = r"""a # b"""  # real`); c != `x = r"""a # b"""  ` {
		t.Fatalf("stripComment cut inside a triple-quoted string: %q", c)
	}
}

// Black and isort write long imports as one parenthesised list. Each name
// must bind on its own, or calls resolve by name guessing to a different
// function with the same name (Graphify's extract.py bound _make_id to
// mcp_ingest instead of extractors.base).
func TestParenthesizedFromImportBindsEachName(t *testing.T) {
	src := "from graphify.extractors.base import (  # noqa: F401\n    _file_stem,\n    _make_id as mk,\n)\n\ndef f():\n    return mk('a')\n"
	m, err := Parse(src, "graphify/extract.py", "graphify.extract")
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Imports) != 1 {
		t.Fatalf("imports: %+v", m.Imports)
	}
	imp := m.Imports[0]
	if len(imp.Names) != 2 || imp.Names[0] != "_file_stem" || imp.Names[1] != "_make_id" || imp.NameAliases["mk"] != "_make_id" {
		t.Fatalf("parenthesised import parsed as names=%q aliases=%v", imp.Names, imp.NameAliases)
	}
}

// Shell scripts assembled from string pieces close one triple-quoted string
// and open the next on the same line. Reduced from Graphify's hooks.py,
// whose last 23 functions were missing.
func TestTripleQuoteClosedAndReopenedOnOneLine(t *testing.T) {
	src := strings.Join([]string{
		`_SCRIPT = """\`,
		`#!/bin/sh`,
		`""" + _GUARD + _ANCHOR + """`,
		`echo body`,
		`""" + _launch(_BODY) + """)`,
		`fi`,
		`"""`,
		``,
		``,
		`def after(root):`,
		`    return root`,
		``,
	}, "\n")
	m, err := Parse(src, "graphify/hooks.py", "graphify.hooks")
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Functions) != 1 || m.Functions[0].Name != "after" || m.Functions[0].LineStart != 10 {
		t.Fatalf("functions after a reopened triple-quoted string: %+v", m.Functions)
	}
}
