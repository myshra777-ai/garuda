// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/myshra777-ai/garuda/internal/buildinfo"
	"github.com/myshra777-ai/garuda/internal/policy"
	"github.com/myshra777-ai/garuda/internal/store"
)

// Data & Logic Audit, criticality tiers and the base rulebook draft for the
// dashboard. Every value comes from the indexed code or from a person's input.

// SurfaceCriticalityTierDTO is a piece of code classified by how much other
// code depends on it: HIGH_SEVERE (have a person approve automated edits),
// MEDIUM (review callers first) or LOW (normal review).
type SurfaceCriticalityTierDTO struct {
	ID                string `json:"id"`
	SurfaceName       string `json:"surface_name"`
	PackagePattern    string `json:"package_pattern"`
	SymbolPattern     string `json:"symbol_pattern"`
	CriticalityTier   string `json:"criticality_tier"`    // HIGH_SEVERE | MEDIUM | LOW
	BlastRadiusImpact string `json:"blast_radius_impact"` // Human-readable explanation of what breaks
	HumanPolicyAction string `json:"human_policy_action"` // HUMAN_FREEZE_DO_NOT_TOUCH | HUMAN_TRADE_OFF_REVIEW | ALLOW_WITH_INFO
	CallersCount      int    `json:"callers_count"`
	DefinedBy         string `json:"defined_by"`
	UpdatedAt         string `json:"updated_at"`
}

// LogicVariantOptionDTO represents one team's formula/logic implementation for a shared business concept.
type LogicVariantOptionDTO struct {
	VariantID            string   `json:"variant_id"`
	TeamScope            string   `json:"team_scope"`             // ops | marketing | management
	TeamDisplayName      string   `json:"team_display_name"`      // e.g. "Ops Team (Claims & Underwriting)"
	SymbolName           string   `json:"symbol_name"`            // e.g. "billing.ComputeTotal"
	FilePath             string   `json:"file_path"`              // e.g. "internal/billing/total.go:42"
	FormulaExpression    string   `json:"formula_expression"`     // e.g. "(Incurred_Claims + LAE) / Earned_Premium"
	CalculatedWeight     float64  `json:"calculated_weight"`      // 0.00 to 1.00 (e.g., 0.70 for active team, 0.15 / 0.15 for others)
	RecommendedChangePct int      `json:"recommended_change_pct"` // e.g., 70% weight allocation
	SeverityTier         string   `json:"severity_tier"`          // LOW | MEDIUM | HIGH_SEVERE
	BlastRadiusCallers   int      `json:"blast_radius_callers"`
	BlastRadiusSurfaces  []string `json:"blast_radius_surfaces"`
	HumanImpactSummary   string   `json:"human_impact_summary"`   // Plain-English explanation (e.g. "Minor UI box alignment vs Taking down whole Search Page")
	ArchitectureHarmRank int      `json:"architecture_harm_rank"` // 1 = Least Harm to Architecture
	HumanDecisionStatus  string   `json:"human_decision_status"`  // AWAITING_HUMAN_DECISION | APPROVED_BY_HUMAN | FROZEN_SEVERE_DO_NOT_TOUCH
	ApprovedBy           string   `json:"approved_by,omitempty"`
	ApprovedAt           string   `json:"approved_at,omitempty"`
}

// LogicDisambiguationGroupDTO groups competing formulas for the same concept across teams.
type LogicDisambiguationGroupDTO struct {
	ConceptID           string                  `json:"concept_id"`
	ConceptName         string                  `json:"concept_name"`
	ActiveTeamContext   string                  `json:"active_team_context"`
	ProblemStatement    string                  `json:"problem_statement"`
	LeastHarmVariantID  string                  `json:"least_harm_variant_id"`
	HumanAdvisoryNotice string                  `json:"human_advisory_notice"`
	Variants            []LogicVariantOptionDTO `json:"variants"`
}

// FinancialAuditDiscrepancyDTO represents a cross-team business/financial number mismatch
// caught by Garuda's AST + data-lineage audit engine before an external audit occurs.
type FinancialAuditDiscrepancyDTO struct {
	ID                  string  `json:"id"`
	MetricName          string  `json:"metric_name"`
	TeamAName           string  `json:"team_a_name"`
	TeamAValueRaw       float64 `json:"team_a_value_raw"`
	TeamAValueFormatted string  `json:"team_a_value_formatted"` // e.g. "48.00 Crore INR (₹48,00,00,000)"
	TeamASourceSymbol   string  `json:"team_a_source_symbol"`
	TeamAFilePath       string  `json:"team_a_file_path"`
	TeamAFormula        string  `json:"team_a_formula"`
	TeamBName           string  `json:"team_b_name"`
	TeamBValueRaw       float64 `json:"team_b_value_raw"`
	TeamBValueFormatted string  `json:"team_b_value_formatted"` // e.g. "4.80 Crore INR (₹4,80,00,000)"
	TeamBSourceSymbol   string  `json:"team_b_source_symbol"`
	TeamBFilePath       string  `json:"team_b_file_path"`
	TeamBFormula        string  `json:"team_b_formula"`
	VarianceRatio       float64 `json:"variance_ratio"`   // e.g. 10.0x discrepancy
	DiscrepancyType     string  `json:"discrepancy_type"` // e.g. "10x Unit Scale Mismatch (Lakhs-to-Crore / Paise Divisor)"
	RootCauseASTTrace   string  `json:"root_cause_ast_trace"`
	SeverityTier        string  `json:"severity_tier"` // HIGH_SEVERE | MEDIUM | LOW
	AuditStatus         string  `json:"audit_status"`  // FLAGGED_FOR_HUMAN_AUDIT | RECONCILED_BY_HUMAN
	ReconciledBy        string  `json:"reconciled_by,omitempty"`
	ReconciledAt        string  `json:"reconciled_at,omitempty"`
}

// SynthesizedRuleItemDTO is a single rule inferred by Garuda from unorganized repo architecture.
type SynthesizedRuleItemDTO struct {
	RuleID          string `json:"rule_id"`
	Category        string `json:"category"`         // LAYER_BOUNDARY | CRITICAL_SURFACE | FORMULA_WEIGHT | FINANCIAL_COMPLIANCE
	CriticalityTier string `json:"criticality_tier"` // HIGH_SEVERE | MEDIUM | LOW
	InferredFrom    string `json:"inferred_from"`    // e.g. "AST Call Graph (18 callers) + internal/store"
	Statement       string `json:"statement"`
	BlastRadiusNote string `json:"blast_radius_note"`
	HumanApproved   bool   `json:"human_approved"`
}

