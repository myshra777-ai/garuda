// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/myshra777-ai/garuda/internal/analyzer"
	"github.com/myshra777-ai/garuda/internal/briefing"
	"github.com/myshra777-ai/garuda/internal/diff"
	"github.com/myshra777-ai/garuda/internal/impact"
	"github.com/myshra777-ai/garuda/internal/knowledge"
	"github.com/myshra777-ai/garuda/internal/policy"
	"github.com/myshra777-ai/garuda/internal/store"
	"github.com/myshra777-ai/garuda/internal/talon"
	"github.com/spf13/cobra"
)

var (
	checkSymbolFlag        string
	checkPoliciesDirFlag   string
	checkWorkspaceFlag     string
	checkSaveFlag          bool
	checkFailOnBlockFlag   bool
	checkFailOnReviewFlag  bool
	checkCoverageGateFlag  string
	checkJSONFlag          bool
	checkDiffFlag          string
	checkStagedFlag        bool
	checkFilesFlag         string
	checkNetNewOnlyFlag    bool
	checkAutoIndexFlag     bool
	checkTagsFlag          string
	checkPlatformFlag      string
	checkCGOFlag           bool
	checkCommitFlag        string
	checkMatrixFlag        bool
	checkWorktreeDirtyFlag bool
	checkDirtyTreeHashFlag string
	checkServicesFlag      string
	checkPRBriefFlag       string
)

// ChangeControlDecision represents the unified governance decision across
// software state, blast radius, runtime/intent evidence, build-context receipt,
// and policy evaluation.
type ChangeControlDecision struct {
	Workspace         string           `json:"workspace"`
	TargetSymbol      string           `json:"target_symbol"`
	DiffMode          string           `json:"diff_mode,omitempty"`
	TouchedFiles      []string         `json:"touched_files,omitempty"`
	TouchedSymbols    []string         `json:"touched_symbols,omitempty"`
	TouchedPackages   []string         `json:"touched_packages,omitempty"`
	AffectedEntities  int              `json:"affected_entities"`
	BySeverity        map[string]int   `json:"by_severity"`
	EvidenceState     map[string]int64 `json:"evidence_state"`
	ADRContradictions int              `json:"adr_contradictions"`
	// ProtectedPathViolations are changed files the repository's own rules
	// say no change may touch (diff, staged or --files mode only).
	ProtectedPathViolations []knowledge.PathViolation `json:"protected_path_violations,omitempty"`
	PoliciesEvaluated       int                       `json:"policies_evaluated"`
	NetNewViolations        int                       `json:"net_new_violations"`
	BaselineViolations      int                       `json:"baseline_violations"`
	Violations              []string                  `json:"violations,omitempty"`
	// BaselineRuleViolations are written rules already broken before this
	// change (diff mode). They are reported but do not block it.
	BaselineRuleViolations []string                         `json:"baseline_rule_violations,omitempty"`
	SelfRepairInstructions []string                         `json:"self_repair_instructions,omitempty"`
	BlockedBy              *string                          `json:"blocked_by,omitempty"`
	BlockedByPolicy        string                           `json:"blocked_by_policy,omitempty"`
	GovernanceOutcome      string                           `json:"governance_outcome"`
	MerkleBlockHeight      *int64                           `json:"merkle_block_height,omitempty"`
	BuildContext           *analyzer.BuildContext           `json:"build_context,omitempty"`
	EnvironmentDrift       *analyzer.EnvironmentDriftReport `json:"environment_drift,omitempty"`
	MatrixResults          []talon.MatrixTargetVerdict      `json:"matrix_results,omitempty"`
	ReproduceCommand       string                           `json:"reproduce_command,omitempty"`
	// EvidenceCoverage is set in diff mode (--staged, --diff, --files). It says
	// how much of the change was analyzed, so an ALLOW on a partly analyzed
	// change is not read as "safe".
	EvidenceCoverage *talon.EvidenceCoverage `json:"evidence_coverage,omitempty"`
	// PolicyOutcome is the decision from policies alone; GovernanceOutcome
	// is the effective decision after the coverage gate.
	PolicyOutcome string              `json:"policy_outcome,omitempty"`
	CoverageGate  *talon.CoverageGate `json:"coverage_gate,omitempty"`
	// ImpactedEntities lists what the change can affect, most severe first,
	// with repository-relative file paths (capped; see the truncated flag).
	ImpactedEntities          []impact.ImpactedSummary    `json:"impacted_entities,omitempty"`
	ImpactedEntitiesTruncated bool                        `json:"impacted_entities_truncated,omitempty"`
	ImpactedServices          []impact.ServiceImpact      `json:"impacted_services,omitempty"`
	ReachedEntrypoints        []impact.ImpactedEntrypoint `json:"reached_entrypoints,omitempty"`
	ImpactedOwners            []string                    `json:"impacted_owners,omitempty"`
	DurationMs                int64                       `json:"duration_ms"`
	EvidenceFailures          []string                    `json:"evidence_failures,omitempty"`
}

