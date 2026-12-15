// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

// Package talon implements the Garuda Talon Active Execution Harness.
package talon

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/myshra777-ai/garuda/internal/analyzer"
	"github.com/myshra777-ai/garuda/internal/diff"
	"github.com/myshra777-ai/garuda/internal/impact"
	"github.com/myshra777-ai/garuda/internal/knowledge"
	"github.com/myshra777-ai/garuda/internal/policy"
	"github.com/myshra777-ai/garuda/internal/store"
)

type ADRGuardrail struct {
	VerificationRevision string `json:"verification_graph_revision,omitempty"`
	Provenance           string `json:"provenance"`
	RecordedStatus       string `json:"recorded_status"`
	Document             string `json:"document"`
	Section              string `json:"section,omitempty"`
	Subject              string `json:"subject"`
	Modality             string `json:"modality"`
	Predicate            string `json:"predicate"`
	Object               string `json:"object"`
	Status               string `json:"status"`
	Reason               string `json:"reason,omitempty"`
}

type PolicyGuardrail struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Decision    string   `json:"decision"`
	Reason      string   `json:"reason"`
	Predicates  []string `json:"predicates"`
	ScopeDomain string   `json:"scope_domain,omitempty"`
}

type HubSummary struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Kind         string `json:"kind"`
	Package      string `json:"package"`
	FilePath     string `json:"file_path"`
	InboundEdges int    `json:"inbound_edges"`
}

type MatrixTargetVerdict struct {
	TargetPlatform          string   `json:"target_platform"`
	CGOEnabled              bool     `json:"cgo_enabled"`
	BuildTags               []string `json:"build_tags"`
	ActiveFilesCount        int      `json:"active_files_count"`
	SkippedByBuildTagsCount int      `json:"skipped_by_build_tags_count"`
	SkippedFilesSample      []string `json:"skipped_files_sample,omitempty"`
	EntitiesCount           int      `json:"entities_count"`
	EdgesCount              int      `json:"edges_count"`
	GraphFingerprint        string   `json:"graph_fingerprint"`
	ReceiptHash             string   `json:"receipt_hash"`
	Outcome                 string   `json:"outcome"`
	ReproduceCommand        string   `json:"reproduce_command"`
}

type WorkspaceContract struct {
	Freshness        string                 `json:"freshness"`
	FreshnessReason  string                 `json:"freshness_reason,omitempty"`
	RepositoryID     string                 `json:"repository_id,omitempty"`
	GraphRevisionID  string                 `json:"graph_revision_id,omitempty"`
	SourceDigest     string                 `json:"source_digest,omitempty"`
	EvidenceIdentity string                 `json:"evidence_identity,omitempty"`
	TenantID         string                 `json:"tenant_id,omitempty"`
	WorkspaceName    string                 `json:"workspace_name"`
	WorkspaceID      string                 `json:"workspace_id"`
	CompiledAt       string                 `json:"compiled_at"`
	EntityCount      int                    `json:"entity_count"`
	ClaimCount       int                    `json:"claim_count"`
	ADRGuardrails    []ADRGuardrail         `json:"adr_guardrails"`
	Policies         []PolicyGuardrail      `json:"policies"`
	TopHubs          []HubSummary           `json:"top_hubs"`
	BuildContext     *analyzer.BuildContext `json:"build_context,omitempty"`
	Markdown         string                 `json:"markdown"`
	MetadataWarnings []string               `json:"metadata_warnings,omitempty"`
}

func resolveTalonPolicyDir(policyDir string) string {
	if strings.TrimSpace(policyDir) != "" {
		if abs, err := filepath.Abs(strings.TrimSpace(policyDir)); err == nil {
			return abs
		}
		return strings.TrimSpace(policyDir)
	}
	candidates := []string{}
	if envDir := strings.TrimSpace(os.Getenv("GARUDA_POLICY_DIR")); envDir != "" {
		candidates = append(candidates, envDir)
	}
	if envRoot := strings.TrimSpace(os.Getenv("GARUDA_REPO_ROOT")); envRoot != "" {
		candidates = append(candidates, filepath.Join(envRoot, "policies"))
	}
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(exeDir, "policies"),
			filepath.Join(filepath.Dir(exeDir), "policies"),
		)
	}
	candidates = append(candidates, "./policies", "../policies")
	for _, cand := range candidates {
		if st, err := os.Stat(cand); err == nil && st.IsDir() {
			if abs, aErr := filepath.Abs(cand); aErr == nil {
				return abs
			}
			return cand
		}
	}
	return policyDir
}

// SelectPolicySource distinguishes a configured path from an optional repository default.
func SelectPolicySource(repoDir, explicit string) string {
	if explicit = strings.TrimSpace(explicit); explicit != "" {
		return explicit
	}
	if configured := strings.TrimSpace(os.Getenv("GARUDA_POLICY_DIR")); configured != "" {
		return configured
	}
	candidate := filepath.Join(repoDir, "policies")
	if _, err := os.Stat(candidate); os.IsNotExist(err) {
		return ""
	}
	return candidate
}

func CompileContract(
	ctx context.Context,
	pool *pgxpool.Pool,
	tenantID, workspaceID uuid.UUID,
	workspaceName, policyDir string,
) (*WorkspaceContract, error) {
	policyDir = resolveTalonPolicyDir(policyDir)
	cacheKey := ""
	if !analyzer.CacheDisabled() {
		if stamps, err := computeWorkspaceGovernanceStamps(ctx, pool, tenantID, workspaceID, policyDir); err == nil {
			cacheKey = sha256Hex(stamps.ContractStamp + "|" + workspaceName)
			if cached, ok := loadCachedContract(cacheKey); ok &&
				cached.TenantID == tenantID.String() && cached.WorkspaceID == workspaceID.String() {
				return cached, nil
			}
		}
	}
	c, err := compileContractUncached(ctx, pool, tenantID, workspaceID, workspaceName, policyDir)
	if err != nil {
		return nil, err
	}
	if cacheKey != "" && len(c.MetadataWarnings) == 0 {
		if stamps, err := computeWorkspaceGovernanceStamps(ctx, pool, tenantID, workspaceID, policyDir); err == nil &&
			cacheKey == sha256Hex(stamps.ContractStamp+"|"+workspaceName) {
			storeCachedContract(cacheKey, c)
		}
	}
	return c, nil
}

