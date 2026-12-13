// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package talon

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/gob"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/myshra777-ai/garuda/internal/analyzer"
	"github.com/myshra777-ai/garuda/internal/diff"
	"github.com/myshra777-ai/garuda/internal/policy"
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
	if base == "" {
		return ""
	}
	return sha256Hex(base + "|check_extra=" + extraScope)
}

type workspaceGovernanceStamps struct {
	GraphStamp    string
	ContractStamp string
	PolicyStamp   string
}

func computeGraphStamp(ctx context.Context, pool *pgxpool.Pool, tenantID, workspaceID uuid.UUID) (string, error) {
	if pool == nil || tenantID == uuid.Nil || workspaceID == uuid.Nil {
		return "", fmt.Errorf("missing graph scope for cache identity")
	}
	var stamp string
	// Hash the ordered contents and row versions. A committed update can
	// keep the same count and timestamps, including on graph publication rows.
	err := pool.QueryRow(ctx, `
		SELECT encode(sha256(convert_to(jsonb_build_array(
			to_jsonb(w), w.xmin::text,
			(SELECT jsonb_agg(jsonb_build_array(to_jsonb(r),r.xmin::text) ORDER BY r.id)
			   FROM repositories r WHERE r.tenant_id=$1 AND r.workspace_id=$2),
			(SELECT jsonb_agg(jsonb_build_array(to_jsonb(e),e.xmin::text) ORDER BY e.id)
			   FROM entities e WHERE e.tenant_id=$1 AND e.workspace_id=$2),
			(SELECT jsonb_agg(jsonb_build_array(to_jsonb(c),c.xmin::text) ORDER BY c.id)
			   FROM claims c WHERE c.tenant_id=$1 AND c.workspace_id=$2)
		)::text,'UTF8')),'hex')
		FROM workspaces w WHERE w.tenant_id=$1 AND w.id=$2
	`, tenantID, workspaceID).Scan(&stamp)
	if err != nil {
		return "", fmt.Errorf("fingerprint graph: %w", err)
	}
	return sha256Hex("graph-v2|" + tenantID.String() + "|" + workspaceID.String() + "|" + stamp), nil
}

func computeWorkspaceGovernanceStamps(
	ctx context.Context, pool *pgxpool.Pool, tenantID, workspaceID uuid.UUID, policyDir string,
) (workspaceGovernanceStamps, error) {
	graph, evidence, err := computeWorkspaceEvidenceStamp(ctx, pool, tenantID, workspaceID, false)
	if err != nil {
		return workspaceGovernanceStamps{}, err
	}
	// Use the policy registry's own loader, ordering, transitive file
	// discovery and validity window. In particular, root-only hashing
	// cannot account for nested policy files.
	active, _, retired, err := policy.LoadRequiredPolicies(ctx, pool, tenantID, workspaceID, policyDir)
	if err != nil {
		return workspaceGovernanceStamps{}, fmt.Errorf("fingerprint effective policies: %w", err)
	}
	policies, err := policy.EvaluationPolicyFingerprint(active, retired)
	if err != nil {
		return workspaceGovernanceStamps{}, fmt.Errorf("fingerprint effective policies: %w", err)
	}
	return workspaceGovernanceStamps{
		GraphStamp: graph, PolicyStamp: policies, ContractStamp: sha256Hex("contract-v2|" + graph + "|" + evidence + "|" + policyDir + "|" + policies),
	}, nil
}