var checkCmd = &cobra.Command{
	Use:   "check [dir]",
	Short: "Turn a proposed software change or git diff into an evidence-backed, build-reproducible governance decision",
	Long: `Connects all five Garuda planes in a single change-control decision with deterministic BuildContext provenance:
  01 ANALYZE    — Resolve software state, build constraints (GOOS/GOARCH/CGO/BuildTags), git-diff touched symbols, and blast radius
  02 CORRELATE  — Link ADR intent (document_claims), static claims, and runtime evidence
  03 POLICY     — Evaluate declarative and transitive policies (with net-new vs baseline filtering)
  04 GOVERN     — Determine final outcome (ALLOW, WARN, REVIEW, or BLOCK) + CI-vs-Editor environment drift + self-repair plan
  05 VERIFY     — Anchor the decision + BuildContext receipt into the RFC 6962 SHA-256 Merkle ledger`,
	Args: cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		start := time.Now()
		dir := "."
		if len(args) > 0 {
			dir = args[0]
		}
		absDir, err := filepath.Abs(dir)
		if err != nil {
			return err
		}

		// Handle --target when passed as os/arch (e.g. --target linux/amd64) vs symbol name
		platformStr := checkPlatformFlag
		symbolStr := checkSymbolFlag
		if platformStr == "" && strings.Contains(symbolStr, "/") &&
			(strings.HasPrefix(symbolStr, "linux/") || strings.HasPrefix(symbolStr, "darwin/") || strings.HasPrefix(symbolStr, "windows/")) {
			platformStr = symbolStr
			symbolStr = ""
		}

		cgoChanged := cmd.Flags().Changed("cgo") || os.Getenv("CGO_ENABLED") != ""
		cgoVal := checkCGOFlag
		if !cmd.Flags().Changed("cgo") && os.Getenv("CGO_ENABLED") != "" {
			cgoVal = os.Getenv("CGO_ENABLED") == "1" || strings.EqualFold(os.Getenv("CGO_ENABLED"), "true")
		}
		targetSpec := buildTargetFromFlags(platformStr, checkTagsFlag, cgoChanged, cgoVal)

		ctx := context.Background()
		dbURL := getDBURL()
		if err := store.Migrate(dbURL, "migrations"); err != nil {
			fmt.Fprintf(os.Stderr, "warning: database migration failed: %v\n", err)
		}
		st, err := store.NewPostgresStore(dbURL)
		if err != nil {
			return fmt.Errorf("connect store: %w", err)
		}
		defer st.Close()

		tenantEnvSet := strings.TrimSpace(os.Getenv("GARUDA_TENANT_ID")) != ""
		tenantID := getTenantID()
		wsName := checkWorkspaceFlag
		if wsName == "" {
			wsName = os.Getenv("GARUDA_WORKSPACE")
		}
		tenantID = store.ResolveTenantForWorkspace(ctx, st.Pool(), tenantID, tenantEnvSet, wsName)
		wsID, resolvedWsName, err := store.EnsureWorkspaceID(ctx, st.Pool(), tenantID, wsName)
		if err != nil {
			return fmt.Errorf("resolve workspace %q: %w", wsName, err)
		}
		wsName = resolvedWsName

		headSHA, expectedCommit, wtDirty, candidateMismatch := inspectGitCandidateState(absDir, checkDiffFlag)
		revSynced := workspaceCommitMatchesCandidate(ctx, st.Pool(), wsID, expectedCommit)

		// Verify indexed graph matches the active candidate revision & working-tree state
		// (GAR58-SEAM-002: covers cold runner, committed changes, uncommitted changes,
		// new/deleted/renamed files, and branch switches without stale fallback).
		var entCount int
		_ = st.Pool().QueryRow(ctx, `SELECT COUNT(*)::int FROM entities WHERE workspace_id = $1 AND kind != 'external'`, wsID).Scan(&entCount)

		// Optional git-diff / staged / explicit files targeting
		isDiffMode := checkStagedFlag || checkDiffFlag != "" || checkFilesFlag != ""
		var explicitFiles []string
		if checkFilesFlag != "" {
			for _, f := range strings.Split(checkFilesFlag, ",") {
				if trimmed := strings.TrimSpace(f); trimmed != "" {
					explicitFiles = append(explicitFiles, trimmed)
				}
			}
		}

		var diffRes *diff.TargetResolution
		var covIn *talon.CoverageInputs
		var mode string
		var deltas []diff.FileDelta
		var dErr error
		if isDiffMode {
			mode, deltas, dErr = diff.CollectGitDeltas(absDir, checkStagedFlag, checkDiffFlag, explicitFiles)
			covIn = &talon.CoverageInputs{DiffError: dErr}
			for _, d := range deltas {
				covIn.ChangedFiles = append(covIn.ChangedFiles, d.FilePath)
			}
		}

		srcDeltas := dErr == nil && diff.HasSourceFileDeltas(deltas)
		staleDirty := dErr == nil && !wtDirty && graphHoldsUncommittedState(ctx, st.Pool(), wsID)
		needsSync := entCount == 0 || !revSynced || wtDirty || (isDiffMode && srcDeltas) || staleDirty

		if checkAutoIndexFlag && needsSync && candidateMismatch == nil {
			runAnalyzeForCheck(absDir, wsName, platformStr, checkTagsFlag, cgoChanged, cgoVal, checkJSONFlag)
			revSynced = workspaceCommitMatchesCandidate(ctx, st.Pool(), wsID, expectedCommit)
		}

		if candidateMismatch != nil {
			if covIn == nil {
				covIn = &talon.CoverageInputs{}
			}
			covIn.DiffError = candidateMismatch
		} else if !checkAutoIndexFlag && !revSynced && expectedCommit != "" {
			if covIn == nil {
				covIn = &talon.CoverageInputs{}
			}
			covIn.DiffError = fmt.Errorf("stale graph: workspace %q is not indexed at candidate revision %s (re-run with --auto-index or `garuda analyze --save`)", wsName, expectedCommit)
		}

		if isDiffMode && dErr == nil {
			var rErr error
			diffRes, rErr = diff.ResolveTouchedEntities(ctx, st.Pool(), wsID, absDir, mode, checkDiffFlag, deltas)
			if rErr != nil {
				dErr = rErr
				diffRes = nil
				if covIn == nil {
					covIn = &talon.CoverageInputs{}
				}
				covIn.DiffError = rErr
			}
		}
		_ = headSHA

		policyDir := talon.SelectPolicySource(absDir, checkPoliciesDirFlag)
		var (
			decision     ChangeControlDecision
			sevMap       = map[string]int{"CRITICAL": 0, "HIGH": 0, "MEDIUM": 0, "LOW": 0}
			evState      = map[string]int64{"SUPPORTED": 0, "UNVERIFIED": 0, "CONTRADICTED": 0}
			checkWitness string
			checkKey     string
			checkCached  bool
		)
		computeCheckKey := func() string {
			return talon.ComputeCheckCacheKey(
				ctx, st.Pool(), tenantID, wsID, absDir, policyDir,
				fmt.Sprintf("sym=%s|svc=%s|diff=%t", symbolStr, checkServicesFlag, isDiffMode),
				talon.GuardOptions{
					RepoDir:       absDir,
					WorkspaceName: wsName,
					PolicyDir:     policyDir,
					Staged:        checkStagedFlag,
					DiffRev:       checkDiffFlag,
					ExplicitFiles: explicitFiles,
					NetNewOnly:    checkNetNewOnlyFlag,
					CoverageGate:  checkCoverageGateFlag,
				},
				mode, deltas, targetSpec,
			)
		}
		documentErr := talon.VerifyDocumentEvidence(ctx, st, tenantID, wsID, absDir)
		if documentErr == nil && !checkSaveFlag && candidateMismatch == nil && revSynced && dErr == nil {
			checkWitness = computeCheckKey()
		}
		if !checkSaveFlag && !checkMatrixFlag &&
			checkCommitFlag == "" && checkDirtyTreeHashFlag == "" && !checkWorktreeDirtyFlag &&
			checkSARIFFlag == "" && checkPRBriefFlag == "" && checkPRCommentFlag == "" &&
			checkNotifySlackFlag == "" && checkNotifyTeamsFlag == "" &&
			checkWitness != "" && !analyzer.CacheDisabled() {
			checkKey = checkWitness
			if raw, ok := talon.LoadCachedBytes("check", checkKey); ok {
				if jsonErr := json.Unmarshal(raw, &decision); jsonErr == nil &&
					len(decision.EvidenceFailures) == 0 && checkKey == computeCheckKey() &&
					talon.VerifyDocumentEvidence(ctx, st, tenantID, wsID, absDir) == nil {
					decision.DurationMs = time.Since(start).Milliseconds()
					if decision.BySeverity != nil {
						sevMap = decision.BySeverity
					}
					if decision.EvidenceState != nil {
						evState = decision.EvidenceState
					}
					checkCached = true
				} else {
					talon.RemoveCachedKey("check", checkKey)
				}
			}
		}

		if !checkCached {
			var evidenceFailures []string
			recordFailure := func(stage string, err error) {
				if err != nil {
					evidenceFailures = append(evidenceFailures, stage+": "+err.Error())
				}
			}
			recordFailure("verify architectural documents", documentErr)
			// 1. Blast Radius for target symbol(s) or union of diff-touched symbols
			affectedCount := 0
			targetDisplay := symbolStr
			if targetDisplay == "" {
				if diffRes != nil && len(diffRes.TouchedEntities) > 0 {
					names := make([]string, 0, min(4, len(diffRes.TouchedEntities)))
					for i, te := range diffRes.TouchedEntities {
						if i >= 4 {
							break
						}
						names = append(names, te.Name)
					}
					targetDisplay = fmt.Sprintf("diff:%s (%d symbols: %s)", diffRes.Mode, len(diffRes.TouchedEntities), strings.Join(names, ", "))
				} else {
					targetDisplay = filepath.Base(absDir)
				}
			}

			var blastResults []*impact.BlastRadiusResult
			idx, idxErr := talon.BuildImpactIndexCached(ctx, st, tenantID, wsID)
			if isDiffMode || symbolStr != "" {
				recordFailure("read impact graph", idxErr)
			}
			if idxErr == nil && diffRes != nil && len(diffRes.TouchedEntities) > 0 {
				seenAffected := make(map[string]impact.SeverityLevel)
				for _, te := range diffRes.TouchedEntities {
					br := impact.ComputeBlastRadius(idx, te.ID.String(), impact.BlastRadiusConfig{
						MaxDepth:        5,
						MinConfidence:   0.50,
						IncludeInferred: true,
					})
					blastResults = append(blastResults, br)
					for sev, list := range br.BySeverity {
						for _, item := range list {
							if prev, exists := seenAffected[item.EntityID]; !exists || sevRank(sev) > sevRank(prev) {
								seenAffected[item.EntityID] = sev
							}
						}
					}
				}
				affectedCount = len(seenAffected)
				for _, sev := range seenAffected {
					sevMap[string(sev)]++
				}
			} else if idxErr == nil && symbolStr != "" {
				var entityIDStr string
				symbolErr := st.Pool().QueryRow(ctx, `
				SELECT id::text FROM entities
				WHERE workspace_id = $1 AND name = $2 AND kind != 'external'
				ORDER BY is_exported DESC LIMIT 1
			`, wsID, symbolStr).Scan(&entityIDStr)
				if errors.Is(symbolErr, pgx.ErrNoRows) {
					symbolErr = fmt.Errorf("no indexed evidence for symbol %q", symbolStr)
				}
				recordFailure("resolve check target", symbolErr)

				if entityIDStr != "" {
					br := impact.ComputeBlastRadius(idx, entityIDStr, impact.BlastRadiusConfig{
						MaxDepth:        5,
						MinConfidence:   0.50,
						IncludeInferred: true,
					})
					blastResults = append(blastResults, br)
					affectedCount = br.TotalAffected
					sevMap["CRITICAL"] = len(br.BySeverity[impact.SeverityCritical])
					sevMap["HIGH"] = len(br.BySeverity[impact.SeverityHigh])
					sevMap["MEDIUM"] = len(br.BySeverity[impact.SeverityMedium])
					sevMap["LOW"] = len(br.BySeverity[impact.SeverityLow])
				}
			} else if !isDiffMode {
				// Whole-workspace check: report the workspace size. In diff mode a
				// change that touches no indexed symbols affects nothing we can see,
				// so the count stays 0 and evidence_coverage explains why.
				_ = st.Pool().QueryRow(ctx, `
				SELECT COUNT(*) FROM entities WHERE workspace_id = $1 AND kind != 'external'
			`, wsID).Scan(&affectedCount)
			}

			// 2. Correlate 3-State Evidence (SUPPORTED / UNVERIFIED / CONTRADICTED) + ADR claims
			rows, err := st.Pool().Query(ctx, `
			SELECT status, COUNT(*)
			FROM claim_verifications
			WHERE workspace_id = $1
			GROUP BY status
		`, wsID)
			recordFailure("read runtime evidence", err)
			if err == nil {
				for rows.Next() {
					var stName string
					var cnt int64
					if err := rows.Scan(&stName, &cnt); err != nil {
						recordFailure("decode runtime evidence", err)
						break
					}
					evState[stName] = cnt
				}
				rows.Close()
				recordFailure("iterate runtime evidence", rows.Err())
			}

			// Verify ADR document_claims against current AST
			adrContradictions := 0
			adrBaseline := 0
			netNewClaims := map[uuid.UUID]bool{}
			var baselineADRMessages []string
			var adrViolations []string
			checkADRs := func() {
				ke := knowledge.NewEvaluator(st.Pool())
				query := st.Pool().Query
				if !checkSaveFlag {
					tx, err := st.Pool().Begin(ctx)
					if err != nil {
						recordFailure("begin ADR preview", err)
						return
					}
					defer tx.Rollback(context.WithoutCancel(ctx))
					query = tx.Query
					ke = knowledge.NewTransactionalEvaluator(tx)
				}
				if isDiffMode && diffRes != nil {
					// A rule already broken on the base commit is baseline: only a
					// rule the diff itself breaks is net-new and blocks the change.
					ke.WithDiffScope(diffScopeForRules(diffRes))
				}
				kStats, _, kErr := ke.EvaluateWorkspace(ctx, tenantID, wsID)
				recordFailure("evaluate ADRs", kErr)
				if kStats != nil {
					adrContradictions = kStats.NetNewContradicted
					adrBaseline = kStats.Contradicted - kStats.NetNewContradicted
					netNewClaims = kStats.NetNewClaimIDs
					evState["CONTRADICTED"] += int64(kStats.Contradicted)
					evState["SUPPORTED"] += int64(kStats.Supported)
				}
				if adrContradictions+adrBaseline > 0 {
					cRows, cErr := query(ctx, `
				SELECT id, COALESCE(document_title, 'ADR'), subject, modality, predicate, object, COALESCE(contradiction_reason, '')
				FROM document_claims
				WHERE tenant_id = $1 AND workspace_id = $2 AND status = 'CONTRADICTED'
				ORDER BY document_path, line_start, id
			`, tenantID, wsID)
					recordFailure("read ADR findings", cErr)
					if cErr == nil {
						for cRows.Next() {
							var id uuid.UUID
							var doc, subj, mod, pred, obj, rsn string
							if err := cRows.Scan(&id, &doc, &subj, &mod, &pred, &obj, &rsn); err == nil {
								if !netNewClaims[id] {
									// Broken before this change; reported, but it does not block it.
									baselineADRMessages = append(baselineADRMessages,
										fmt.Sprintf("[ADR:%s] %s %s %s %s — %s", doc, subj, mod, pred, obj, rsn))
									continue
								}
								adrViolations = append(adrViolations,
									fmt.Sprintf("[ADR:%s] %s %s %s %s — %s", doc, subj, mod, pred, obj, rsn))
							} else {
								recordFailure("decode ADR finding", err)
								break
							}
						}
						cRows.Close()
						recordFailure("iterate ADR findings", cRows.Err())
					}
				}
			}
			checkADRs()

			// Protected paths ("Never edit `sdk/python/` directly"), checked
			// against the changed files themselves.
			var pathViolations []knowledge.PathViolation
			var pathRepairs []string
			advisoryPaths := 0
			if covIn != nil && covIn.DiffError == nil && len(covIn.ChangedFiles) > 0 {
				var pathErr error
				pathViolations, pathErr = knowledge.ProtectedPathViolations(ctx, st.Pool(), tenantID, wsID, covIn.ChangedFiles)
				recordFailure("verify protected paths", pathErr)
				for _, v := range pathViolations {
					adrViolations = append(adrViolations, v.Message())
					if v.Advisory {
						advisoryPaths++
						pathRepairs = append(pathRepairs, fmt.Sprintf("Review the change to %s: the skill in %s says not to touch `%s`.", v.File, v.DocumentPath, v.Pattern))
						continue
					}
					adrContradictions++
					pathRepairs = append(pathRepairs, fmt.Sprintf("Revert the change to %s: %s (line %d) says no change may modify `%s`. Change the source it is generated from instead.", v.File, v.DocumentPath, v.DocumentLine, v.Pattern))
				}
			}

			// 3. Build DiffScopeFilter if diff mode or net-new-only is requested
			var scopeFilter *policy.DiffScopeFilter
			if checkNetNewOnlyFlag || isDiffMode {
				entMap := make(map[uuid.UUID]bool)
				pkgMap := make(map[string]bool)
				if diffRes != nil {
					for _, te := range diffRes.TouchedEntities {
						entMap[te.ID] = true
					}
					for _, p := range diffRes.TouchedPackages {
						pkgMap[p] = true
					}
				}
				scopeFilter = &policy.DiffScopeFilter{
					TouchedEntityIDs: entMap,
					TouchedPackages:  pkgMap,
					AddedImports:     diff.AddedImportSet(diffRes),
					OnlyNetNew:       true,
				}
			}

			// 4. Evaluate Policies & Seal Merkle Receipt (with BuildContext)
			activeBuildCtx := analyzer.ResolveBuildContext(absDir, "", wsName, targetSpec)
			if checkCommitFlag != "" {
				activeBuildCtx.CommitSHA = checkCommitFlag
				activeBuildCtx.CommitShort = checkCommitFlag[:min(12, len(checkCommitFlag))]
				activeBuildCtx.ReproduceCommand = activeBuildCtx.FormatReproduceCommand(wsName)
				activeBuildCtx.ReceiptHash = activeBuildCtx.ComputeReceiptHash()
			}
			if checkWorktreeDirtyFlag {
				activeBuildCtx.WorktreeDirty = true
				activeBuildCtx.ReproduceCommand = activeBuildCtx.FormatReproduceCommand(wsName)
				activeBuildCtx.ReceiptHash = activeBuildCtx.ComputeReceiptHash()
			}
			if checkDirtyTreeHashFlag != "" {
				activeBuildCtx.DirtyFilesHash = checkDirtyTreeHashFlag
				activeBuildCtx.ReproduceCommand = activeBuildCtx.FormatReproduceCommand(wsName)
				activeBuildCtx.ReceiptHash = activeBuildCtx.ComputeReceiptHash()
			}

			eng := policy.NewEngine(st.Pool())
			runRes, err := eng.Run(
				ctx,
				tenantID,
				wsID,
				policyDir,
				"workspace",
				wsName,
				"garuda-check-cli",
				policy.RunOptions{
					DryRun:              !checkSaveFlag || len(evidenceFailures) > 0,
					RequirePolicySource: true,
					DiffScope:           scopeFilter,
					RepoDir:             absDir,
					BuildTarget:         targetSpec,
					BuildContext:        activeBuildCtx,
					VerifyEvidence: func() error {
						return talon.VerifyDocumentEvidence(ctx, st, tenantID, wsID, absDir)
					},
				},
			)
			recordFailure("evaluate policies", err)
			if runRes == nil {
				runRes = &policy.RunResult{FinalDecision: policy.DecisionInconclusive, BuildContext: activeBuildCtx}
			}

			outcome := string(runRes.FinalDecision)
			if adrContradictions > 0 {
				outcome = string(policy.DecisionBlock)
			} else if outcome == "ALLOW" && (evState["CONTRADICTED"]-int64(adrBaseline) > 0 || sevMap["CRITICAL"] > 5 || advisoryPaths > 0) {
				outcome = "REVIEW"
			}

			var latestBlock *int64
			var violations []string
			var repairs []string
			violations = append(violations, adrViolations...)
			nonPathADR := len(adrViolations) - len(pathViolations)
			if nonPathADR < 0 {
				nonPathADR = 0
			}
			for _, v := range adrViolations[:nonPathADR] {
				repairs = append(repairs, "Refactor code to satisfy ADR rule: "+v)
			}
			repairs = append(repairs, pathRepairs...)

			for _, ev := range runRes.Evaluations {
				if ev.MerkleBlockHeight != nil {
					latestBlock = ev.MerkleBlockHeight
				}
				if ev.Decision != policy.DecisionAllow {
					for _, note := range ev.Evidence.ReasoningNotes {
						violations = append(violations, fmt.Sprintf("[%s:%s] %s", ev.PolicyExternalID, ev.Decision, note))
					}
					repairs = append(repairs, fmt.Sprintf("Policy %s (%s): %s", ev.PolicyExternalID, ev.PolicyTitle, ev.Reason))
				}
			}

			var blockedByStr *string
			if runRes.BlockedBy != nil {
				s := runRes.BlockedBy.String()
				blockedByStr = &s
			}

			var matrixResults []talon.MatrixTargetVerdict
			if checkMatrixFlag {
				matrixResults, err = talon.RunMatrixVerification(ctx, absDir, wsName, nil)
				recordFailure("verify requested build matrix", err)
			}

			decision = ChangeControlDecision{
				Workspace:               wsName,
				TargetSymbol:            targetDisplay,
				AffectedEntities:        affectedCount,
				BySeverity:              sevMap,
				EvidenceState:           evState,
				ADRContradictions:       adrContradictions,
				ProtectedPathViolations: pathViolations,
				PoliciesEvaluated:       len(runRes.Evaluations),
				NetNewViolations:        runRes.NetNewViolationsCount + adrContradictions,
				BaselineViolations:      runRes.BaselineViolationsCount + adrBaseline,
				BaselineRuleViolations:  baselineADRMessages,
				Violations:              violations,
				SelfRepairInstructions:  repairs,
				BlockedBy:               blockedByStr,
				BlockedByPolicy:         runRes.BlockedByPolicyID,
				GovernanceOutcome:       outcome,
				MerkleBlockHeight:       latestBlock,
				BuildContext:            runRes.BuildContext,
				EnvironmentDrift:        runRes.EnvironmentDrift,
				MatrixResults:           matrixResults,
				DurationMs:              time.Since(start).Milliseconds(),
			}
			if runRes.BuildContext != nil {
				decision.ReproduceCommand = runRes.BuildContext.ReproduceCommand
			}
			if diffRes != nil {
				decision.DiffMode = diffRes.Mode
				decision.TouchedFiles = diffRes.TouchedFiles
				decision.TouchedPackages = diffRes.TouchedPackages
				for _, te := range diffRes.TouchedEntities {
					decision.TouchedSymbols = append(decision.TouchedSymbols, fmt.Sprintf("%s.%s (%s:%d)", te.Package, te.Name, filepath.Base(te.FilePath), te.LineStart))
				}
			}

			decision.ImpactedEntities, decision.ImpactedEntitiesTruncated = impact.SummarizeImpacted(blastResults, absDir, impact.DefaultImpactedLimit)
			if len(decision.ImpactedEntities) == 0 {
				decision.ImpactedEntities = nil
			}

			// Reverse AST entrypoint & service-impact trace (P0.1: services.yaml + CODEOWNERS)
			if idxErr == nil && idx != nil && len(blastResults) > 0 {
				traceTargetIDs := make([]string, 0, len(blastResults))
				for _, br := range blastResults {
					if br != nil && br.TargetEntityID != "" {
						traceTargetIDs = append(traceTargetIDs, br.TargetEntityID)
					}
				}
				if len(traceTargetIDs) > 0 {
					svcCatalog, catErr := impact.LoadServiceCatalog(absDir, checkServicesFlag)
					if catErr != nil {
						fmt.Fprintf(os.Stderr, "warning: could not load services catalog: %v\n", catErr)
						svcCatalog = &impact.ServiceCatalog{}
					}
					co := briefing.LoadCodeowners(absDir)
					traceRes := impact.TraceServiceImpact(idx, traceTargetIDs, svcCatalog, co.Match, absDir, impact.DefaultServiceTraceConfig())
					decision.ImpactedServices = traceRes.Services
					decision.ReachedEntrypoints = traceRes.Entrypoints
					decision.ImpactedOwners = traceRes.ImpactedOwners
				}
			}

			if covIn != nil {
				covIn.GraphAvailable = diffRes != nil && (idxErr == nil || len(diffRes.TouchedEntities) == 0)
				covIn.ImpactedEntities = affectedCount
				if diffRes != nil {
					covIn.ResolvedFiles = diffRes.ResolvedFiles
					covIn.TouchedEntities = len(diffRes.TouchedEntities)
				}
				for _, ev := range runRes.Evaluations {
					covIn.PolicyDecisions = append(covIn.PolicyDecisions, string(ev.Decision))
				}
				decision.EvidenceCoverage = talon.ComputeEvidenceCoverage(*covIn)
				decision.EvidenceCoverage.TestEvidence = talon.CollectTestEvidence(absDir, covIn.ChangedFiles, activeBuildCtx)
				decision.PolicyOutcome = decision.GovernanceOutcome
				effective, gate := talon.ApplyCoverageGate(decision.GovernanceOutcome, decision.EvidenceCoverage, talon.CoverageGateMode(checkCoverageGateFlag))
				decision.CoverageGate = gate
				if gate.Raised {
					decision.GovernanceOutcome = effective
					decision.SelfRepairInstructions = append(decision.SelfRepairInstructions,
						"Coverage: "+gate.Reason+". Re-index (`garuda analyze . --incremental --save`) and check again, or ask a person to review the change.")
				}
			}

			if checkWitness != "" && checkWitness != computeCheckKey() {
				recordFailure("verify governance evidence", fmt.Errorf("governance evidence changed during evaluation"))
			}
			if len(evidenceFailures) > 0 {
				decision.EvidenceFailures = evidenceFailures
				decision.GovernanceOutcome = string(policy.DecisionBlock)
				if decision.EvidenceCoverage != nil {
					decision.EvidenceCoverage.Verdict = talon.CoverageInconclusive
					decision.EvidenceCoverage.Gaps = append(decision.EvidenceCoverage.Gaps, evidenceFailures...)
					decision.CoverageGate.Raised = decision.PolicyOutcome != decision.GovernanceOutcome
					decision.CoverageGate.EffectiveOutcome = decision.GovernanceOutcome
					decision.CoverageGate.Reason = "mandatory governance evidence unavailable"
				}
			}

			// Keep diff-mode decisions so the dashboard can show coverage and the
			// code a change can affect. A failure here never changes the verdict.
			if checkSaveFlag && covIn != nil {
				if err := saveCheckDecision(ctx, st, tenantID, wsID, &decision); err != nil {
					fmt.Fprintf(os.Stderr, "warning: could not save this check for the dashboard: %v\n", err)
				}
			}
			if checkKey != "" && len(evidenceFailures) == 0 &&
				(decision.EvidenceCoverage == nil || decision.EvidenceCoverage.Verdict == talon.CoverageComplete) {
				if raw, mErr := json.Marshal(&decision); mErr == nil {
					talon.StoreCachedBytes("check", checkKey, raw)
				}
			}
		} // end if !checkCached

		if checkJSONFlag {
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			_ = enc.Encode(decision)
		} else {
			fmt.Println()
			fmt.Println("╔═══════════════════════════════════════════════════════════════════╗")
			fmt.Println("║               GARUDA CHANGE-CONTROL DECISION                      ║")
			fmt.Println("╚═══════════════════════════════════════════════════════════════════╝")
			fmt.Printf("  Change:      %s (workspace: %s)\n", decision.TargetSymbol, decision.Workspace)
			if decision.BuildContext != nil {
				bc := decision.BuildContext
				fmt.Printf("  Build Env:   %s\n", bc.SummaryLine())
				if bc.ReceiptHash != "" {
					fmt.Printf("  Receipt SHA: %s\n", bc.ReceiptHash[:min(16, len(bc.ReceiptHash))])
				}
				fmt.Printf("  Reproduce:   %s\n", bc.ReproduceCommand)
			}
			if decision.EnvironmentDrift != nil && decision.EnvironmentDrift.DriftDetected {
				fmt.Printf("  Env Drift:   ⚠️  %s\n", decision.EnvironmentDrift.Summary)
				for _, d := range decision.EnvironmentDrift.Discrepancies {
					fmt.Printf("               • %s\n", d)
				}
			}
			if len(decision.TouchedFiles) > 0 {
				fmt.Printf("  Diff Scope:  %d file(s), %d touched symbol(s)\n",
					len(decision.TouchedFiles), len(decision.TouchedSymbols))
			}
			fmt.Printf("  Affected:    %d entities (CRITICAL=%d, HIGH=%d)\n",
				decision.AffectedEntities, sevMap["CRITICAL"], sevMap["HIGH"])
			if len(decision.ImpactedServices) > 0 {
				svcNames := make([]string, 0, len(decision.ImpactedServices))
				for _, svc := range decision.ImpactedServices {
					svcNames = append(svcNames, fmt.Sprintf("%s [%s]", svc.ServiceName, svc.Tier))
				}
				fmt.Printf("  Services:    %d impacted (%s) · %d entrypoint(s)\n",
					len(decision.ImpactedServices), strings.Join(svcNames, ", "), len(decision.ReachedEntrypoints))
			}
			if len(decision.ImpactedOwners) > 0 {
				fmt.Printf("  Owners:      %s\n", strings.Join(decision.ImpactedOwners, ", "))
			}
			for i, line := range decision.EvidenceCoverage.SummaryLines() {
				if i == 0 {
					fmt.Printf("  Coverage:    %s\n", line)
				} else {
					fmt.Printf("               • %s\n", line)
				}
			}
			fmt.Printf("  Evidence:    SUPPORTED=%d  |  UNVERIFIED=%d  |  CONTRADICTED=%d\n",
				evState["SUPPORTED"], evState["UNVERIFIED"], evState["CONTRADICTED"])
			fmt.Printf("  Policies:    %d evaluated in %dms (Net-New=%d, Baseline=%d)\n",
				decision.PoliciesEvaluated, decision.DurationMs, decision.NetNewViolations, decision.BaselineViolations)
			if decision.MerkleBlockHeight != nil {
				fmt.Printf("  Merkle Seal: RFC 6962 block #%d\n", *decision.MerkleBlockHeight)
			}
			if len(decision.MatrixResults) > 0 {
				fmt.Println("  Build Matrix:")
				for _, mr := range decision.MatrixResults {
					fpShort := mr.GraphFingerprint
					if len(fpShort) > 10 {
						fpShort = fpShort[:10]
					}
					fmt.Printf("    • %-14s cgo=%-5t tags=%-8v files=%d (skipped=%d) edges=%d fp=%s [%s]\n",
						mr.TargetPlatform, mr.CGOEnabled, mr.BuildTags, mr.ActiveFilesCount, mr.SkippedByBuildTagsCount, mr.EdgesCount, fpShort, mr.Outcome)
				}
			}
			fmt.Println("───")
			fmt.Printf("  GOVERNANCE OUTCOME: %s\n", decision.GovernanceOutcome)
			if decision.CoverageGate != nil && decision.CoverageGate.Raised {
				fmt.Printf("  Raised from:        %s (%s)\n", decision.CoverageGate.PolicyOutcome, decision.CoverageGate.Reason)
			}
			if decision.BlockedBy != nil {
				fmt.Printf("  Blocked By:         %s (%s)\n", *decision.BlockedBy, decision.BlockedByPolicy)
			}
			for _, v := range decision.Violations {
				fmt.Printf("  ✗ Violation:        %s\n", v)
			}
			for _, r := range decision.SelfRepairInstructions {
				fmt.Printf("  → Self-Repair:      %s\n", r)
			}
			fmt.Println()
		}

		emitCheckIntegrations(decision)

		if checkFailOnBlockFlag && decision.GovernanceOutcome == string(policy.DecisionBlock) {
			os.Exit(2)
		}
		if checkFailOnReviewFlag && decision.GovernanceOutcome != string(policy.DecisionAllow) {
			os.Exit(2)
		}
		return nil
	},
}

