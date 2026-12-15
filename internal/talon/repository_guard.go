// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package talon

import (
	"bytes"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"errors"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/myshra777-ai/garuda/internal/analyzer"
	"github.com/myshra777-ai/garuda/internal/diff"
	"github.com/myshra777-ai/garuda/internal/policy"
	"github.com/myshra777-ai/garuda/internal/store"
)

// ResolveCheckout derives the checkout identity from Git and the local filesystem.
func ResolveCheckout(ctx context.Context, dir string) (store.TalonCheckout, error) {
	var checkout store.TalonCheckout
	dir, err := filepath.Abs(dir)
	if err != nil {
		return store.TalonCheckout{}, err
	}
	dir, err = filepath.EvalSymlinks(dir)
	if err != nil {
		return store.TalonCheckout{}, err
	}
	for _, item := range []struct {
		flag  string
		value *string
	}{
		{"--show-toplevel", &checkout.Root},
		{"--absolute-git-dir", &checkout.GitDir},
		{"--git-common-dir", &checkout.CommonDir},
	} {
		b, err := gitOutput(ctx, dir, "rev-parse", "--path-format=absolute", item.flag)
		if err != nil {
			return store.TalonCheckout{}, fmt.Errorf("resolve Git checkout (%s): %w", item.flag, err)
		}
		*item.value, err = filepath.EvalSymlinks(strings.TrimSuffix(string(b), "\n"))
		if err != nil {
			return store.TalonCheckout{}, err
		}
	}
	if checkout.Root != dir {
		return store.TalonCheckout{}, fmt.Errorf("use the Git checkout root for Talon verification")
	}
	h := sha256.New()
	for _, path := range []string{checkout.Root, checkout.GitDir, checkout.CommonDir} {
		identity, err := directoryIdentity(path)
		if err != nil {
			return store.TalonCheckout{}, err
		}
		fmt.Fprintf(h, "%s\x00", identity)
	}
	checkout.DirectoryIdentity = fmt.Sprintf("%x", h.Sum(nil))
	return checkout, nil
}

// gitOutput runs git with a fixed argument vector (no shell). Callers pass only
// literal flags or values guarded by --end-of-options; root must be an absolute
// path so it can never be parsed as a git option.
func gitOutput(ctx context.Context, root string, args ...string) ([]byte, error) {
	if !filepath.IsAbs(root) {
		return nil, fmt.Errorf("git working directory must be absolute: %q", root)
	}
	return exec.CommandContext(ctx, "git", append([]string{"-C", filepath.Clean(root)}, args...)...).Output()
}

// CheckoutSourceDigest binds file content and the index independently of the short
// display hash. It covers Git-visible files and non-test Go inputs from ignored
// directories that the analyzer discovers.
func CheckoutSourceDigest(ctx context.Context, root string) (string, error) {
	index, err := gitOutput(ctx, root, "ls-files", "--stage", "-z")
	if err != nil {
		return "", err
	}
	ordered, err := checkoutPaths(ctx, root)
	if err != nil {
		return "", err
	}

	rootFS, err := os.OpenRoot(root)
	if err != nil {
		return "", err
	}
	defer rootFS.Close()
	h := sha256.New()
	fmt.Fprintf(h, "talon-source-v1\x00%x\x00", sha256.Sum256(index))
	for _, path := range ordered {
		info, err := rootFS.Stat(path)
		if errors.Is(err, fs.ErrNotExist) {
			fmt.Fprintf(h, "%s\x00missing\x00", path)
			continue
		}
		if err != nil {
			return "", err
		}
		if !info.Mode().IsRegular() {
			return "", fmt.Errorf("cannot bind non-regular analyzer input %q", path)
		}
		f, err := rootFS.Open(path)
		if err != nil {
			return "", err
		}
		sum := sha256.New()
		_, readErr := io.Copy(sum, f)
		closeErr := f.Close()
		if err := errors.Join(readErr, closeErr); err != nil {
			return "", err
		}
		fmt.Fprintf(h, "%s\x00%x\x00", path, sum.Sum(nil))
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

func checkoutPaths(ctx context.Context, root string) ([]string, error) {
	files, err := gitOutput(ctx, root, "ls-files", "--cached", "--others", "--exclude-standard", "-z")
	if err != nil {
		return nil, err
	}
	paths := make(map[string]bool)
	for _, name := range bytes.Split(files, []byte{0}) {
		if len(name) != 0 && string(name) != ".garuda/LAST_DECISION.env" {
			paths[string(name)] = true
		}
	}
	if !hasGoWorkspaceMarker(root) {
		// No Go workspace: Git's tracked and untracked, non-ignored files are
		// every analyzer input, so they alone bind the digest.
		return sortedPaths(paths), nil
	}
	ws, err := analyzer.DiscoverWorkspace(root)
	if err != nil {
		return nil, err
	}
	for _, pkgRoot := range ws.PackageRoots {
		rel, err := filepath.Rel(root, pkgRoot)
		if err != nil || !filepath.IsLocal(rel) {
			return nil, fmt.Errorf("Go package is outside the enrolled checkout")
		}
		entries, err := os.ReadDir(pkgRoot)
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".go") {
				paths[filepath.ToSlash(filepath.Join(rel, entry.Name()))] = true
			}
		}
	}
	for _, module := range ws.Modules {
		rel, err := filepath.Rel(root, module.RootPath)
		if err != nil || !filepath.IsLocal(rel) {
			return nil, fmt.Errorf("Go module is outside the enrolled checkout")
		}
		for _, name := range []string{"go.mod", "go.sum"} {
			paths[filepath.ToSlash(filepath.Join(rel, name))] = true
		}
	}
	paths["go.work"], paths["go.work.sum"] = true, true
	return sortedPaths(paths), nil
}