// SynthesizedRulebookDTO is the structured base rulebook generated by Garuda from unorganized repos.
type SynthesizedRulebookDTO struct {
	ID              string                   `json:"id"`
	Workspace       string                   `json:"workspace"`
	VersionTag      string                   `json:"version_tag"`
	Status          string                   `json:"status"` // DRAFT_AWAITING_HUMAN_APPROVAL | APPROVED_BASE_RULEBOOK
	Title           string                   `json:"title"`
	Summary         string                   `json:"summary"`
	MarkdownContent string                   `json:"markdown_content"`
	Rules           []SynthesizedRuleItemDTO `json:"rules"`
	ApprovedBy      string                   `json:"approved_by,omitempty"`
	ApprovedAt      string                   `json:"approved_at,omitempty"`
	MerkleHash      string                   `json:"merkle_hash,omitempty"`
	UpdatedAt       string                   `json:"updated_at"`
}

// HumanDecisionHubResponse is the Data & Logic Audit payload for one workspace.
type HumanDecisionHubResponse struct {
	Workspace           string                         `json:"workspace"`
	ActiveTeamRole      string                         `json:"active_team_role"`
	GovernancePrinciple string                         `json:"governance_principle"`
	CriticalityTiers    []SurfaceCriticalityTierDTO    `json:"criticality_tiers"`
	LogicGroups         []LogicDisambiguationGroupDTO  `json:"logic_groups"`
	FinancialAudits     []FinancialAuditDiscrepancyDTO `json:"financial_audits"`
	SynthesizedRulebook SynthesizedRulebookDTO         `json:"synthesized_rulebook"`
	UpdatedAt           string                         `json:"updated_at"`
}

// liveCriticalityTiers ranks the workspace's functions and types by how many
// other entities call them directly, and classifies the most depended-on ones.
// Everything here comes from the indexed graph; an unindexed workspace, or one
// whose code has no callers, returns an empty list.
func liveCriticalityTiers(ctx context.Context, pgStore *store.PostgresStore, workspaceID uuid.UUID) []SurfaceCriticalityTierDTO {
	tiers := []SurfaceCriticalityTierDTO{}
	if pgStore == nil || pgStore.Pool() == nil || workspaceID == uuid.Nil {
		return tiers
	}
	rows, err := pgStore.Pool().Query(ctx, `
		WITH `+store.ProductionCallersCTE()+`
		SELECT COALESCE(NULLIF(e.package_path, ''), NULLIF(e.package, ''), ''), e.name, e.kind,
		       COALESCE(e.file_path, ''),
		       k.callers AS callers_count
		  FROM prod_callers k
		  JOIN entities e ON e.id = k.to_entity_id
		  JOIN prod_entities pe ON pe.id = e.id
		 WHERE e.workspace_id = $1
		   AND e.kind NOT IN ('external', 'package', 'file')
		 ORDER BY callers_count DESC, e.name ASC
		 LIMIT 8
	`, workspaceID)
	if err != nil {
		return tiers
	}
	defer rows.Close()
	now := time.Now().UTC().Format(time.RFC3339)
	for rows.Next() {
		var pkgPath, symName, kind, filePath string
		var callers int
		if rows.Scan(&pkgPath, &symName, &kind, &filePath, &callers) != nil || callers == 0 {
			continue
		}
		tier, action, impact := classifyByCallers(callers)
		tiers = append(tiers, SurfaceCriticalityTierDTO{
			ID:                fmt.Sprintf("tier-live-%s-%s", pkgPath, symName),
			SurfaceName:       surfaceName(pkgPath, symName, kind),
			PackagePattern:    pkgPath,
			SymbolPattern:     symName,
			CriticalityTier:   tier,
			BlastRadiusImpact: impact,
			HumanPolicyAction: action,
			CallersCount:      callers,
			DefinedBy:         "Measured from the indexed code",
			UpdatedAt:         now,
		})
	}
	return tiers
}

// classifyByCallers maps a direct-caller count to a criticality tier, the
// review it calls for, and a one-line explanation.
func classifyByCallers(callers int) (tier, action, impact string) {
	switch {
	case callers >= 25:
		return "HIGH_SEVERE", "HUMAN_FREEZE_DO_NOT_TOUCH",
			fmt.Sprintf("%d direct callers. A change here reaches a large part of the code; have a person approve automated edits.", callers)
	case callers >= 5:
		return "MEDIUM", "HUMAN_TRADE_OFF_REVIEW",
			fmt.Sprintf("%d direct callers. Review the callers before changing its signature or behaviour.", callers)
	default:
		return "LOW", "ALLOW_WITH_INFO",
			fmt.Sprintf("%d direct callers. Small reach; normal review is enough.", callers)
	}
}

// surfaceName formats "pkg.Symbol (kind)", or "Symbol (kind)" when the package is unknown.
func surfaceName(pkgPath, symName, kind string) string {
	if pkgPath == "" {
		return fmt.Sprintf("%s (%s)", symName, kind)
	}
	return fmt.Sprintf("%s.%s (%s)", shortPackageName(pkgPath), symName, kind)
}

// shortPackageName returns the last element of a package path, keeping the
// element before a Go major-version suffix ("github.com/go-chi/chi/v5" -> "chi/v5").
func shortPackageName(pkgPath string) string {
	parts := strings.Split(strings.Trim(pkgPath, "/"), "/")
	if len(parts) == 0 {
		return pkgPath
	}
	last := parts[len(parts)-1]
	if len(parts) >= 2 && len(last) >= 2 && last[0] == 'v' && strings.Trim(last[1:], "0123456789") == "" {
		return parts[len(parts)-2] + "/" + last
	}
	return last
}

