// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package policy

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/myshra777-ai/garuda/internal/analyzer"
	"github.com/myshra777-ai/garuda/internal/store"
	"gopkg.in/yaml.v3"
)

// Engine coordinates policy loading, evaluation, and persistence.
type Engine struct {
	pool      *pgxpool.Pool
	evaluator *Evaluator
}

type registryReader interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

// LoadActivePolicies returns the effective workspace policy set. Stored definitions
// take precedence; changing one requires an explicit save.
func LoadActivePolicies(ctx context.Context, pool *pgxpool.Pool, tenantID, workspaceID uuid.UUID, policyDir string) ([]ParsedPolicy, []string, []string, error) {
	var registry registryReader
	if pool != nil {
		registry = pool
	}
	return loadActivePolicies(ctx, registry, tenantID, workspaceID, policyDir, false, false, false, false)
}

// EvaluationPolicyFingerprint binds the policy definitions and file content used
// by the evaluation. It is independent of optional audit/presentation fields.
func EvaluationPolicyFingerprint(active []ParsedPolicy, retired []string) (string, error) {
	type source struct {
		Definition *Policy
		SourceHash string
	}
	selected := make([]source, 0, len(active))
	for _, entry := range active {
		selected = append(selected, source{entry.Policy, entry.SourceHash})
	}
	encoded, err := json.Marshal(struct {
		Active  []source
		Retired []string
	}{selected, retired})
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sha256.Sum256(encoded)), nil
}

// LoadRequiredPolicies treats a specified filesystem source as mandatory.
func LoadRequiredPolicies(ctx context.Context, pool *pgxpool.Pool, tenantID, workspaceID uuid.UUID, policyDir string) ([]ParsedPolicy, []string, []string, error) {
	var registry registryReader
	if pool != nil {
		registry = pool
	}
	return loadActivePolicies(ctx, registry, tenantID, workspaceID, policyDir, false, false, false, true)
}

