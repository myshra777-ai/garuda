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
