// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

// Package briefing implements Phase P12 (Reports and Briefs):
//   - AI agent first-connect onboarding briefs (components, risky code with real
//     blast radius, impacted services, CODEOWNERS ownership, rules, and decisions)
//   - Human-approved draft ADRs (Markdown + declarative YAML policy), never applied automatically
package briefing

import (
	"context"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/myshra777-ai/garuda/internal/history"
	"github.com/myshra777-ai/garuda/internal/impact"
	"github.com/myshra777-ai/garuda/internal/knowledge"
	"github.com/myshra777-ai/garuda/internal/store"
)

// ScaleSummary captures workspace size for an onboarding brief.
type ScaleSummary struct {
	Repositories  int `json:"repositories"`
	Packages      int `json:"packages"`
	Entities      int `json:"entities"`
	Relationships int `json:"relationships"`
}

// ComponentSummary describes a major package, service, or subsystem in the workspace.
type ComponentSummary struct {
	Name        string   `json:"name"`
	Service     string   `json:"service,omitempty"`
	EntityCount int      `json:"entity_count"`
	FileCount   int      `json:"file_count,omitempty"`
	Kind        string   `json:"kind,omitempty"`
	Owners      []string `json:"owners,omitempty"`
}

// SeverityCounts summarizes blast-radius affected entities by severity tier.
type SeverityCounts struct {
	Critical int `json:"critical"`
	High     int `json:"high"`
	Medium   int `json:"medium"`
	Low      int `json:"low"`
}

// RiskySymbol describes a high-centrality hub with its measured blast radius,
// impacted services/packages, and impacted owners.
type RiskySymbol struct {
	EntityID           string         `json:"entity_id,omitempty"`
	Name               string         `json:"name"`
	Package            string         `json:"package"`
	Service            string         `json:"service,omitempty"`
	Kind               string         `json:"kind"`
	File               string         `json:"file,omitempty"`
	Callers            int            `json:"callers"`
	Criticality        string         `json:"criticality,omitempty"`
	BlastRadiusTotal   int            `json:"blast_radius_total"`
	AffectedFilesCount int            `json:"affected_files_count"`
	SeverityBreakdown  SeverityCounts `json:"severity_breakdown"`
	ImpactedServices   []string       `json:"impacted_services,omitempty"`
	ImpactedOwners     []string       `json:"impacted_owners,omitempty"`
	SampleCallers      []string       `json:"sample_callers,omitempty"`
	ImpactSummary      string         `json:"impact_summary,omitempty"`
}

// ServiceImpactSummary aggregates how much blast-radius exposure a service/subsystem carries.
type ServiceImpactSummary struct {
	Service          string   `json:"service"`
	AffectedEntities int      `json:"affected_entities"`
	ExposedByHubs    []string `json:"exposed_by_hubs,omitempty"`
	Owners           []string `json:"owners,omitempty"`
}

// RuleSummary captures an active written rule or declarative YAML policy.
type RuleSummary struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Modality string `json:"modality,omitempty"`
	Status   string `json:"status"`
	Source   string `json:"source,omitempty"`
}

// DecisionSummary captures a recent canonical or historical architectural decision.
type DecisionSummary struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Status    string `json:"status,omitempty"`
	SourceRef string `json:"source_ref,omitempty"`
	Date      string `json:"date,omitempty"`
}

// OnboardingBrief is the structured first-connect context package for AI coding agents
// and engineering dashboards (Free & Paid).
type OnboardingBrief struct {
	Workspace        string                 `json:"workspace"`
	AgentID          string                 `json:"agent_id,omitempty"`
	FirstConnect     bool                   `json:"first_connect"`
	GeneratedAt      string                 `json:"generated_at"`
	CodeownersSource string                 `json:"codeowners_source,omitempty"`
	Scale            ScaleSummary           `json:"scale"`
	Components       []ComponentSummary     `json:"components"`
	RiskyCode        []RiskySymbol          `json:"risky_code"`
	ImpactedServices []ServiceImpactSummary `json:"impacted_services"`
	ImpactedOwners   []string               `json:"impacted_owners"`
	ActiveRules      []RuleSummary                `json:"active_rules"`
	RecentDecisions  []DecisionSummary            `json:"recent_decisions"`
	DocKnowledge     []knowledge.DocKnowledgeItem `json:"doc_knowledge,omitempty"`
	Entrypoints      []string                     `json:"entrypoints,omitempty"`
	TokenBudget      int                          `json:"token_budget,omitempty"`
	EstimatedTokens  int                          `json:"estimated_tokens,omitempty"`
	Truncated        bool                         `json:"truncated,omitempty"`
	AgentChecklist   []string                     `json:"agent_checklist"`
	Markdown         string                       `json:"markdown"`
}

