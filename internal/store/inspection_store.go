// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/myshra777-ai/garuda/internal/analyzer"
)

// InspectionClaim describes a resolved outgoing, incoming, or module import relationship.
type InspectionClaim struct {
	ClaimType       string `json:"claim_type"`
	TargetID        string `json:"target_id"`
	TargetName      string `json:"target_name"`
	TargetQualified string `json:"target_qualified,omitempty"`
	TargetKind      string `json:"target_kind,omitempty"`
	TargetPackage string `json:"target_package,omitempty"`
	TargetFile    string `json:"target_file,omitempty"`
	LineStart     int    `json:"line_start,omitempty"`
	IsTypeOnly    bool   `json:"is_type_only,omitempty"`
	ViaModule     bool   `json:"via_module,omitempty"`
}

type EntityInspection struct {
	ID             string            `json:"id"`
	Name           string            `json:"name"`
	Kind           string            `json:"kind"`
	Package        string            `json:"package"`
	FilePath       string            `json:"file_path"`
	LineStart      int               `json:"line_start,omitempty"`
	LineEnd        int               `json:"line_end,omitempty"`
	Signature      string            `json:"signature"`
	IsExported     bool              `json:"is_exported"`
	Fields         []analyzer.Field  `json:"fields,omitempty"`
	Methods        []analyzer.Method `json:"methods,omitempty"`
	Outgoing       []InspectionClaim `json:"outgoing,omitempty"`
	Incoming       []InspectionClaim `json:"incoming,omitempty"`
	ModuleImports  []InspectionClaim `json:"module_imports,omitempty"`
	OutgoingClaims []string          `json:"outgoing_claims,omitempty"`
	IncomingClaims []string          `json:"incoming_claims,omitempty"`
}

type EntityListing struct {
	Name       string
	Kind       string
	Package    string
	FilePath   string
	IsExported bool
}

type GraphEntityNode struct {
	ID         string
	Name       string
	Kind       string
	Package    string
	FilePath   string
	IsExported bool
}

type GraphClaimEdge struct {
	From string
	To   string
	Type string
}

func qualifiedDisplayName(pkg, name string) string {
	n := strings.TrimSpace(name)
	p := strings.TrimSpace(pkg)
	if p == "" || n == "" || strings.Contains(n, ".") || strings.Contains(n, "/") {
		return n
	}
	if idx := strings.LastIndex(p, "/"); idx >= 0 && idx+1 < len(p) {
		p = p[idx+1:]
	}
	if idx := strings.LastIndex(p, "."); idx >= 0 && idx+1 < len(p) {
		p = p[idx+1:]
	}
	if p == "" || p == n {
		return n
	}
	return p + "." + n
}

func formatInspectionClaimLine(dirArrow string, ic InspectionClaim) string {
	display := qualifiedDisplayName(ic.TargetPackage, ic.TargetName)
	loc := ic.TargetFile
	if loc != "" && ic.LineStart > 0 {
		loc = fmt.Sprintf("%s:%d", loc, ic.LineStart)
	}
	suffix := ""
	if ic.IsTypeOnly {
		suffix += " [type-only]"
	}
	if ic.ViaModule {
		suffix += " [file-module]"
	}
	if loc != "" {
		return fmt.Sprintf("      • %s %s %s (%s)%s", ic.ClaimType, dirArrow, display, loc, suffix)
	}
	return fmt.Sprintf("      • %s %s %s%s", ic.ClaimType, dirArrow, display, suffix)
}

