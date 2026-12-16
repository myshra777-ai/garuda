// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"sort"
	"sync"
)

var toolArgWhitelist = map[string][]string{
	"garuda.briefing":                    {"workspace", "tenant_id", "agent_id"},
	"garuda.entities":                    {"workspace", "package", "kind", "limit", "cursor", "offset", "include_fixtures", "scope", "tenant_id"},
	"garuda.find_entity":                 {"workspace", "name", "name_pattern", "kind", "package", "file_path_contains", "exported_only", "include_fixtures", "scope", "limit", "tenant_id"},
	"garuda.inspect":                     {"workspace", "entity_id", "name", "include_fixtures", "scope", "tenant_id"},
	"garuda.neighbors":                   {"workspace", "entity_id", "name", "edge_kinds", "include_external", "include_fixtures", "limit", "cursor", "offset", "tenant_id"},
	"garuda.subclasses":                  {"workspace", "entity_id", "name", "language", "include_fixtures", "limit", "tenant_id"},
	"garuda.implementers":                {"workspace", "entity_id", "name", "include_fixtures", "limit", "tenant_id"},
	"garuda.blast_radius":                {"workspace", "entity_id", "name", "symbol", "depth", "min_confidence", "include_fixtures", "tenant_id"},
	"garuda.query":                       {},
	"garuda.query_claims":                {"workspace", "subject", "status", "tenant_id"},
	"garuda.policy.list":                 {"tenant_id"},
	"garuda.policy.evaluate":             {"workspace", "subject_kind", "subject_id", "target", "include_fixtures", "tenant_id"},
	"garuda.verify_policy_evaluation":    {"evaluation_id", "tenant_id"},
	"garuda.verify_evidence":             {"evidence_id", "evaluation_id", "decision_id", "workspace", "tenant_id"},
	"garuda.governance.status":           {"workspace", "tenant_id"},
	"garuda.check_drift":                 {"workspace", "tenant_id"},
	"garuda.get_lineage":                 {"decision_id", "actor", "symbol", "name", "entity_id", "workspace", "tenant_id"},
	"garuda.get_impact":                  {"decision_id", "entity_id", "symbol", "name", "include_fixtures", "workspace", "tenant_id"},
	"garuda.detect_contradictions":       {"workspace", "scope", "status", "tenant_id"},
	"garuda.propose_decision":            {"scope_domain", "scope_system", "workspace", "tenant_id"},
	"garuda.create_task":                 {"workspace", "title", "description", "priority", "owner_agent_id", "target_agent_id", "agent_id", "task_id", "scope_domain", "scope_system", "tenant_id"},
	"garuda.handoff":                     {"task_id", "source_agent_id", "target_agent_id", "reason", "checkpoint_digest", "workspace", "tenant_id"},
	"garuda.resume":                      {"agent_id", "checkpoint_id", "workspace", "tenant_id", "inspect_only", "current_revision", "current_policy_digest", "current_graph_fingerprint", "acknowledge_drift"},
	"garuda.talon_pre_edit":              {"workspace", "target", "symbol", "file", "include_fixtures", "tenant_id"},
	"garuda.talon_verify_edit":           {"workspace", "repo_dir", "staged", "diff", "files", "save_ledger", "save_to_ledger", "tenant_id"},
	"garuda.disambiguate_logic":          {"workspace", "team", "concept", "include_fixtures", "tenant_id"},
	"garuda.decide_logic_variant":        {"workspace", "team", "variant_id", "decision_action", "custom_weight", "approved_by", "tenant_id"},
	"garuda.audit_data_discrepancy":      {"workspace", "metric", "team_a_name", "team_a_cr", "team_a_crore", "team_a_val", "team_b_name", "team_b_cr", "team_b_crore", "team_b_val", "include_fixtures", "tenant_id"},
	"garuda.reconcile_data_audit":        {"workspace", "audit_id", "metric", "approved_by", "tenant_id"},
	"garuda.audit_financial_discrepancy": {"workspace", "metric", "team_a_name", "team_a_cr", "team_a_crore", "team_a_val", "team_b_name", "team_b_cr", "team_b_crore", "team_b_val", "include_fixtures", "tenant_id"},
	"garuda.reconcile_financial_audit":   {"workspace", "audit_id", "metric", "approved_by", "tenant_id"},
	"garuda.synthesize_rulebook":         {"workspace", "output", "output_path", "path", "tenant_id"},
	"garuda.approve_base_rulebook":       {"workspace", "approved_by", "output", "output_path", "path", "tenant_id"},
	"garuda.criticality_tiers":           {"workspace", "tier_filter", "surface_name", "package_pattern", "criticality_tier", "tenant_id"},
	"garuda.docs_graph":                  {"workspace", "doc_type", "query", "include_knowledge", "tenant_id"},
	"garuda.docs_ingest":                 {"workspace", "path", "title", "doc_type", "tenant_id"},
	"garuda.doctor_diagnose":             {"workspace", "fix", "tenant_id"},
	"garuda.build_matrix_check":          {"workspace", "repo_dir", "diff", "tenant_id"},
	"garuda.hygiene_report":              {"workspace", "limit", "include_fixtures", "tenant_id"},
	"garuda.reset_audit_state":           {"workspace", "purge_docs", "tenant_id"},
	"garuda.create_workspace":            {"workspace", "name", "tenant_id"},
	"garuda.verify_receipt":              {"workspace", "receipt_hash", "tenant_id"},
	"garuda.diff_snapshots":              {"workspace", "tenant_id"},
	"garuda.diff_impact":                 {"workspace", "repo_dir", "staged", "diff", "files", "tenant_id"},
	"garuda.symbol_test_coverage":        {"workspace", "symbol", "name", "package", "include_fixtures", "tenant_id"},
	"garuda.snapshot":                    {"tenant_id", "workspace"},
	"garuda.explain_claim":               {"tenant_id", "workspace", "claim_id", "id"},
	"garuda.snippet":                     {"tenant_id", "workspace", "entity_id", "name", "file_path", "line_start", "include_fixtures"},
	"garuda.summary":                     {"tenant_id", "workspace", "scope"},
	"garuda.owners":                      {"tenant_id", "workspace", "entity_id", "name"},
	"garuda.verify_claim":                {"tenant_id", "workspace", "claim", "text", "claim_id", "from_symbol", "predicate", "to_symbol"},
	"garuda.test_coverage":               {"tenant_id", "workspace", "symbol", "name", "package", "include_fixtures"},
	"garuda.audit_export":                {"workspace", "format", "tenant_id"},
	"garuda.preflight_bundle":            {"workspace", "target", "symbol", "name", "include_fixtures", "tenant_id"},
	"garuda.change_history":              {"workspace", "repo_dir", "limit", "since_commit", "file", "line", "include_authors", "tenant_id"},
	"garuda.onboarding_brief":            {"workspace", "agent_id", "tenant_id"},
	"garuda.draft_adr":                   {"workspace", "number", "title", "context", "decision", "consequences", "rule_subject", "rule_modality", "rule_predicate", "rule_object", "severity", "tenant_id"},
	"garuda.pr_brief":                    {"workspace", "symbol", "target", "diff", "staged", "files", "services", "repo_dir", "max_depth", "include_inferred", "format", "tenant_id"},
	"garuda.contract_audit":              {"repo_dir", "base_spec", "head_spec", "format", "workspace", "tenant_id"},
	"garuda.runtime_reconcile":           {"otel_file", "otel_json", "repo_dir", "workspace", "tenant_id"},
}