// OnboardingInput holds the workspace slices used to build a deterministic OnboardingBrief.
type OnboardingInput struct {
	Workspace        string
	AgentID          string
	FirstConnect     bool
	CodeownersSource string
	Scale            ScaleSummary
	Components       []ComponentSummary
	RiskyCode        []RiskySymbol
	ImpactedServices []ServiceImpactSummary
	ImpactedOwners   []string
	ActiveRules      []RuleSummary
	RecentDecisions  []DecisionSummary
	DocKnowledge     []knowledge.DocKnowledgeItem
	Entrypoints      []string
}

// LoadWorkspaceOnboardingBrief loads components, high-centrality hubs, 3-hop
// transitive blast radius, impacted services, CODEOWNERS ownership, active rules,
// and recent decisions from PostgreSQL + repo metadata in a single shared pipeline
// used by the CLI (`garuda brief --onboarding`), MCP (`garuda.onboarding_brief`),
// and the Web Dashboard.
func LoadWorkspaceOnboardingBrief(
	ctx context.Context,
	st *store.PostgresStore,
	tenantID, workspaceID uuid.UUID,
	workspaceName, agentID string,
	firstConnect bool,
	repoDir string,
) (*OnboardingBrief, error) {
	if strings.TrimSpace(repoDir) == "" {
		if cwd, err := os.Getwd(); err == nil {
			repoDir = cwd
		}
	}

	co := LoadCodeowners(repoDir)

	in := OnboardingInput{
		Workspace:        workspaceName,
		AgentID:          agentID,
		FirstConnect:     firstConnect,
		CodeownersSource: co.SourcePath,
	}

	if st == nil || st.Pool() == nil || workspaceID == uuid.Nil {
		return BuildOnboardingBrief(in), nil
	}

	// 1. Workspace scale counts
	if counts, err := st.GetWorkspaceCounts(ctx, workspaceID); err == nil {
		in.Scale = ScaleSummary{
			Repositories:  counts.Repositories,
			Entities:      counts.Entities,
			Relationships: counts.Claims,
		}
	}

	// 2. Distinct production packages & top components (excluding tests, fixtures, generated, .d.ts)
	var totalPkgs int
	_ = st.Pool().QueryRow(ctx, `
		SELECT COUNT(DISTINCT COALESCE(NULLIF(e.package, ''), '(root)'))::int
		FROM entities e
		WHERE e.workspace_id = $1 AND e.kind NOT IN ('external', 'file', 'module')`+store.AnchoredProductionSQL("e", "e.workspace_id"),
		workspaceID).Scan(&totalPkgs)
	in.Scale.Packages = totalPkgs

	if rows, qErr := st.Pool().Query(ctx, `
		SELECT COALESCE(NULLIF(e.package, ''), '(root)') AS pkg,
		       COUNT(*)::int AS entity_cnt,
		       COUNT(DISTINCT NULLIF(e.file_path, ''))::int AS file_cnt,
		       COALESCE(MIN(NULLIF(e.file_path, '')), '') AS sample_file
		FROM entities e
		WHERE e.workspace_id = $1
		  AND e.kind NOT IN ('external', 'file', 'module')`+store.AnchoredProductionSQL("e", "e.workspace_id")+`
		GROUP BY pkg
		ORDER BY entity_cnt DESC, pkg ASC
		LIMIT 10
	`, workspaceID); qErr == nil {
		for rows.Next() {
			var pkg, sampleFile string
			var entityCnt, fileCnt int
			if rows.Scan(&pkg, &entityCnt, &fileCnt, &sampleFile) == nil {
				owners := co.Match(sampleFile)
				in.Components = append(in.Components, ComponentSummary{
					Name:        pkg,
					Service:     NormalizeServiceName(pkg, sampleFile),
					EntityCount: entityCnt,
					FileCount:   fileCnt,
					Owners:      owners,
				})
			}
		}
		rows.Close()
	}

	// 3. Top production hubs WITH entity ID and file path
	type rawHub struct {
		id      string
		name    string
		kind    string
		pkg     string
		file    string
		callers int
	}
	var hubs []rawHub
	if rows, qErr := st.Pool().Query(ctx, `
		SELECT e.id, e.name, e.kind, COALESCE(e.package, ''), COALESCE(e.file_path, ''), COUNT(DISTINCT c.from_entity_id)::int AS callers
		FROM entities e
		JOIN claims c ON c.to_entity_id = e.id AND c.workspace_id = e.workspace_id`+store.FromProductionCodeSQL("c")+`
		WHERE e.workspace_id = $1
		  AND e.kind NOT IN ('external', 'package', 'file', 'module')`+store.AnchoredProductionSQL("e", "e.workspace_id")+`
		GROUP BY e.id, e.name, e.kind, e.package, e.file_path
		ORDER BY callers DESC, e.name ASC
		LIMIT 8
	`, workspaceID); qErr == nil {
		for rows.Next() {
			var h rawHub
			if rows.Scan(&h.id, &h.name, &h.kind, &h.pkg, &h.file, &h.callers) == nil {
				hubs = append(hubs, h)
			}
		}
		rows.Close()
	}

	// 4. Build ImpactIndex once and compute real 3-hop blast radius, impacted services, and owners per hub
	idx, idxErr := st.BuildImpactIndex(ctx, workspaceID)
	serviceExposureMap := make(map[string]*ServiceImpactSummary)
	serviceOwnerSets := make(map[string]map[string]struct{})
	serviceHubSets := make(map[string]map[string]struct{})
	globalOwnerSet := make(map[string]struct{})

	for _, h := range hubs {
		rs := RiskySymbol{
			EntityID: h.id,
			Name:     h.name,
			Package:  h.pkg,
			Service:  NormalizeServiceName(h.pkg, h.file),
			Kind:     h.kind,
			File:     h.file,
			Callers:  h.callers,
		}

		if idxErr == nil && idx != nil {
			br := impact.ComputeBlastRadius(idx, h.id, impact.BlastRadiusConfig{
				MaxDepth:        3,
				MinConfidence:   0.50,
				IncludeInferred: true,
			})
			rs.BlastRadiusTotal = br.TotalAffected
			rs.SeverityBreakdown = SeverityCounts{
				Critical: len(br.BySeverity[impact.SeverityCritical]),
				High:     len(br.BySeverity[impact.SeverityHigh]),
				Medium:   len(br.BySeverity[impact.SeverityMedium]),
				Low:      len(br.BySeverity[impact.SeverityLow]),
			}

			fileSet := make(map[string]struct{})
			svcCounts := make(map[string]int)
			ownerCounts := make(map[string]int)
			sampleSet := make(map[string]struct{})

			// Include owner of the hub's own file
			for _, ow := range co.Match(h.file) {
				ownerCounts[ow]++
				globalOwnerSet[ow] = struct{}{}
			}

			severities := []impact.SeverityLevel{
				impact.SeverityCritical,
				impact.SeverityHigh,
				impact.SeverityMedium,
				impact.SeverityLow,
			}
			for _, sev := range severities {
				for _, ie := range br.BySeverity[sev] {
					if ie.FilePath != "" {
						fileSet[ie.FilePath] = struct{}{}
					}
					svc := NormalizeServiceName(ie.Package, ie.FilePath)
					svcCounts[svc]++

					// Roll up into global service exposure map
					exp, ok := serviceExposureMap[svc]
					if !ok {
						exp = &ServiceImpactSummary{Service: svc}
						serviceExposureMap[svc] = exp
						serviceOwnerSets[svc] = make(map[string]struct{})
						serviceHubSets[svc] = make(map[string]struct{})
					}
					exp.AffectedEntities++
					serviceHubSets[svc][h.name] = struct{}{}

					for _, ow := range co.Match(ie.FilePath) {
						ownerCounts[ow]++
						globalOwnerSet[ow] = struct{}{}
						serviceOwnerSets[svc][ow] = struct{}{}
					}

					if len(rs.SampleCallers) < 4 && ie.Name != "" {
						label := fmt.Sprintf("%s (%s)", ie.Name, svc)
						if _, dup := sampleSet[label]; !dup {
							sampleSet[label] = struct{}{}
							rs.SampleCallers = append(rs.SampleCallers, label)
						}
					}
				}
			}

			rs.AffectedFilesCount = len(fileSet)
			rs.ImpactedServices = SortedKeysDesc(svcCounts, 6)
			rs.ImpactedOwners = SortedKeysDesc(ownerCounts, 6)
			rs.ImpactSummary = formatHubImpactSummary(rs)
		}

		in.RiskyCode = append(in.RiskyCode, rs)
	}

	// Finalize aggregated impacted services & global owners
	for svc, exp := range serviceExposureMap {
		for hubName := range serviceHubSets[svc] {
			exp.ExposedByHubs = append(exp.ExposedByHubs, hubName)
		}
		sort.Strings(exp.ExposedByHubs)
		if len(exp.ExposedByHubs) > 4 {
			exp.ExposedByHubs = exp.ExposedByHubs[:4]
		}
		for ow := range serviceOwnerSets[svc] {
			exp.Owners = append(exp.Owners, ow)
		}
		sort.Strings(exp.Owners)
		in.ImpactedServices = append(in.ImpactedServices, *exp)
	}
	sort.Slice(in.ImpactedServices, func(i, j int) bool {
		if in.ImpactedServices[i].AffectedEntities != in.ImpactedServices[j].AffectedEntities {
			return in.ImpactedServices[i].AffectedEntities > in.ImpactedServices[j].AffectedEntities
		}
		return in.ImpactedServices[i].Service < in.ImpactedServices[j].Service
	})
	if len(in.ImpactedServices) > 10 {
		in.ImpactedServices = in.ImpactedServices[:10]
	}

	for ow := range globalOwnerSet {
		in.ImpactedOwners = append(in.ImpactedOwners, ow)
	}
	sort.Strings(in.ImpactedOwners)

	// 5. Active rules & policies (combine document_claims + policies table)
	ruleSeen := make(map[string]struct{})
	if rows, qErr := st.Pool().Query(ctx, `
		SELECT id::text, COALESCE(document_title, 'Rule'), COALESCE(modality, ''), COALESCE(status, 'UNVERIFIED'), COALESCE(document_path, '')
		FROM document_claims
		WHERE tenant_id = $1 AND workspace_id = $2
		ORDER BY CASE status WHEN 'CONTRADICTED' THEN 0 WHEN 'SUPPORTED' THEN 1 ELSE 2 END, document_title ASC
		LIMIT 10
	`, tenantID, workspaceID); qErr == nil {
		for rows.Next() {
			var r RuleSummary
			if rows.Scan(&r.ID, &r.Title, &r.Modality, &r.Status, &r.Source) == nil {
				ruleSeen[r.Title] = struct{}{}
				in.ActiveRules = append(in.ActiveRules, r)
			}
		}
		rows.Close()
	}
	if briefingDTO, bErr := st.GetBriefing(ctx, tenantID, workspaceID, workspaceName, agentID, "onboarding-brief"); bErr == nil && briefingDTO != nil {
		for _, title := range briefingDTO.Policies.Titles {
			if _, dup := ruleSeen[title]; dup {
				continue
			}
			ruleSeen[title] = struct{}{}
			in.ActiveRules = append(in.ActiveRules, RuleSummary{
				ID:     title,
				Title:  title,
				Status: "ACTIVE",
			})
		}
	}

	// 6. Recent decisions (decisions table -> workspace_documents ADRs -> recent git-history decisions)
	if rows, qErr := st.Pool().Query(ctx, `
		SELECT id::text, COALESCE(title, ''), COALESCE(status, ''), created_at::text
		FROM decisions
		WHERE tenant_id = $1 AND (workspace_id = $2 OR workspace_id IS NULL)
		ORDER BY created_at DESC
		LIMIT 10
	`, tenantID, workspaceID); qErr == nil {
		for rows.Next() {
			var d DecisionSummary
			if rows.Scan(&d.ID, &d.Title, &d.Status, &d.Date) == nil && d.Title != "" {
				in.RecentDecisions = append(in.RecentDecisions, d)
			}
		}
		rows.Close()
	}
	if len(in.RecentDecisions) == 0 {
		if rows, qErr := st.Pool().Query(ctx, `
			SELECT id::text, COALESCE(title, ''), COALESCE(status, 'INGESTED'), COALESCE(path, ''), updated_at::text
			FROM workspace_documents
			WHERE tenant_id = $1 AND workspace_id = $2 AND UPPER(COALESCE(doc_type, '')) IN ('ADR', 'DECISION', 'RULEBOOK')
			ORDER BY updated_at DESC
			LIMIT 8
		`, tenantID, workspaceID); qErr == nil {
			for rows.Next() {
				var d DecisionSummary
				if rows.Scan(&d.ID, &d.Title, &d.Status, &d.SourceRef, &d.Date) == nil && d.Title != "" {
					in.RecentDecisions = append(in.RecentDecisions, d)
				}
			}
			rows.Close()
		}
	}
	if len(in.RecentDecisions) == 0 && repoDir != "" {
		if rep, hErr := history.ScanWindow(ctx, history.Options{RepoDir: repoDir, MaxCommits: 25, IncludeAuthors: false}); hErr == nil && rep != nil {
			for _, hd := range rep.ExtractedDecisions {
				in.RecentDecisions = append(in.RecentDecisions, DecisionSummary{
					ID:        hd.SourceRef,
					Title:     hd.Title,
					Status:    "FROM_GIT_HISTORY",
					SourceRef: hd.SourceRef,
					Date:      hd.Date,
				})
				if len(in.RecentDecisions) >= 5 {
					break
				}
			}
		}
	}

	cs := store.NewClaimStore(st.Pool())
	if kItems, kErr := cs.SearchDocumentKnowledge(ctx, tenantID, workspaceID, "", "", 12); kErr == nil && len(kItems) > 0 {
		in.DocKnowledge = kItems
	}
	if rows, epErr := st.Pool().Query(ctx, `
		SELECT COALESCE(NULLIF(e.package, ''), '') || CASE WHEN COALESCE(e.package, '') <> '' THEN '.' ELSE '' END || e.name || ' (' || COALESCE(e.file_path, '') || ':' || COALESCE(e.line_start, 0)::text || ')'
		FROM entities e
		WHERE e.workspace_id = $1 AND e.is_exported = true AND e.kind IN ('function', 'method', 'class')
		  AND (e.name = 'main' OR e.name ILIKE 'Handle%' OR e.name ILIKE 'handle%' OR e.name ILIKE '%Router%' OR e.file_path ILIKE 'cmd/%')
		  `+store.AnchoredProductionSQL("e", "e.workspace_id")+`
		ORDER BY e.file_path ASC, e.line_start ASC
		LIMIT 10
	`, workspaceID); epErr == nil {
		for rows.Next() {
			var label string
			if rows.Scan(&label) == nil && label != "" {
				in.Entrypoints = append(in.Entrypoints, label)
			}
		}
		rows.Close()
	}

	return BuildOnboardingBrief(in), nil
}

