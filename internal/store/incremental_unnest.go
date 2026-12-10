// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/myshra777-ai/garuda/internal/analyzer"
)

const incrementalUnnestChunkSize = 2000

type entityUpsertRow struct {
	id          uuid.UUID
	tenantID    uuid.UUID
	workspaceID uuid.UUID
	repoID      uuid.UUID
	analysisID  uuid.UUID
	name        string
	kind        string
	pkg         string
	pkgPath     string
	modPath     string
	recvType    string
	filePath    string
	commitSHA   string
	line        int
	lineStart   int
	lineEnd     int
	signature   string
	fieldsJSON  []byte
	methodsJSON []byte
	isExported  bool
	language    string
	isGenerated bool
}

type extStubRow struct {
	id          uuid.UUID
	tenantID    uuid.UUID
	workspaceID uuid.UUID
	repoID      uuid.UUID
	analysisID  uuid.UUID
	name        string
	pkgPath     string
	modPath     string
	commitSHA   string
}

type claimUpsertRow struct {
	id               uuid.UUID
	tenantID         uuid.UUID
	workspaceID      uuid.UUID
	repoID           uuid.UUID
	snapshotID       uuid.UUID
	fromID           uuid.UUID
	toID             uuid.UUID
	claimType        string
	epistemicClass   string
	confidence       float64
	resolutionStatus string
	resolutionMethod string
	isTypeOnly       bool
	filePath         string
	commitSHA        string
	lineStart        int
	lineEnd          int
}

