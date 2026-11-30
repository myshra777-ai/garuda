// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package main

// Path arguments from MCP clients are untrusted: over HTTP (garuda-mcp
// --http) they come from the network. Every tool argument that names a
// file or directory goes through confinePath before it touches the
// filesystem, and a workspace name never becomes a path segment as-is.

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// confinePath resolves p (absolute, or relative to root) and returns it only
// if it lies inside root. Symlinks are resolved for paths that exist, so a
// link inside root cannot point outside it.
func confinePath(root, p string) (string, bool) {
	root = strings.TrimSpace(root)
	p = strings.TrimSpace(p)
	if root == "" || p == "" {
		return "", false
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return "", false
	}
	absRoot = filepath.Clean(absRoot)

	// Reduce p to a path relative to root and require it to be local (no
	// "..", not absolute) before anything touches the filesystem.
	rel := filepath.Clean(p)
	if filepath.IsAbs(rel) {
		r, err := filepath.Rel(absRoot, rel)
		if err != nil {
			return "", false
		}
		rel = r
	}
	if rel == "." {
		rel = ""
	} else if !filepath.IsLocal(rel) || strings.Contains(rel, "..") {
		// IsLocal rejects any ".." element; the Contains check also
		// rejects names that merely contain "..", which keeps the guard
		// in a form static analysers (CodeQL) recognise.
		return "", false
	}
	candidate := filepath.Join(absRoot, rel)

	// A symlink inside root must not lead outside it.
	realRoot := absRoot
	if r, err := filepath.EvalSymlinks(absRoot); err == nil {
		realRoot = r
	}
	// Resolve the nearest part of the path that exists, then append the
	// parts that do not exist yet (they cannot be symlinks). Checking only
	// the target and its parent missed escape/new-dir/file.md, where
	// "escape" links outside the root and "new-dir" is created later.
	existing := candidate
	var missing []string
	for {
		if _, err := os.Lstat(existing); err == nil {
			break
		}
		parent := filepath.Dir(existing)
		if parent == existing {
			return "", false
		}
		missing = append([]string{filepath.Base(existing)}, missing...)
		existing = parent
	}
	realExisting, err := filepath.EvalSymlinks(existing)
	if err != nil {
		return "", false
	}
	resolved := filepath.Join(append([]string{realExisting}, missing...)...)
	if resolved != realRoot && !strings.HasPrefix(resolved, realRoot+string(filepath.Separator)) {
		return "", false
	}
	return resolved, true
}

// confineToAny returns p confined to the first root that contains it.
func confineToAny(roots []string, p string) (string, bool) {
	for _, r := range roots {
		if c, ok := confinePath(r, p); ok {
			return c, true
		}
	}
	return "", false
}

// mcpAllowedRoots are the directories tools may read: the repository Garuda
// runs from, the clones Garuda makes under ~/.garuda/repos, and any listed
// in GARUDA_MCP_ALLOWED_ROOTS (separated by the OS path-list separator).
func mcpAllowedRoots() []string {
	var roots []string
	if r := resolveMCPRepoRoot(); r != "" {
		roots = append(roots, r)
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		roots = append(roots, filepath.Join(home, ".garuda", "repos"))
	}
	for _, r := range filepath.SplitList(os.Getenv("GARUDA_MCP_ALLOWED_ROOTS")) {
		if r = strings.TrimSpace(r); r != "" {
			roots = append(roots, r)
		}
	}
	return roots
}

var safeWorkspaceDirRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,99}$`)

// safeWorkspaceDirName turns a workspace name into one path segment. Names
// with separators, "..", or other characters become a stable hash, so a
// name like "../../home" cannot steer a write or delete outside the
// directory meant for it.
func safeWorkspaceDirName(ws string) string {
	ws = strings.TrimSpace(ws)
	if safeWorkspaceDirRe.MatchString(ws) && !strings.Contains(ws, "..") && filepath.IsLocal(ws) {
		return ws
	}
	sum := sha256.Sum256([]byte(ws))
	return "ws-" + hex.EncodeToString(sum[:8])
}

// isolatedWorkspaceDir is the scratch directory for a workspace with no
// indexed repositories.
func isolatedWorkspaceDir(ws string) string {
	return filepath.Join(os.TempDir(), "garuda-workspaces", safeWorkspaceDirName(ws))
}
