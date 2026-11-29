// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/myshra777-ai/garuda/internal/talon"
)

// The Talon hub shows a build-matrix verdict (the repository analysed for
// four platform targets). Running that analysis inside the page request
// re-analysed the whole repository four times on every load: 3 s for a
// 1,500-symbol repository, more than 40 s while another repository was
// being indexed, and gigabytes of memory on large ones. The matrix is now
// computed once per repository commit, in the background, one repository
// at a time; the page shows it once it is ready.

type matrixEntry struct {
	done    bool
	results []talon.MatrixTargetVerdict
}

var (
	matrixMu    sync.Mutex
	matrixCache = map[string]*matrixEntry{}
	matrixSlot  = make(chan struct{}, 1)
)

// cachedMatrixVerification returns the build-matrix verdicts for the
// repository at root if they have been computed for its current commit, and
// otherwise starts computing them and returns ready=false.
func cachedMatrixVerification(root, workspaceName string) (results []talon.MatrixTargetVerdict, ready bool) {
	key := root + "@" + headCommit(root)
	matrixMu.Lock()
	entry, ok := matrixCache[key]
	if !ok {
		entry = &matrixEntry{}
		matrixCache[key] = entry
	}
	done := entry.done
	results = entry.results
	matrixMu.Unlock()
	if done {
		return results, true
	}
	if !ok {
		go func() {
			matrixSlot <- struct{}{}
			defer func() { <-matrixSlot }()
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
			defer cancel()
			res, _ := talon.RunMatrixVerification(ctx, root, workspaceName, nil)
			matrixMu.Lock()
			entry.results = res
			entry.done = true
			matrixMu.Unlock()
		}()
	}
	return nil, false
}

// headCommit returns the repository's HEAD commit, or "" when it cannot be
// read (the cache then keys on the folder alone).
func headCommit(root string) string {
	out, err := exec.Command("git", "-C", root, "rev-parse", "HEAD").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
