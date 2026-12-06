// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package analyzer

import (
	"go/build"
	"os"
	"os/exec"
	"strings"
)

// A binary built with -trimpath (the release builds are) does not know its
// GOROOT: build.Default.GOROOT is empty, the default importer cannot find
// the standard library, and every file that imports "context" or "net/http"
// loses its type information. On a Go codebase that dropped about 30% of
// the call edges without any error. Ask the installed toolchain instead.
func init() {
	if build.Default.GOROOT != "" {
		return
	}
	if env := strings.TrimSpace(os.Getenv("GOROOT")); env != "" {
		build.Default.GOROOT = env
		return
	}
	if out, err := exec.Command("go", "env", "GOROOT").Output(); err == nil {
		if root := strings.TrimSpace(string(out)); root != "" {
			build.Default.GOROOT = root
		}
	}
}
