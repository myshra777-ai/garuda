// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package api

import (
	"os/exec"
	"strings"
	"sync"

	"github.com/myshra777-ai/garuda/internal/talon"
)

// The Talon hub shows a build-matrix verdict: the repository analysed for
// four platform targets. Running that inside the page request re-analysed
// the whole repository four times on every load (3 s on a 1,500-symbol
// repository, 40 s+ under load, gigabytes of memory on large ones), and
// starting it in the background on every first view still queued four full
// analyses per repository on a laptop. The matrix now runs only when someone
// asks for it (the hub's build-matrix check); its result is kept per
// repository commit and shown on later page loads.

var (
	matrixMu    sync.Mutex
	matrixCache = map[string][]talon.MatrixTargetVerdict{}
)

func matrixKey(root string) string { return root + "@" + headCommit(root) }

// cachedMatrixVerification returns the build-matrix verdicts last computed
// for the repository's current commit, if any.
func cachedMatrixVerification(root string) ([]talon.MatrixTargetVerdict, bool) {
	matrixMu.Lock()
	defer matrixMu.Unlock()
	res, ok := matrixCache[matrixKey(root)]
	return res, ok
}

// storeMatrixVerification keeps verdicts computed on request.
func storeMatrixVerification(root string, res []talon.MatrixTargetVerdict) {
	if len(res) == 0 {
		return
	}
	matrixMu.Lock()
	defer matrixMu.Unlock()
	matrixCache[matrixKey(root)] = res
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
