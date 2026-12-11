// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package buildinfo

import (
	"runtime/debug"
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

const validSHA = "0123456789abcdef0123456789abcdef01234567"

func bi(settings ...debug.BuildSetting) *debug.BuildInfo {
	return &debug.BuildInfo{Settings: settings}
}

func set(k, v string) debug.BuildSetting { return debug.BuildSetting{Key: k, Value: v} }

// TestComputeNeverReportsAnUnverifiedBuildAsClean is the regression this fix exists
// for: ldflags-injected provenance (used when Go's automatic VCS stamping is
// unavailable, e.g. building from a linked git worktree) must never cause a build
// whose actual dirty-state was never confirmed to be reported as Modified=false.
func TestComputeNeverReportsAnUnverifiedBuildAsClean(t *testing.T) {
	cases := []struct {
		name             string
		injectedModified string
		wantModified     bool
	}{
		{"unset", "", true},
		{"garbage value", "maybe", true},
		{"explicit true", "true", true},
		{"explicit false — the only way to report clean", "false", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			info := compute(nil, validSHA, "", c.injectedModified)
			if info.Modified != c.wantModified {
				t.Errorf("injectedModified=%q: got Modified=%v, want %v", c.injectedModified, info.Modified, c.wantModified)
			}
			if info.Commit != validSHA {
				t.Errorf("expected injected commit to be used when no automatic stamp exists, got %q", info.Commit)
			}
		})
	}
}

// TestComputeDefaultsToDirtyWithNoSignalAtAll covers a plain `go build` with no
// automatic VCS stamping and no injected ldflags at all — e.g. exactly what building
// from a git worktree produces today without the Makefile's -ldflags. Must still
// never claim clean.
func TestComputeDefaultsToDirtyWithNoSignalAtAll(t *testing.T) {
	info := compute(nil, "", "", "")
	if info.Commit != "unknown" {
		t.Errorf("expected unknown commit with no signal at all, got %q", info.Commit)
	}
	if !info.Modified {
		t.Error("a build with no VCS signal at all must be reported as Modified=true, not falsely clean")
	}
}

// TestComputePrefersAutomaticStampingOverInjectedValues: when Go's own VCS stamping
// succeeded (e.g. building from the main checkout, not a worktree), the injected
// ldflags values must never override a value the toolchain already trusts.
func TestComputePrefersAutomaticStampingOverInjectedValues(t *testing.T) {
	autoRevision := "deadbeefdeadbeefdeadbeefdeadbeefdeadbeef"
	info := compute(
		bi(set("vcs.revision", autoRevision), set("vcs.modified", "false"), set("vcs.time", "2026-01-01T00:00:00Z")),
		validSHA, "2020-01-01T00:00:00Z", "true", // injected values disagree with automatic ones
	)
	if info.Commit != autoRevision {
		t.Errorf("expected automatic vcs.revision to win, got %q", info.Commit)
	}
	if info.Modified {
		t.Error("expected automatic vcs.modified=false to win over an injected \"true\"")
	}
	if info.CommitTime != "2026-01-01T00:00:00Z" {
		t.Errorf("expected automatic vcs.time to win, got %q", info.CommitTime)
	}
}

// TestComputeIgnoresMalformedInjectedCommit: a commit that isn't exactly 40 hex
// characters must be ignored outright, not partially trusted.
func TestComputeIgnoresMalformedInjectedCommit(t *testing.T) {
	for _, bad := range []string{"too-short", "not-hex-" + validSHA[:32], "", validSHA + "x"} {
		info := compute(nil, bad, "", "false")
		if info.Commit != "unknown" {
			t.Errorf("injectedCommit=%q: expected malformed commit to be ignored, got %q", bad, info.Commit)
		}
		if !info.Modified {
			t.Errorf("injectedCommit=%q: malformed commit must not let a clean claim through either", bad)
		}
	}
}