// rulebookFromTiers drafts rules from the measured criticality tiers. Only
// HIGH_SEVERE and MEDIUM entries become rules; nothing is approved until a
// person approves it.
func rulebookFromTiers(workspaceName string, tiers []SurfaceCriticalityTierDTO) SynthesizedRulebookDTO {
	if workspaceName == "" {
		workspaceName = "default"
	}
	rules := []SynthesizedRuleItemDTO{}
	for _, t := range tiers {
		if t.CriticalityTier == "LOW" {
			continue
		}
		statement := fmt.Sprintf("Before changing `%s`, review the %d places in production code that use it directly.", t.SymbolPattern, t.CallersCount)
		if t.CriticalityTier == "HIGH_SEVERE" {
			statement = fmt.Sprintf("Automated edits to `%s` need a named person to approve them: %d places in production code use it directly (call, implement or reference it).", t.SymbolPattern, t.CallersCount)
		}
		rules = append(rules, SynthesizedRuleItemDTO{
			RuleID:          fmt.Sprintf("DRAFT-%03d", len(rules)+1),
			Category:        "CRITICAL_SURFACE",
			CriticalityTier: t.CriticalityTier,
			InferredFrom:    fmt.Sprintf("%d direct uses of %s in production code (tests and generated code are not counted)", t.CallersCount, t.SurfaceName),
			Statement:       statement,
			BlastRadiusNote: t.BlastRadiusImpact,
			HumanApproved:   false,
		})
	}

	summary := "Drafted from the most depended-on code in this workspace. Edit it, then approve it to make it your base rulebook."
	if len(rules) == 0 {
		summary = "No code in this workspace has enough callers to suggest a rule yet. Rules from your design docs appear after you ingest them."
	}
	md := buildRulebookMarkdown(workspaceName, "DRAFT_AWAITING_HUMAN_APPROVAL", rules)
	sum := sha256.Sum256([]byte(md))
	return SynthesizedRulebookDTO{
		ID:              "rulebook-draft-" + workspaceName,
		Workspace:       workspaceName,
		VersionTag:      "draft",
		Status:          "DRAFT_AWAITING_HUMAN_APPROVAL",
		Title:           "Base rulebook (draft)",
		Summary:         summary,
		MarkdownContent: md,
		Rules:           rules,
		MerkleHash:      hex.EncodeToString(sum[:]),
		UpdatedAt:       time.Now().UTC().Format(time.RFC3339),
	}
}

func buildRulebookMarkdown(workspaceName, status string, rules []SynthesizedRuleItemDTO) string {
	var b strings.Builder
	b.WriteString("# Base rulebook\n\n")
	b.WriteString(fmt.Sprintf("- **Workspace**: `%s`\n", workspaceName))
	b.WriteString(fmt.Sprintf("- **Status**: `%s`\n", status))
	b.WriteString("- Drafted by Garuda from the indexed code. Nothing here applies until a person approves it.\n\n")
	if len(rules) == 0 {
		b.WriteString("No rules drafted yet.\n")
		return b.String()
	}
	b.WriteString("## Rules\n\n")
	for _, r := range rules {
		app := "PENDING_HUMAN_REVIEW"
		if r.HumanApproved {
			app = "APPROVED"
		}
		b.WriteString(fmt.Sprintf("### `%s` — [%s] (%s · %s)\n", r.RuleID, r.CriticalityTier, r.Category, app))
		b.WriteString(fmt.Sprintf("- **Based on**: %s\n", r.InferredFrom))
		b.WriteString(fmt.Sprintf("- **Rule**: %s\n", r.Statement))
		b.WriteString(fmt.Sprintf("- **Why**: %s\n\n", r.BlastRadiusNote))
	}
	return b.String()
}

func rulebookPolicyDir() string {
	if path := strings.TrimSpace(os.Getenv("GARUDA_POLICY_DIR")); path != "" {
		return path
	}
	return filepath.Join(resolveRepoRoot(), "policies")
}

// applyApprovedRulebook consults the scoped registry; a file alone is historical evidence.
func applyApprovedRulebook(ctx context.Context, pgStore *store.PostgresStore, tenantID, workspaceID uuid.UUID, rulebook *SynthesizedRulebookDTO) {
	if pgStore == nil || pgStore.Pool() == nil || workspaceID == uuid.Nil {
		return
	}
	a, stale, err := policy.CurrentRulebookApproval(ctx, pgStore.Pool(), tenantID, workspaceID, rulebookPolicyDir())
	if err != nil || stale {
		rulebook.Status = "DRAFT_AWAITING_HUMAN_APPROVAL"
		return
	}
	if a == nil {
		return
	}
	rulebook.Status = "APPROVED_BASE_RULEBOOK"
	rulebook.VersionTag = "approved"
	rulebook.MarkdownContent = a.Content
	rulebook.MerkleHash = a.Digest
	rulebook.ApprovedBy = a.Approver
	rulebook.ApprovedAt = a.ApprovedAt.UTC().Format(time.RFC3339)
}

// buildHumanDecisionHubPayload assembles the Data & Logic Audit payload. It
// reports only what was measured in the indexed code or recorded by a person:
// competing formulas and cross-team number checks appear once someone runs
// them (garuda audit logic / garuda audit data-logic, or the MCP tools), never
// as built-in examples.
func (s *Server) buildHumanDecisionHubPayload(ctx context.Context, pgStore *store.PostgresStore, tenantID, workspaceID uuid.UUID, workspaceName, activeTeam string) HumanDecisionHubResponse {
	if workspaceName == "" {
		workspaceName = "default"
	}
	if activeTeam == "" {
		activeTeam = "ops"
	}
	now := time.Now().UTC().Format(time.RFC3339)

	hasCode, _ := workspaceHasIndexedCode(ctx, pgStore, tenantID, workspaceID)
	if !hasCode {
		emptyMd := "# No repositories indexed yet\n\nIndex a repository in workspace `" + workspaceName + "` (with **Index Repo URL** or `garuda analyze`) to draft a base rulebook from its code.\n"
		return HumanDecisionHubResponse{
			Workspace:           workspaceName,
			ActiveTeamRole:      strings.ToLower(activeTeam),
			GovernancePrinciple: "Index a repository in this workspace to see how far changes reach and which code needs a person's review.",
			CriticalityTiers:    []SurfaceCriticalityTierDTO{},
			LogicGroups:         []LogicDisambiguationGroupDTO{},
			FinancialAudits:     []FinancialAuditDiscrepancyDTO{},
			SynthesizedRulebook: SynthesizedRulebookDTO{
				ID:              "rulebook-empty-" + workspaceName,
				Workspace:       workspaceName,
				VersionTag:      "unindexed",
				Status:          "AWAITING_REPO_INDEX",
				Title:           "Base rulebook (no repositories indexed yet)",
				Summary:         "Index a repository in this workspace to draft a base rulebook.",
				MarkdownContent: emptyMd,
				Rules:           []SynthesizedRuleItemDTO{},
				UpdatedAt:       now,
			},
			UpdatedAt: now,
		}
	}

	tiers := liveCriticalityTiers(ctx, pgStore, workspaceID)
	rulebook := rulebookFromTiers(workspaceName, tiers)
	applyApprovedRulebook(ctx, pgStore, tenantID, workspaceID, &rulebook)

	return HumanDecisionHubResponse{
		Workspace:           workspaceName,
		ActiveTeamRole:      strings.ToLower(activeTeam),
		GovernancePrinciple: "Garuda shows how far a change reaches and which code is most depended on, so a person makes the call instead of an AI guessing.",
		CriticalityTiers:    tiers,
		LogicGroups:         []LogicDisambiguationGroupDTO{},
		FinancialAudits:     []FinancialAuditDiscrepancyDTO{},
		SynthesizedRulebook: rulebook,
		UpdatedAt:           now,
	}
}