func loadActivePolicies(ctx context.Context, registry registryReader, tenantID, workspaceID uuid.UUID, policyDir string, save, reconcile, reactivate, requireSource bool) ([]ParsedPolicy, []string, []string, error) {
	supersededSet := make(map[string]bool)
	registryIDs := make(map[string]struct{})
	now := time.Now().UTC()

	byID := make(map[string]ParsedPolicy)
	if reconcile {
		info, err := os.Stat(policyDir)
		if err != nil || !info.IsDir() {
			return nil, nil, nil, fmt.Errorf("reconcile requires an existing policy directory")
		}
	}
	if policyDir != "" {
		if _, statErr := os.Stat(policyDir); statErr == nil {
			parsed, err := ParseDirectory(policyDir)
			if err != nil {
				return nil, nil, nil, fmt.Errorf("fail-closed policy parse error in %s: %w", policyDir, err)
			}
			for _, pp := range parsed {
				if pp.Policy == nil {
					continue
				}
				pid := strings.ToLower(strings.TrimSpace(pp.Policy.ID))
				if pid == "" {
					continue
				}
				if pp.Policy.ExpiresAt != nil && !now.Before(*pp.Policy.ExpiresAt) {
					supersededSet[pid] = true
					continue
				}
				pp.Policy.ID = pid
				if strings.TrimSpace(pp.Policy.Title) == "" {
					pp.Policy.Title = pid
				}
				pp.fromFile = true
				if _, exists := byID[pid]; exists {
					return nil, nil, nil, fmt.Errorf("duplicate policy ID %s", pid)
				}
				byID[pid] = pp
			}
		} else if requireSource || reconcile || !os.IsNotExist(statErr) {
			return nil, nil, nil, fmt.Errorf("access policy path %s: %w", policyDir, statErr)
		}
	}

	if registry != nil && tenantID != uuid.Nil {
		rows, err := registry.Query(ctx, `
			SELECT id, workspace_local, COALESCE(statement, ''), COALESCE(scope_domain, ''),
			       COALESCE(scope_system, ''), COALESCE(actor, ''), COALESCE(status, 'active'),
			       COALESCE(metadata, '{}'::jsonb), COALESCE(source_path, ''), COALESCE(source_hash, ''),
			       valid_from <= $3 AND (valid_to IS NULL OR valid_to > $3), updated_at
			FROM policies
			WHERE tenant_id = $1 AND (NOT workspace_local OR workspace_id = $2 OR status = 'scope_unresolved')
			ORDER BY workspace_local, created_at, id
		`, tenantID, workspaceID, now)
		if err != nil {
			return nil, nil, nil, fmt.Errorf("query policy registry: %w", err)
		}
		defer rows.Close()
		{
			for rows.Next() {
				var stmt, sDom, sSys, actor, status, srcPath, srcHash string
				var metaBytes []byte
				var rowID uuid.UUID
				var workspaceLocal, currentlyValid bool
				var revision time.Time
				if err := rows.Scan(&rowID, &workspaceLocal, &stmt, &sDom, &sSys, &actor, &status, &metaBytes, &srcPath, &srcHash, &currentlyValid, &revision); err != nil {
					return nil, nil, nil, fmt.Errorf("read policy registry: %w", err)
				}
				if status == "scope_unresolved" {
					return nil, nil, nil, fmt.Errorf("policy %s has unresolved legacy workspace ownership", rowID)
				}
				pid := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(stmt, "POLICY:")))
				if pid == "" {
					return nil, nil, nil, fmt.Errorf("policy %s has an empty registry identifier", rowID)
				}
				if _, found := registryIDs[pid]; found {
					return nil, nil, nil, fmt.Errorf("policy %s has conflicting tenant and workspace identities", pid)
				}
				registryIDs[pid] = struct{}{}
				source := byID[pid]
				switch status {
				case "active", "superseded", "retired", "deprecated", "disabled", "archived", "expired":
				default:
					return nil, nil, nil, fmt.Errorf("unknown policy status %q for %s", status, pid)
				}
				if status != "active" || !currentlyValid {
					if save && reactivate && status == "retired" && currentlyValid && workspaceLocal && source.fromFile {
						source.registryID = rowID
						source.registryHash = srcHash
						byID[pid] = source
						continue
					}
					supersededSet[pid] = true
					delete(byID, pid)
					continue
				}
				if workspaceLocal && reconcile && !source.fromFile {
					supersededSet[pid] = true
					continue
				}
				var meta map[string]any
				if err := json.Unmarshal(metaBytes, &meta); err != nil || meta == nil {
					return nil, nil, nil, fmt.Errorf("invalid metadata for policy %s", pid)
				}
				if !workspaceLocal && source.fromFile {
					return nil, nil, nil, fmt.Errorf("policy %s conflicts with a tenant policy", pid)
				}
				if workspaceLocal {
					if save && source.fromFile {
						source.registryID = rowID
						source.registryHash = srcHash
						byID[pid] = source
						continue
					}
					definition, ok := meta["definition_yaml_v1"].(string)
					restored := new(Policy)
					decoder := yaml.NewDecoder(strings.NewReader(definition))
					decoder.KnownFields(true)
					if !ok || decoder.Decode(restored) != nil || decoder.Decode(new(yaml.Node)) != io.EOF || validate(restored) != nil || restored.ID != pid {
						return nil, nil, nil, fmt.Errorf("policy %s needs a valid persisted definition or an explicit save from its source", pid)
					}
					if restored.ExpiresAt != nil && !now.Before(*restored.ExpiresAt) {
						supersededSet[pid] = true
						delete(byID, pid)
						continue
					}
					delete(supersededSet, pid)
					byID[pid] = ParsedPolicy{Policy: restored, SourcePath: srcPath, SourceHash: srcHash, registryID: rowID, registryHash: srcHash, registryRevision: revision.UTC()}
					continue
				}
				if _, structured := meta["definition_yaml_v1"]; structured {
					return nil, nil, nil, fmt.Errorf("structured policy %s has no workspace ownership", pid)
				}
				if _, structured := meta["then"]; structured && pid != "warn-missing-runtime" {
					return nil, nil, nil, fmt.Errorf("legacy structured policy %s has no workspace ownership", pid)
				}
				if strings.HasPrefix(stmt, "POLICY:") && pid != "warn-missing-runtime" {
					return nil, nil, nil, fmt.Errorf("policy %s has no recognized tenant definition", pid)
				}
				metaTitle, _ := meta["title"].(string)
				metaDesc, _ := meta["description"].(string)
				metaVer, _ := meta["version"].(string)
				if metaVer == "" {
					metaVer = "v1"
				}

				// Reconstruct active DB-only policy (e.g. warn-missing-runtime) so it is NEVER skipped (fixes B-03 & B-10)
				title := strings.TrimSpace(metaTitle)
				if title == "" {
					if pid == "warn-missing-runtime" {
						title = "Exported functions should have runtime evidence"
					} else {
						title = pid
					}
				}
				pol := &Policy{
					ID:          pid,
					Version:     metaVer,
					Title:       title,
					Description: metaDesc,
					Priority:    100,
					Language:    "go",
					Authority:   actor,
					Scope: Scope{
						Domain: sDom,
						System: sSys,
					},
					When: []Predicate{
						{
							Type: "verification_missing",
							Params: map[string]any{
								"kind":     "function",
								"exported": true,
								"limit":    25,
							},
						},
					},
					Then: Outcome{
						Decision: DecisionWarn,
						Reason:   title,
					},
				}
				if srcPath == "" {
					srcPath = "policies/" + pid + ".yaml"
				}
				byID[pid] = ParsedPolicy{
					Policy:           pol,
					SourcePath:       srcPath,
					SourceHash:       srcHash,
					registryID:       rowID,
					registryRevision: revision.UTC(),
				}
			}
			if err := rows.Err(); err != nil {
				return nil, nil, nil, fmt.Errorf("iterate policy registry: %w", err)
			}
		}
	}

	activeList := make([]ParsedPolicy, 0, len(byID))
	activeIDs := make([]string, 0, len(byID))
	for pid, pp := range byID {
		activeIDs = append(activeIDs, pid)
		activeList = append(activeList, pp)
	}
	sort.Strings(activeIDs)
	sort.SliceStable(activeList, func(i, j int) bool {
		if activeList[i].Policy.Priority != activeList[j].Policy.Priority {
			return activeList[i].Policy.Priority > activeList[j].Policy.Priority
		}
		return activeList[i].Policy.ID < activeList[j].Policy.ID
	})

	supersededIDs := make([]string, 0, len(supersededSet))
	for k := range supersededSet {
		supersededIDs = append(supersededIDs, k)
	}
	sort.Strings(supersededIDs)

	return activeList, activeIDs, supersededIDs, nil
}

