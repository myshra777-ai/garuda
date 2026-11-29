// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package buildinfo

import (
	"strings"
	"testing"
)

func TestGetIdentifiesTheRunningBinary(t *testing.T) {
	i := Get()
	if i.GoVersion == "" || !strings.Contains(i.Platform, "/") {
		t.Fatalf("missing toolchain or platform: %+v", i)
	}
	if len(i.BinarySHA256) != 64 {
		t.Errorf("binary checksum %q is not a SHA-256", i.BinarySHA256)
	}
	if i.Commit == "" {
		t.Error("commit must be a hash or \"unknown\", never empty")
	}
	if !strings.Contains(i.String(), i.GoVersion) {
		t.Errorf("String() = %q", i.String())
	}
}