func filterArgs(toolName string, args map[string]interface{}) map[string]interface{} {
	allow, ok := toolArgWhitelist[toolName]
	if !ok || len(allow) == 0 {
		return map[string]interface{}{}
	}
	out := make(map[string]interface{}, len(allow))
	for _, key := range allow {
		if v, ok := args[key]; ok {
			out[key] = v
		}
	}
	return out
}

var (
	acceptedArgsOnce sync.Once
	acceptedArgs     map[string]map[string]bool
)

// unknownToolArgs reports arguments a tool neither declares in its schema nor
// reads (toolArgWhitelist lists the undeclared ones handlers accept). Unknown
// arguments used to be dropped silently, so a guessed name such as "query"
// on find_entity returned the workspace's top hubs instead of an error.
func unknownToolArgs(toolName string, args map[string]interface{}) (unknown, accepted []string) {
	acceptedArgsOnce.Do(func() {
		acceptedArgs = make(map[string]map[string]bool, len(allTools))
		for _, tool := range allTools {
			name, _ := tool["name"].(string)
			set := map[string]bool{"agent_id": true}
			if schema, ok := tool["inputSchema"].(map[string]interface{}); ok {
				if props, ok := schema["properties"].(map[string]interface{}); ok {
					for k := range props {
						set[k] = true
					}
				}
			}
			for _, k := range toolArgWhitelist[name] {
				set[k] = true
			}
			acceptedArgs[name] = set
		}
	})
	set, ok := acceptedArgs[toolName]
	if !ok {
		return nil, nil
	}
	for k := range args {
		if !set[k] {
			unknown = append(unknown, k)
		}
	}
	if len(unknown) == 0 {
		return nil, nil
	}
	for k := range set {
		accepted = append(accepted, k)
	}
	sort.Strings(unknown)
	sort.Strings(accepted)
	return unknown, accepted
}
