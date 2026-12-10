// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package talon

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/gob"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/myshra777-ai/garuda/internal/analyzer"
	"github.com/myshra777-ai/garuda/internal/diff"
	"github.com/myshra777-ai/garuda/internal/store"
	"github.com/myshra777-ai/garuda/internal/version"
)

type talonDiskCache struct {
	mu      sync.RWMutex
	mem     map[string][]byte
	baseDir string
}

var defaultTalonCache = &talonDiskCache{
	mem: make(map[string][]byte),
}

func (c *talonDiskCache) cacheDir() string {
	if c.baseDir != "" {
		return c.baseDir
	}
	return analyzer.DefaultDiskCacheDir("talon_v1")
}

func (c *talonDiskCache) getBytes(key string) ([]byte, bool) {
	if analyzer.CacheDisabled() {
		return nil, false
	}
	c.mu.RLock()
	if b, ok := c.mem[key]; ok {
		c.mu.RUnlock()
		return b, true
	}
	c.mu.RUnlock()

	dir := c.cacheDir()
	if dir == "" {
		return nil, false
	}
	raw, err := os.ReadFile(filepath.Join(dir, key+".gob"))
	if err != nil {
		return nil, false
	}
	return raw, true
}

func (c *talonDiskCache) removeKey(key string) {
	c.mu.Lock()
	delete(c.mem, key)
	c.mu.Unlock()
	if dir := c.cacheDir(); dir != "" {
		_ = os.Remove(filepath.Join(dir, key+".gob"))
	}
}

func (c *talonDiskCache) putBytes(key string, raw []byte) {
	if analyzer.CacheDisabled() || len(raw) == 0 {
		return
	}
	c.mu.Lock()
	c.mem[key] = raw
	c.mu.Unlock()

	dir := c.cacheDir()
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return
	}
	tmp, err := os.CreateTemp(dir, key+".*.tmp")
	if err != nil {
		return
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return
	}
	_ = tmp.Close()
	_ = os.Rename(tmpPath, filepath.Join(dir, key+".gob"))
}

func ClearTalonCache() {
	defaultTalonCache.mu.Lock()
	defaultTalonCache.mem = make(map[string][]byte)
	defaultTalonCache.mu.Unlock()
}

// LoadCachedBytes retrieves a namespaced raw byte entry from persistent/memory Talon cache.
func LoadCachedBytes(namespace, key string) ([]byte, bool) {
	if namespace == "" || key == "" {
		return nil, false
	}
	return defaultTalonCache.getBytes(namespace + "_" + key)
}

// StoreCachedBytes persists a namespaced raw byte entry into persistent/memory Talon cache.
func StoreCachedBytes(namespace, key string, raw []byte) {
	if namespace == "" || key == "" {
		return
	}
	defaultTalonCache.putBytes(namespace+"_"+key, raw)
}

// RemoveCachedKey removes a corrupted or invalidated cache entry.
func RemoveCachedKey(namespace, key string) {
	if namespace == "" || key == "" {
		return
	}
	defaultTalonCache.removeKey(namespace + "_" + key)
}

// ComputeCheckCacheKey returns a security-scoped, freshness-verified cache key for
// read-only `garuda check --save=false` governance decisions.
func ComputeCheckCacheKey(
	ctx context.Context,
	pool *pgxpool.Pool,
	tenantID, workspaceID uuid.UUID,
	absRepo, policyDir, extraScope string,
	opts GuardOptions,
	mode string,
	deltas []diff.FileDelta,
	targetSpec *analyzer.BuildTargetSpec,
) string {
	bctx := analyzer.ResolveBuildContext(absRepo, "go", opts.WorkspaceName, targetSpec)
	if rec := store.GetLatestRecordedBuildContext(ctx, pool, tenantID, workspaceID); rec != nil && rec.GraphFingerprint != "" {
		bctx.GraphFingerprint = rec.GraphFingerprint
	}
	base := computeGuardCacheKey(ctx, pool, tenantID, workspaceID, absRepo, policyDir, opts, mode, deltas, bctx)
	return sha256Hex(base + "|check_extra=" + extraScope)
}

type workspaceGovernanceStamps struct {
	GraphStamp    string
	ContractStamp string
}