func formatHubImpactSummary(r RiskySymbol) string {
	if r.BlastRadiusTotal == 0 {
		return fmt.Sprintf("%d direct callers", r.Callers)
	}
	return fmt.Sprintf("%d direct callers · %d total affected within 3 hops (CRIT %d / HIGH %d / MED %d / LOW %d) across %d file(s) and %d service(s)",
		r.Callers,
		r.BlastRadiusTotal,
		r.SeverityBreakdown.Critical,
		r.SeverityBreakdown.High,
		r.SeverityBreakdown.Medium,
		r.SeverityBreakdown.Low,
		r.AffectedFilesCount,
		len(r.ImpactedServices),
	)
}

// BuildOnboardingBrief normalizes, sorts, caps, and renders an OnboardingBrief
// so a new AI agent session starts with a concise, accurate picture of the repository.
func BuildOnboardingBrief(in OnboardingInput) *OnboardingBrief {
	ws := strings.TrimSpace(in.Workspace)
	if ws == "" {
		ws = "default"
	}

	comps := append([]ComponentSummary(nil), in.Components...)
	sort.Slice(comps, func(i, j int) bool {
		if comps[i].EntityCount != comps[j].EntityCount {
			return comps[i].EntityCount > comps[j].EntityCount
		}
		return comps[i].Name < comps[j].Name
	})
	if len(comps) > 10 {
		comps = comps[:10]
	}
	if in.Scale.Packages == 0 && len(comps) > 0 {
		in.Scale.Packages = len(comps)
	}

	risky := append([]RiskySymbol(nil), in.RiskyCode...)
	sort.Slice(risky, func(i, j int) bool {
		if risky[i].BlastRadiusTotal != risky[j].BlastRadiusTotal {
			return risky[i].BlastRadiusTotal > risky[j].BlastRadiusTotal
		}
		if risky[i].Callers != risky[j].Callers {
			return risky[i].Callers > risky[j].Callers
		}
		return risky[i].Name < risky[j].Name
	})
	if len(risky) > 8 {
		risky = risky[:8]
	}
	for i := range risky {
		if risky[i].Criticality == "" {
			switch {
			case risky[i].Callers >= 25 || risky[i].BlastRadiusTotal >= 50:
				risky[i].Criticality = "CRITICAL"
			case risky[i].Callers >= 10 || risky[i].BlastRadiusTotal >= 15:
				risky[i].Criticality = "HIGH"
			default:
				risky[i].Criticality = "MEDIUM"
			}
		}
		if risky[i].ImpactSummary == "" {
			risky[i].ImpactSummary = formatHubImpactSummary(risky[i])
		}
	}

	rules := append([]RuleSummary(nil), in.ActiveRules...)
	if len(rules) > 15 {
		rules = rules[:15]
	}

	decisions := append([]DecisionSummary(nil), in.RecentDecisions...)
	if len(decisions) > 10 {
		decisions = decisions[:10]
	}

	checklist := []string{
		fmt.Sprintf("Before editing a symbol, run `garuda.talon_pre_edit` (or `garuda talon brief <symbol> --workspace %s`).", ws),
		"Check impacted services and CODEOWNERS before touching CRITICAL/HIGH hubs.",
		fmt.Sprintf("Immediately after editing, run `garuda.talon_verify_edit` (or `garuda talon guard --workspace %s --diff HEAD`).", ws),
		"Propose new architectural constraints via `garuda.draft_adr` for human approval; never apply ADRs automatically.",
	}

	brief := &OnboardingBrief{
		Workspace:        ws,
		AgentID:          strings.TrimSpace(in.AgentID),
		FirstConnect:     in.FirstConnect,
		GeneratedAt:      time.Now().UTC().Format(time.RFC3339),
		CodeownersSource: in.CodeownersSource,
		Scale:            in.Scale,
		Components:       comps,
		RiskyCode:        risky,
		ImpactedServices: in.ImpactedServices,
		ImpactedOwners:   in.ImpactedOwners,
		ActiveRules:      rules,
		RecentDecisions:  decisions,
		DocKnowledge:     in.DocKnowledge,
		Entrypoints:      in.Entrypoints,
		AgentChecklist:   checklist,
	}
	brief.Markdown = RenderOnboardingMarkdown(brief)
	brief.EstimatedTokens = estimateTokenCount(brief.Markdown)
	return brief
}