func compileContractUncached(
	ctx context.Context,
	pool *pgxpool.Pool,
	tenantID, workspaceID uuid.UUID,
	workspaceName, policyDir string,
) (*WorkspaceContract, error) {
	policyDir = resolveTalonPolicyDir(policyDir)
	buildCtx := store.GetLatestRecordedBuildContext(ctx, pool, tenantID, workspaceID)

	c := &WorkspaceContract{
		TenantID:      tenantID.String(),
		WorkspaceName: workspaceName,
		WorkspaceID:   workspaceID.String(),
		CompiledAt:    time.Now().UTC().Format(time.RFC3339),
		ADRGuardrails: make([]ADRGuardrail, 0),
		Policies:      make([]PolicyGuardrail, 0),
		TopHubs:       make([]HubSummary, 0),
		BuildContext:  buildCtx,
	}

	if pool != nil && workspaceID != uuid.Nil {
		if err := pool.QueryRow(ctx, `
			SELECT COUNT(*)::int FROM entities WHERE workspace_id = $1 AND tenant_id = $2 AND kind != 'external'
		`+store.ProductionEntityScopeSQL, workspaceID, tenantID).Scan(&c.EntityCount); err != nil {
			c.MetadataWarnings = append(c.MetadataWarnings, "entity count unavailable")
		}

		if err := pool.QueryRow(ctx, `
			SELECT COUNT(*)::int FROM claims WHERE workspace_id = $1 AND tenant_id = $2
		`, workspaceID, tenantID).Scan(&c.ClaimCount); err != nil {
			c.MetadataWarnings = append(c.MetadataWarnings, "relationship count unavailable")
		}

		rows, err := pool.Query(ctx, `
			SELECT CASE WHEN document_version_id IS NULL THEN 'UNRESOLVED' ELSE 'REPOSITORY_BOUND' END,
			       COALESCE(document_title, 'ADR'), COALESCE(section_title, ''),
			       subject, modality, predicate, object,
			       COALESCE(status, 'UNVERIFIED'), COALESCE(contradiction_reason, ''), COALESCE(verification_graph_revision::text, '')
			FROM document_claims
			WHERE tenant_id = $1 AND workspace_id = $2
			ORDER BY modality DESC, subject ASC, id
		`, tenantID, workspaceID)
		if err != nil {
			return nil, fmt.Errorf("read contract ADR claims: %w", err)
		}
		for rows.Next() {
			var g ADRGuardrail
			if err := rows.Scan(&g.Provenance, &g.Document, &g.Section, &g.Subject, &g.Modality, &g.Predicate, &g.Object, &g.RecordedStatus, &g.Reason, &g.VerificationRevision); err != nil {
				rows.Close()
				return nil, fmt.Errorf("decode contract ADR claim: %w", err)
			}
			g.Status = g.RecordedStatus
			// A stored status has no recorded graph revision attesting it.
			if g.Provenance == "UNRESOLVED" || g.Status == "SUPPORTED" || g.Status == "CONTRADICTED" {
				g.Status = "UNVERIFIED"
			}
			c.ADRGuardrails = append(c.ADRGuardrails, g)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("iterate contract ADR claims: %w", err)
		}

		hRows, err := pool.Query(ctx, `
			SELECT e.id::text, e.name, e.kind, COALESCE(e.package, ''), COALESCE(e.file_path, ''),
			       COUNT(c.id)::int AS inbound
			FROM entities e
			JOIN claims c ON c.to_entity_id = e.id AND c.workspace_id = e.workspace_id`+store.FromProductionCodeSQL("c")+`
			WHERE e.workspace_id = $1
			  AND e.kind NOT IN ('external', 'package', 'file', 'module')`+store.AnchoredEntityScopeSQL("e.file_path", "e.package", "e.workspace_id")+`
			  AND COALESCE(e.file_path, '') !~* '/(tests?|garuda-validation)/'
			  AND COALESCE(e.file_path, '') NOT ILIKE '%_test.go'
			  AND COALESCE(e.package, '') NOT ILIKE 'sqlmodel%'
			  AND COALESCE(e.package, '') NOT ILIKE 'tests.%'`+store.ProductionCodeSQL("e")+`
			GROUP BY e.id, e.name, e.kind, e.package, e.file_path
			ORDER BY inbound DESC, e.name ASC
			LIMIT 10
		`, workspaceID)
		if err == nil {
			for hRows.Next() {
				var h HubSummary
				if hRows.Scan(&h.ID, &h.Name, &h.Kind, &h.Package, &h.FilePath, &h.InboundEdges) == nil {
					if idx := strings.Index(h.FilePath, "/garuda/"); idx >= 0 {
						h.FilePath = h.FilePath[idx+len("/garuda/"):]
					}
					c.TopHubs = append(c.TopHubs, h)
				}
			}
			hRows.Close()
			if hRows.Err() != nil {
				c.MetadataWarnings = append(c.MetadataWarnings, "architectural hubs incomplete")
			}
		} else {
			c.MetadataWarnings = append(c.MetadataWarnings, "architectural hubs unavailable")
		}
	}

	if policyDir != "" {
		if _, err := os.Stat(policyDir); err != nil {
			return nil, fmt.Errorf("compile contract: required policy source %s: %w", policyDir, err)
		}
	}
	activePolicies, _, _, err := policy.LoadRequiredPolicies(ctx, pool, tenantID, workspaceID, policyDir)
	if err != nil {
		return nil, fmt.Errorf("compile contract: %w", err)
	}
	for _, pp := range activePolicies {
		p := pp.Policy
		var preds []string
		for _, w := range p.When {
			preds = append(preds, w.Type)
		}
		c.Policies = append(c.Policies, PolicyGuardrail{
			ID:          p.ID,
			Title:       p.Title,
			Decision:    string(p.Then.Decision),
			Reason:      strings.TrimSpace(p.Then.Reason),
			Predicates:  preds,
			ScopeDomain: p.Scope.Domain,
		})
	}

	c.Markdown = RenderContractMarkdown(c)
	return c, nil
}

func RenderContractMarkdown(c *WorkspaceContract) string {
	var b strings.Builder
	b.WriteString("# GARUDA TALON — ARCHITECTURAL CONTRACT DRAFT\n\n")
	b.WriteString(fmt.Sprintf("- **Workspace**: `%s` (`%s`)\n", c.WorkspaceName, c.WorkspaceID))
	b.WriteString(fmt.Sprintf("- **Graph Scale**: %d AST entities | %d verified edges\n", c.EntityCount, c.ClaimCount))
	for _, warning := range c.MetadataWarnings {
		b.WriteString("- **Metadata**: " + warning + "\n")
	}
	if c.BuildContext != nil {
		b.WriteString(fmt.Sprintf("- **Build Receipt**: `%s`\n", c.BuildContext.SummaryLine()))
		b.WriteString(fmt.Sprintf("- **Reproduce Command**: `%s`\n", c.BuildContext.ReproduceCommand))
	}
	freshness := c.Freshness
	if freshness == "" {
		freshness = "UNVERIFIED"
	}
	b.WriteString(fmt.Sprintf("- **Snapshot freshness**: `%s`\n", freshness))
	if c.FreshnessReason != "" {
		b.WriteString(fmt.Sprintf("- **Freshness detail**: %s\n", c.FreshnessReason))
	}
	b.WriteString("- **Enforcement Protocol**: `FAIL-CLOSED`\n\n")

	b.WriteString("## 1. Mandatory Agent Execution Protocol (Non-Negotiable)\n\n")
	b.WriteString("You are operating inside a **Garuda Talon Enforced Workspace**. Every code change is verified against the AST call graph, ingested Architecture Decision Records (ADRs), and declarative YAML policies before completion:\n\n")
	b.WriteString("1. **BEFORE editing any file or symbol**: Call MCP tool `garuda.talon_pre_edit` with the target file or symbol name to inspect its callers, layer boundaries, and ADR rules.\n")
	b.WriteString("2. **WHILE writing code**: Respect all `MUST` / `MUST_NOT` ADR rules and YAML architectural policies listed below.\n")
	b.WriteString("3. **IMMEDIATELY AFTER editing any file**: Call MCP tool `garuda.talon_verify_edit` to verify 0 net-new policy & ADR violations.\n")
	b.WriteString("4. **ON `BLOCK` VERDICT**: Follow the `self_repair_instructions` in the verdict immediately and re-run `garuda.talon_verify_edit` until `ALLOW` is returned.\n")
	b.WriteString("5. **NO MCP TOOLS?** Run the same checks from a terminal with JSON output: see `.garuda/CLI_CONTRACT.md`.\n\n")

	b.WriteString("## 2. Active Declarative Policy Guardrails\n\n")
	if len(c.Policies) == 0 {
		b.WriteString("- Standard Garuda structural integrity policies apply.\n\n")
	} else {
		for _, p := range c.Policies {
			b.WriteString(fmt.Sprintf("- **`[%s]` %s** (`%s`, predicates: `%s`): %s\n",
				p.Decision, p.Title, p.ID, strings.Join(p.Predicates, ", "), p.Reason))
		}
		b.WriteString("\n")
	}

	b.WriteString("## 3. Ingested ADR & Documentation Claims (`document_claims`)\n\n")
	if len(c.ADRGuardrails) == 0 {
		b.WriteString("- No explicit ADR claims ingested yet.\n\n")
	} else {
		for _, g := range c.ADRGuardrails {
			b.WriteString(fmt.Sprintf("- **`[%s]`** `%s` **%s %s** `%s` *(source: %s, provenance: %s, evidence status: %s)*\n",
				g.Modality, g.Subject, g.Modality, g.Predicate, g.Object, g.Document, g.Provenance, g.Status))
		}
		b.WriteString("\n")
	}

	b.WriteString("## 4. High-Blast-Radius Architectural Hubs\n\n")
	if len(c.TopHubs) == 0 {
		b.WriteString("- Run `./bin/garuda analyze . --save` to populate workspace hub rankings.\n")
	} else {
		for _, h := range c.TopHubs {
			b.WriteString(fmt.Sprintf("- **`%s.%s`** (%s, %d inbound edges) — `%s`\n",
				h.Package, h.Name, h.Kind, h.InboundEdges, h.FilePath))
		}
	}

	return b.String()
}

type InstallSummary struct {
	ContractPath      string `json:"contract_path"`
	CursorRulePath    string `json:"cursor_rule_path"`
	CursorMCPPath     string `json:"cursor_mcp_path"`
	ClaudeMDPath      string `json:"claude_md_path"`
	ClaudeSettings    string `json:"claude_settings_path"`
	AgentsMDPath      string `json:"agents_md_path"`
	WindsurfRulesPath string `json:"windsurf_rules_path"`
	GitPreCommitPath  string `json:"git_pre_commit_path,omitempty"`
	GitCommitMsgPath  string `json:"git_commit_msg_path,omitempty"`
}

func talonExeSuffix() string {
	if runtime.GOOS == "windows" {
		return ".exe"
	}
	return ""
}

