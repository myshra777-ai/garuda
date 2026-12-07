// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package api

import "testing"

func TestSharedDir(t *testing.T) {
	cases := []struct{ a, b, want string }{
		{"/home/u/code/app/cmd/main.go", "/home/u/code/app/internal/x.go", "/home/u/code/app"},
		{"/home/u/code/app/internal/a.go", "/home/u/code/app/internal/b.go", "/home/u/code/app/internal"},
		{"/home/u/code/app/main.go", "/home/u/code/app/main.go", "/home/u/code/app"},
		{"/a/x.go", "/b/y.go", ""},
	}
	for _, c := range cases {
		if got := sharedDir(c.a, c.b); got != c.want {
			t.Errorf("sharedDir(%q, %q) = %q, want %q", c.a, c.b, got, c.want)
		}
	}
}
