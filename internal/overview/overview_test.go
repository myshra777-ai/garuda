// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package overview

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildOverviewAndMeetingMode(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "internal/pay"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "internal/pay/charge.go"), []byte("package pay\nfunc Charge() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "CLAUDE.md"), []byte("# Rules\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	rep, err := Build(dir)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if rep.TotalCodeFiles != 1 || rep.Languages["go"] != 1 {
		t.Fatalf("unexpected counts: %+v", rep)
	}
	if len(rep.GoverningDocs) != 1 || rep.GoverningDocs[0] != "CLAUDE.md" {
		t.Fatalf("unexpected governing docs: %v", rep.GoverningDocs)
	}
	md := FormatMarkdown(rep, true)
	if !strings.Contains(md, "Executive Architecture Brief") || !strings.Contains(md, "internal/pay") {
		t.Fatalf("unexpected meeting markdown:\n%s", md)
	}
}