func InstallHooks(
	repoRoot, garudaBin, mcpBin, dbURL, workspaceName string,
	contract *WorkspaceContract,
) (*InstallSummary, error) {
	absRoot, err := filepath.Abs(repoRoot)
	if err != nil {
		return nil, err
	}
	ext := talonExeSuffix()
	if garudaBin == "" {
		garudaBin = filepath.Join(absRoot, "bin", "garuda"+ext)
	}
	if mcpBin == "" {
		mcpBin = filepath.Join(absRoot, "bin", "garuda-mcp"+ext)
	}

	contractMD := ""
	if contract != nil && contract.Markdown != "" {
		contractMD = contract.Markdown
	} else {
		contractMD = RenderContractMarkdown(&WorkspaceContract{
			WorkspaceName: workspaceName,
			WorkspaceID:   "auto",
			CompiledAt:    time.Now().UTC().Format(time.RFC3339),
			BuildContext:  analyzer.ResolveBuildContext(absRoot, "go", workspaceName, nil),
		})
	}

	summary := &InstallSummary{}
	garudaDir := filepath.Join(absRoot, ".garuda")
	_ = os.MkdirAll(garudaDir, 0755)
	contractPath := filepath.Join(garudaDir, "TALON_CONTRACT.md")
	if err := os.WriteFile(contractPath, []byte(contractMD), 0644); err != nil {
		return nil, fmt.Errorf("write %s: %w", contractPath, err)
	}
	summary.ContractPath = contractPath
	_ = os.WriteFile(filepath.Join(garudaDir, "CLI_CONTRACT.md"), []byte(RenderCLIContract(workspaceName)), 0644)

	cursorRulesDir := filepath.Join(absRoot, ".cursor", "rules")
	_ = os.MkdirAll(cursorRulesDir, 0755)
	cursorRulePath := filepath.Join(cursorRulesDir, "garuda-talon.mdc")
	cursorMDC := "---\n" +
		"description: Garuda Talon Active Architectural & ADR Enforcement Contract\n" +
		"globs: [\"**/*\"]\n" +
		"alwaysApply: true\n" +
		"---\n\n" +
		contractMD
	_ = os.WriteFile(cursorRulePath, []byte(cursorMDC), 0644)
	summary.CursorRulePath = cursorRulePath

	cursorMCPPath := filepath.Join(absRoot, ".cursor", "mcp.json")
	mcpEnv := map[string]string{
		"DATABASE_URL":         dbURL,
		"GARUDA_WORKSPACE":     workspaceName,
		"GARUDA_TALON_ENFORCE": "true",
		"GARUDA_REPO_ROOT":     absRoot,
	}
	cursorConfig := map[string]interface{}{
		"mcpServers": map[string]interface{}{
			"garuda": map[string]interface{}{
				"command": mcpBin,
				"env":     mcpEnv,
			},
		},
	}
	if cursorData, err := json.MarshalIndent(cursorConfig, "", "  "); err == nil {
		_ = os.WriteFile(cursorMCPPath, cursorData, 0644)
		summary.CursorMCPPath = cursorMCPPath
	}

	claudeDir := filepath.Join(absRoot, ".claude")
	_ = os.MkdirAll(claudeDir, 0755)
	claudeSettingsPath := filepath.Join(claudeDir, "settings.json")
	guardCmd := fmt.Sprintf("\"%s\" talon guard --hook --workspace %s", filepath.ToSlash(garudaBin), workspaceName)
	claudeSettings := map[string]interface{}{
		"hooks": map[string]interface{}{
			"PostToolUse": []map[string]interface{}{
				{
					"matcher": "Edit|Write|MultiEdit",
					"hooks": []map[string]interface{}{
						{
							"type":    "command",
							"command": guardCmd,
						},
					},
				},
			},
		},
	}
	if csData, err := json.MarshalIndent(claudeSettings, "", "  "); err == nil {
		_ = os.WriteFile(claudeSettingsPath, csData, 0644)
		summary.ClaudeSettings = claudeSettingsPath
	}

	claudeMDPath := filepath.Join(absRoot, "CLAUDE.md")
	upsertMarkedSection(claudeMDPath, contractMD)
	summary.ClaudeMDPath = claudeMDPath

	agentsMDPath := filepath.Join(absRoot, "AGENTS.md")
	upsertMarkedSection(agentsMDPath, contractMD)
	summary.AgentsMDPath = agentsMDPath

	windsurfPath := filepath.Join(absRoot, ".windsurfrules")
	upsertMarkedSection(windsurfPath, contractMD)
	summary.WindsurfRulesPath = windsurfPath

	gitHooksDir := filepath.Join(absRoot, ".git", "hooks")
	if st, err := os.Stat(gitHooksDir); err == nil && st.IsDir() {
		slashBin := filepath.ToSlash(garudaBin)
		preCommitPath := filepath.Join(gitHooksDir, "pre-commit")
		preCommitScript := fmt.Sprintf("#!/usr/bin/env bash\n# Garuda Talon Active Pre-Commit Gate\nset -e\nif [ -x %q ] || [ -f %q ]; then\n  %q talon guard --staged --fail-on-block --workspace %q\nfi\n", slashBin, slashBin, slashBin, workspaceName)
		if os.WriteFile(preCommitPath, []byte(preCommitScript), 0755) == nil {
			summary.GitPreCommitPath = preCommitPath
		}

		commitMsgPath := filepath.Join(gitHooksDir, "commit-msg")
		commitMsgScript := "#!/usr/bin/env bash\n" +
			"COMMIT_MSG_FILE=\"$1\"\n" +
			"if [ -f \".garuda/LAST_DECISION.env\" ]; then\n" +
			"  source \".garuda/LAST_DECISION.env\"\n" +
			"  if [ -n \"${GARUDA_LAST_OUTCOME:-}\" ] && ! grep -q \"Garuda-Governance-Outcome:\" \"$COMMIT_MSG_FILE\" 2>/dev/null; then\n" +
			"    echo \"\" >> \"$COMMIT_MSG_FILE\"\n" +
			"    echo \"Garuda-Governance-Outcome: ${GARUDA_LAST_OUTCOME}\" >> \"$COMMIT_MSG_FILE\"\n" +
			"  fi\n" +
			"fi\n"
		if os.WriteFile(commitMsgPath, []byte(commitMsgScript), 0755) == nil {
			summary.GitCommitMsgPath = commitMsgPath
		}
	}

	return summary, nil
}

const (
	talonStartMarker = "<!-- GARUDA-TALON:START -->"
	talonEndMarker   = "<!-- GARUDA-TALON:END -->"
)

func upsertMarkedSection(filePath, sectionContent string) {
	wrapped := talonStartMarker + "\n" + sectionContent + "\n" + talonEndMarker + "\n"
	existingBytes, err := os.ReadFile(filePath)
	if err != nil {
		_ = os.WriteFile(filePath, []byte(wrapped), 0644)
		return
	}
	existing := string(existingBytes)
	sIdx := strings.Index(existing, talonStartMarker)
	eIdx := strings.Index(existing, talonEndMarker)
	if sIdx >= 0 && eIdx > sIdx {
		updated := existing[:sIdx] + wrapped + existing[eIdx+len(talonEndMarker):]
		_ = os.WriteFile(filePath, []byte(strings.TrimLeft(updated, "\n")), 0644)
		return
	}
	updated := strings.TrimRight(existing, "\n") + "\n\n" + wrapped
	_ = os.WriteFile(filePath, []byte(updated), 0644)
}

type PreEditBriefing struct {
	TenantID          string                 `json:"tenant_id"`
	Workspace         string                 `json:"workspace"`
	WorkspaceID       string                 `json:"workspace_id"`
	Target            string                 `json:"target"`
	ScopeFilter       string                 `json:"scope_filter"`
	IncludeFixtures   bool                   `json:"include_fixtures"`
	PolicyDecision    string                 `json:"policy_decision,omitempty"`
	MatchedEntities   []HubSummary           `json:"matched_entities"`
	BlastRadiusTotal  int                    `json:"blast_radius_total"`
	BySeverity        map[string]int         `json:"by_severity"`
	ApplicableADRs    []ADRGuardrail         `json:"applicable_adrs"`
	ActivePolicies    []PolicyGuardrail      `json:"active_policies"`
	Violations        []string               `json:"violations,omitempty"`
	EvidenceFailures  []string               `json:"evidence_failures,omitempty"`
	BuildContext      *analyzer.BuildContext `json:"build_context,omitempty"`
	MandatoryProtocol []string               `json:"mandatory_protocol"`
}

func BuildPreEditBriefing(
	ctx context.Context,
	st *store.PostgresStore,
	tenantID, workspaceID uuid.UUID,
	workspaceName, target, policyDir string,
) (*PreEditBriefing, error) {
	if st == nil || st.Pool() == nil {
		return nil, fmt.Errorf("missing workspace database")
	}
	return BuildPreEditBriefingWithOpts(ctx, st, tenantID, workspaceID, workspaceName, target, policyDir, false)
}

