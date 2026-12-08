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
	once         sync.Once
	cached       Info
	sourceCommit string // Linked by release builders that know the exact Git revision.
)

// Get returns the build record of the running binary. The commit comes from
// release metadata or the version-control stamp Go embeds when available.
func Get() Info {
	once.Do(func() {
		cached = Info{Commit: "unknown", GoVersion: runtime.Version(), Platform: runtime.GOOS + "/" + runtime.GOARCH}
		if bi, ok := debug.ReadBuildInfo(); ok {
			for _, s := range bi.Settings {
				switch s.Key {
				case "vcs.revision":
					cached.Commit = s.Value
				case "vcs.time":
					cached.CommitTime = s.Value
				case "vcs.modified":
					cached.Modified = s.Value == "true"
				}
			}
		}
		if len(sourceCommit) == 40 {
			if _, err := hex.DecodeString(sourceCommit); err == nil {
				cached.Commit = sourceCommit
			}
		}
		cached.BinarySHA256 = executableSHA256()
	})
	return cached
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