// HandleDashboardLogicWeights serves GET /api/v1/dashboard/logic-weights
func (s *Server) HandleDashboardLogicWeights(w http.ResponseWriter, r *http.Request) {
	applySecurityHeaders(w)
	ctx := r.Context()
	team := strings.TrimSpace(r.URL.Query().Get("team"))
	if team == "" {
		team = "ops"
	}
	wsName := strings.TrimSpace(r.URL.Query().Get("workspace"))
	pgStore, _ := s.store.(*store.PostgresStore)
	var tenantID, workspaceID uuid.UUID
	approverLabel := ""
	if pgStore != nil {
		if scope, err := workspaceScopeFromRequest(ctx, r, pgStore); err == nil {
			if !scope.IsTenantOwner && scope.AccountType == "team_member" {
				writeJSONError(w, http.StatusForbidden, "Tenant Owner authority required to approve or freeze organization-wide formula weights", map[string]any{"role": scope.WorkspaceRole})
				return
			}
			tenantID = scope.TenantID
			workspaceID = scope.WorkspaceID
			wsName = scope.WorkspaceName
			approverLabel = fmt.Sprintf("%s <%s>", scope.UserFullName, scope.UserEmail)
		}
	}
	if approverLabel == "" {
		approverLabel = fmt.Sprintf("Verified Owner (%s team)", strings.ToUpper(team))
	}
	payload := s.buildHumanDecisionHubPayload(ctx, pgStore, tenantID, workspaceID, wsName, team)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(payload)
}

// LogicDecisionRequest records a human developer's decision on a competing formula or criticality tier.
type LogicDecisionRequest struct {
	Workspace        string  `json:"workspace"`
	TeamRole         string  `json:"team_role"`
	VariantID        string  `json:"variant_id"`
	DecisionAction   string  `json:"decision_action"` // APPROVE_VARIANT | FREEZE_SEVERE | SET_CUSTOM_WEIGHT
	CustomWeight     float64 `json:"custom_weight,omitempty"`
	StakeholderNotes string  `json:"stakeholder_notes,omitempty"`
}

// HandleDashboardLogicDecision serves POST /api/v1/dashboard/logic-weights/decide
func (s *Server) HandleDashboardLogicDecision(w http.ResponseWriter, r *http.Request) {
	applySecurityHeaders(w)
	ctx := r.Context()
	var req LogicDecisionRequest
	_ = json.NewDecoder(r.Body).Decode(&req)

	team := req.TeamRole
	if team == "" {
		team = "ops"
	}
	wsName := req.Workspace
	if wsName == "" {
		wsName = "default"
	}
	pgStore, _ := s.store.(*store.PostgresStore)
	var tenantID, workspaceID uuid.UUID
	approverLabel := ""
	if pgStore != nil {
		if scope, err := workspaceScopeFromRequest(ctx, r, pgStore); err == nil {
			tenantID = scope.TenantID
			workspaceID = scope.WorkspaceID
			wsName = scope.WorkspaceName
			approverLabel = fmt.Sprintf("%s <%s>", scope.UserFullName, scope.UserEmail)
		}
	}
	if approverLabel == "" {
		approverLabel = fmt.Sprintf("Verified Owner (%s team)", strings.ToUpper(team))
	}

	payload := s.buildHumanDecisionHubPayload(ctx, pgStore, tenantID, workspaceID, wsName, team)
	for gIdx := range payload.LogicGroups {
		for vIdx := range payload.LogicGroups[gIdx].Variants {
			v := &payload.LogicGroups[gIdx].Variants[vIdx]
			if v.VariantID == req.VariantID {
				if req.DecisionAction == "FREEZE_SEVERE" {
					v.HumanDecisionStatus = "FROZEN_SEVERE_DO_NOT_TOUCH"
				} else {
					v.HumanDecisionStatus = "APPROVED_BY_HUMAN"
				}
				if req.CustomWeight > 0 && req.CustomWeight <= 1.0 {
					v.CalculatedWeight = req.CustomWeight
					v.RecommendedChangePct = int(req.CustomWeight * 100)
				}
				v.ApprovedBy = approverLabel
				v.ApprovedAt = time.Now().UTC().Format(time.RFC3339)
			}
		}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":  "human_decision_recorded",
		"Message": fmt.Sprintf("Recorded human decision (%s) for variant %s under %s team context.", req.DecisionAction, req.VariantID, strings.ToUpper(team)),
		"hub":     payload,
	})
}