// BuildPreEditBriefingWithOpts computes targeted pre-edit context and enforces the exact
// same production scope filter as find_entity (fixing B-08 & D2) unless includeFixtures is true.
func BuildPreEditBriefingWithOpts(
	ctx context.Context,
	st *store.PostgresStore,
	tenantID, workspaceID uuid.UUID,
	workspaceName, target, policyDir string,
	includeFixtures bool,
) (*PreEditBriefing, error) {
	if st == nil || st.Pool() == nil {
		return nil, fmt.Errorf("missing workspace database")
	}
	if tenantID == uuid.Nil || workspaceID == uuid.Nil {
		return nil, fmt.Errorf("tenant and workspace are required for pre-edit verification")
	}
	target = strings.TrimSpace(target)
	pool := st.Pool()
	contract, err := CompileContract(ctx, pool, tenantID, workspaceID, workspaceName, policyDir)
	if err != nil {
		return nil, err
	}

	scopeLabel := "production_only (include_fixtures=false)"
	if includeFixtures {
		scopeLabel = "all_including_fixtures (include_fixtures=true)"
	}

	brief := &PreEditBriefing{
		TenantID:        tenantID.String(),
		Workspace:       workspaceName,
		WorkspaceID:     workspaceID.String(),
		Target:          target,
		ScopeFilter:     scopeLabel,
		IncludeFixtures: includeFixtures,
		PolicyDecision:  "ALLOW",
		MatchedEntities: make([]HubSummary, 0),
		BySeverity:      map[string]int{"CRITICAL": 0, "HIGH": 0, "MEDIUM": 0, "LOW": 0},
		ApplicableADRs:  make([]ADRGuardrail, 0),
		ActivePolicies:  contract.Policies,
		Violations:      make([]string, 0),
		BuildContext:    contract.BuildContext,
		MandatoryProtocol: []string{
			"1. Do not introduce direct edges that violate active layer_violation or transitive_claim_exists policies.",
			"2. Respect all MUST and MUST_NOT ADR claims applicable to the target symbol/package.",
			"3. Immediately after editing, call garuda.talon_verify_edit to verify 0 net-new violations.",
		},
	}

	recordEvidenceFailure := func(err error) {
		brief.EvidenceFailures = append(brief.EvidenceFailures, err.Error())
		if brief.PolicyDecision != "BLOCK" {
			brief.PolicyDecision = "REVIEW"
		}
	}
	if err := verifyWorkspaceDocuments(ctx, st, tenantID, workspaceID, store.TalonGraphPublication{}); err != nil {
		recordEvidenceFailure(err)
	}
	if strings.ContainsAny(target, "\x00\n\r") {
		return nil, fmt.Errorf("invalid pre-edit target")
	}
	if target == "" {
		brief.PolicyDecision = "REVIEW"
		brief.Violations = append(brief.Violations, "a concrete target is required for pre-edit authorization")
		brief.MatchedEntities = contract.TopHubs
		brief.ApplicableADRs = contract.ADRGuardrails
		return brief, nil
	}

	checkProtectedPaths := func(files []string) {
		violations, err := knowledge.ProtectedPathViolations(ctx, pool, tenantID, workspaceID, files)
		for _, violation := range violations {
			brief.Violations = append(brief.Violations, violation.Message())
			if !violation.Advisory {
				brief.PolicyDecision = "BLOCK"
			} else if brief.PolicyDecision == "ALLOW" {
				brief.PolicyDecision = "REVIEW"
			}
		}
		if err != nil {
			recordEvidenceFailure(fmt.Errorf("verify protected paths: %w", err))
		}
	}

	if pool != nil && workspaceID != uuid.Nil {
		scopeSQL := store.AnchoredEntityScopeSQL("e.file_path", "e.package", "e.workspace_id")
		if includeFixtures {
			scopeSQL = ""
		}
		rows, qErr := pool.Query(ctx, `
			SELECT e.id::text, e.name, e.kind, COALESCE(e.package, ''), COALESCE(e.file_path, ''),
			       COALESCE(NULLIF(e.language, ''), NULLIF(r.language, ''), 'go'),
			       (SELECT COUNT(*)::int FROM claims c JOIN entities ef ON ef.id = c.from_entity_id WHERE c.to_entity_id = e.id AND c.workspace_id = e.workspace_id AND c.tenant_id = e.tenant_id AND ef.kind != 'external') AS inbound
			FROM entities e
			LEFT JOIN repositories r ON r.id = e.repository_id
			WHERE e.workspace_id = $1 AND e.tenant_id = $3
			  AND e.kind != 'external'
			  AND (lower(e.name) = lower($2)
			       OR right(lower(e.name), length($2) + 1) = '.' || lower($2)
			       OR strpos(lower(COALESCE(e.file_path, '')), lower($2)) > 0)
		`+scopeSQL+`
			ORDER BY inbound DESC, e.is_exported DESC, e.id
		`, workspaceID, target, tenantID)
		if qErr != nil {
			return nil, fmt.Errorf("resolve pre-edit target: %w", qErr)
		}
		for rows.Next() {
			var h HubSummary
			var lang string
			if err := rows.Scan(&h.ID, &h.Name, &h.Kind, &h.Package, &h.FilePath, &lang, &h.InboundEdges); err != nil {
				rows.Close()
				return nil, fmt.Errorf("scan pre-edit target: %w", err)
			}
			brief.MatchedEntities = append(brief.MatchedEntities, h)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("read pre-edit target: %w", err)
		}
		if len(brief.MatchedEntities) == 0 && brief.PolicyDecision == "ALLOW" {
			brief.PolicyDecision = "REVIEW"
			brief.Violations = append(brief.Violations, "pre-edit target has no indexed evidence; human review required")
		}

		var workspaceRoot string
		if err := pool.QueryRow(ctx, `SELECT COALESCE(root_path, '') FROM workspaces WHERE tenant_id=$1 AND id=$2`,
			tenantID, workspaceID).Scan(&workspaceRoot); err != nil {
			recordEvidenceFailure(fmt.Errorf("resolve protected-path scope: %w", err))
		}
		targetPaths := map[string]bool{}
		if strings.ContainsAny(target, "/.") && !filepath.IsAbs(target) {
			targetPaths[filepath.ToSlash(filepath.Clean(target))] = true
		}
		for _, entity := range brief.MatchedEntities {
			path := entity.FilePath
			if filepath.IsAbs(path) && filepath.IsAbs(workspaceRoot) {
				path, _ = filepath.Rel(workspaceRoot, path)
			}
			if filepath.IsLocal(path) {
				targetPaths[filepath.ToSlash(filepath.Clean(path))] = true
			}
		}
		files := make([]string, 0, len(targetPaths))
		for path := range targetPaths {
			files = append(files, path)
		}
		checkProtectedPaths(files)

		// Check if any matched entity violates layer boundaries (e.g. HandleCheckout -> RawQuery when include_fixtures=true)
		for _, me := range brief.MatchedEntities {
			meUUID, err := uuid.Parse(me.ID)
			if err != nil {
				recordEvidenceFailure(fmt.Errorf("parse indexed entity identity: %w", err))
				continue
			}
			var badTarget string
			err = pool.QueryRow(ctx, `
					SELECT COALESCE(e2.package || '.' || e2.name, e2.name)
					FROM claims c
					JOIN entities e2 ON e2.id = c.to_entity_id AND e2.tenant_id = c.tenant_id
					                 AND e2.workspace_id = c.workspace_id
					WHERE c.workspace_id = $1 AND c.from_entity_id = $2 AND c.tenant_id = $3
					  AND (COALESCE(e2.package, '') IN ('database/sql', 'db') OR e2.name IN ('RawQuery', 'OpenDB'))
					LIMIT 1
				`, workspaceID, meUUID, tenantID).Scan(&badTarget)
			if errors.Is(err, pgx.ErrNoRows) {
				continue
			}
			if err != nil {
				recordEvidenceFailure(fmt.Errorf("verify dependency boundary: %w", err))
				continue
			}
			if badTarget != "" {
				brief.PolicyDecision = "BLOCK"
				brief.Violations = append(brief.Violations, fmt.Sprintf("[architecture-no-api-to-store-bypass:BLOCK] layer violation: %s.%s -> %s", me.Package, me.Name, badTarget))
			}
		}
	}

	if st != nil && len(brief.MatchedEntities) > 0 {
		if idx, idxErr := BuildImpactIndexCached(ctx, st, tenantID, workspaceID); idxErr != nil {
			recordEvidenceFailure(fmt.Errorf("load pre-edit impact graph: %w", idxErr))
		} else {
			seen := make(map[string]impact.SeverityLevel)
			for _, me := range brief.MatchedEntities {
				br := impact.ComputeBlastRadius(idx, me.ID, impact.BlastRadiusConfig{
					MaxDepth:        4,
					MinConfidence:   0.50,
					IncludeInferred: true,
				})
				for sev, list := range br.BySeverity {
					for _, item := range list {
						if !includeFixtures && strings.Contains(strings.ToLower(item.FilePath), "fixture") {
							continue
						}
						if prev, ok := seen[item.EntityID]; !ok || sevRank(sev) > sevRank(prev) {
							seen[item.EntityID] = sev
						}
					}
				}
			}
			brief.BlastRadiusTotal = len(seen)
			for _, sev := range seen {
				brief.BySeverity[string(sev)]++
			}
		}
	}

	targetLower := strings.ToLower(strings.TrimSpace(target))
	matchedPkgs := make(map[string]bool)
	matchedNames := make(map[string]bool)
	for _, me := range brief.MatchedEntities {
		if me.Name != "" {
			matchedNames[strings.ToLower(me.Name)] = true
		}
		if me.Package != "" {
			matchedPkgs[strings.ToLower(me.Package)] = true
		}
	}
	if len(brief.MatchedEntities) > 0 {
		for _, g := range contract.ADRGuardrails {
			subjLower := strings.ToLower(g.Subject)
			objLower := strings.ToLower(g.Object)
			if matchedNames[subjLower] || matchedNames[objLower] ||
				strings.Contains(subjLower, targetLower) || strings.Contains(objLower, targetLower) ||
				matchedPkgs[subjLower] || matchedPkgs[objLower] {
				brief.ApplicableADRs = append(brief.ApplicableADRs, g)
			}
		}
	}

	if len(brief.MatchedEntities) > 10 {
		brief.MatchedEntities = brief.MatchedEntities[:10]
	}

	return brief, nil
}

