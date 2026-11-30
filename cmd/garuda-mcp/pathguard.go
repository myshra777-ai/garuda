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
	if real, err := filepath.EvalSymlinks(absRoot); err == nil {
		absRoot = real
	}
	candidate := p
	if !filepath.IsAbs(candidate) {
		candidate = filepath.Join(absRoot, candidate)
	}
	candidate = filepath.Clean(candidate)
	if real, err := filepath.EvalSymlinks(candidate); err == nil {
		candidate = real
	} else if realDir, err := filepath.EvalSymlinks(filepath.Dir(candidate)); err == nil {
		// Not created yet (an output file): check its directory instead.
		candidate = filepath.Join(realDir, filepath.Base(candidate))
	}
	if candidate != absRoot && !strings.HasPrefix(candidate, absRoot+string(filepath.Separator)) {
		return "", false
	}
	return candidate, true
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
	if safeWorkspaceDirRe.MatchString(ws) && !strings.Contains(ws, "..") {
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