func computeWorkspaceGovernanceStamps(
	ctx context.Context,
	pool *pgxpool.Pool,
	tenantID, workspaceID uuid.UUID,
	policyDir string,
) workspaceGovernanceStamps {
	policyHash := hashPolicyDir(policyDir)
	if pool == nil || workspaceID == uuid.Nil {
		gh := sha256Hex("no-db")
		ch := sha256Hex("no-db|" + policyHash)
		return workspaceGovernanceStamps{GraphStamp: gh, ContractStamp: ch}
	}

	var (
		entCount, claimCount, docCount, polCount int64
		entMax, docMax, polMax                   string
	)
	_ = pool.QueryRow(ctx, `
		SELECT
			COALESCE((SELECT COUNT(*) FROM entities WHERE workspace_id = $1 AND kind <> 'external'), 0)::bigint,
			COALESCE((SELECT MAX(updated_at)::text FROM entities WHERE workspace_id = $1), ''),
			COALESCE((SELECT COUNT(*) FROM claims WHERE workspace_id = $1), 0)::bigint,
			COALESCE((SELECT COUNT(*) FROM document_claims WHERE workspace_id = $1), 0)::bigint,
			COALESCE((SELECT MAX(updated_at)::text FROM document_claims WHERE workspace_id = $1), ''),
			COALESCE((SELECT COUNT(*) FROM policies WHERE tenant_id = $2 AND (NOT workspace_local OR workspace_id = $1 OR status = 'scope_unresolved')), 0)::bigint,
			COALESCE((SELECT MAX(updated_at)::text FROM policies WHERE tenant_id = $2 AND (NOT workspace_local OR workspace_id = $1 OR status = 'scope_unresolved')), '')
	`, workspaceID, tenantID).Scan(&entCount, &entMax, &claimCount, &docCount, &docMax, &polCount, &polMax)

	recFP := ""
	if rec := store.GetLatestRecordedBuildContext(ctx, pool, tenantID, workspaceID); rec != nil {
		recFP = rec.GraphFingerprint
	}

	graphPayload := fmt.Sprintf("ver=%s|%s|ws=%s|fp=%s|e=%d:%s|c=%d",
		version.Version, runtime.Version(), workspaceID.String(), recFP, entCount, entMax, claimCount)
	contractPayload := fmt.Sprintf("%s|t=%s|d=%d:%s|p=%d:%s|dir=%s:%s",
		graphPayload, tenantID.String(), docCount, docMax, polCount, polMax, policyDir, policyHash)

	return workspaceGovernanceStamps{
		GraphStamp:    sha256Hex(graphPayload),
		ContractStamp: sha256Hex(contractPayload),
	}
}