type GuardOptions struct {
	RepoDir       string
	WorkspaceName string
	PolicyDir     string
	Staged        bool
	DiffRev       string
	ExplicitFiles []string
	NetNewOnly    bool
	SaveLedger    bool
	HookMode      bool
	BuildTarget   *analyzer.BuildTargetSpec
	Matrix        bool
	// CoverageGate is "standard" (default), "strict" or "report"; empty
	// reads GARUDA_COVERAGE_GATE. See ApplyCoverageGate.
	CoverageGate string
}

// GuardVerdict is the structured outcome of `garuda talon guard` or `garuda.talon_verify_edit` (BUG-17 & B-13).
type GuardVerdict struct {
	TenantID                string         `json:"tenant_id"`
	Workspace               string         `json:"workspace"`
	WorkspaceID             string         `json:"workspace_id"`
	RepositoryID            string         `json:"repository_id,omitempty"`
	GraphRevisionID         string         `json:"graph_revision_id,omitempty"`
	EvidenceSourceDigest    string         `json:"evidence_source_digest,omitempty"`
	Outcome                 string         `json:"outcome"`
	AgentShouldProceed      bool           `json:"agent_should_proceed"`
	SaveToLedger            bool           `json:"save_to_ledger"`
	SideEffects             []string       `json:"side_effects"`
	TouchedFiles            []string       `json:"touched_files"`
	TouchedSymbols          []string       `json:"touched_symbols"`
	TouchedPackages         []string       `json:"touched_packages"`
	BlastRadiusAffected     int            `json:"blast_radius_affected"`
	BySeverity              map[string]int `json:"by_severity"`
	NetNewViolationsCount   int            `json:"net_new_violations_count"`
	BaselineViolationsCount int            `json:"baseline_violations_count"`
	ADRContradictionsCount  int            `json:"adr_contradictions_count"`
	// ProtectedPathViolations are changed files the team's own rules say
	// no change may touch ("Never edit `sdk/python/` directly"). A rule
	// from an instruction file or ADR blocks; one from a skill is advisory.
	ProtectedPathViolations []knowledge.PathViolation        `json:"protected_path_violations,omitempty"`
	BaselineID              string                           `json:"baseline_id"`
	Violations              []string                         `json:"violations"`
	BaselineViolations      []string                         `json:"baseline_violations"`
	SelfRepairInstructions  []string                         `json:"self_repair_instructions"`
	SelfRepairPrompt        string                           `json:"self_repair_prompt,omitempty"`
	MerkleBlockHeight       *int64                           `json:"merkle_block_height,omitempty"`
	BuildContext            *analyzer.BuildContext           `json:"build_context,omitempty"`
	EnvironmentDrift        *analyzer.EnvironmentDriftReport `json:"environment_drift,omitempty"`
	MatrixResults           []MatrixTargetVerdict            `json:"matrix_results,omitempty"`
	ReproduceCommand        string                           `json:"reproduce_command,omitempty"`
	// EvidenceCoverage says how much of the change the guard could see.
	// An ALLOW with PARTIAL or INCONCLUSIVE coverage means "nothing found in
	// what was analyzed", not "safe".
	EvidenceCoverage *EvidenceCoverage `json:"evidence_coverage,omitempty"`
	// PolicyOutcome is the decision from policies alone; Outcome is the
	// effective decision after the coverage gate, which every surface uses.
	PolicyOutcome         string        `json:"policy_outcome"`
	CoverageGate          *CoverageGate `json:"coverage_gate,omitempty"`
	DurationMs            int64         `json:"duration_ms"`
	EvidenceFailures      []string      `json:"evidence_failures,omitempty"`
	CacheStatus           string        `json:"cache_status,omitempty"`
	FingerprintDurationMs int64         `json:"fingerprint_duration_ms"`
	RetrievalDurationMs   int64         `json:"retrieval_duration_ms"`
	EvaluationDurationMs  int64         `json:"evaluation_duration_ms"`
}