func NewEngine(pool *pgxpool.Pool) *Engine {
	return &Engine{
		pool:      pool,
		evaluator: NewEvaluator(pool),
	}
}

// RunResult is the aggregate outcome of one policy pass.
type RunResult struct {
	WorkspaceID             uuid.UUID                        `json:"workspace_id"`
	Evaluations             []*Evaluation                    `json:"evaluations"`
	FinalDecision           Decision                         `json:"final_decision"` // highest-severity across all
	BlockedBy               *uuid.UUID                       `json:"blocked_by,omitempty"`
	BlockedByPolicyID       string                           `json:"blocked_by_policy_id,omitempty"`
	BlockedByTitle          string                           `json:"blocked_by_title,omitempty"`
	NetNewViolationsCount   int                              `json:"net_new_violations_count"`
	BaselineViolationsCount int                              `json:"baseline_violations_count"`
	Summary                 string                           `json:"summary"`
	ReconcileCount          int                              `json:"reconcile_count"`
	Preview                 bool                             `json:"preview"`
	BuildContext            *analyzer.BuildContext           `json:"build_context,omitempty"`
	EnvironmentDrift        *analyzer.EnvironmentDriftReport `json:"environment_drift,omitempty"`
}

// RunOptions tunes the behavior of one policy pass.
type RunOptions struct {
	DryRun          bool
	Reconcile       bool
	Reactivate      bool
	DiffScope       *DiffScopeFilter
	RepoDir         string
	BuildTarget     *analyzer.BuildTargetSpec
	BuildContext    *analyzer.BuildContext
	IncludeFixtures bool
	// RecordedBuildContext is the repository-scoped receipt validated by Talon.
	RecordedBuildContext *analyzer.BuildContext
	// VerifyEvidence rechecks the evaluated source before returning or anchoring a verdict.
	VerifyEvidence        func() error
	RequirePolicySource   bool
	VerifyPolicySelection func(string) error
}