func flushEntityChunks(ctx context.Context, tx pgx.Tx, rows []entityUpsertRow) error {
	for start := 0; start < len(rows); start += incrementalUnnestChunkSize {
		end := start + incrementalUnnestChunkSize
		if end > len(rows) {
			end = len(rows)
		}
		chunk := rows[start:end]
		n := len(chunk)
		ids := make([]uuid.UUID, n)
		tenants := make([]uuid.UUID, n)
		workspaces := make([]uuid.UUID, n)
		repos := make([]uuid.UUID, n)
		analyses := make([]uuid.UUID, n)
		names := make([]string, n)
		kinds := make([]string, n)
		pkgs := make([]string, n)
		pkgPaths := make([]string, n)
		modPaths := make([]string, n)
		recvs := make([]string, n)
		files := make([]string, n)
		commits := make([]string, n)
		lines := make([]int32, n)
		lStarts := make([]int32, n)
		lEnds := make([]int32, n)
		sigs := make([]string, n)
		fields := make([]string, n)
		methods := make([]string, n)
		exported := make([]bool, n)
		langs := make([]string, n)
		generated := make([]bool, n)
		for i, r := range chunk {
			ids[i] = r.id
			tenants[i] = r.tenantID
			workspaces[i] = r.workspaceID
			repos[i] = r.repoID
			analyses[i] = r.analysisID
			names[i] = r.name
			kinds[i] = r.kind
			pkgs[i] = r.pkg
			pkgPaths[i] = r.pkgPath
			modPaths[i] = r.modPath
			recvs[i] = r.recvType
			files[i] = r.filePath
			commits[i] = r.commitSHA
			lines[i] = int32(r.line)
			lStarts[i] = int32(r.lineStart)
			lEnds[i] = int32(r.lineEnd)
			sigs[i] = r.signature
			fields[i] = string(r.fieldsJSON)
			methods[i] = string(r.methodsJSON)
			exported[i] = r.isExported
			langs[i] = r.language
			generated[i] = r.isGenerated
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO entities (
				id, tenant_id, workspace_id, repository_id, analysis_id,
				name, kind, package, package_path, module_path, receiver_type,
				file_path, commit_sha, line, line_start, line_end,
				signature, fields, methods, is_exported, language, is_generated,
				created_at, updated_at
			)
			SELECT
				u.id, u.tenant_id, u.workspace_id, u.repository_id, u.analysis_id,
				u.name, u.kind, u.package, u.package_path, u.module_path, u.receiver_type,
				u.file_path, u.commit_sha, u.line, u.line_start, u.line_end,
				u.signature, u.fields, u.methods, u.is_exported, COALESCE(NULLIF(u.language, ''), 'go'), u.is_generated,
				NOW(), NOW()
			FROM UNNEST(
				$1::uuid[], $2::uuid[], $3::uuid[], $4::uuid[], $5::uuid[],
				$6::text[], $7::text[], $8::text[], $9::text[], $10::text[], $11::text[],
				$12::text[], $13::text[], $14::int4[], $15::int4[], $16::int4[],
				$17::text[], $18::jsonb[], $19::jsonb[], $20::bool[], $21::text[], $22::bool[]
			) AS u(
				id, tenant_id, workspace_id, repository_id, analysis_id,
				name, kind, package, package_path, module_path, receiver_type,
				file_path, commit_sha, line, line_start, line_end,
				signature, fields, methods, is_exported, language, is_generated
			)
			ON CONFLICT (id) DO UPDATE SET
				analysis_id   = EXCLUDED.analysis_id,
				name          = EXCLUDED.name,
				kind          = EXCLUDED.kind,
				package       = EXCLUDED.package,
				package_path  = EXCLUDED.package_path,
				module_path   = EXCLUDED.module_path,
				receiver_type = EXCLUDED.receiver_type,
				file_path     = EXCLUDED.file_path,
				language      = EXCLUDED.language,
				commit_sha    = EXCLUDED.commit_sha,
				line          = EXCLUDED.line,
				line_start    = EXCLUDED.line_start,
				line_end      = EXCLUDED.line_end,
				signature     = EXCLUDED.signature,
				fields        = EXCLUDED.fields,
				methods       = EXCLUDED.methods,
				is_exported   = EXCLUDED.is_exported,
				is_generated  = EXCLUDED.is_generated,
				updated_at    = NOW()
		`,
			ids, tenants, workspaces, repos, analyses,
			names, kinds, pkgs, pkgPaths, modPaths, recvs,
			files, commits, lines, lStarts, lEnds,
			sigs, fields, methods, exported, langs, generated,
		); err != nil {
			return fmt.Errorf("failed to incrementally upsert entity chunk: %w", err)
		}
	}
	return nil
}

func flushExtStubChunks(ctx context.Context, tx pgx.Tx, rows []extStubRow) error {
	for start := 0; start < len(rows); start += incrementalUnnestChunkSize {
		end := start + incrementalUnnestChunkSize
		if end > len(rows) {
			end = len(rows)
		}
		chunk := rows[start:end]
		n := len(chunk)
		ids := make([]uuid.UUID, n)
		tenants := make([]uuid.UUID, n)
		workspaces := make([]uuid.UUID, n)
		repos := make([]uuid.UUID, n)
		analyses := make([]uuid.UUID, n)
		names := make([]string, n)
		pkgPaths := make([]string, n)
		modPaths := make([]string, n)
		commits := make([]string, n)
		for i, r := range chunk {
			ids[i] = r.id
			tenants[i] = r.tenantID
			workspaces[i] = r.workspaceID
			repos[i] = r.repoID
			analyses[i] = r.analysisID
			names[i] = r.name
			pkgPaths[i] = r.pkgPath
			modPaths[i] = r.modPath
			commits[i] = r.commitSHA
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO entities (
				id, tenant_id, workspace_id, repository_id, analysis_id,
				name, kind, package, package_path, module_path, receiver_type,
				file_path, commit_sha, line, line_start, line_end,
				signature, fields, methods, is_exported, language,
				created_at, updated_at
			)
			SELECT
				u.id, u.tenant_id, u.workspace_id, u.repository_id, u.analysis_id,
				u.name, 'external', u.pkg_path, u.pkg_path, u.mod_path, '',
				'', u.commit_sha, 0, 0, 0,
				'', '[]'::jsonb, '[]'::jsonb, true, 'external',
				NOW(), NOW()
			FROM UNNEST(
				$1::uuid[], $2::uuid[], $3::uuid[], $4::uuid[], $5::uuid[],
				$6::text[], $7::text[], $8::text[], $9::text[]
			) AS u(id, tenant_id, workspace_id, repository_id, analysis_id, name, pkg_path, mod_path, commit_sha)
			ON CONFLICT (id) DO NOTHING
		`, ids, tenants, workspaces, repos, analyses, names, pkgPaths, modPaths, commits); err != nil {
			return fmt.Errorf("failed to insert external stub chunk: %w", err)
		}
	}
	return nil
}