// HandleDashboardCriticalityTiers serves GET & POST /api/v1/dashboard/criticality-tiers
func (s *Server) HandleDashboardCriticalityTiers(w http.ResponseWriter, r *http.Request) {
	applySecurityHeaders(w)
	tiers := []SurfaceCriticalityTierDTO{}
	if pgStore, ok := s.store.(*store.PostgresStore); ok && pgStore != nil {
		if scope, err := workspaceScopeFromRequest(r.Context(), r, pgStore); err == nil {
			tiers = liveCriticalityTiers(r.Context(), pgStore, scope.WorkspaceID)
		}
	}

	if r.Method == http.MethodPost {
		var incoming SurfaceCriticalityTierDTO
		if err := json.NewDecoder(r.Body).Decode(&incoming); err == nil && incoming.SurfaceName != "" {
			if incoming.ID == "" {
				incoming.ID = "tier-custom-" + fmt.Sprintf("%d", time.Now().Unix())
			}
			if incoming.CriticalityTier == "" {
				incoming.CriticalityTier = "HIGH_SEVERE"
			}
			if incoming.HumanPolicyAction == "" {
				switch incoming.CriticalityTier {
				case "HIGH_SEVERE":
					incoming.HumanPolicyAction = "HUMAN_FREEZE_DO_NOT_TOUCH"
				case "MEDIUM":
					incoming.HumanPolicyAction = "HUMAN_TRADE_OFF_REVIEW"
				default:
					incoming.HumanPolicyAction = "ALLOW_WITH_INFO"
				}
			}
			incoming.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
			tiers = append([]SurfaceCriticalityTierDTO{incoming}, tiers...)
		}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":            "ok",
		"criticality_tiers": tiers,
	})
}

// FinancialReconcileRequest allows a user to run a live financial discrepancy check or mark an item reconciled.
type FinancialReconcileRequest struct {
	Workspace      string  `json:"workspace"`
	AuditID        string  `json:"audit_id,omitempty"`
	MetricName     string  `json:"metric_name,omitempty"`
	TeamAName      string  `json:"team_a_name,omitempty"`
	TeamAValueCr   float64 `json:"team_a_value_cr,omitempty"`
	TeamBName      string  `json:"team_b_name,omitempty"`
	TeamBValueCr   float64 `json:"team_b_value_cr,omitempty"`
	ResolutionNote string  `json:"resolution_note,omitempty"`
}

// HandleDashboardFinancialAudit serves GET & POST /api/v1/dashboard/financial-audit
func (s *Server) HandleDashboardFinancialAudit(w http.ResponseWriter, r *http.Request) {
	applySecurityHeaders(w)
	audits := []FinancialAuditDiscrepancyDTO{}

	if r.Method == http.MethodPost {
		if pgStore, ok := s.store.(*store.PostgresStore); ok && pgStore != nil {
			if scope, err := workspaceScopeFromRequest(r.Context(), r, pgStore); err == nil {
				if !scope.IsTenantOwner && scope.AccountType == "team_member" {
					writeJSONError(w, http.StatusForbidden, "Tenant Owner authority required to reconcile organization-wide data & logic audits", map[string]any{"role": scope.WorkspaceRole})
					return
				}
			}
		}
		var req FinancialReconcileRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err == nil {
			if req.AuditID != "" {
				for i := range audits {
					if audits[i].ID == req.AuditID {
						audits[i].AuditStatus = "RECONCILED_BY_HUMAN"
						audits[i].ReconciledBy = "Human Auditor / Finance Lead"
						audits[i].ReconciledAt = time.Now().UTC().Format(time.RFC3339)
					}
				}
			} else if req.MetricName != "" && req.TeamAValueCr > 0 && req.TeamBValueCr > 0 {
				ratio := req.TeamAValueCr / req.TeamBValueCr
				if ratio < 1.0 {
					ratio = req.TeamBValueCr / req.TeamAValueCr
				}
				sev := "MEDIUM"
				if ratio >= 2.0 || (req.TeamAValueCr-req.TeamBValueCr) >= 5.0 || (req.TeamBValueCr-req.TeamAValueCr) >= 5.0 {
					sev = "HIGH_SEVERE"
				}
				customAudit := FinancialAuditDiscrepancyDTO{
					ID:                  fmt.Sprintf("fin-audit-manual-%d", time.Now().Unix()),
					MetricName:          req.MetricName,
					TeamAName:           req.TeamAName,
					TeamAValueRaw:       req.TeamAValueCr * 1e7,
					TeamAValueFormatted: fmt.Sprintf("%.2f Crore INR", req.TeamAValueCr),
					TeamBName:           req.TeamBName,
					TeamBValueRaw:       req.TeamBValueCr * 1e7,
					TeamBValueFormatted: fmt.Sprintf("%.2f Crore INR", req.TeamBValueCr),
					VarianceRatio:       ratio,
					DiscrepancyType:     fmt.Sprintf("%.2fx difference between the two reported numbers", ratio),
					RootCauseASTTrace:   fmt.Sprintf("Manual check: %s reported %.2f Crore and %s reported %.2f Crore (%.2fx apart). These are the numbers you entered; Garuda has not traced which code produced them. Run `garuda audit data-logic` with the source symbols to trace them.", req.TeamAName, req.TeamAValueCr, req.TeamBName, req.TeamBValueCr, ratio),
					SeverityTier:        sev,
					AuditStatus:         "FLAGGED_FOR_HUMAN_AUDIT",
				}
				audits = append([]FinancialAuditDiscrepancyDTO{customAudit}, audits...)
			}
		}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":           "ok",
		"financial_audits": audits,
	})
}

// RulebookApprovalRequest allows the stakeholder to edit and approve the synthesized base rulebook.
type RulebookApprovalRequest struct {
	Workspace       string                   `json:"workspace"`
	Title           string                   `json:"title,omitempty"`
	MarkdownContent string                   `json:"markdown_content,omitempty"`
	ApprovedBy      string                   `json:"approved_by,omitempty"`
	Rules           []SynthesizedRuleItemDTO `json:"rules,omitempty"`
}