// Run loads all active policies from the Single Policy Registry (YAML + DB),
// evaluates every single active policy against the workspace (guaranteeing
// len(Evaluations) == len(activePolicies), fixing B-03), prevents vacuous ALLOW
// when 0 entities match scope (fixing B-04), and anchors non-dry-run evaluations.
func (e *Engine) Run(
	ctx context.Context,
	tenantID, workspaceID uuid.UUID,
	policyDir string,
	subjectKind, subjectID, actor string,
	opts RunOptions,
) (*RunResult, error) {
	dryRun := opts.DryRun

	var tx pgx.Tx
	var registry registryReader
	if e.pool != nil {
		registry = e.pool
	}
	if (opts.Reconcile || opts.Reactivate) && dryRun {
		return nil, fmt.Errorf("reconciliation/reactivation requires an explicit save")
	}
	if !dryRun {
		if e.pool == nil {
			return nil, fmt.Errorf("a database is required to save policies")
		}
		var err error
		tx, err = e.pool.Begin(ctx)
		if err != nil {
			return nil, fmt.Errorf("begin policy registry transaction: %w", err)
		}
		defer tx.Rollback(context.WithoutCancel(ctx))
		var owned uuid.UUID
		err = tx.QueryRow(ctx, `
			SELECT id FROM workspaces WHERE tenant_id = $1 AND id = $2 FOR NO KEY UPDATE
		`, tenantID, workspaceID).Scan(&owned)
		if err != nil {
			return nil, fmt.Errorf("lock policy workspace: %w", err)
		}
		registry = tx
	}
	activePolicies, _, retired, err := loadActivePolicies(ctx, registry, tenantID, workspaceID, policyDir, !dryRun, opts.Reconcile, opts.Reactivate, opts.RequirePolicySource)
	if err != nil {
		return nil, fmt.Errorf("load active policies: %w", err)
	}

	repoDir := opts.RepoDir
	if repoDir == "" && policyDir != "" {
		repoDir = filepath.Dir(policyDir)
	}
	if repoDir == "" {
		repoDir = "."
	}
	wsLabel := subjectID
	if wsLabel == "" {
		wsLabel = "default"
	}

	activeBuildCtx := opts.BuildContext
	if activeBuildCtx == nil {
		activeBuildCtx = analyzer.ResolveBuildContext(repoDir, "", wsLabel, opts.BuildTarget)
	}
	recordedBuildCtx := opts.RecordedBuildContext
	if recordedBuildCtx == nil && registry != nil {
		recordedBuildCtx = store.GetLatestRecordedBuildContextWithQuerier(ctx, registry, tenantID, workspaceID)
	}
	if recordedBuildCtx != nil && recordedBuildCtx.GraphFingerprint != "" {
		activeBuildCtx.GraphFingerprint = recordedBuildCtx.GraphFingerprint
		activeBuildCtx.ReceiptHash = activeBuildCtx.ComputeReceiptHash()
	}
	driftReport := analyzer.DetectEnvironmentDrift(recordedBuildCtx, activeBuildCtx, wsLabel)

	result := &RunResult{
		WorkspaceID:      workspaceID,
		Preview:          dryRun,
		BuildContext:     activeBuildCtx,
		EnvironmentDrift: driftReport,
	}

	sourceStatements := make([]string, 0, len(activePolicies))
	diffScope := opts.DiffScope
	if opts.IncludeFixtures {
		if diffScope == nil {
			diffScope = &DiffScopeFilter{IncludeFixtures: true}
		} else {
			diffScope.IncludeFixtures = true
		}
	}

	eval := e.evaluator
	if tx != nil {
		eval = &Evaluator{pool: e.pool, db: tx}
	}

	var evaluationErr error
	for _, pp := range activePolicies {
		p := pp.Policy
		if pp.fromFile {
			sourceStatements = append(sourceStatements, "POLICY:"+p.ID)
		}

		ev, evalErr := eval.EvaluateWithScope(ctx, p, tenantID, workspaceID, subjectKind, subjectID, actor, diffScope)
		if evalErr != nil {
			slog.Error("policy evaluation failed (fail-closed)",
				"policy_id", p.ID, "workspace_id", workspaceID, "error", evalErr)
			evaluationErr = errors.Join(evaluationErr, fmt.Errorf("fail-closed: policy %s evaluation failed: %w", p.ID, evalErr))
			continue
		}
		ev.PolicyExternalID = p.ID
		ev.PolicyTitle = p.Title
		ev.EvaluatedAt = time.Now().UTC()
		ev.BuildContext = activeBuildCtx
		ev.Evidence.BuildContext = activeBuildCtx

		result.NetNewViolationsCount += ev.NetNewViolationsCount
		result.BaselineViolationsCount += ev.BaselineViolationsCount

		if dryRun {
			if ev.PolicyID == uuid.Nil {
				ev.PolicyID = uuid.NewSHA1(uuid.NameSpaceOID, []byte(p.ID))
			}
			result.Evaluations = append(result.Evaluations, ev)
			if ev.Decision.Severity() > result.FinalDecision.Severity() {
				result.FinalDecision = ev.Decision
			}
			if ev.Decision == DecisionBlock {
				id := ev.PolicyID
				result.BlockedBy = &id
				result.BlockedByPolicyID = p.ID
				result.BlockedByTitle = p.Title
			}
			continue
		}

		ev.PolicyID = pp.registryID
		if pp.fromFile {
			policyUUID, err := upsertPolicy(ctx, tx, tenantID, workspaceID, pp, opts.Reactivate)
			if err != nil {
				return result, fmt.Errorf("fail-closed: failed to persist policy %s: %w", p.ID, err)
			}
			ev.PolicyID = policyUUID
		}

		result.Evaluations = append(result.Evaluations, ev)
		if ev.Decision.Severity() > result.FinalDecision.Severity() {
			result.FinalDecision = ev.Decision
		}
		if ev.Decision == DecisionBlock {
			id := ev.PolicyID
			result.BlockedBy = &id
			result.BlockedByPolicyID = p.ID
			result.BlockedByTitle = p.Title
		}
	}
	if evaluationErr != nil {
		return result, evaluationErr
	}
	if len(result.Evaluations) == 0 {
		result.FinalDecision = DecisionAllow
	}
	if opts.VerifyPolicySelection != nil {
		selected, err := EvaluationPolicyFingerprint(activePolicies, retired)
		if err != nil {
			return result, fmt.Errorf("fingerprint evaluated policy selection: %w", err)
		}
		if err := opts.VerifyPolicySelection(selected); err != nil {
			return result, err
		}
	}

	var selectedWriteStamp string
	var committedReader *pgx.Conn
	if !dryRun {
		var err error
		selectedWriteStamp, err = EvaluationPolicyFingerprint(activePolicies, retired)
		if err != nil {
			return result, fmt.Errorf("fingerprint evaluated policy selection: %w", err)
		}
		// Read committed inputs independently of the transaction's own registry
		// writes. This also avoids competing for a second slot in the pool.
		committedReader, err = pgx.ConnectConfig(ctx, e.pool.Config().ConnConfig)
		if err != nil {
			return result, fmt.Errorf("connect to recheck committed policy evidence: %w", err)
		}
		defer committedReader.Close(context.WithoutCancel(ctx))
	}
	verifyPublication := func() error {
		if opts.VerifyEvidence != nil {
			if err := opts.VerifyEvidence(); err != nil {
				return err
			}
		}
		if committedReader == nil {
			return nil
		}
		active, _, retired, err := loadActivePolicies(ctx, committedReader, tenantID, workspaceID,
			policyDir, true, opts.Reconcile, opts.Reactivate, opts.RequirePolicySource)
		if err != nil {
			return fmt.Errorf("recheck committed policy evidence: %w", err)
		}
		current, err := EvaluationPolicyFingerprint(active, retired)
		if err != nil {
			return fmt.Errorf("fingerprint current policy selection: %w", err)
		}
		if selectedWriteStamp != current {
			return fmt.Errorf("policy selection changed during write-mode evaluation")
		}
		return nil
	}
	if err := verifyPublication(); err != nil {
		return result, err
	}

	if !dryRun {
		if opts.Reconcile {
			retired, err := tx.Exec(ctx, `
				UPDATE policies
				   SET status = 'retired', updated_at = NOW()
				 WHERE tenant_id = $1 AND workspace_id = $2 AND workspace_local
				   AND status = 'active' AND NOT (statement = ANY($3::text[]))
			`, tenantID, workspaceID, sourceStatements)
			if err != nil {
				return result, fmt.Errorf("reconcile workspace policies: %w", err)
			}
			result.ReconcileCount = int(retired.RowsAffected())
		}
		// Policy rows, proof leaves, roots and evaluations publish atomically.
		// Report receipt metadata only after the transaction commits.
		heights := make([]int64, 0, len(result.Evaluations))
		for _, ev := range result.Evaluations {
			height, proof, err := appendEvaluationTx(ctx, tx, ev)
			if err != nil {
				return result, fmt.Errorf("fail-closed: failed to anchor evaluation for policy %s: %w", ev.PolicyExternalID, err)
			}
			staged := *ev
			staged.MerkleBlockHeight = &height
			if err := persistEvaluationTx(ctx, tx, &staged, proof); err != nil {
				return result, fmt.Errorf("fail-closed: failed to persist evaluation for policy %s: %w", ev.PolicyExternalID, err)
			}
			heights = append(heights, height)
		}
		if err := verifyPublication(); err != nil {
			return result, err
		}
		if err := tx.Commit(ctx); err != nil {
			return result, fmt.Errorf("commit policy evaluations and receipts: %w", err)
		}
		for i, ev := range result.Evaluations {
			ev.MerkleBlockHeight = &heights[i]
		}

	}

	result.Summary = fmt.Sprintf(
		"workspace=%s policies=%d evaluations=%d final=%s net_new=%d baseline=%d (%s)",
		workspaceID, len(activePolicies), len(result.Evaluations), result.FinalDecision,
		result.NetNewViolationsCount, result.BaselineViolationsCount,
		activeBuildCtx.SummaryLine(),
	)
	return result, nil
}