func estimateTokenCount(s string) int {
	if len(s) == 0 {
		return 0
	}
	return (len(s) + 3) / 4
}

// ApplyTokenBudget enforces a strict deterministic character/token ceiling on an
// OnboardingBrief while preserving provenance and top hubs.
func ApplyTokenBudget(b *OnboardingBrief, maxTokens int) *OnboardingBrief {
	if b == nil || maxTokens <= 0 {
		return b
	}
	b.TokenBudget = maxTokens
	// Trim lowest-priority tails until rendered markdown fits within maxTokens.
	for estimateTokenCount(b.Markdown) > maxTokens {
		changed := false
		switch {
		case len(b.DocKnowledge) > 2:
			b.DocKnowledge = b.DocKnowledge[:len(b.DocKnowledge)-1]
			changed = true
		case len(b.Components) > 4:
			b.Components = b.Components[:len(b.Components)-1]
			changed = true
		case len(b.RiskyCode) > 3:
			b.RiskyCode = b.RiskyCode[:len(b.RiskyCode)-1]
			changed = true
		case len(b.ImpactedServices) > 3:
			b.ImpactedServices = b.ImpactedServices[:len(b.ImpactedServices)-1]
			changed = true
		case len(b.RecentDecisions) > 2:
			b.RecentDecisions = b.RecentDecisions[:len(b.RecentDecisions)-1]
			changed = true
		case len(b.ActiveRules) > 3:
			b.ActiveRules = b.ActiveRules[:len(b.ActiveRules)-1]
			changed = true
		case len(b.DocKnowledge) > 0:
			b.DocKnowledge = nil
			changed = true
		}
		if !changed {
			break
		}
		b.Truncated = true
		b.Markdown = RenderOnboardingMarkdown(b)
	}
	const truncSuffix = "\n\n... [truncated to budget]"
	maxChars := maxTokens * 4
	if maxChars > len(truncSuffix) && len(b.Markdown) > maxChars {
		b.Markdown = b.Markdown[:maxChars-len(truncSuffix)] + truncSuffix
		b.Truncated = true
	} else if len(b.Markdown) > maxChars && maxChars > 0 {
		b.Markdown = b.Markdown[:maxChars]
		b.Truncated = true
	}
	b.EstimatedTokens = estimateTokenCount(b.Markdown)
	return b
}

