// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package analyzer

import (
	"go/types"
	"strings"
	"testing"
)

// panickingImporter mimics go/internal/gcimporter decoding export data from a
// newer Go toolchain: it panics instead of returning an error.
type panickingImporter struct{}

func (panickingImporter) Import(path string) (*types.Package, error) {
	panic("cannot decode \"" + path + "\", export data version 5 is greater than maximum supported version 2")
}

// A repository built by a newer Go toolchain used to crash `garuda analyze`
// (cloudflared, go 1.27.4, with a Garuda built by go 1.26). The stdlib import
// must now fail closed as an unresolved import with an actionable message.
func TestImportFromStdlibFallbackPanicBecomesError(t *testing.T) {
	imp := &MultiModuleImporter{
		fallback:   panickingImporter{},
		packages:   map[string]*types.Package{},
		failed:     map[string]error{},
		inProgress: map[string]bool{},
		unresolved: map[string]string{},
	}
	pkg, err := imp.ImportFrom("context", "", 0)
	if pkg != nil || err == nil {
		t.Fatalf("expected an error and no package, got pkg=%v err=%v", pkg, err)
	}
	for _, want := range []string{"context", "export data version 5", "Garuda was built with"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %q", err, want)
		}
	}
	if _, ok := imp.unresolved["context"]; !ok {
		t.Error("the failed stdlib import must be recorded as unresolved")
	}
	if _, err2 := imp.ImportFrom("context", "", 0); err2 == nil {
		t.Error("a failed import must stay failed on the second lookup")
	}
}