func RunGuard(
	ctx context.Context,
	st *store.PostgresStore,
	tenantID, workspaceID uuid.UUID,
	opts GuardOptions,
) (*GuardVerdict, error) {
	if st == nil || st.Pool() == nil {
		return nil, fmt.Errorf("missing workspace database")
	}
	start := time.Now()
	absRepo, err := filepath.Abs(opts.RepoDir)
	if err != nil {
		absRepo = opts.RepoDir
	}
	policyDir := SelectPolicySource(absRepo, opts.PolicyDir)

	var pool *pgxpool.Pool
	if st != nil {
		pool = st.Pool()
	}

	mode, deltas, deltaErr := diff.CollectGitDeltas(absRepo, opts.Staged, opts.DiffRev, opts.ExplicitFiles)
	if deltaErr != nil {
		verdict := rejectGraphEvidence(tenantID, workspaceID, opts, deltaErr, nil)
		verdict.EvidenceCoverage = ComputeEvidenceCoverage(CoverageInputs{DiffError: deltaErr})
		// Preserve the configured response for invalid change input. Identity
		// checks below independently impose a non-authorizing floor.
		if CoverageGateMode(opts.CoverageGate) == CoverageGateStandard {
			verdict.Outcome = string(policy.DecisionReview)
			verdict.CoverageGate.EffectiveOutcome = verdict.Outcome
			verdict.SelfRepairPrompt = ""
		}
		return verdict, nil
	}
	release, err := st.LockTalonGraph(ctx, tenantID, workspaceID, false)
	if err != nil {
		return nil, err
	}
	defer release()
	publication, err := st.ReadTalonGraph(ctx, tenantID, workspaceID)
	if err != nil {
		return nil, err
	}
	checkout, err := ResolveCheckout(ctx, absRepo)
	if err != nil {
		return rejectGraphEvidence(tenantID, workspaceID, opts, err, nil), nil
	}
	absRepo = checkout.Root
	active := analyzer.ResolveBuildContext(absRepo, "", opts.WorkspaceName, opts.BuildTarget)
	drift := analyzer.DetectEnvironmentDrift(publication.BuildContext, active, opts.WorkspaceName)
	digest, err := validateGraphApplicability(ctx, st, tenantID, workspaceID, opts, checkout, active, publication)
	if err != nil {
		return rejectGraphEvidence(tenantID, workspaceID, opts, err, drift), nil
	}
	// Read the delta again after binding the source. The final source check
	// then detects changes across diff collection and evaluation.
	mode, deltas, deltaErr = diff.CollectGitDeltas(absRepo, opts.Staged, opts.DiffRev, opts.ExplicitFiles)
	if deltaErr != nil {
		return rejectGraphEvidence(tenantID, workspaceID, opts, deltaErr, drift), nil
	}
	currentSource := func() error {
		now, err := CheckoutSourceDigest(ctx, absRepo)
		if err != nil || now != digest {
			return fmt.Errorf("checkout source changed during guard verification")
		}
		current, err := ResolveCheckout(ctx, absRepo)
		if err != nil || current != checkout {
			return fmt.Errorf("checkout identity changed during guard verification")
		}
		head, err := gitOutput(ctx, absRepo, "rev-parse", "HEAD")
		if err != nil || strings.TrimSpace(string(head)) != active.CommitSHA {
			return fmt.Errorf("checkout revision changed during guard verification")
		}
		owned, err := st.TalonGraphOwned(ctx, tenantID, workspaceID, publication.RepositoryID, publication.RevisionID)
		if err != nil {
			return fmt.Errorf("recheck indexed graph ownership: %w", err)
		}
		if !owned {
			return fmt.Errorf("graph rows changed during guard verification")
		}
		return nil
	}
	// Use the recorded receipt as evidence, without combining it with the
	// current directory's metadata or a more recent tenant-wide analysis.
	buildReceipt := *publication.BuildContext
	activeBuildCtx := &buildReceipt

	cacheKey := ""
	cacheStatus := "disabled"
	fingerprintDuration := time.Duration(0)
	fingerprint := func() (workspaceGovernanceStamps, error) {
		begin := time.Now()
		stamps, err := computeWorkspaceGovernanceStamps(ctx, pool, tenantID, workspaceID, policyDir)
		fingerprintDuration += time.Since(begin)
		return stamps, err
	}
	documentErr := verifyWorkspaceDocuments(ctx, st, tenantID, workspaceID, publication)
	var writeGraph, writeEvidence string
	var writeEvidenceErr error
	writeFingerprint := func() (string, string, error) {
		begin := time.Now()
		graph, evidence, err := computeWorkspaceEvidenceStamp(ctx, pool, tenantID, workspaceID, true)
		fingerprintDuration += time.Since(begin)
		return graph, evidence, err
	}
	if opts.SaveLedger && documentErr == nil {
		writeGraph, writeEvidence, writeEvidenceErr = writeFingerprint()
	}
	var witness workspaceGovernanceStamps
	if !opts.SaveLedger && documentErr == nil {
		var stampErr error
		witness, stampErr = fingerprint()
		if stampErr != nil {
			cacheStatus = "unavailable"
		} else if !opts.Matrix && !analyzer.CacheDisabled() {
			if base := guardCacheKey(witness, tenantID, workspaceID, absRepo, policyDir, opts, mode, deltas, activeBuildCtx); base != "" {
				cacheKey = sha256Hex("scoped-guard-v3|" + base + "|" + publication.RepositoryID.String() +
					"|" + publication.RevisionID.String() + "|" + digest + "|" + activeBuildCtx.ReceiptHash)
				cacheStatus = "miss"
			}
		}
	}
	verifyEvidence := func() error {
		if err := currentSource(); err != nil {
			return err
		}
		if err := verifyWorkspaceDocuments(ctx, st, tenantID, workspaceID, publication); err != nil {
			return err
		}
		if writeEvidenceErr != nil {
			return writeEvidenceErr
		}
		if writeGraph != "" {
			graph, evidence, err := writeFingerprint()
			if err != nil {
				return err
			}
			if graph != writeGraph || evidence != writeEvidence {
				return fmt.Errorf("mandatory governance evidence changed during write-mode evaluation")
			}
		}
		if witness.ContractStamp != "" {
			after, err := fingerprint()
			if err != nil {
				return err
			}
			if after != witness {
				return fmt.Errorf("mandatory governance evidence changed during evaluation")
			}
		}
		return nil
	}
	if cached, ok := loadCachedGuardVerdict(cacheKey); ok &&
		cached.TenantID == tenantID.String() && cached.WorkspaceID == workspaceID.String() &&
		cached.RepositoryID == publication.RepositoryID.String() && cached.GraphRevisionID == publication.RevisionID.String() &&
		cached.EvidenceSourceDigest == digest && cached.BuildContext != nil &&
		cached.BuildContext.ReceiptHash == activeBuildCtx.ReceiptHash &&
		cached.EvidenceCoverage != nil && cached.EvidenceCoverage.Verdict == CoverageComplete &&
		cached.AgentShouldProceed == (cached.Outcome == string(policy.DecisionAllow)) {
		if err := verifyEvidence(); err != nil {
			return rejectGraphEvidence(tenantID, workspaceID, opts, err, drift), nil
		}
		cached.CacheStatus = "hit"
		cached.FingerprintDurationMs = fingerprintDuration.Milliseconds()
		cached.RetrievalDurationMs = (time.Since(start) - fingerprintDuration).Milliseconds()
		cached.EvaluationDurationMs = 0
		cached.DurationMs = time.Since(start).Milliseconds()
		return cached, nil
	}
	var failures []string
	if documentErr != nil {
		failures = append(failures, documentErr.Error())
	}

	if writeEvidenceErr != nil {
		failures = append(failures, writeEvidenceErr.Error())
	}

	var diffRes *diff.TargetResolution
	if pool != nil && deltaErr == nil {
		var resolveErr error
		diffRes, resolveErr = diff.ResolveRepositoryTouchedEntities(ctx, pool, tenantID, workspaceID,
			publication.RepositoryID, absRepo, mode, opts.DiffRev, deltas)
		if resolveErr != nil {
			return rejectGraphEvidence(tenantID, workspaceID, opts, resolveErr, drift), nil
		}
	}

	sevMap := map[string]int{"CRITICAL": 0, "HIGH": 0, "MEDIUM": 0, "LOW": 0}
	affectedCount := 0
	graphAvailable := diffRes != nil

	if st != nil && diffRes != nil && len(diffRes.TouchedEntities) > 0 {
		idx, idxErr := st.BuildImpactIndex(ctx, workspaceID)
		if idxErr != nil {
			graphAvailable = false
			failures = append(failures, fmt.Sprintf("read impact graph: %v", idxErr))
		} else {
			seen := make(map[string]impact.SeverityLevel)
			for _, te := range diffRes.TouchedEntities {
				br := impact.ComputeBlastRadius(idx, te.ID.String(), impact.BlastRadiusConfig{
					MaxDepth:        5,
					MinConfidence:   0.50,
					IncludeInferred: true,
				})
				for sev, list := range br.BySeverity {
					for _, item := range list {
						if prev, ok := seen[item.EntityID]; !ok || sevRank(sev) > sevRank(prev) {
							seen[item.EntityID] = sev
						}
					}
				}
			}
			affectedCount = len(seen)
			for _, sev := range seen {
				sevMap[string(sev)]++
			}
		}
	}

	var scopeFilter *policy.DiffScopeFilter
	touchedNames := make(map[string]bool)
	if opts.NetNewOnly {
		entMap := make(map[uuid.UUID]bool)
		pkgMap := make(map[string]bool)
		if diffRes != nil {
			for _, te := range diffRes.TouchedEntities {
				entMap[te.ID] = true
				touchedNames[te.Name] = true
				if te.Package != "" {
					touchedNames[te.Package+"."+te.Name] = true
				}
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

	adrContradictions := 0
	baselineADRContradictions := 0
	violations := make([]string, 0)
	baselineViolations := make([]string, 0)
	repairs := make([]string, 0)

	evaluateADRs := func() error {
		var previewTx pgx.Tx
		ke := knowledge.NewEvaluator(pool)
		if !opts.SaveLedger {
			previewTx, err = pool.Begin(ctx)
			if err != nil {
				return fmt.Errorf("start ADR preview: %w", err)
			}
			defer previewTx.Rollback(context.WithoutCancel(ctx))
			ke = knowledge.NewTransactionalEvaluator(previewTx)
		}
		if documentErr == nil {
			ke.WithDocumentVerificationRevision(publication.RevisionID)
		}
		if opts.NetNewOnly && diffRes != nil {
			ruleScope := &knowledge.DiffScope{AddedImports: diffRes.AddedImports, ChangedLines: map[string][]knowledge.LineSpan{}}
			for _, d := range diffRes.Deltas {
				for _, h := range d.Hunks {
					ruleScope.ChangedLines[d.FilePath] = append(ruleScope.ChangedLines[d.FilePath], knowledge.LineSpan{Start: h.Start, End: h.End})
				}
			}
			for _, te := range diffRes.TouchedEntities {
				if te.ExactHunk && te.ID != uuid.Nil {
					ruleScope.TouchedEntityIDs = append(ruleScope.TouchedEntityIDs, te.ID)
				}
			}
			ke.WithDiffScope(ruleScope)
		}
		kStats, _, err := ke.EvaluateWorkspace(ctx, tenantID, workspaceID)
		if err != nil {
			if kStats != nil && kStats.NetNewContradicted > 0 {
				adrContradictions = kStats.NetNewContradicted
				violations = append(violations, fmt.Sprintf("[ADR] %d confirmed contradiction(s) before evidence collection failed", adrContradictions))
			}
			return fmt.Errorf("evaluate workspace ADR claims: %w", err)
		}
		const contradictions = `
			SELECT id, matched_entity_id, COALESCE(document_title, 'ADR'), subject, modality, predicate, object, COALESCE(contradiction_reason, '')
			FROM document_claims
			WHERE tenant_id = $1 AND workspace_id = $2 AND status = 'CONTRADICTED'
		`
		query := pool.Query
		if previewTx != nil {
			query = previewTx.Query
		}
		rows, rErr := query(ctx, contradictions, tenantID, workspaceID)
		if rErr != nil {
			return fmt.Errorf("read workspace ADR contradictions: %w", rErr)
		}
		for rows.Next() {
			var claimID uuid.UUID
			var matchedID *uuid.UUID
			var doc, subj, mod, pred, obj, rsn string
			if err := rows.Scan(&claimID, &matchedID, &doc, &subj, &mod, &pred, &obj, &rsn); err != nil {
				rows.Close()
				return fmt.Errorf("scan workspace ADR contradiction: %w", err)
			}
			isNetNew := !opts.NetNewOnly
			if opts.NetNewOnly {
				if diffRes != nil && kStats != nil {
					// The evaluator knows which rules this diff breaks.
					isNetNew = kStats.NetNewClaimIDs[claimID]
				} else if matchedID != nil && scopeFilter != nil && scopeFilter.MatchesEntity(*matchedID, "") {
					isNetNew = true
				} else if touchedNames[subj] || touchedNames[obj] {
					isNetNew = true
				}
			}
			msg := fmt.Sprintf("[ADR:%s] %s %s %s %s (%s)", doc, subj, mod, pred, obj, rsn)
			if isNetNew {
				adrContradictions++
				violations = append(violations, msg)
				repairs = append(repairs, fmt.Sprintf("Remove forbidden %s edge from `%s` to `%s` to satisfy %s.", pred, subj, obj, doc))
			} else {
				baselineADRContradictions++
				baselineViolations = append(baselineViolations, msg)
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return fmt.Errorf("read workspace ADR contradictions: %w", err)
		}
		if previewTx != nil {
			if err := previewTx.Rollback(ctx); err != nil {
				return fmt.Errorf("discard ADR preview: %w", err)
			}
		}
		return nil
	}
	if err := evaluateADRs(); err != nil {
		failures = append(failures, err.Error())
	}

	// Protected paths: checked against the changed files themselves, so
	// they hold even where the code graph cannot see the change (generated
	// SDKs, migrations, config).
	var pathViolations []knowledge.PathViolation
	advisoryPaths := 0
	if pool != nil && deltaErr == nil && len(deltas) > 0 {
		changed := make([]string, 0, len(deltas))
		for _, d := range deltas {
			changed = append(changed, d.FilePath)
		}
		pathViolations, err = knowledge.ProtectedPathViolations(ctx, pool, tenantID, workspaceID, changed)
		if err != nil {
			failures = append(failures, fmt.Sprintf("evaluate protected paths: %v", err))
		}
		for _, v := range pathViolations {
			violations = append(violations, v.Message())
			if v.Advisory {
				advisoryPaths++
				repairs = append(repairs, fmt.Sprintf("Review the change to %s: the skill in %s says not to touch `%s`.", v.File, v.DocumentPath, v.Pattern))
				continue
			}
			adrContradictions++
			repairs = append(repairs, fmt.Sprintf("Revert the change to %s: %s (line %d) says no change may modify `%s`. Change the source it is generated from instead.", v.File, v.DocumentPath, v.DocumentLine, v.Pattern))
		}
	}

	evaluationStart := time.Now()
	preEvaluationFingerprint := fingerprintDuration
	retrievalDuration := evaluationStart.Sub(start) - fingerprintDuration
	eng := policy.NewEngine(pool)
	runRes, err := eng.Run(
		ctx,
		tenantID,
		workspaceID,
		policyDir,
		"talon-guard",
		opts.WorkspaceName,
		"garuda-talon",
		policy.RunOptions{
			DryRun:               !opts.SaveLedger || len(failures) > 0,
			RequirePolicySource:  true,
			DiffScope:            scopeFilter,
			RepoDir:              absRepo,
			BuildTarget:          opts.BuildTarget,
			BuildContext:         activeBuildCtx,
			RecordedBuildContext: publication.BuildContext,
			VerifyEvidence:       verifyEvidence,
			VerifyPolicySelection: func(selected string) error {
				if witness.PolicyStamp != "" && witness.PolicyStamp != selected {
					return fmt.Errorf("policy selection changed during governance evaluation")
				}
				return nil
			},
		},
	)
	if err != nil {
		failures = append(failures, err.Error())
	}
	if runRes == nil {
		runRes = &policy.RunResult{FinalDecision: policy.DecisionInconclusive, BuildContext: activeBuildCtx}
	}

	var latestBlock *int64
	for _, ev := range runRes.Evaluations {
		if ev.MerkleBlockHeight != nil {
			latestBlock = ev.MerkleBlockHeight
		}
		for _, bNote := range ev.Evidence.BaselineNotes {
			baselineViolations = append(baselineViolations, fmt.Sprintf("[%s] %s", ev.PolicyExternalID, bNote))
		}
		if ev.Decision != policy.DecisionAllow && ev.Decision != policy.DecisionInconclusive {
			for _, note := range ev.Evidence.ReasoningNotes {
				violations = append(violations, fmt.Sprintf("[%s:%s] %s", ev.PolicyExternalID, ev.Decision, note))
			}
			repairs = append(repairs, fmt.Sprintf("Satisfy policy `%s` (%s): %s", ev.PolicyExternalID, ev.PolicyTitle, ev.Reason))
		}
	}

	outcome := string(runRes.FinalDecision)
	if adrContradictions > 0 {
		outcome = string(policy.DecisionBlock)
	} else if advisoryPaths > 0 && (outcome == string(policy.DecisionAllow) || outcome == string(policy.DecisionWarn) || outcome == "") {
		outcome = string(policy.DecisionReview)
	}

	var matrixResults []MatrixTargetVerdict
	if opts.Matrix {
		matrixResults, err = RunMatrixVerification(ctx, absRepo, opts.WorkspaceName, nil)
		if err != nil {
			failures = append(failures, fmt.Sprintf("verify requested build matrix: %v", err))
		}
	}

	sideEffects := []string{}
	if latestBlock != nil {
		sideEffects = []string{"merkle_ledger_append"}
	}

	baselineID := "baseline-" + activeBuildCtx.CommitShort
	if activeBuildCtx.GraphFingerprint != "" && len(activeBuildCtx.GraphFingerprint) >= 12 {
		baselineID = "baseline-" + activeBuildCtx.GraphFingerprint[:12]
	}

	verdict := &GuardVerdict{
		TenantID:                tenantID.String(),
		Workspace:               opts.WorkspaceName,
		WorkspaceID:             workspaceID.String(),
		RepositoryID:            publication.RepositoryID.String(),
		GraphRevisionID:         publication.RevisionID.String(),
		EvidenceSourceDigest:    digest,
		Outcome:                 outcome,
		AgentShouldProceed:      outcome == string(policy.DecisionAllow),
		SaveToLedger:            opts.SaveLedger,
		SideEffects:             sideEffects,
		TouchedFiles:            make([]string, 0),
		TouchedSymbols:          make([]string, 0),
		TouchedPackages:         make([]string, 0),
		BlastRadiusAffected:     affectedCount,
		BySeverity:              sevMap,
		NetNewViolationsCount:   runRes.NetNewViolationsCount + adrContradictions,
		BaselineViolationsCount: len(baselineViolations),
		ADRContradictionsCount:  adrContradictions,
		ProtectedPathViolations: pathViolations,
		BaselineID:              baselineID,
		Violations:              violations,
		BaselineViolations:      baselineViolations,
		SelfRepairInstructions:  repairs,
		MerkleBlockHeight:       latestBlock,
		BuildContext:            runRes.BuildContext,
		EnvironmentDrift:        drift,
		MatrixResults:           matrixResults,
		ReproduceCommand:        activeBuildCtx.ReproduceCommand,
	}

	if diffRes != nil {
		if diffRes.TouchedFiles != nil {
			verdict.TouchedFiles = diffRes.TouchedFiles
		}
		if diffRes.TouchedPackages != nil {
			verdict.TouchedPackages = diffRes.TouchedPackages
		}
		for _, te := range diffRes.TouchedEntities {
			verdict.TouchedSymbols = append(verdict.TouchedSymbols,
				fmt.Sprintf("%s.%s (%s:%d)", te.Package, te.Name, filepath.Base(te.FilePath), te.LineStart))
		}
	}

	covIn := CoverageInputs{
		DiffError:        deltaErr,
		GraphAvailable:   graphAvailable,
		ImpactedEntities: affectedCount,
	}
	for _, d := range deltas {
		covIn.ChangedFiles = append(covIn.ChangedFiles, d.FilePath)
	}
	if diffRes != nil {
		covIn.ResolvedFiles = diffRes.ResolvedFiles
		covIn.TouchedEntities = len(diffRes.TouchedEntities)
	}
	for _, ev := range runRes.Evaluations {
		covIn.PolicyDecisions = append(covIn.PolicyDecisions, string(ev.Decision))
	}
	verdict.EvidenceCoverage = ComputeEvidenceCoverage(covIn)
	verdict.EvidenceCoverage.TestEvidence = CollectTestEvidence(absRepo, covIn.ChangedFiles, active)

	// The effective decision accounts for what Garuda could not see: an
	// ALLOW on a change it could not analyze is not passed through.
	verdict.PolicyOutcome = verdict.Outcome
	effective, gate := ApplyCoverageGate(verdict.Outcome, verdict.EvidenceCoverage, CoverageGateMode(opts.CoverageGate))
	verdict.CoverageGate = gate
	if gate.Raised {
		outcome = effective
		verdict.Outcome = effective
		verdict.AgentShouldProceed = false
		verdict.SelfRepairInstructions = append(verdict.SelfRepairInstructions,
			"Coverage: "+gate.Reason+". Re-index (`garuda analyze . --incremental --save`) and check again, or ask a person to review the change.")
	}

	if len(failures) != 0 {
		verdict.EvidenceFailures = failures
		verdict.EvidenceCoverage.Verdict = CoverageInconclusive
		verdict.EvidenceCoverage.Gaps = append(verdict.EvidenceCoverage.Gaps, failures...)
		outcome = string(policy.DecisionBlock)
		verdict.Outcome = outcome
		verdict.AgentShouldProceed = false
		verdict.CoverageGate.Raised = verdict.PolicyOutcome != outcome
		verdict.CoverageGate.EffectiveOutcome = outcome
		verdict.CoverageGate.Reason = "mandatory governance evidence or requested persistence failed"
	}
	verdict.CacheStatus = cacheStatus
	verdict.RetrievalDurationMs = retrievalDuration.Milliseconds()
	verdict.FingerprintDurationMs = fingerprintDuration.Milliseconds()
	verdict.EvaluationDurationMs = (time.Since(evaluationStart) - (fingerprintDuration - preEvaluationFingerprint)).Milliseconds()
	if verdict.EvaluationDurationMs < 0 {
		verdict.EvaluationDurationMs = 0
	}

	if outcome == string(policy.DecisionBlock) {
		verdict.SelfRepairPrompt = BuildSelfRepairPrompt(verdict)
	}
	verdict.DurationMs = time.Since(start).Milliseconds()

	if opts.SaveLedger && len(failures) == 0 {
		garudaDir := filepath.Join(absRepo, ".garuda")
		envLines := fmt.Sprintf("GARUDA_LAST_OUTCOME=%s\n", verdict.Outcome)
		if verdict.MerkleBlockHeight != nil {
			envLines += fmt.Sprintf("GARUDA_LAST_MERKLE_BLOCK=%d\n", *verdict.MerkleBlockHeight)
		}
		if verdict.BuildContext != nil {
			envLines += fmt.Sprintf("GARUDA_BUILD_RECEIPT=%q\n", verdict.BuildContext.SummaryLine())
			envLines += fmt.Sprintf("GARUDA_REPRODUCE_CMD=%q\n", verdict.BuildContext.ReproduceCommand)
		}
		if err := os.MkdirAll(garudaDir, 0755); err != nil {
			recordVerdictPersistenceFailure(verdict, err)
		} else if err := os.WriteFile(filepath.Join(garudaDir, "LAST_DECISION.env"), []byte(envLines), 0644); err != nil {
			recordVerdictPersistenceFailure(verdict, err)
		}
	}

	if cacheKey != "" && len(failures) == 0 && verdict.EvidenceCoverage.Verdict == CoverageComplete {
		storeCachedGuardVerdict(cacheKey, verdict)
	}
	return verdict, nil
}

func recordVerdictPersistenceFailure(verdict *GuardVerdict, err error) {
	reason := "persist local guard verdict: " + err.Error()
	verdict.EvidenceFailures = append(verdict.EvidenceFailures, reason)
	verdict.EvidenceCoverage.Verdict = CoverageInconclusive
	verdict.EvidenceCoverage.Gaps = append(verdict.EvidenceCoverage.Gaps, reason)
	verdict.Outcome = string(policy.DecisionBlock)
	verdict.AgentShouldProceed = false
	verdict.CoverageGate.Raised = verdict.PolicyOutcome != verdict.Outcome
	verdict.CoverageGate.EffectiveOutcome = verdict.Outcome
	verdict.CoverageGate.Reason = reason
	verdict.SelfRepairPrompt = BuildSelfRepairPrompt(verdict)
}

func RunMatrixVerification(
	ctx context.Context,
	repoDir, workspaceName string,
	customTargets []analyzer.BuildTargetSpec,
) ([]MatrixTargetVerdict, error) {
	absRepo, err := filepath.Abs(repoDir)
	if err != nil {
		absRepo = repoDir
	}
	wsMeta, err := analyzer.DiscoverWorkspace(absRepo)
	if err != nil {
		return nil, err
	}

	cgoFalse := false
	cgoTrue := true
	targets := customTargets
	if len(targets) == 0 {
		targets = []analyzer.BuildTargetSpec{
			{TargetOS: "linux", TargetArch: "amd64", CGOEnabled: &cgoFalse, BuildTags: nil},
			{TargetOS: "linux", TargetArch: "amd64", CGOEnabled: &cgoTrue, BuildTags: []string{"cgo"}},
			{TargetOS: "darwin", TargetArch: "arm64", CGOEnabled: &cgoTrue, BuildTags: nil},
			{TargetOS: "windows", TargetArch: "amd64", CGOEnabled: &cgoFalse, BuildTags: nil},
		}
	}

	var out []MatrixTargetVerdict
	for i := range targets {
		spec := targets[i]
		res, aErr := analyzer.AnalyzeWorkspaceWithOptions(ctx, wsMeta, analyzer.WorkspaceAnalysisOptions{
			WorkspaceName: workspaceName,
			BuildTarget:   &spec,
		})
		if aErr != nil || res == nil || res.BuildContext == nil {
			continue
		}
		bc := res.BuildContext
		out = append(out, MatrixTargetVerdict{
			TargetPlatform:          bc.TargetPlatform,
			CGOEnabled:              bc.CGOEnabled,
			BuildTags:               bc.BuildTags,
			ActiveFilesCount:        bc.ActiveFilesCount,
			SkippedByBuildTagsCount: bc.SkippedByBuildTagsCount,
			SkippedFilesSample:      bc.SkippedFilesSample,
			EntitiesCount:           len(res.Entities),
			EdgesCount:              len(res.Relationships),
			GraphFingerprint:        bc.GraphFingerprint,
			ReceiptHash:             bc.ReceiptHash,
			Outcome:                 "ALLOW",
			ReproduceCommand:        bc.ReproduceCommand,
		})
	}
	return out, nil
}

func BuildSelfRepairPrompt(v *GuardVerdict) string {
	var b strings.Builder
	b.WriteString("GARUDA TALON ENFORCEMENT GATE: CHANGE BLOCKED\n")
	b.WriteString(fmt.Sprintf("Workspace: %s | Outcome: %s | Net-New Violations: %d | ADR Contradictions: %d\n",
		v.Workspace, v.Outcome, v.NetNewViolationsCount, v.ADRContradictionsCount))
	if v.BuildContext != nil {
		b.WriteString(fmt.Sprintf("Build Receipt: %s\n", v.BuildContext.SummaryLine()))
		b.WriteString(fmt.Sprintf("Reproduce Verdict: %s\n", v.BuildContext.ReproduceCommand))
	}
	b.WriteString("\n")

	if len(v.TouchedSymbols) > 0 {
		b.WriteString("Touched Symbols in Your Diff:\n")
		for _, s := range v.TouchedSymbols {
			b.WriteString("  - " + s + "\n")
		}
		b.WriteString("\n")
	}

	if len(v.Violations) > 0 {
		b.WriteString("Detected Architectural & ADR Violations:\n")
		for _, viol := range v.Violations {
			b.WriteString("  ✗ " + viol + "\n")
		}
		b.WriteString("\n")
	}

	if len(v.SelfRepairInstructions) > 0 {
		b.WriteString("Mandatory Self-Repair Actions:\n")
		for i, inst := range v.SelfRepairInstructions {
			b.WriteString(fmt.Sprintf("  %d. %s\n", i+1, inst))
		}
		b.WriteString("\n")
	}

	b.WriteString("Refactor the offending code now, then invoke `garuda.talon_verify_edit` to confirm `ALLOW`.\n")
	return b.String()
}

func RunHarnessLoop(
	ctx context.Context,
	st *store.PostgresStore,
	tenantID, workspaceID uuid.UUID,
	opts GuardOptions,
	agentArgs []string,
	maxRetries int,
	reIndexFn func(repoDir string),
) (*GuardVerdict, int, error) {
	if maxRetries <= 0 {
		maxRetries = 3
	}

	var lastVerdict *GuardVerdict
	repairPrompt := ""

	for attempt := 1; attempt <= maxRetries; attempt++ {
		if len(agentArgs) > 0 {
			cmd := exec.CommandContext(ctx, agentArgs[0], agentArgs[1:]...)
			cmd.Dir = opts.RepoDir
			cmd.Stdout = os.Stdout
			cmd.Stderr = os.Stderr
			env := os.Environ()
			env = append(env, "GARUDA_TALON_ENFORCE=true")
			env = append(env, fmt.Sprintf("GARUDA_TALON_ATTEMPT=%d", attempt))
			if repairPrompt != "" {
				env = append(env, "GARUDA_TALON_REPAIR_PROMPT="+repairPrompt)
				cmd.Stdin = bytes.NewBufferString(repairPrompt)
			}
			_ = cmd.Run()
		}

		if reIndexFn != nil {
			reIndexFn(opts.RepoDir)
		}

		verdict, err := RunGuard(ctx, st, tenantID, workspaceID, opts)
		if err != nil {
			return nil, attempt, err
		}
		lastVerdict = verdict

		if verdict.AgentShouldProceed || verdict.Outcome != string(policy.DecisionBlock) || len(verdict.EvidenceFailures) > 0 {
			return verdict, attempt, nil
		}
		repairPrompt = verdict.SelfRepairPrompt
	}

	return lastVerdict, maxRetries, nil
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