// RenderOnboardingMarkdown formats an OnboardingBrief as clean, scannable Markdown
// showing WHAT will be impacted, HOW MUCH, WHICH SERVICES, and WHO owns them.
func RenderOnboardingMarkdown(b *OnboardingBrief) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "# Garuda Onboarding Brief — Workspace `%s`\n\n", b.Workspace)
	fmt.Fprintf(&sb, "- **Scale:** %d repositories · %d packages · %d entities · %d relationships\n",
		b.Scale.Repositories, b.Scale.Packages, b.Scale.Entities, b.Scale.Relationships)
	if b.FirstConnect {
		sb.WriteString("- **Session:** First connect (initial orientation brief)\n")
	}
	if b.CodeownersSource != "" {
		fmt.Fprintf(&sb, "- **Ownership Map:** Loaded from `%s`\n", b.CodeownersSource)
	} else {
		sb.WriteString("- **Ownership Map:** No `CODEOWNERS` file found (add `.github/CODEOWNERS` to map impacted services to teams)\n")
	}
	sb.WriteString("\n")

	sb.WriteString("## 1. Key Components & Services\n")
	if len(b.Components) == 0 {
		sb.WriteString("_No indexed components yet. Run `garuda analyze . --save` to populate the workspace._\n\n")
	} else {
		for _, c := range b.Components {
			svc := c.Service
			if svc == "" {
				svc = c.Name
			}
			ownerNote := ""
			if len(c.Owners) > 0 {
				ownerNote = " · owners: " + strings.Join(c.Owners, ", ")
			}
			if c.FileCount > 0 {
				fmt.Fprintf(&sb, "- **`%s`** (`%s`) — %d entities across %d files%s\n", svc, c.Name, c.EntityCount, c.FileCount, ownerNote)
			} else {
				fmt.Fprintf(&sb, "- **`%s`** (`%s`) — %d entities%s\n", svc, c.Name, c.EntityCount, ownerNote)
			}
		}
		sb.WriteString("\n")
	}

	sb.WriteString("## 2. Risky Code, Blast Radius & Who/What Is Impacted\n")
	if len(b.RiskyCode) == 0 {
		sb.WriteString("_No high-centrality hubs recorded yet._\n\n")
	} else {
		for _, r := range b.RiskyCode {
			loc := r.Package
			if r.File != "" {
				loc = r.File
			}
			fmt.Fprintf(&sb, "- **[%s]** `%s` (%s, `%s`)\n", r.Criticality, r.Name, r.Kind, loc)
			fmt.Fprintf(&sb, "  - **Impact & Reach:** %s\n", r.ImpactSummary)
			if len(r.ImpactedServices) > 0 {
				fmt.Fprintf(&sb, "  - **Impacted Services / Packages:** `%s`\n", strings.Join(r.ImpactedServices, "`, `"))
			}
			if len(r.ImpactedOwners) > 0 {
				fmt.Fprintf(&sb, "  - **Impacted Owners (CODEOWNERS):** %s\n", strings.Join(r.ImpactedOwners, ", "))
			} else if b.CodeownersSource == "" {
				sb.WriteString("  - **Impacted Owners:** _Unmapped (add `.github/CODEOWNERS` to tag teams automatically)_\n")
			}
			if len(r.SampleCallers) > 0 {
				fmt.Fprintf(&sb, "  - **Sample Affected Callers:** %s\n", strings.Join(r.SampleCallers, ", "))
			}
		}
		sb.WriteString("\n")
	}

	sb.WriteString("## 3. Impacted Services & Ownership Summary\n")
	if len(b.ImpactedServices) == 0 {
		sb.WriteString("_No cross-service blast-radius exposure recorded yet._\n\n")
	} else {
		for _, svc := range b.ImpactedServices {
			owners := "Unmapped"
			if len(svc.Owners) > 0 {
				owners = strings.Join(svc.Owners, ", ")
			}
			hubs := ""
			if len(svc.ExposedByHubs) > 0 {
				hubs = " (via `" + strings.Join(svc.ExposedByHubs, "`, `") + "`)"
			}
			fmt.Fprintf(&sb, "- **`%s`** — %d impacted entities%s · **Owners:** %s\n",
				svc.Service, svc.AffectedEntities, hubs, owners)
		}
		sb.WriteString("\n")
	}

	sb.WriteString("## 4. Active Rules & Policies\n")
	if len(b.ActiveRules) == 0 {
		sb.WriteString("_No active rules or ingested policy documents._\n\n")
	} else {
		for _, rule := range b.ActiveRules {
			fmt.Fprintf(&sb, "- **[%s]** `%s`: %s\n", rule.Status, rule.ID, rule.Title)
		}
		sb.WriteString("\n")
	}

	sb.WriteString("## 5. Recent Decisions\n")
	if len(b.RecentDecisions) == 0 {
		sb.WriteString("_No recorded architectural decisions yet. Run `garuda adr draft` or `garuda docs ingest docs/adr`._\n\n")
	} else {
		for _, d := range b.RecentDecisions {
			ref := ""
			if d.SourceRef != "" {
				ref = fmt.Sprintf(" (`%s`)", d.SourceRef)
			}
			fmt.Fprintf(&sb, "- **%s**: %s%s\n", d.ID, d.Title, ref)
		}
		sb.WriteString("\n")
	}

	if len(b.DocKnowledge) > 0 {
		sb.WriteString("## 5c. Non-Normative Documentation Provenance\n")
		for _, k := range b.DocKnowledge {
			fmt.Fprintf(&sb, "- **`%s` L%d-%d** (`%s`): %s\n", k.DocumentPath, k.LineStart, k.LineEnd, k.SectionHeading, k.Summary)
		}
		sb.WriteString("\n")
	}

	if len(b.Entrypoints) > 0 {
		sb.WriteString("## 5d. Discovered Entrypoints\n")
		for _, ep := range b.Entrypoints {
			fmt.Fprintf(&sb, "- `%s`\n", ep)
		}
		sb.WriteString("\n")
	}

	sb.WriteString("## 6. Agent Workflow Checklist\n")
	for i, step := range b.AgentChecklist {
		fmt.Fprintf(&sb, "%d. %s\n", i+1, step)
	}
	return sb.String()
}
