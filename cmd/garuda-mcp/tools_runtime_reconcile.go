// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/myshra777-ai/garuda/internal/runtime"
)

// handleRuntimeReconcile implements `garuda.runtime_reconcile` (P7 Live Runtime OTel Reconciliation).
func (s *MCPServer) handleRuntimeReconcile(args map[string]interface{}) (interface{}, error) {
	wsName, _ := args["workspace"].(string)
	if strings.TrimSpace(wsName) == "" {
		wsName = defaultWorkspaceName()
	}

	repoDir, _ := args["repo_dir"].(string)
	if strings.TrimSpace(repoDir) == "" || strings.TrimSpace(repoDir) == "." {
		repoDir = resolveMCPRepoRoot()
	} else {
		confined, ok := confineToAny(mcpAllowedRoots(), repoDir)
		if !ok {
			return map[string]interface{}{
				"status":         "rejected",
				"rejected_field": "repo_dir",
				"reason":         fmt.Sprintf("repo_dir %q is outside allowed MCP roots", repoDir),
			}, nil
		}
		repoDir = confined
	}

	var (
		obs    []runtime.RuntimeObservation
		source string
		err    error
	)
	otelFile, _ := args["otel_file"].(string)
	otelJSON, _ := args["otel_json"].(string)
	switch {
	case strings.TrimSpace(otelFile) != "":
		confinedFile, ok := confinePath(repoDir, otelFile)
		if !ok {
			return map[string]interface{}{
				"status":         "rejected",
				"rejected_field": "otel_file",
				"reason":         fmt.Sprintf("otel_file %q escapes repository root", otelFile),
			}, nil
		}
		source = otelFile
		obs, err = runtime.ParseOTLPTraceFile(confinedFile)
	case strings.TrimSpace(otelJSON) != "":
		source = "inline-otlp-json"
		obs, err = runtime.ParseOTLPTraceBytes([]byte(otelJSON))
	default:
		source = "empty"
		obs = []runtime.RuntimeObservation{}
	}
	if err != nil {
		return map[string]interface{}{"status": "error", "reason": err.Error()}, nil
	}

	var staticSyms []runtime.StaticSymbol
	if s.store != nil && s.safePool() != nil {
		if _, wsID, rErr := s.resolveTenantAndWorkspace(args); rErr == nil {
			rows, qErr := s.safePool().Query(context.Background(), `
				SELECT name, COALESCE(package, ''), COALESCE(kind, ''), COALESCE(file_path, ''), is_exported
				FROM entities
				WHERE workspace_id = $1 AND is_exported = true AND kind IN ('function', 'method')
				ORDER BY name
				LIMIT 1000
			`, wsID)
			if qErr == nil {
				defer rows.Close()
				for rows.Next() {
					var sym runtime.StaticSymbol
					if rows.Scan(&sym.Name, &sym.Package, &sym.Kind, &sym.File, &sym.IsExported) == nil {
						staticSyms = append(staticSyms, sym)
					}
				}
			}
		}
	}

	report := runtime.ReconcileStaticAndRuntime(wsName, source, staticSyms, obs)
	return map[string]interface{}{
		"status":   "ok",
		"report":   report,
		"markdown": runtime.FormatReconciliationMarkdown(report),
	}, nil
}