func sevRank(s impact.SeverityLevel) int {
	switch s {
	case impact.SeverityCritical:
		return 4
	case impact.SeverityHigh:
		return 3
	case impact.SeverityMedium:
		return 2
	case impact.SeverityLow:
		return 1
	default:
		return 0
	}
}

func init() {
	checkCmd.Flags().StringVar(&checkSymbolFlag, "symbol", "", "Target symbol or service name being modified")
	checkCmd.Flags().StringVar(&checkSymbolFlag, "target", "", "Target symbol OR target platform (e.g. linux/amd64)")
	checkCmd.Flags().StringVar(&checkPlatformFlag, "platform", "", "Target platform in os/arch format (e.g. linux/amd64, darwin/arm64, windows/amd64)")
	checkCmd.Flags().StringVar(&checkTagsFlag, "tags", "", "Comma-separated build tags / environment markers (e.g. integration,purego)")
	checkCmd.Flags().BoolVar(&checkCGOFlag, "cgo", false, "Enable CGO when evaluating Go //go:build cgo constraints")
	checkCmd.Flags().StringVar(&checkCommitFlag, "commit", "", "Exact git commit SHA for build-context receipt verification")
	checkCmd.Flags().BoolVar(&checkWorktreeDirtyFlag, "worktree-dirty", false, "Assert working tree dirty state when checking build-context receipt")
	checkCmd.Flags().StringVar(&checkDirtyTreeHashFlag, "dirty-tree-hash", "", "Dirty working tree files hash for receipt verification")
	checkCmd.Flags().BoolVar(&checkMatrixFlag, "matrix", false, "Verify graph across cross-platform build matrix (linux/amd64, darwin/arm64, windows/amd64, cgo/purego)")
	checkCmd.Flags().StringVar(&checkDiffFlag, "diff", "", "Git revision or range to target (e.g. HEAD~1..HEAD or main...HEAD)")
	checkCmd.Flags().BoolVar(&checkStagedFlag, "staged", false, "Target staged git index changes (git diff --cached)")
	checkCmd.Flags().StringVar(&checkFilesFlag, "files", "", "Comma-separated list of modified files to target")
	checkCmd.Flags().BoolVar(&checkNetNewOnlyFlag, "net-new-only", false, "Only block on net-new violations touching the active diff")
	checkCmd.Flags().BoolVar(&checkAutoIndexFlag, "auto-index", true, "Automatically run incremental AST sync on dirty files before checking")
	checkCmd.Flags().StringVar(&checkPoliciesDirFlag, "policies", "", "Directory containing policy YAML files")
	checkCmd.Flags().StringVar(&checkPoliciesDirFlag, "policy", "", "Alias for --policies")
	checkCmd.Flags().StringVarP(&checkWorkspaceFlag, "workspace", "w", "", "Workspace name")
	checkCmd.Flags().StringVar(&checkWorkspaceFlag, "project", "", "Alias for --workspace")
	checkCmd.Flags().BoolVarP(&checkSaveFlag, "save", "s", true, "Persist evaluations and seal RFC 6962 Merkle receipt")
	checkCmd.Flags().BoolVar(&checkFailOnBlockFlag, "fail-on-block", false, "Exit with code 2 when outcome is BLOCK")
	checkCmd.Flags().BoolVar(&checkFailOnReviewFlag, "fail-on-review", false, "Exit with code 2 when outcome is REVIEW or BLOCK")
	checkCmd.Flags().StringVar(&checkCoverageGateFlag, "coverage-gate", "", "How evidence coverage affects the outcome: standard (default), strict or report (or set GARUDA_COVERAGE_GATE)")
	checkCmd.Flags().BoolVar(&checkJSONFlag, "json", false, "Emit structured JSON decision card")
	checkCmd.Flags().StringVar(&checkNotifySlackFlag, "notify-slack", "", "Slack incoming webhook URL for violation alerts (or set GARUDA_SLACK_WEBHOOK)")
	checkCmd.Flags().StringVar(&checkNotifyTeamsFlag, "notify-teams", "", "Microsoft Teams webhook URL for violation alerts (or set GARUDA_TEAMS_WEBHOOK)")
	checkCmd.Flags().StringVar(&checkPRCommentFlag, "pr-comment", "", "Write GitHub PR Markdown review report to file")
	checkCmd.Flags().StringVar(&checkPRBriefFlag, "pr-brief", "", "Write PR Change Brief Markdown (impacted services, entrypoints, owners) to file or - for stdout")
	checkCmd.Flags().StringVar(&checkServicesFlag, "services", "", "Path to services.yaml (auto-detects .garuda/services.yaml or services.yaml)")
	checkCmd.Flags().StringVar(&checkSARIFFlag, "sarif", "", "Write GitHub Code Scanning SARIF v2.1.0 report to file")
	rootCmd.AddCommand(checkCmd)
}