func upsertPolicy(ctx context.Context, tx pgx.Tx, tenantID, workspaceID uuid.UUID, pp ParsedPolicy, reactivate bool) (uuid.UUID, error) {
	p := pp.Policy
	definition, err := yaml.Marshal(p)
	if err != nil {
		return uuid.Nil, err
	}
	var id uuid.UUID
	err = tx.QueryRow(ctx, `
		INSERT INTO policies (
			tenant_id, workspace_id, workspace_local, statement, scope_domain, scope_system,
			actor, status, metadata, source_path, source_hash
		) VALUES ($1, $2, TRUE, $3, $4, $5, $6, 'active', $7, $8, $9)
		ON CONFLICT (tenant_id, workspace_id, statement) WHERE workspace_local AND workspace_id IS NOT NULL
		DO UPDATE SET scope_domain = EXCLUDED.scope_domain, scope_system = EXCLUDED.scope_system,
			actor = EXCLUDED.actor, metadata = EXCLUDED.metadata, source_path = EXCLUDED.source_path,
			source_hash = EXCLUDED.source_hash, status = 'active',
			updated_at = CASE WHEN policies.metadata->>'definition_yaml_v1'
			       IS DISTINCT FROM EXCLUDED.metadata->>'definition_yaml_v1'
			       OR policies.status IS DISTINCT FROM 'active'
			       THEN clock_timestamp() ELSE policies.updated_at END
		WHERE (policies.status = 'active' OR ($12 AND policies.status = 'retired'))
		  AND ((policies.id = $10 AND COALESCE(policies.source_hash, '') = $11)
		       OR policies.source_hash = EXCLUDED.source_hash
		       OR $12)
		RETURNING id
	`, tenantID, workspaceID, "POLICY:"+p.ID, p.Scope.Domain, p.Scope.System,
		p.Authority, policyMetadataJSON(p, string(definition)), pp.SourcePath, pp.SourceHash,
		pp.registryID, pp.registryHash, reactivate).Scan(&id)
	return id, err
}