// Write-mode ADR evaluation updates its own status columns. Keep those output
// fields out of the write witness while retaining normative inputs and scope.
func computeWorkspaceEvidenceStamp(
	ctx context.Context, pool *pgxpool.Pool, tenantID, workspaceID uuid.UUID, ignoreOwnADRResults bool,
) (string, string, error) {
	graph, err := computeGraphStamp(ctx, pool, tenantID, workspaceID)
	if err != nil {
		return "", "", err
	}
	var evidence string
	err = pool.QueryRow(ctx, `
		SELECT encode(sha256(convert_to(jsonb_build_array(
			(SELECT jsonb_agg(jsonb_build_array(CASE WHEN $3 THEN to_jsonb(d) - ARRAY[
				'status', 'contradiction_reason', 'matched_entity_id', 'updated_at', 'verification_graph_revision'
			  ] ELSE to_jsonb(d) END, CASE WHEN $3 THEN '' ELSE d.xmin::text END) ORDER BY d.id)
			   FROM document_claims d WHERE d.tenant_id=$1 AND d.workspace_id=$2),
			(SELECT jsonb_agg(jsonb_build_array(to_jsonb(v),v.xmin::text) ORDER BY v.id)
			   FROM claim_verifications v WHERE v.tenant_id=$1 AND v.workspace_id=$2),
			(SELECT jsonb_agg(jsonb_build_array(to_jsonb(g),g.xmin::text) ORDER BY g.id)
			   FROM governance_document_versions g WHERE g.tenant_id=$1 AND g.workspace_id=$2 AND g.superseded_at IS NULL),
			(SELECT jsonb_agg(jsonb_build_array(to_jsonb(p),p.xmin::text) ORDER BY p.repository_id)
			   FROM talon_graph_publications p WHERE p.tenant_id=$1 AND p.workspace_id=$2)
		)::text,'UTF8')),'hex')
	`, tenantID, workspaceID, ignoreOwnADRResults).Scan(&evidence)
	if err != nil {
		return "", "", fmt.Errorf("fingerprint governance evidence: %w", err)
	}
	return graph, evidence, nil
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
	resolvedPolicyDir := policyDir
	stamps, err := computeWorkspaceGovernanceStamps(ctx, pool, tenantID, workspaceID, resolvedPolicyDir)
	if err != nil {
		return ""
	}
	return guardCacheKey(stamps, tenantID, workspaceID, absRepo, resolvedPolicyDir, opts, mode, deltas, activeBuildCtx)
}

func guardCacheKey(stamps workspaceGovernanceStamps, tenantID, workspaceID uuid.UUID,
	absRepo, resolvedPolicyDir string, opts GuardOptions, mode string, deltas []diff.FileDelta,
	activeBuildCtx *analyzer.BuildContext,
) string {
	headSHA := ""
	if activeBuildCtx != nil {
		headSHA = activeBuildCtx.CommitSHA
	}

	h := sha256.New()
	_, _ = fmt.Fprintf(h, "guard_v3|%s|%s|t=%s|ws=%s|repo=%s|pdir=%s|head=%s|mode=%s|staged=%t|diff=%s|netnew=%t|hook=%t|gate=%s|cstamp=%s",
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
				return ""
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
	if err := json.Unmarshal(raw, &v); err != nil {
		defaultTalonCache.removeKey("guard_" + key)
		return nil, false
	}
	return &v, true
}

func storeCachedGuardVerdict(key string, v *GuardVerdict) {
	if key == "" || v == nil || analyzer.CacheDisabled() {
		return
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return
	}
	defaultTalonCache.putBytes("guard_"+key, raw)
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
	stamp, stampErr := computeGraphStamp(ctx, st.Pool(), tenantID, workspaceID)
	if stampErr != nil {
		return st.BuildImpactIndex(ctx, workspaceID)
	}
	if raw, ok := defaultTalonCache.getBytes("impact_" + stamp); ok {
		var snap store.ImpactIndexSnapshot
		if err := gob.NewDecoder(bytes.NewReader(raw)).Decode(&snap); err == nil && snap.WorkspaceID == workspaceID {
			return store.NewImpactIndexFromSnapshot(snap), nil
		}
		defaultTalonCache.removeKey("impact_" + stamp)
	}
	idx, err := st.BuildImpactIndex(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if after, err := computeGraphStamp(ctx, st.Pool(), tenantID, workspaceID); err == nil && after == stamp {
		if err := gob.NewEncoder(&buf).Encode(idx.Snapshot()); err == nil {
			defaultTalonCache.putBytes("impact_"+stamp, buf.Bytes())
		}
	}
	return idx, nil
}