// saveCheckDecision records a diff-mode decision in check_decisions, the
// table the dashboard's Change Review reads its latest check from.
func saveCheckDecision(ctx context.Context, st *store.PostgresStore, tenantID, workspaceID uuid.UUID, d *ChangeControlDecision) error {
	raw, err := json.Marshal(d)
	if err != nil {
		return err
	}
	coverage := ""
	if d.EvidenceCoverage != nil {
		coverage = d.EvidenceCoverage.Verdict
	}
	_, err = st.Pool().Exec(ctx, `
		INSERT INTO check_decisions (tenant_id, workspace_id, outcome, diff_mode, coverage, decision)
		VALUES ($1, $2, $3, $4, $5, $6)
	`, tenantID, workspaceID, d.GovernanceOutcome, d.DiffMode, coverage, raw)
	return err
}

func runAnalyzeForCheck(absDir, wsName, platformStr, tags string, cgoChanged, cgoVal, quietStdout bool) {
	workspaceFlag = wsName
	incrementalFlag = false
	saveFlag = true
	setAnalyzeBuildFlags(platformStr, tags, cgoChanged, cgoVal)
	if quietStdout {
		origStdout := os.Stdout
		os.Stdout = os.Stderr
		handleAnalyze(absDir)
		os.Stdout = origStdout
		return
	}
	handleAnalyze(absDir)
}