// InspectEntityDetails retrieves full entity metadata and resolved incoming/outgoing/module claims.
func (s *PostgresStore) InspectEntityDetails(ctx context.Context, tenantID, workspaceID uuid.UUID, entityName string) (*EntityInspection, error) {
	var insp EntityInspection
	var fieldsJSON, methodsJSON []byte

	targetID, resolveErr := s.ResolveImpactTarget(ctx, workspaceID, entityName)
	var err error
	if resolveErr == nil && targetID != uuid.Nil {
		err = s.pool.QueryRow(ctx, `
			SELECT id, name, kind, COALESCE(package, ''), COALESCE(file_path, ''),
			       COALESCE(line_start, 0), COALESCE(line_end, 0),
			       COALESCE(fields, '[]'::jsonb), COALESCE(methods, '[]'::jsonb),
			       COALESCE(signature, ''), COALESCE(is_exported, false)
			FROM entities
			WHERE tenant_id = $1 AND workspace_id = $2 AND id = $3
		`, tenantID, workspaceID, targetID).Scan(
			&insp.ID, &insp.Name, &insp.Kind, &insp.Package, &insp.FilePath,
			&insp.LineStart, &insp.LineEnd,
			&fieldsJSON, &methodsJSON, &insp.Signature, &insp.IsExported,
		)
	} else {
		// Suffix / file-path fallback so module stems like "high_level" or dotted symbols resolve cleanly.
		err = s.pool.QueryRow(ctx, `
			SELECT e.id, e.name, e.kind, COALESCE(e.package, ''), COALESCE(e.file_path, ''),
			       COALESCE(e.line_start, 0), COALESCE(e.line_end, 0),
			       COALESCE(e.fields, '[]'::jsonb), COALESCE(e.methods, '[]'::jsonb),
			       COALESCE(e.signature, ''), COALESCE(e.is_exported, false)
			FROM entities e
			WHERE e.tenant_id = $1 AND e.workspace_id = $2 AND e.kind != 'external'
			  AND (
			      e.name = $3
			      OR e.name ILIKE '%.' || $3
			      OR COALESCE(e.package, '') || '.' || e.name = $3
			      OR COALESCE(e.receiver_type, '') || '.' || e.name = $3
			      OR e.file_path ILIKE '%/' || $3
			      OR e.file_path ILIKE '%/' || $3 || '.%'
			  )
			ORDER BY
			  CASE WHEN e.name = $3 THEN 0 WHEN e.name ILIKE '%.' || $3 THEN 1 WHEN e.kind IN ('struct','class','function') THEN 2 ELSE 3 END,
			  e.is_exported DESC, e.line_start ASC, e.id ASC
			LIMIT 1
		`, tenantID, workspaceID, strings.TrimSpace(entityName)).Scan(
			&insp.ID, &insp.Name, &insp.Kind, &insp.Package, &insp.FilePath,
			&insp.LineStart, &insp.LineEnd,
			&fieldsJSON, &methodsJSON, &insp.Signature, &insp.IsExported,
		)
	}
	if err != nil {
		return nil, fmt.Errorf("entity '%s' not found: %w", entityName, err)
	}

	if len(fieldsJSON) > 0 {
		_ = json.Unmarshal(fieldsJSON, &insp.Fields)
	}
	if len(methodsJSON) > 0 {
		_ = json.Unmarshal(methodsJSON, &insp.Methods)
	}

	seenOut := map[string]bool{}
	rowsOut, err := s.pool.Query(ctx, `
		SELECT c.claim_type,
		       COALESCE(t.id::text, c.to_entity_id::text),
		       COALESCE(NULLIF(t.name, ''), c.to_entity_id::text),
		       COALESCE(t.kind, ''), COALESCE(t.package, ''), COALESCE(t.file_path, ''),
		       COALESCE(t.line_start, 0), COALESCE(c.is_type_only, false)
		FROM claims c
		LEFT JOIN entities t ON t.id = c.to_entity_id
		WHERE c.tenant_id = $1 AND c.workspace_id = $2 AND c.from_entity_id = $3
		ORDER BY c.claim_type ASC, t.name ASC
	`, tenantID, workspaceID, insp.ID)
	if err == nil {
		defer rowsOut.Close()
		for rowsOut.Next() {
			var ic InspectionClaim
			if err := rowsOut.Scan(&ic.ClaimType, &ic.TargetID, &ic.TargetName, &ic.TargetKind, &ic.TargetPackage, &ic.TargetFile, &ic.LineStart, &ic.IsTypeOnly); err == nil {
				ic.TargetQualified = qualifiedDisplayName(ic.TargetPackage, ic.TargetName)
				key := ic.ClaimType + "|" + ic.TargetQualified
				if !seenOut[key] {
					seenOut[key] = true
					insp.Outgoing = append(insp.Outgoing, ic)
					insp.OutgoingClaims = append(insp.OutgoingClaims, formatInspectionClaimLine("->", ic))
				}
			}
		}
	}

	// Include enclosing file/module IMPORTS so inspecting a function/class/file also reveals module dependencies.
	if strings.TrimSpace(insp.FilePath) != "" {
		rowsMod, mErr := s.pool.Query(ctx, `
			SELECT c.claim_type,
			       COALESCE(t.id::text, c.to_entity_id::text),
			       COALESCE(NULLIF(t.name, ''), c.to_entity_id::text),
			       COALESCE(t.kind, ''), COALESCE(t.package, ''), COALESCE(t.file_path, ''),
			       COALESCE(t.line_start, 0), COALESCE(c.is_type_only, false)
			FROM claims c
			JOIN entities mod ON mod.id = c.from_entity_id
			LEFT JOIN entities t ON t.id = c.to_entity_id
			WHERE c.tenant_id = $1 AND c.workspace_id = $2
			  AND mod.file_path = $3 AND mod.id <> $4
			  AND c.claim_type = 'IMPORTS'
			ORDER BY t.name ASC
		`, tenantID, workspaceID, insp.FilePath, insp.ID)
		if mErr == nil {
			defer rowsMod.Close()
			for rowsMod.Next() {
				var ic InspectionClaim
				if rowsMod.Scan(&ic.ClaimType, &ic.TargetID, &ic.TargetName, &ic.TargetKind, &ic.TargetPackage, &ic.TargetFile, &ic.LineStart, &ic.IsTypeOnly) == nil {
					ic.ViaModule = true
					ic.TargetQualified = qualifiedDisplayName(ic.TargetPackage, ic.TargetName)
					insp.ModuleImports = append(insp.ModuleImports, ic)
					key := ic.ClaimType + "|" + ic.TargetQualified
					if !seenOut[key] {
						seenOut[key] = true
						insp.Outgoing = append(insp.Outgoing, ic)
						insp.OutgoingClaims = append(insp.OutgoingClaims, formatInspectionClaimLine("->", ic))
					}
				}
			}
		}
	}

	rowsIn, err := s.pool.Query(ctx, `
		SELECT c.claim_type,
		       COALESCE(f.id::text, c.from_entity_id::text),
		       COALESCE(NULLIF(f.name, ''), c.from_entity_id::text),
		       COALESCE(f.kind, ''), COALESCE(f.package, ''), COALESCE(f.file_path, ''),
		       COALESCE(f.line_start, 0), COALESCE(c.is_type_only, false)
		FROM claims c
		JOIN entities f ON f.id = c.from_entity_id
		WHERE c.tenant_id = $1 AND c.workspace_id = $2 AND c.to_entity_id = $3
		ORDER BY c.claim_type ASC, f.name ASC
	`, tenantID, workspaceID, insp.ID)
	if err == nil {
		defer rowsIn.Close()
		for rowsIn.Next() {
			var ic InspectionClaim
			if err := rowsIn.Scan(&ic.ClaimType, &ic.TargetID, &ic.TargetName, &ic.TargetKind, &ic.TargetPackage, &ic.TargetFile, &ic.LineStart, &ic.IsTypeOnly); err == nil {
				ic.TargetQualified = qualifiedDisplayName(ic.TargetPackage, ic.TargetName)
				insp.Incoming = append(insp.Incoming, ic)
				insp.IncomingClaims = append(insp.IncomingClaims, formatInspectionClaimLine("<-", ic))
			}
		}
	}

	return &insp, nil
}

