// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
	"github.com/myshra777-ai/garuda/internal/store"
)

// workspaceRepoRoot returns a folder on this machine that holds the
// workspace's repository, or "" when none can be found. Hooks, the build
// matrix and diff checks read this folder, so they describe the workspace's
// own code and never the folder the dashboard server happens to run in.
//
// It looks, in order, at:
//   - a file:// repository URL (what `garuda analyze` stores for a folder with no Git remote);
//   - the clone the dashboard makes under ~/.garuda/repos when you index a URL;
//   - the server's own checkout, when its Git remote matches the repository URL.
func workspaceRepoRoot(ctx context.Context, pgStore *store.PostgresStore, workspaceID uuid.UUID) string {
	if pgStore == nil || pgStore.Pool() == nil || workspaceID == uuid.Nil {
		return ""
	}
	rows, err := pgStore.Pool().Query(ctx, `
		SELECT COALESCE(url, '') FROM repositories
		 WHERE workspace_id = $1
		 ORDER BY updated_at DESC NULLS LAST
	`, workspaceID)
	if err != nil {
		return ""
	}
	var urls []string
	for rows.Next() {
		var u string
		if rows.Scan(&u) == nil && strings.TrimSpace(u) != "" {
			urls = append(urls, strings.TrimSpace(u))
		}
	}
	rows.Close()

	home, _ := os.UserHomeDir()
	serverRoot := resolveRepoRoot()
	serverRemote := normalizeRepoURL(gitRemoteURL(serverRoot))

	for _, u := range urls {
		if strings.HasPrefix(u, "file://") {
			if dir := strings.TrimPrefix(u, "file://"); isDir(dir) {
				return dir
			}
			continue
		}
		if filepath.IsAbs(u) && isDir(u) {
			return u
		}
		if home != "" {
			if dir := filepath.Join(home, ".garuda", "repos", repoSlugFromURL(u)); isDir(dir) {
				return dir
			}
		}
		if serverRemote != "" && normalizeRepoURL(u) == serverRemote {
			return serverRoot
		}
	}
	// A repository onboarded from a local path stores its git remote as the
	// URL, not the checkout path. Fall back to where its code was indexed:
	// the directory every indexed absolute file path shares, walked up to the
	// enclosing git root, so services.yaml and CODEOWNERS load for any local
	// checkout, not only the dashboard server's own repository.
	return indexedRepoRoot(ctx, pgStore, workspaceID)
}

// indexedRepoRoot returns the git root that contains every indexed file of
// the workspace, or "" when paths are relative or no such directory exists.
func indexedRepoRoot(ctx context.Context, pgStore *store.PostgresStore, workspaceID uuid.UUID) string {
	var lo, hi string
	if err := pgStore.Pool().QueryRow(ctx, `
		SELECT COALESCE(MIN(file_path), ''), COALESCE(MAX(file_path), '')
		  FROM entities
		 WHERE workspace_id = $1 AND kind != 'external' AND file_path LIKE '/%'
	`, workspaceID).Scan(&lo, &hi); err != nil || lo == "" || hi == "" {
		return ""
	}
	dir := sharedDir(lo, hi)
	for d := dir; d != "" && d != "/" && d != "."; d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, ".git")); err == nil {
			return d
		}
	}
	if isDir(dir) {
		return dir
	}
	return ""
}

// sharedDir is the longest directory both absolute paths start with. The
// lexicographically smallest and largest paths share exactly the directory
// every path between them shares.
func sharedDir(a, b string) string {
	n := 0
	for n < len(a) && n < len(b) && a[n] == b[n] {
		n++
	}
	if n == len(a) && n == len(b) {
		return filepath.Dir(a)
	}
	prefix := a[:n]
	if i := strings.LastIndex(prefix, "/"); i > 0 {
		return prefix[:i]
	}
	return ""
}

// repoSlugFromURL mirrors the folder name HandleDashboardRepoIngest clones into.
func repoSlugFromURL(repoURL string) string {
	cleaned := strings.TrimSuffix(strings.TrimSuffix(repoURL, "/"), ".git")
	parts := strings.Split(cleaned, "/")
	slug := "repo"
	if len(parts) >= 2 {
		slug = parts[len(parts)-2] + "-" + parts[len(parts)-1]
	} else if len(parts) == 1 && parts[0] != "" {
		slug = parts[0]
	}
	slug = strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			return r
		}
		return '-'
	}, slug)
	if slug == "" {
		slug = "ingested-repo"
	}
	return slug
}

// normalizeRepoURL reduces https, ssh and credentialed Git URLs to host/owner/repo.
func normalizeRepoURL(u string) string {
	u = strings.TrimSpace(strings.ToLower(u))
	if u == "" {
		return ""
	}
	u = strings.TrimSuffix(strings.TrimSuffix(u, "/"), ".git")
	for _, p := range []string{"https://", "http://", "ssh://", "git://"} {
		u = strings.TrimPrefix(u, p)
	}
	if at := strings.LastIndex(u, "@"); at >= 0 {
		u = u[at+1:]
	}
	return strings.Replace(u, ":", "/", 1)
}

func gitRemoteURL(dir string) string {
	if dir == "" {
		return ""
	}
	out, err := exec.Command("git", "-C", dir, "config", "--get", "remote.origin.url").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func isDir(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.IsDir()
}