func inspectGitCandidateState(absDir, diffSpec string) (headSHA, expectedCommit string, dirty bool, mismatch error) {
	if out, err := exec.Command("git", "-C", absDir, "rev-parse", "HEAD").Output(); err == nil {
		headSHA = strings.TrimSpace(string(out))
	}
	if headSHA == "" {
		return "", "", false, nil
	}
	if _, wtDeltas, err := diff.CollectGitDeltas(absDir, false, "", nil); err == nil && len(wtDeltas) > 0 {
		dirty = true
	} else if stOut, sErr := exec.Command("git", "-C", absDir, "status", "--porcelain").Output(); sErr == nil && strings.TrimSpace(string(stOut)) != "" {
		dirty = true
	}
	expectedCommit = headSHA
	if dirty {
		expectedCommit = headSHA[:min(8, len(headSHA))] + "-dirty"
	}
	rhs := ""
	if idx := strings.LastIndex(diffSpec, "..."); idx >= 0 {
		rhs = strings.TrimSpace(diffSpec[idx+3:])
	} else if idx := strings.LastIndex(diffSpec, ".."); idx >= 0 {
		rhs = strings.TrimSpace(diffSpec[idx+2:])
	}
	if rhs != "" {
		if targetOut, err := exec.Command("git", "-C", absDir, "rev-parse", "--verify", rhs+"^{commit}").Output(); err == nil {
			rhsSHA := strings.TrimSpace(string(targetOut))
			if rhsSHA != "" && rhsSHA != headSHA {
				mismatch = fmt.Errorf("worktree HEAD (%s) does not match requested --diff candidate revision %s (%s)", headSHA, rhs, rhsSHA)
			}
		}
	}
	return headSHA, expectedCommit, dirty, mismatch
}