// ListWorkspaceEntities lists all entities in a given workspace.
func (s *PostgresStore) ListWorkspaceEntities(ctx context.Context, tenantID, workspaceID uuid.UUID) ([]EntityListing, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT name, kind, package, file_path, is_exported
		FROM entities
		WHERE tenant_id = $1 AND workspace_id = $2
		ORDER BY package, name
	`, tenantID, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("failed to query workspace entities: %w", err)
	}
	defer rows.Close()

	var entities []EntityListing
	for rows.Next() {
		var e EntityListing
		if err := rows.Scan(&e.Name, &e.Kind, &e.Package, &e.FilePath, &e.IsExported); err != nil {
			return nil, err
		}
		entities = append(entities, e)
	}
	return entities, rows.Err()
}

// FindRepositoryByFilter resolves a repository in a workspace by UUID, URL pattern, or module path.
func (s *PostgresStore) FindRepositoryByFilter(ctx context.Context, workspaceID uuid.UUID, filter string) (*Repository, error) {
	if filter == "" {
		return nil, nil
	}
	var r Repository
	if repoUUID, err := uuid.Parse(filter); err == nil {
		err := s.pool.QueryRow(ctx, `
			SELECT id, url, default_branch, language, module_path, enabled, analysis_status
			FROM repositories
			WHERE workspace_id = $1 AND id = $2
		`, workspaceID, repoUUID).Scan(&r.ID, &r.URL, &r.DefaultBranch, &r.Language, &r.ModulePath, &r.Enabled, &r.AnalysisStatus)
		if err != nil {
			return nil, err
		}
		return &r, nil
	}

	err := s.pool.QueryRow(ctx, `
		SELECT id, url, default_branch, language, module_path, enabled, analysis_status
		FROM repositories
		WHERE workspace_id = $1 AND (url LIKE $2 OR module_path = $3)
		LIMIT 1
	`, workspaceID, "%"+filter+"%", filter).Scan(&r.ID, &r.URL, &r.DefaultBranch, &r.Language, &r.ModulePath, &r.Enabled, &r.AnalysisStatus)
	if err != nil {
		return nil, err
	}
	return &r, nil
}

// GetWorkspaceGraphElements retrieves nodes and edges for graph generation.
func (s *PostgresStore) GetWorkspaceGraphElements(ctx context.Context, tenantID, workspaceID uuid.UUID, repoID *uuid.UUID) ([]GraphEntityNode, []GraphClaimEdge, error) {
	query := `
		SELECT
			id,
			COALESCE(name, 'unknown') as name,
			COALESCE(kind, 'unknown') as kind,
			COALESCE(package, '') as package,
			COALESCE(file_path, '') as file_path,
			COALESCE(is_exported, false) as is_exported
		FROM entities
		WHERE tenant_id = $1 AND workspace_id = $2
	`
	args := []interface{}{tenantID, workspaceID}
	if repoID != nil {
		query += ` AND repository_id = $3`
		args = append(args, *repoID)
	}

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to query entities for graph: %w", err)
	}
	defer rows.Close()

	var nodes []GraphEntityNode
	for rows.Next() {
		var n GraphEntityNode
		if err := rows.Scan(&n.ID, &n.Name, &n.Kind, &n.Package, &n.FilePath, &n.IsExported); err != nil {
			return nil, nil, err
		}
		nodes = append(nodes, n)
	}

	claimRows, err := s.pool.Query(ctx, `
		SELECT from_entity_id, to_entity_id, claim_type
		FROM claims
		WHERE tenant_id = $1 AND workspace_id = $2
	`, tenantID, workspaceID)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to query claims for graph: %w", err)
	}
	defer claimRows.Close()

	var edges []GraphClaimEdge
	for claimRows.Next() {
		var fromID, toID uuid.UUID
		var claimType string
		if err := claimRows.Scan(&fromID, &toID, &claimType); err != nil {
			continue
		}
		if fromID == uuid.Nil || toID == uuid.Nil {
			continue
		}
		edges = append(edges, GraphClaimEdge{
			From: fromID.String(),
			To:   toID.String(),
			Type: claimType,
		})
	}

	return nodes, edges, nil
}