func hashPolicyDir(policyDir string) string {
	if policyDir == "" {
		return "empty"
	}
	entries, err := os.ReadDir(policyDir)
	if err != nil {
		return "missing"
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() {
			ext := filepath.Ext(e.Name())
			if ext == ".yaml" || ext == ".yml" {
				names = append(names, e.Name())
			}
		}
	}
	sort.Strings(names)
	h := sha256.New()
	for _, name := range names {
		p := filepath.Join(policyDir, name)
		data, rErr := os.ReadFile(p)
		if rErr != nil {
			continue
		}
		_, _ = fmt.Fprintf(h, "%s:%d:", name, len(data))
		_, _ = h.Write(data)
		_, _ = h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func loadCachedContract(key string) (*WorkspaceContract, bool) {
	raw, ok := defaultTalonCache.getBytes("contract_" + key)
	if !ok {
		return nil, false
	}
	var c WorkspaceContract
	if err := gob.NewDecoder(bytes.NewReader(raw)).Decode(&c); err != nil {
		defaultTalonCache.removeKey("contract_" + key)
		return nil, false
	}
	c.CompiledAt = time.Now().UTC().Format(time.RFC3339)
	return &c, true
}

func storeCachedContract(key string, c *WorkspaceContract) {
	if c == nil || analyzer.CacheDisabled() {
		return
	}
	var buf bytes.Buffer
	if err := gob.NewEncoder(&buf).Encode(c); err != nil {
		return
	}
	defaultTalonCache.putBytes("contract_"+key, buf.Bytes())
}

func computeGuardCacheKey(
	ctx context.Context,
	pool *pgxpool.Pool,
	tenantID, workspaceID uuid.UUID,
	absRepo, policyDir string,
	opts GuardOptions,
	mode string,
	deltas []diff.FileDelta,
	activeBuildCtx *analyzer.BuildContext,
) string {
	resolvedPolicyDir := resolveTalonPolicyDir(policyDir)
	stamps := computeWorkspaceGovernanceStamps(ctx, pool, tenantID, workspaceID, resolvedPolicyDir)

	headSHA := ""
	if out, err := exec.Command("git", "-C", absRepo, "rev-parse", "HEAD").Output(); err == nil {
		headSHA = string(bytes.TrimSpace(out))
	}

	h := sha256.New()
	_, _ = fmt.Fprintf(h, "guard_v1|%s|%s|t=%s|ws=%s|repo=%s|pdir=%s|head=%s|mode=%s|staged=%t|diff=%s|netnew=%t|hook=%t|gate=%s|cstamp=%s",
		version.Version, runtime.Version(),
		tenantID.String(), workspaceID.String(),
		filepath.Clean(absRepo), resolvedPolicyDir,
		headSHA, mode, opts.Staged, opts.DiffRev, opts.NetNewOnly, opts.HookMode,
		string(CoverageGateMode(opts.CoverageGate)),
		stamps.ContractStamp,
	)
	if activeBuildCtx != nil {
		_, _ = fmt.Fprintf(h, "|bctx=%s|fp=%s", activeBuildCtx.SummaryLine(), activeBuildCtx.GraphFingerprint)
	}
	exp := append([]string(nil), opts.ExplicitFiles...)
	sort.Strings(exp)
	for _, ef := range exp {
		_, _ = fmt.Fprintf(h, "|ef=%s", ef)
	}
	sortedDeltas := append([]diff.FileDelta(nil), deltas...)
	sort.Slice(sortedDeltas, func(i, j int) bool {
		return sortedDeltas[i].FilePath < sortedDeltas[j].FilePath
	})
	for _, d := range sortedDeltas {
		_, _ = fmt.Fprintf(h, "|d=%s:%s:%s", d.Status, d.OldFilePath, d.FilePath)
		for _, hk := range d.Hunks {
			_, _ = fmt.Fprintf(h, ":%d-%d", hk.Start, hk.End)
		}
		if d.FilePath != "" && d.Status != "D" {
			full := filepath.Join(absRepo, filepath.FromSlash(d.FilePath))
			if data, err := os.ReadFile(full); err == nil {
				fh := sha256.Sum256(data)
				_, _ = fmt.Fprintf(h, ":%x", fh)
			} else {
				_, _ = fmt.Fprintf(h, ":missing")
			}
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

func loadCachedGuardVerdict(key string) (*GuardVerdict, bool) {
	if key == "" || analyzer.CacheDisabled() {
		return nil, false
	}
	raw, ok := defaultTalonCache.getBytes("guard_" + key)
	if !ok {
		return nil, false
	}
	var v GuardVerdict
	if err := gob.NewDecoder(bytes.NewReader(raw)).Decode(&v); err != nil {
		defaultTalonCache.removeKey("guard_" + key)
		return nil, false
	}
	return &v, true
}

func storeCachedGuardVerdict(key string, v *GuardVerdict) {
	if key == "" || v == nil || analyzer.CacheDisabled() {
		return
	}
	var buf bytes.Buffer
	if err := gob.NewEncoder(&buf).Encode(v); err != nil {
		return
	}
	defaultTalonCache.putBytes("guard_"+key, buf.Bytes())
}

// BuildImpactIndexCached loads the workspace ImpactIndex from persistent disk/memory
// cache keyed by the current workspace graph stamp, falling back to PostgreSQL on miss.
func BuildImpactIndexCached(
	ctx context.Context,
	st *store.PostgresStore,
	tenantID, workspaceID uuid.UUID,
) (*store.ImpactIndex, error) {
	if st == nil || st.Pool() == nil {
		return nil, fmt.Errorf("missing workspace database")
	}
	if analyzer.CacheDisabled() {
		return st.BuildImpactIndex(ctx, workspaceID)
	}
	stamps := computeWorkspaceGovernanceStamps(ctx, st.Pool(), tenantID, workspaceID, "")
	if raw, ok := defaultTalonCache.getBytes("impact_" + stamps.GraphStamp); ok {
		var snap store.ImpactIndexSnapshot
		if err := gob.NewDecoder(bytes.NewReader(raw)).Decode(&snap); err == nil {
			return store.NewImpactIndexFromSnapshot(snap), nil
		}
		defaultTalonCache.removeKey("impact_" + stamps.GraphStamp)
	}
	idx, err := st.BuildImpactIndex(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := gob.NewEncoder(&buf).Encode(idx.Snapshot()); err == nil {
		defaultTalonCache.putBytes("impact_"+stamps.GraphStamp, buf.Bytes())
	}
	return idx, nil
}
