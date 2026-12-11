// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

// Package buildinfo reports exactly which build of Garuda produced a result:
// the source commit, whether the working tree had uncommitted changes, the
// Go version and a SHA-256 of the running binary. A version label alone does
// not identify an analyzer that changes between tags, so audit results carry
// this record and anyone can rebuild the same engine.
package buildinfo

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"runtime"
	"runtime/debug"
	"sync"
)

// Info identifies one Garuda build.
type Info struct {
	Commit       string `json:"commit"`                  // 40-character source commit, or "unknown"
	CommitTime   string `json:"commit_time,omitempty"`   // RFC 3339
	Modified     bool   `json:"modified"`                // built from a tree with uncommitted changes
	GoVersion    string `json:"go_version"`              // toolchain that built the binary
	Platform     string `json:"platform"`                // GOOS/GOARCH
	BinarySHA256 string `json:"binary_sha256,omitempty"` // checksum of the running executable
}

var (
	once   sync.Once
	cached Info

	// Linked by release builders that know the exact Git revision, for builds where
	// the Go toolchain's own automatic VCS stamping is unavailable — e.g. building from
	// a linked git worktree, which Go does not stamp at all (confirmed 2026-12-11; see
	// docs/benchmarks/V2_VALIDATION_LEDGER.md). Ignored whenever automatic stamping did
	// find a revision; this only fills a gap, never overrides a value Go itself trusts.
	sourceCommit string

	// RFC 3339 commit time, linked alongside sourceCommit. Only used when automatic
	// stamping didn't supply one.
	sourceCommitTime string

	// "true" or "false", linked alongside sourceCommit. Any other value — including
	// unset — is treated as an unverified dirty-state and reported as Modified=true.
	// This must never silently report a build as clean when its actual working-tree
	// state was never actually checked at build time.
	sourceModified string
)

// Get returns the build record of the running binary. The commit comes from
// release metadata or the version-control stamp Go embeds when available.
func Get() Info {
	once.Do(func() {
		bi, _ := debug.ReadBuildInfo()
		cached = compute(bi, sourceCommit, sourceCommitTime, sourceModified)
		cached.BinarySHA256 = executableSHA256()
	})
	return cached
}

// compute is Get's pure core, factored out so the dirty-state defaulting below is
// exercised directly by tests rather than only through whatever VCS stamping happens
// to be available in the test binary itself.
func compute(bi *debug.BuildInfo, injectedCommit, injectedCommitTime, injectedModified string) Info {
	info := Info{Commit: "unknown", GoVersion: runtime.Version(), Platform: runtime.GOOS + "/" + runtime.GOARCH, Modified: true}
	haveAutoCommit, haveAutoModified := false, false
	if bi != nil {
		for _, s := range bi.Settings {
			switch s.Key {
			case "vcs.revision":
				info.Commit = s.Value
				haveAutoCommit = true
			case "vcs.time":
				info.CommitTime = s.Value
			case "vcs.modified":
				info.Modified = s.Value == "true"
				haveAutoModified = true
			}
		}
	}
	if !haveAutoCommit && len(injectedCommit) == 40 {
		if _, err := hex.DecodeString(injectedCommit); err == nil {
			info.Commit = injectedCommit
			if info.CommitTime == "" {
				info.CommitTime = injectedCommitTime
			}
			if !haveAutoModified {
				switch injectedModified {
				case "true":
					info.Modified = true
				case "false":
					info.Modified = false
				default:
					info.Modified = true // unknown dirty-state: never claim clean
				}
			}
		}
	}
	return info
}

// String is a one-line form for logs and the --version flag.
func (i Info) String() string {
	commit := i.Commit
	if i.Modified {
		commit += " (modified)"
	}
	s := "commit " + commit + " · " + i.GoVersion + " · " + i.Platform
	if i.BinarySHA256 != "" {
		s += " · sha256 " + i.BinarySHA256
	}
	return s
}

func executableSHA256() string {
	path, err := os.Executable()
	if err != nil {
		return ""
	}
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
}