func workspaceCommitMatchesCandidate(ctx context.Context, pool *pgxpool.Pool, wsID uuid.UUID, expectedCommit string) bool {
	if pool == nil || expectedCommit == "" {
		return true
	}
	rows, err := pool.Query(ctx, `SELECT COALESCE(current_commit, '') FROM repositories WHERE workspace_id = $1`, wsID)
	if err != nil {
		return false
	}
	defer rows.Close()
	count := 0
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			return false
		}
		count++
		if c == "" || c != expectedCommit {
			return false
		}
	}
	return count > 0
}

// graphHoldsUncommittedState reports whether the workspace's saved graph was
// last synced from a working tree with uncommitted changes. A check on a tree
// without those changes must re-index first: an incremental sync of a clean
// tree is skipped, so the graph would keep the earlier change's code.
func graphHoldsUncommittedState(ctx context.Context, pool *pgxpool.Pool, wsID uuid.UUID) bool {
	var n int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*)::int FROM repositories WHERE workspace_id = $1 AND current_commit LIKE '%-dirty'`, wsID).Scan(&n); err != nil {
		return false
	}
	return n > 0
}

// diffScopeForRules turns a diff into the scope the rule evaluator uses to
// tell a rule the change breaks from one that was already broken: the
// entities whose lines the diff touches (exact hunk matches only, not the
// whole-file fallback) and the imports it adds.
func diffScopeForRules(res *diff.TargetResolution) *knowledge.DiffScope {
	scope := &knowledge.DiffScope{AddedImports: res.AddedImports, ChangedLines: changedLinesForRules(res)}
	for _, te := range res.TouchedEntities {
		if !te.ExactHunk {
			continue
		}
		if te.ID != uuid.Nil {
			scope.TouchedEntityIDs = append(scope.TouchedEntityIDs, te.ID)
		}
	}
	return scope
}

// changedLinesForRules returns the line ranges each changed file's diff
// writes, keyed by repository-relative path, for the rule evaluator.
func changedLinesForRules(res *diff.TargetResolution) map[string][]knowledge.LineSpan {
	out := map[string][]knowledge.LineSpan{}
	for _, d := range res.Deltas {
		for _, h := range d.Hunks {
			out[d.FilePath] = append(out[d.FilePath], knowledge.LineSpan{Start: h.Start, End: h.End})
		}
	}
	return out
}
