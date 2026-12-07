// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package knowledge

import (
	"regexp"
	"testing"
)

func TestCommonDirPrefix(t *testing.T) {
	cases := []struct{ a, b, want string }{
		{"/home/u/code/polar/clients/a.ts", "/home/u/code/polar/server/x.py", "/home/u/code/polar"},
		{"/home/u/code/polar/server/a.py", "/home/u/code/polar/server/b.py", "/home/u/code/polar/server"},
		{"/a/x.go", "/a/x.go", "/a"},
		{"", "/a/b", ""},
		{"/a/b.go", "/c/d.go", ""},
	}
	for _, c := range cases {
		if got := commonDirPrefix(c.a, c.b); got != c.want {
			t.Errorf("commonDirPrefix(%q, %q) = %q, want %q", c.a, c.b, got, c.want)
		}
	}
}

// A rule in server/AGENTS.md must apply to server/ wherever the repository
// is checked out, not only under a folder named repos/.
func TestScopePatternAnchorsAtCheckoutRoot(t *testing.T) {
	re := regexp.MustCompile(scopePattern("/home/u/code/polar", "server"))
	for path, want := range map[string]bool{
		"/home/u/code/polar/server/polar/kit/math.py": true,
		"/home/u/code/polar/clients/server/x.ts":      false,
		"/home/u/code/polar/serverless/x.py":          false,
		"server/polar/kit/math.py":                    true,
		"/bench/repos/polar/server/polar/x.py":        true,
	} {
		if got := re.MatchString(path); got != want {
			t.Errorf("scope server, path %q: got %v, want %v", path, got, want)
		}
	}
	// Every indexed file inside server/: the root is .../polar/server.
	re = regexp.MustCompile(scopePattern("/home/u/code/polar/server", "server/polar"))
	if !re.MatchString("/home/u/code/polar/server/polar/kit/math.py") {
		t.Errorf("root inside the scope: file under the scope did not match")
	}
	if re.MatchString("/home/u/code/polar/server/tests/x.py") {
		t.Errorf("root inside the scope: file outside server/polar matched")
	}
}
