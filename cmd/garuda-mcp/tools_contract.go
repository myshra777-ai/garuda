// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"strings"

	"github.com/myshra777-ai/garuda/internal/contract"
)

// handleContractAudit implements `garuda.contract_audit` (P5 Contract Intelligence).
// Scans OpenAPI, Protobuf, and GraphQL specifications against Go/JS/TS/Python
// routes and client calls to detect contractual holes, undocumented endpoints,
// and ghost dependencies, or diffs two OpenAPI specs for breaking changes.
func (s *MCPServer) handleContractAudit(args map[string]interface{}) (interface{}, error) {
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

	baseSpec, _ := args["base_spec"].(string)
	headSpec, _ := args["head_spec"].(string)
	if strings.TrimSpace(baseSpec) != "" || strings.TrimSpace(headSpec) != "" {
		if strings.TrimSpace(baseSpec) == "" || strings.TrimSpace(headSpec) == "" {
			return map[string]interface{}{
				"status": "error",
				"reason": "both base_spec and head_spec are required for contract diff mode",
			}, nil
		}
		cBase, ok1 := confinePath(repoDir, baseSpec)
		cHead, ok2 := confinePath(repoDir, headSpec)
		if !ok1 || !ok2 {
			return map[string]interface{}{
				"status":         "rejected",
				"rejected_field": "base_spec",
				"reason":         "spec paths must stay inside repository root",
			}, nil
		}
		diff, err := contract.DiffOpenAPIFiles(cBase, cHead)
		if err != nil {
			return map[string]interface{}{"status": "error", "reason": err.Error()}, nil
		}
		return map[string]interface{}{
			"status":   "ok",
			"mode":     "diff",
			"diff":     diff,
			"markdown": contract.FormatDiffMarkdown(diff),
		}, nil
	}

	report, err := contract.AnalyzeRepository(repoDir)
	if err != nil {
		return map[string]interface{}{"status": "error", "reason": err.Error()}, nil
	}
	return map[string]interface{}{
		"status":   "ok",
		"mode":     "scan",
		"report":   report,
		"markdown": contract.FormatReportMarkdown(report),
	}, nil
}