// HandleDashboardRulebook serves GET /api/v1/dashboard/rulebook-draft and POST /api/v1/dashboard/rulebook-approve
func (s *Server) HandleDashboardRulebook(w http.ResponseWriter, r *http.Request) {
	applySecurityHeaders(w)
	wsName := strings.TrimSpace(r.URL.Query().Get("workspace"))
	if wsName == "" {
		wsName = "default"
	}
	var tenantID, workspaceID uuid.UUID
	if pgStore, ok := s.store.(*store.PostgresStore); ok && pgStore != nil {
		if scope, err := workspaceScopeFromRequest(r.Context(), r, pgStore); err == nil {
			tenantID = scope.TenantID
			workspaceID = scope.WorkspaceID
			wsName = scope.WorkspaceName
		}
	}
	var tiers []SurfaceCriticalityTierDTO
	if pgStore, ok := s.store.(*store.PostgresStore); ok && pgStore != nil {
		tiers = liveCriticalityTiers(r.Context(), pgStore, workspaceID)
	}
	rb := rulebookFromTiers(wsName, tiers)
	approvedPath := filepath.Join(durableTenantStorageDir(tenantID, workspaceID, "rulebooks"), "APPROVED_BASE_RULEBOOK.md")

	pgStore, _ := s.store.(*store.PostgresStore)
	if r.Method == http.MethodPost {
		if pgStore == nil || pgStore.Pool() == nil || workspaceID == uuid.Nil || tenantID == uuid.Nil {
			s.RespondWithError(w, http.StatusBadRequest, "a scoped workspace is required")
			return
		}
		signedInUser := ""
		if pgStore, ok := s.store.(*store.PostgresStore); ok && pgStore != nil {
			if scope, err := workspaceScopeFromRequest(r.Context(), r, pgStore); err == nil {
				if !scope.IsTenantOwner && scope.AccountType == "team_member" {
					writeJSONError(w, http.StatusForbidden, "Tenant Owner authority required to approve and seal the Base Rulebook", map[string]any{"role": scope.WorkspaceRole})
					return
				}
				signedInUser = strings.TrimSpace(fmt.Sprintf("%s <%s>", scope.UserFullName, scope.UserEmail))
			}
		}
		var req RulebookApprovalRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req.Workspace != "" && req.Workspace != wsName {
			s.RespondWithError(w, http.StatusBadRequest, "approval workspace does not match request scope")
			return
		}
		if req.Title != "" {
			rb.Title = req.Title
		}
		if len(req.Rules) > 0 {
			rb.Rules = req.Rules
		}
		approver := strings.TrimSpace(req.ApprovedBy)
		if approver == "" {
			approver = signedInUser
		}
		rb.Status = "APPROVED_BASE_RULEBOOK"
		rb.VersionTag = "approved"
		rb.ApprovedBy = approver
		rb.ApprovedAt = time.Now().UTC().Format(time.RFC3339)

		if strings.TrimSpace(req.MarkdownContent) != "" {
			rb.MarkdownContent = req.MarkdownContent
		} else {
			rb.MarkdownContent = buildRulebookMarkdown(wsName, rb.Status, rb.Rules)
		}
		fingerprint, _, _, err := policy.EffectivePolicyFingerprint(r.Context(), pgStore.Pool(), tenantID, workspaceID, rulebookPolicyDir())
		if err != nil {
			s.RespondWithError(w, http.StatusConflict, "effective policies unavailable")
			return
		}
		rb.MarkdownContent += fmt.Sprintf("\n- **Policy Set Fingerprint**: %s\n", fingerprint)
		sum := sha256.Sum256([]byte(rb.MarkdownContent))
		rb.MerkleHash = hex.EncodeToString(sum[:])

		approvedAt, _ := time.Parse(time.RFC3339, rb.ApprovedAt)
		if err := policy.SaveRulebookApproval(r.Context(), pgStore.Pool(), tenantID, workspaceID, policy.RulebookApproval{
			Title: rb.Title, Content: rb.MarkdownContent, Approver: approver, Digest: rb.MerkleHash,
			Fingerprint: fingerprint, ApprovedAt: approvedAt,
		}); err != nil {
			s.RespondWithError(w, http.StatusInternalServerError, "could not record scoped approval")
			return
		}
		_ = os.MkdirAll(filepath.Dir(approvedPath), 0700)
		_ = os.WriteFile(approvedPath, []byte(rb.MarkdownContent), 0600)
		if pgStore, ok := s.store.(*store.PostgresStore); ok && pgStore != nil && pgStore.Pool() != nil && workspaceID != uuid.Nil {
			_, _ = pgStore.Pool().Exec(r.Context(), `
				INSERT INTO workspace_documents (id, tenant_id, workspace_id, workspace_name, title, doc_type, path, content, sha256_hash, status)
				VALUES ($1, $2, $3, $4, $5, 'RULEBOOK', '.garuda/APPROVED_BASE_RULEBOOK.md', $6, $7, 'APPROVED')
				ON CONFLICT (tenant_id, workspace_id, path) DO UPDATE
				SET title = EXCLUDED.title, content = EXCLUDED.content, sha256_hash = EXCLUDED.sha256_hash, status = 'APPROVED', updated_at = NOW()
			`, uuid.New(), tenantID, workspaceID, wsName, rb.Title, rb.MarkdownContent, rb.MerkleHash)
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status":   "approved",
			"message":  "Base Rulebook approved and persisted to .garuda/APPROVED_BASE_RULEBOOK.md",
			"rulebook": rb,
		})
		return
	}

	applyApprovedRulebook(r.Context(), pgStore, tenantID, workspaceID, &rb)

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(rb)
}