func persistEvaluationTx(ctx context.Context, tx pgx.Tx, ev *Evaluation, proof []byte) error {
	evidenceJSON, err := json.Marshal(ev.Evidence)
	if err != nil {
		return fmt.Errorf("marshal evidence: %w", err)
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO policy_evaluations (
			id, tenant_id, workspace_id, policy_id, policy_version,
			decision, reason, evidence, evaluated_at,
			merkle_block_height, merkle_proof, verification_version,
			subject_kind, subject_id, actor
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,1,$12,$13,$14)
	`,
		ev.ID, ev.TenantID, ev.WorkspaceID, ev.PolicyID, ev.PolicyVersion,
		string(ev.Decision), ev.Reason, evidenceJSON, ev.EvaluatedAt,
		ev.MerkleBlockHeight, proof,
		ev.SubjectKind, ev.SubjectID, ev.Actor,
	)

	if err != nil {
		return fmt.Errorf("insert evaluation: %w", err)
	}
	return nil
}

func policyMetadataJSON(p *Policy, definition string) []byte {
	b, _ := json.Marshal(map[string]any{
		"definition_yaml_v1": definition,
		"external_id":        p.ID,
		"title":              p.Title,
		"description":        p.Description,
		"priority":           p.Priority,
		"language":           p.Language,
		"version":            p.Version,
		"when":               p.When,
		"then":               p.Then,
	})
	return b
}