// hasGoWorkspaceMarker reports whether root holds a go.mod or go.work. With
// one, Go workspace discovery must succeed or the digest fails closed.
func hasGoWorkspaceMarker(root string) bool {
	for _, name := range []string{"go.mod", "go.work"} {
		if _, err := os.Lstat(filepath.Join(root, name)); err == nil {
			return true
		}
	}
	return false
}

func sortedPaths(paths map[string]bool) []string {
	ordered := make([]string, 0, len(paths))
	for path := range paths {
		ordered = append(ordered, path)
	}
	sort.Strings(ordered)
	return ordered
}

// compareGitContent hashes raw files rather than depending on the Git stat cache,
// which can hide a changed file marked assume-unchanged or skip-worktree.
func compareGitContent(ctx context.Context, root string, staged bool) error {
	args := []string{"ls-tree", "-r", "-z", "HEAD"}
	objectField := 2
	view := "HEAD"
	if staged {
		args = []string{"ls-files", "--stage", "-z"}
		objectField = 1
		view = "index"
	}
	entries, err := gitOutput(ctx, root, args...)
	if err != nil {
		return err
	}
	objects := make(map[string]string)
	for _, entry := range bytes.Split(entries, []byte{0}) {
		header, path, ok := strings.Cut(string(entry), "\t")
		if len(entry) == 0 {
			continue
		}
		fields := strings.Fields(header)
		if !ok || len(fields) != 3 || staged && fields[2] != "0" {
			return fmt.Errorf("cannot verify unresolved Git %s entries", view)
		}
		objects[path] = fields[objectField]
	}
	algorithm, err := gitOutput(ctx, root, "rev-parse", "--show-object-format")
	if err != nil {
		return err
	}
	var newHash func() hash.Hash
	switch strings.TrimSpace(string(algorithm)) {
	case "sha1":
		newHash = sha1.New // Git's object encoding, not the evidence digest.
	case "sha256":
		newHash = sha256.New
	default:
		return fmt.Errorf("unsupported Git object format")
	}
	paths, err := checkoutPaths(ctx, root)
	if err != nil {
		return err
	}
	for path := range objects {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	rootFS, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer rootFS.Close()
	previous := ""
	for _, path := range paths {
		if path == previous {
			continue
		}
		previous = path
		_, source := analyzedLanguages[strings.ToLower(filepath.Ext(path))]
		config := diff.HasConfigOrDependencyDeltas([]diff.FileDelta{{FilePath: path}})
		if !source && !config {
			continue
		}
		info, err := rootFS.Lstat(path)
		if errors.Is(err, fs.ErrNotExist) && objects[path] == "" {
			continue
		}
		if err != nil || !info.Mode().IsRegular() || objects[path] == "" {
			return fmt.Errorf("working-tree input %q differs from the Git %s", path, view)
		}
		f, err := rootFS.Open(path)
		if err != nil {
			return err
		}
		h := newHash()
		io.WriteString(h, "blob "+strconv.FormatInt(info.Size(), 10)+"\x00")
		_, readErr := io.Copy(h, f)
		closeErr := f.Close()
		if err := errors.Join(readErr, closeErr); err != nil {
			return err
		}
		if fmt.Sprintf("%x", h.Sum(nil)) != objects[path] {
			return fmt.Errorf("working-tree input %q differs from the Git %s", path, view)
		}
	}
	return nil
}

// CanRefreshTalonGraph authorizes auto-indexing only for a checkout already enrolled
// in the requested workspace. RunGuard independently validates the new publication.
func CanRefreshTalonGraph(ctx context.Context, st *store.PostgresStore, tenantID, workspaceID uuid.UUID, root string) (bool, error) {
	published, err := st.ReadTalonGraph(ctx, tenantID, workspaceID)
	if err != nil {
		return false, err
	}
	checkout, err := ResolveCheckout(ctx, root)
	return err == nil && published.Checkout == checkout && published.RepositoryID != uuid.Nil, nil
}

func verifyCandidateMode(ctx context.Context, root string, opts GuardOptions, head string) error {
	if opts.Staged {
		return compareGitContent(ctx, root, true)
	}
	if strings.Contains(opts.DiffRev, "..") && len(opts.ExplicitFiles) == 0 {
		_, right, _ := strings.Cut(opts.DiffRev, "..")
		right = strings.TrimPrefix(right, ".")
		if right == "" {
			right = "HEAD"
		}
		b, err := gitOutput(ctx, root, "rev-parse", "--verify", "--end-of-options", right+"^{commit}")
		if err != nil || strings.TrimSpace(string(b)) != head {
			return fmt.Errorf("requested revision range does not end at the indexed HEAD")
		}
		return compareGitContent(ctx, root, false)
	}
	return nil
}

func validateGraphApplicability(ctx context.Context, st *store.PostgresStore, tenantID, workspaceID uuid.UUID, opts GuardOptions, checkout store.TalonCheckout, current *analyzer.BuildContext, p store.TalonGraphPublication) (string, error) {
	if p.RepositoryID == uuid.Nil || p.Checkout.Root == "" {
		return "", fmt.Errorf("no enrolled single-repository graph in this tenant and workspace")
	}
	if checkout != p.Checkout {
		return "", fmt.Errorf("checkout does not own the workspace's indexed repository")
	}
	recorded := p.BuildContext
	if recorded == nil || current.CommitSHA == "uncommitted" || p.SourceDigest == "" {
		return "", fmt.Errorf("no complete repository-scoped graph publication for this checkout")
	}
	if current.CommitSHA != recorded.CommitSHA ||
		current.Language != recorded.Language || current.TargetPlatform != recorded.TargetPlatform ||
		current.CGOEnabled != recorded.CGOEnabled || current.CompilerVersion != recorded.CompilerVersion ||
		strings.Join(current.BuildTags, ",") != strings.Join(recorded.BuildTags, ",") ||
		current.ConfigManifestHash != recorded.ConfigManifestHash {
		return "", fmt.Errorf("indexed revision or build context differs from the evaluated checkout")
	}
	if err := verifyCandidateMode(ctx, checkout.Root, opts, current.CommitSHA); err != nil {
		return "", err
	}
	digest, err := CheckoutSourceDigest(ctx, checkout.Root)
	if err != nil {
		return "", fmt.Errorf("read checkout source identity: %w", err)
	}
	if digest != p.SourceDigest {
		return "", fmt.Errorf("graph publication is stale for this source or Git index")
	}
	owned, err := st.TalonGraphOwned(ctx, tenantID, workspaceID, p.RepositoryID, p.RevisionID)
	if err != nil {
		return "", fmt.Errorf("verify graph row ownership: %w", err)
	}
	if !owned {
		return "", fmt.Errorf("workspace graph rows do not belong to the validated repository publication")
	}
	return digest, nil
}

func rejectGraphEvidence(tenantID, workspaceID uuid.UUID, opts GuardOptions, detail error, drift *analyzer.EnvironmentDriftReport) *GuardVerdict {
	reason := "Repository evidence unavailable: " + detail.Error()
	outcome := string(policy.DecisionBlock)
	verdict := &GuardVerdict{
		TenantID: tenantID.String(), WorkspaceID: workspaceID.String(), Workspace: opts.WorkspaceName,
		Outcome: outcome, PolicyOutcome: string(policy.DecisionInconclusive),
		TouchedFiles: []string{}, TouchedSymbols: []string{}, TouchedPackages: []string{}, SideEffects: []string{},
		Violations: []string{reason}, EnvironmentDrift: drift,
		SelfRepairInstructions: []string{"Verify the enrolled checkout and workspace, then re-index that checkout with the requested build target."},
		EvidenceCoverage:       &EvidenceCoverage{Verdict: CoverageInconclusive, Gaps: []string{reason}},
		CoverageGate: &CoverageGate{Mode: CoverageGateMode(opts.CoverageGate), PolicyOutcome: string(policy.DecisionInconclusive),
			EffectiveOutcome: outcome, Raised: true, Reason: reason},
	}
	verdict.SelfRepairPrompt = BuildSelfRepairPrompt(verdict)
	return verdict
}