func flushClaimChunks(ctx context.Context, tx pgx.Tx, rows []claimUpsertRow) error {
	for start := 0; start < len(rows); start += incrementalUnnestChunkSize {
		end := start + incrementalUnnestChunkSize
		if end > len(rows) {
			end = len(rows)
		}
		chunk := rows[start:end]
		n := len(chunk)
		ids := make([]uuid.UUID, n)
		tenants := make([]uuid.UUID, n)
		workspaces := make([]uuid.UUID, n)
		repos := make([]uuid.UUID, n)
		snaps := make([]uuid.UUID, n)
		froms := make([]uuid.UUID, n)
		tos := make([]uuid.UUID, n)
		types := make([]string, n)
		epis := make([]string, n)
		confs := make([]float64, n)
		resStats := make([]string, n)
		resMeths := make([]string, n)
		typeOnlies := make([]bool, n)
		files := make([]string, n)
		commits := make([]string, n)
		lStarts := make([]int32, n)
		lEnds := make([]int32, n)
		for i, r := range chunk {
			ids[i] = r.id
			tenants[i] = r.tenantID
			workspaces[i] = r.workspaceID
			repos[i] = r.repoID
			snaps[i] = r.snapshotID
			froms[i] = r.fromID
			tos[i] = r.toID
			types[i] = r.claimType
			epis[i] = r.epistemicClass
			confs[i] = r.confidence
			resStats[i] = r.resolutionStatus
			resMeths[i] = r.resolutionMethod
			typeOnlies[i] = r.isTypeOnly
			files[i] = r.filePath
			commits[i] = r.commitSHA
			lStarts[i] = int32(r.lineStart)
			lEnds[i] = int32(r.lineEnd)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO claims (
				id, tenant_id, workspace_id, repository_id, snapshot_id,
				from_entity_id, to_entity_id, claim_type, epistemic_class, confidence,
				resolution_status, resolution_method, is_type_only,
				file_path, commit_sha, line_start, line_end,
				created_at
			)
			SELECT
				u.id, u.tenant_id, u.workspace_id, u.repository_id, u.snapshot_id,
				u.from_entity_id, u.to_entity_id, u.claim_type, u.epistemic_class, u.confidence,
				u.resolution_status, u.resolution_method, u.is_type_only,
				u.file_path, u.commit_sha, u.line_start, u.line_end,
				NOW()
			FROM UNNEST(
				$1::uuid[], $2::uuid[], $3::uuid[], $4::uuid[], $5::uuid[],
				$6::uuid[], $7::uuid[], $8::text[], $9::text[], $10::float8[],
				$11::text[], $12::text[], $13::bool[],
				$14::text[], $15::text[], $16::int4[], $17::int4[]
			) AS u(
				id, tenant_id, workspace_id, repository_id, snapshot_id,
				from_entity_id, to_entity_id, claim_type, epistemic_class, confidence,
				resolution_status, resolution_method, is_type_only,
				file_path, commit_sha, line_start, line_end
			)
			ON CONFLICT (workspace_id, from_entity_id, to_entity_id, claim_type) DO UPDATE SET
				snapshot_id        = EXCLUDED.snapshot_id,
				epistemic_class    = EXCLUDED.epistemic_class,
				confidence         = EXCLUDED.confidence,
				resolution_status  = EXCLUDED.resolution_status,
				resolution_method  = EXCLUDED.resolution_method,
				is_type_only       = EXCLUDED.is_type_only,
				file_path          = EXCLUDED.file_path,
				commit_sha         = EXCLUDED.commit_sha,
				line_start         = EXCLUDED.line_start,
				line_end           = EXCLUDED.line_end
		`,
			ids, tenants, workspaces, repos, snaps,
			froms, tos, types, epis, confs,
			resStats, resMeths, typeOnlies,
			files, commits, lStarts, lEnds,
		); err != nil {
			return fmt.Errorf("failed to incrementally upsert claim chunk: %w", err)
		}
	}
	return nil
}

// FilterFilesNeedingSync compares unmodified dependent files against PostgreSQL and
// drops files whose persisted entity and outgoing claim sets are already identical
// to `result` (preserving exact semantic equivalence while eliminating redundant
// high-fan-in hub rewrites such as Lightdash `packages/common/src/index.ts`).
func (s *PostgresStore) FilterFilesNeedingSync(
	ctx context.Context,
	tenantID, workspaceID, repoID uuid.UUID,
	repoRoot string,
	result *analyzer.Result,
	candidateDepFiles []string,
) ([]string, error) {
	if len(candidateDepFiles) == 0 || result == nil {
		return nil, nil
	}
	absRoot := ""
	if repoRoot != "" {
		if a, err := filepath.Abs(repoRoot); err == nil {
			absRoot = a
		}
	}
	variants, candSet := buildRepoPathVariants(absRoot, candidateDepFiles)
	if len(variants) == 0 {
		return nil, nil
	}

	entityIDMap := make(map[string]uuid.UUID, len(result.Entities)*4)
	expEntRows := make(map[string][]string, len(candSet))
	expClaimRows := make(map[string][]string, len(candSet))

	for i := range result.Entities {
		e := &result.Entities[i]
		eid := GenerateCanonicalEntityID(tenantID, workspaceID, repoID, e)
		registerEntityLookup(entityIDMap, e, eid)
		rel := normalizeRepoRelPath(absRoot, e.File)
		if rel != "" && candSet[rel] && e.Kind != analyzer.KindExternal {
			expEntRows[rel] = append(expEntRows[rel], fmt.Sprintf(
				"%s|%s|%s|%s|%d|%d|%s|%t",
				eid.String(), e.Name, string(e.Kind), e.Signature, e.LineStart, e.LineEnd, e.File, e.Exported,
			))
		}
	}
	for _, rel := range result.Relationships {
		evRel := normalizeRepoRelPath(absRoot, rel.Evidence.File)
		if evRel == "" || !candSet[evRel] {
			continue
		}
		fromID, okF := entityIDMap[rel.From]
		toID, okT := entityIDMap[rel.To]
		if !okF || !okT {
			// Cannot prove equivalence locally if either endpoint falls back to DB; re-sync cleanly.
			expClaimRows[evRel] = append(expClaimRows[evRel], "FORCE_SYNC:"+rel.From+"->"+rel.To)
			continue
		}
		rs := rel.ResolutionStatus
		if rs == "" {
			rs = "AMBIGUOUS"
		}
		rm := rel.ResolutionMethod
		if rm == "" {
			rm = "HEURISTIC"
		}
		ls := rel.Evidence.LineStart
		if ls == 0 {
			ls = rel.Evidence.Line
		}
		expClaimRows[evRel] = append(expClaimRows[evRel], fmt.Sprintf(
			"%s|%s|%s|%s|%s|%t|%d",
			fromID.String(), toID.String(), rel.Type, rs, rm, rel.IsTypeOnly, ls,
		))
	}

	dbEntRows := make(map[string][]string, len(candSet))
	eRows, err := s.pool.Query(ctx, `
		SELECT id, name, kind, COALESCE(signature, ''), COALESCE(line_start, 0), COALESCE(line_end, 0), file_path, COALESCE(is_exported, false)
		  FROM entities
		 WHERE workspace_id = $1 AND repository_id = $2 AND kind <> 'external' AND file_path = ANY($3)
	`, workspaceID, repoID, variants)
	if err != nil {
		return candidateDepFiles, err
	}
	for eRows.Next() {
		var id uuid.UUID
		var name, kind, sig, fp string
		var ls, le int
		var exp bool
		if err := eRows.Scan(&id, &name, &kind, &sig, &ls, &le, &fp, &exp); err != nil {
			eRows.Close()
			return candidateDepFiles, err
		}
		rel := normalizeRepoRelPath(absRoot, fp)
		if rel != "" && candSet[rel] {
			dbEntRows[rel] = append(dbEntRows[rel], fmt.Sprintf(
				"%s|%s|%s|%s|%d|%d|%s|%t",
				id.String(), name, kind, sig, ls, le, fp, exp,
			))
		}
	}
	eRows.Close()
	if err := eRows.Err(); err != nil {
		return candidateDepFiles, err
	}

	dbClaimRows := make(map[string][]string, len(candSet))
	cRows, err := s.pool.Query(ctx, `
		SELECT COALESCE(NULLIF(fe.file_path, ''), c.file_path), c.from_entity_id, c.to_entity_id,
		       c.claim_type, COALESCE(c.resolution_status, ''), COALESCE(c.resolution_method, ''),
		       COALESCE(c.is_type_only, false), COALESCE(c.line_start, 0)
		  FROM claims c
		  LEFT JOIN entities fe ON fe.id = c.from_entity_id
		 WHERE c.workspace_id = $1 AND c.repository_id = $2
		   AND COALESCE(NULLIF(fe.file_path, ''), c.file_path) = ANY($3)
	`, workspaceID, repoID, variants)
	if err != nil {
		return candidateDepFiles, err
	}
	for cRows.Next() {
		var fp, cType, rs, rm string
		var fromID, toID uuid.UUID
		var typeOnly bool
		var ls int
		if err := cRows.Scan(&fp, &fromID, &toID, &cType, &rs, &rm, &typeOnly, &ls); err != nil {
			cRows.Close()
			return candidateDepFiles, err
		}
		rel := normalizeRepoRelPath(absRoot, fp)
		if rel != "" && candSet[rel] {
			dbClaimRows[rel] = append(dbClaimRows[rel], fmt.Sprintf(
				"%s|%s|%s|%s|%s|%t|%d",
				fromID.String(), toID.String(), cType, rs, rm, typeOnly, ls,
			))
		}
	}
	cRows.Close()
	if err := cRows.Err(); err != nil {
		return candidateDepFiles, err
	}

	hashRows := func(rows []string) string {
		if len(rows) == 0 {
			return "empty"
		}
		cp := append([]string(nil), rows...)
		sort.Strings(cp)
		h := sha256.New()
		for _, r := range cp {
			if strings.HasPrefix(r, "FORCE_SYNC:") {
				return "force:" + r
			}
			h.Write([]byte(r))
			h.Write([]byte("\n"))
		}
		return hex.EncodeToString(h.Sum(nil))
	}

	var needed []string
	for _, f := range candidateDepFiles {
		rel := normalizeRepoRelPath(absRoot, f)
		if rel == "" {
			continue
		}
		if hashRows(expEntRows[rel]) != hashRows(dbEntRows[rel]) || hashRows(expClaimRows[rel]) != hashRows(dbClaimRows[rel]) {
			needed = append(needed, f)
		}
	}
	return needed, nil
}
