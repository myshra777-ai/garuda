// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package python

import (
	"slices"
	"testing"
)

func TestQuoteCorpus(t *testing.T) {
	type functionStart struct {
		name string
		line int
	}
	// The expected pairs are (name, lineno) from CPython's ast.parse for
	// FunctionDef and AsyncFunctionDef nodes, ordered by source position.
	cases := []struct {
		name   string
		source string
		want   []functionStart
		// defect names a reproduced parser bug and skips the fixture until it
		// is fixed, so the corpus can record a defect without failing the
		// suite. Empty for every fixture the parser currently gets right.
		defect string
	}{
		{
			name: "f_string_quotes_and_braces",
			source: `def render(mapping):
    return f"{{literal}} {mapping['(#']}"
async def after():
    pass
`,
			want: []functionStart{{"render", 1}, {"after", 3}},
		},
		{
			name: "f_string_reuses_delimiter",
			source: `def render(mapping):
    return f"{{literal}} {mapping["("]}"
def after():
    pass
`,
			want: []functionStart{{"render", 1}, {"after", 3}},
		},
		{
			name: "nested_quotes_in_single_line_strings",
			source: `def before():
    return 'literal "[(#)]" and \'quote\''
value = "literal '[(#)]' and \"quote\""
def after():
    pass
`,
			want: []functionStart{{"before", 1}, {"after", 4}},
		},
		{
			name: "inline_prefixed_triple_quotes",
			source: `import re
def before(text):
    for match in re.finditer(r"""import\(\s*['"]([^'"]+)['"]\)""", text):
        pass
def after():
    pass
`,
			want: []functionStart{{"before", 2}, {"after", 5}},
		},
		{
			name: "multiline_triple_quote_prefixes",
			source: `def before():
    pass
a = b"""# [(
def hidden_b(): pass
"""
b_value = rb'''# [(
def hidden_rb(): pass
'''
c = br"""# [(
def hidden_br(): pass
"""
d = u'''# [(
def hidden_u(): pass
'''
e = f"""{{# [(}} {1}
def hidden_f(): pass
"""
f_value = rf'''{{# [(}} {2}
def hidden_rf(): pass
'''
g = fr"""{{# [(}} {3}
def hidden_fr(): pass
"""
def after():
    pass
`,
			want: []functionStart{{"before", 1}, {"after", 24}},
		},
		{
			name: "backslash_line_continuation",
			source: `def before():
    pass
def continued \
        (value):
    return value
def after():
    pass
`,
			want: []functionStart{{"before", 1}, {"continued", 3}, {"after", 6}},
		},
		{
			// Reduced from CPython's typing.py (`Callable.__doc__ = \`). The
			// joined line opens the triple-quoted string, so the join has to
			// happen before the string is detected or the docstring body
			// spills into the code stream.
			name: "backslash_continuation_into_triple_quote",
			source: `def before():
    pass
DOC = \
    """Prose with [(# and
def hidden(): pass
"""
def after():
    pass
`,
			want: []functionStart{{"before", 1}, {"after", 7}},
		},
		{
			// Reduced from yt_dlp's jsinterp.py. In a raw f-string the
			// backslash is literal, so `\{{` is an escaped brace and must not
			// leave a replacement field open across the closing quote.
			name: "raw_fstring_escaped_brace",
			source: `NAME = "x"
def before():
    pass
pattern = rf'catch\s*(?P<err>\(\s*{NAME}\s*\))?\{{'
def after():
    pass
`,
			want: []functionStart{{"before", 2}, {"after", 5}},
		},
		{
			name: "docstring_followed_by_def_at_same_indent",
			source: `"""Module docstring with [(#)."""
def outer():
    """Function docstring.
    Still the docstring."""
    def inner():
        pass
    return inner
def after():
    pass
`,
			want: []functionStart{{"outer", 2}, {"inner", 5}, {"after", 8}},
		},
		{
			name: "triple_quotes_in_comments",
			source: `def before():
    pass  # '''
from collections import (  # """
    Counter,  # ''' def hidden(): pass
)
# """ [(
def after():
    pass
`,
			want: []functionStart{{"before", 1}, {"after", 7}},
		},
		{
			// Python permits semicolons between simple statements in a def's
			// inline suite. Two def statements require separate logical lines.
			name: "semicolons_in_inline_def_suite",
			source: `def before(): value = "def hidden(): pass;"; return value;
def after(): result = '[(#)]'; return result
`,
			want: []functionStart{{"before", 1}, {"after", 2}},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.defect != "" {
				t.Skip(tc.defect)
			}
			mod, err := Parse(tc.source, "quote_corpus.py", "quote_corpus")
			if err != nil {
				t.Fatal(err)
			}
			got := make([]functionStart, 0, len(mod.Functions))
			for _, fn := range mod.Functions {
				got = append(got, functionStart{fn.Name, fn.LineStart})
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("function names and start lines = %v, want %v (CPython ast)", got, tc.want)
			}
		})
	}
}