// HandleDashboardRepoIngest handles POST /api/v1/dashboard/repo-ingest.
// Allows a user to paste any GitHub/Git repository URL (e.g. https://github.com/myshra777-ai/garuda)
// or local repository path directly in the Web Dashboard without using the CLI.
// Clones/pulls the repository into ~/.garuda/repos/<slug>, runs `garuda analyze --save`
// and `garuda talon init`, and returns the updated workspace topology summary.
func (s *Server) HandleDashboardRepoIngest(w http.ResponseWriter, r *http.Request) {
	// Cloning and indexing a large repository takes minutes; the server's
	// default write timeout would drop the response while indexing still runs.
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(30 * time.Minute))
	ctx := r.Context()
	wsName := strings.TrimSpace(r.URL.Query().Get("workspace"))
	pgStore, _ := s.store.(*store.PostgresStore)
	var tenantID, workspaceID uuid.UUID
	if pgStore != nil {
		if scope, err := workspaceScopeFromRequest(ctx, r, pgStore); err == nil {
			tenantID = scope.TenantID
			workspaceID = scope.WorkspaceID
			wsName = scope.WorkspaceName
		}
	}

	var body struct {
		RepoURL     string `json:"repo_url"`
		Workspace   string `json:"workspace"`
		Description string `json:"description"`
		Branch      string `json:"branch"`
		CreateOnly  bool   `json:"create_only"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)

	repoURL := strings.TrimSpace(body.RepoURL)
	if repoURL == "" {
		repoURL = strings.TrimSpace(r.URL.Query().Get("repo_url"))
	}
	if strings.TrimSpace(body.Workspace) != "" {
		wsName = strings.TrimSpace(body.Workspace)
	}
	if wsName == "" {
		wsName = "default"
	}

	// Ensure the target workspace and workspace_members rows exist in PostgreSQL
	// so the user can immediately switch to it in the Dashboard Workspace Picker.
	if pgStore != nil && pgStore.Pool() != nil {
		if tenantID == uuid.Nil {
			// A new workspace name has no scope yet. Create it in the signed-in
			// user's own tenant; only a request with no session (local tooling)
			// falls back to the default CLI tenant.
			if sess, ok := SessionFromContext(ctx); ok && sess.UserID != "" {
				var primary *uuid.UUID
				if err := pgStore.Pool().QueryRow(ctx, `SELECT primary_tenant_id FROM users WHERE id = $1`, sess.UserID).Scan(&primary); err != nil || primary == nil || *primary == uuid.Nil {
					writeJSONError(w, http.StatusForbidden, "your account has no tenant to create workspace "+wsName+" in", nil)
					return
				}
				tenantID = *primary
			} else {
				tenantID = uuid.MustParse("00000000-0000-0000-0000-000000000001")
			}
		}
		_, _ = pgStore.Pool().Exec(ctx, `
			INSERT INTO tenants (id, name) VALUES ($1, $2) ON CONFLICT (id) DO NOTHING
		`, tenantID, "tenant-"+tenantID.String()[:8])
		wsDesc := strings.TrimSpace(body.Description)
		if wsDesc == "" {
			wsDesc = "Workspace created via Garuda Dashboard"
		}
		derivedID := uuid.NewSHA1(uuid.NameSpaceOID, []byte(tenantID.String()+":workspace:"+strings.ToLower(wsName)))
		_ = pgStore.Pool().QueryRow(ctx, `
			INSERT INTO workspaces (id, tenant_id, name, root_path, is_go_work, description)
			VALUES ($1, $2, $3, '.', false, $4)
			ON CONFLICT (tenant_id, name) DO UPDATE SET updated_at = NOW()
			RETURNING id
		`, derivedID, tenantID, wsName, wsDesc).Scan(&workspaceID)
		if workspaceID == uuid.Nil {
			workspaceID = derivedID
		}
		if sess, ok := SessionFromContext(ctx); ok && sess.UserID != "" {
			_, _ = pgStore.Pool().Exec(ctx, `
				INSERT INTO workspace_members (user_id, workspace_id, role, created_at)
				VALUES ($1, $2, 'owner', NOW())
				ON CONFLICT (user_id, workspace_id) DO NOTHING
			`, sess.UserID, workspaceID)
		}
		// Only add members whose primary_tenant_id matches this tenant
		_, _ = pgStore.Pool().Exec(ctx, `
			INSERT INTO workspace_members (user_id, workspace_id, role, created_at)
			SELECT tm.user_id, $1, CASE WHEN tm.role IN ('owner', 'admin') THEN 'owner' ELSE 'member' END, NOW()
			  FROM tenant_members tm
			  JOIN users u ON u.id = tm.user_id
			 WHERE tm.tenant_id = $2
			   AND (u.primary_tenant_id = $2 OR u.account_type = 'team_member')
			ON CONFLICT (user_id, workspace_id) DO NOTHING
		`, workspaceID, tenantID)
	}

	if repoURL == "" || body.CreateOnly {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"status":                "created",
			"workspace":             wsName,
			"workspace_id":          workspaceID.String(),
			"repositories_indexed":  0,
			"entities_indexed":      0,
			"packages_indexed":      0,
			"relationships_indexed": 0,
			"indexed_at":            time.Now().UTC().Format(time.RFC3339),
		})
		return
	}

	homeDir, _ := os.UserHomeDir()
	if homeDir == "" {
		homeDir = "/tmp"
	}
	reposBaseDir := filepath.Join(homeDir, ".garuda", "repos")
	_ = os.MkdirAll(reposBaseDir, 0755)

	targetPath := ""
	repoSlug := "repo"
	isRemote := strings.HasPrefix(repoURL, "http://") || strings.HasPrefix(repoURL, "https://") || strings.HasPrefix(repoURL, "git@")

	if !isRemote {
		expanded := repoURL
		if strings.HasPrefix(expanded, "~/") {
			expanded = filepath.Join(homeDir, strings.TrimPrefix(expanded, "~/"))
		}
		if st, err := os.Stat(expanded); err == nil && st.IsDir() {
			targetPath = expanded
			repoSlug = filepath.Base(expanded)
		}
	}

	if targetPath == "" {
		cleanedURL := strings.TrimSuffix(strings.TrimSuffix(repoURL, "/"), ".git")
		parts := strings.Split(cleanedURL, "/")
		if len(parts) >= 2 {
			repoSlug = parts[len(parts)-2] + "-" + parts[len(parts)-1]
		} else if len(parts) == 1 && parts[0] != "" {
			repoSlug = parts[0]
		}
		repoSlug = strings.Map(func(r rune) rune {
			if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
				return r
			}
			return '-'
		}, repoSlug)
		if repoSlug == "" {
			repoSlug = "ingested-repo"
		}

		absBase, bErr := filepath.Abs(reposBaseDir)
		cleanSlug := filepath.Base(filepath.Clean(repoSlug))
		if bErr != nil || cleanSlug == "." || cleanSlug == ".." || cleanSlug == string(filepath.Separator) || strings.Contains(cleanSlug, "..") {
			writeJSONError(w, http.StatusBadRequest, "invalid repository slug", nil)
			return
		}
		cloneDest := filepath.Clean(filepath.Join(absBase, cleanSlug))
		if !strings.HasPrefix(cloneDest, absBase+string(filepath.Separator)) {
			writeJSONError(w, http.StatusBadRequest, "invalid repository destination path", nil)
			return
		}
		if _, err := os.Stat(filepath.Join(cloneDest, ".git")); err == nil {
			if _, shErr := os.Stat(filepath.Join(cloneDest, ".git", "shallow")); shErr == nil {
				unsh := exec.CommandContext(ctx, "git", "fetch", "--unshallow", "--filter=blob:none")
				unsh.Dir = cloneDest
				if unsh.Run() != nil {
					fb := exec.CommandContext(ctx, "git", "fetch", "--unshallow")
					fb.Dir = cloneDest
					_ = fb.Run()
				}
			}
			pullCmd := exec.CommandContext(ctx, "git", "pull", "--ff-only")
			pullCmd.Dir = cloneDest
			_ = pullCmd.Run()
			targetPath = cloneDest
		} else {
			cloneArgs := []string{"clone", "--filter=blob:none"}
			if strings.TrimSpace(body.Branch) != "" {
				cloneArgs = append(cloneArgs, "--branch", strings.TrimSpace(body.Branch))
			}
			cloneArgs = append(cloneArgs, repoURL, cloneDest)
			cloneCmd := exec.CommandContext(ctx, "git", cloneArgs...)
			if out, err := cloneCmd.CombinedOutput(); err == nil {
				targetPath = cloneDest
			} else {
				writeJSONError(w, http.StatusUnprocessableEntity, "could not clone "+repoURL+": "+lastLines(string(out), 3), nil)
				return
			}
		}
	}
	if targetPath == "" {
		writeJSONError(w, http.StatusUnprocessableEntity, "no folder or repository found at "+repoURL, nil)
		return
	}

	// Locate the garuda CLI binary to run deterministic AST indexing & Talon contract compilation
	garudaBin := "./bin/garuda"
	if exe, err := os.Executable(); err == nil {
		cand := filepath.Join(filepath.Dir(exe), "garuda")
		if _, stErr := os.Stat(cand); stErr == nil {
			garudaBin = cand
		}
	}

	analyzeStatus := "indexed"
	cmd := exec.CommandContext(ctx, garudaBin, "analyze", targetPath, "--workspace", wsName, "--save")
	// The indexer writes in long batches; it must not inherit the API
	// server's per-statement timeout for dashboard reads.
	env := make([]string, 0, len(os.Environ())+1)
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "GARUDA_STATEMENT_TIMEOUT=") {
			env = append(env, kv)
		}
	}
	cmd.Env = append(env, "GARUDA_TENANT_ID="+tenantID.String())
	outBytes, analyzeErr := cmd.CombinedOutput()
	analyzeOutput := string(outBytes)
	if analyzeErr != nil {
		writeJSONError(w, http.StatusInternalServerError, "indexing failed: "+lastLines(analyzeOutput, 3), map[string]any{"cli_output": analyzeOutput})
		return
	}
	// Indexing only reads the repository. It does not run `talon init`, which
	// rewrites AGENTS.md and CLAUDE.md and installs Git hooks: that would change
	// the code being scanned and mix Garuda's contract into the repository's own
	// rules. Hooks are installed only when someone clicks Install hooks.

	var entitiesCount, packagesCount, relsCount, reposCount int
	counted := false
	if pg, ok := s.store.(*store.PostgresStore); ok && pg != nil && pg.Pool() != nil {
		if workspaceID == uuid.Nil {
			workspaceID, _ = store.ResolveWorkspaceID(ctx, pg.Pool(), tenantID, wsName)
		}
		if workspaceID != uuid.Nil {
			_ = pg.Pool().QueryRow(ctx, `SELECT COUNT(*)::int FROM repositories WHERE workspace_id = $1`, workspaceID).Scan(&reposCount)
			_ = pg.Pool().QueryRow(ctx, `SELECT COUNT(*) FILTER (WHERE kind != 'external')::int, COUNT(DISTINCT package) FILTER (WHERE kind != 'external')::int FROM entities WHERE workspace_id = $1`, workspaceID).Scan(&entitiesCount, &packagesCount)
			_ = pg.Pool().QueryRow(ctx, `SELECT COUNT(*)::int FROM claims WHERE workspace_id = $1`, workspaceID).Scan(&relsCount)
			counted = true
		}
	}

	if counted && entitiesCount == 0 {
		// The analyzer exited cleanly but nothing is in the workspace: report
		// it as a failure rather than a successful scan of an empty repository.
		writeJSONError(w, http.StatusUnprocessableEntity, "indexing saved no code: "+lastLines(analyzeOutput, 3), map[string]any{"cli_output": analyzeOutput})
		return
	}

	// Take in the repository's own rules (agent instruction files and
	// decision records) so the Docs & Rules graph and the rule checks are
	// filled without a separate upload. Read-only: nothing in the clone changes.
	docsIngested, rulesExtracted := 0, 0
	var docCov docCoverage
	if pg, ok := s.store.(*store.PostgresStore); ok {
		docsIngested, rulesExtracted, docCov = ingestRepoRuleDocs(ctx, pg, tenantID, workspaceID, wsName, targetPath)
		if pg != nil && pg.Pool() != nil && workspaceID != uuid.Nil {
			var persistedDocs, persistedRules int
			if qErr := pg.Pool().QueryRow(ctx, `
				SELECT COUNT(DISTINCT document_path)::int,
				       COUNT(*) FILTER (WHERE NULLIF(TRIM(COALESCE(object, '')), '') IS NOT NULL)::int
				FROM document_claims
				WHERE workspace_id = $1
			`, workspaceID).Scan(&persistedDocs, &persistedRules); qErr == nil && persistedDocs > 0 {
				docsIngested = persistedDocs
				rulesExtracted = persistedRules
			}
		}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"status":                analyzeStatus,
		"workspace":             wsName,
		"repo_url":              repoURL,
		"repo_slug":             repoSlug,
		"local_path":            targetPath,
		"repositories_indexed":  reposCount,
		"entities_indexed":      entitiesCount,
		"packages_indexed":      packagesCount,
		"relationships_indexed": relsCount,
		"documents_ingested":    docsIngested,
		"rules_extracted":       rulesExtracted,
		"document_coverage":     docCov,
		"build":                 buildinfo.Get(),
		"cli_output":            analyzeOutput,
		"indexed_at":            time.Now().UTC().Format(time.RFC3339),
	})
}

// lastLines returns the last n non-empty lines of s, for short error messages.
func lastLines(s string, n int) string {
	var lines []string
	for _, l := range strings.Split(strings.TrimSpace(s), "\n") {
		if strings.TrimSpace(l) != "" {
			lines = append(lines, strings.TrimSpace(l))
		}
	}
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	if len(lines) == 0 {
		return "no output"
	}
	return strings.Join(lines, " · ")
}
