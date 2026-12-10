// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/myshra777-ai/garuda/internal/analyzer"
)

// moduleCache caches module paths per workspace to avoid repeated DB queries
type moduleCache struct {
	mu      sync.RWMutex
	cache   map[string]map[string]uuid.UUID
	expires map[string]time.Time
	ttl     time.Duration
}

func newModuleCache(ttl time.Duration) *moduleCache {
	return &moduleCache{
		cache:   make(map[string]map[string]uuid.UUID),
		expires: make(map[string]time.Time),
		ttl:     ttl,
	}
}

func (c *moduleCache) get(workspaceID string) (map[string]uuid.UUID, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if expiry, ok := c.expires[workspaceID]; ok && time.Now().Before(expiry) {
		return c.cache[workspaceID], true
	}
	return nil, false
}

func (c *moduleCache) set(workspaceID string, modules map[string]uuid.UUID) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.cache[workspaceID] = modules
	c.expires[workspaceID] = time.Now().Add(c.ttl)
}

func (c *moduleCache) Invalidate(workspaceID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.cache, workspaceID)
	delete(c.expires, workspaceID)
}

var crossRepoCache = newModuleCache(5 * time.Minute)

func (s *PostgresStore) getModuleMap(ctx context.Context, workspaceID uuid.UUID) (map[string]uuid.UUID, error) {
	wsID := workspaceID.String()
	if modules, ok := crossRepoCache.get(wsID); ok {
		return modules, nil
	}

	rows, err := s.pool.Query(ctx, `
		SELECT id, module_path FROM repositories
		WHERE workspace_id = $1 AND module_path IS NOT NULL AND module_path != ''
	`, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("failed to query module paths: %w", err)
	}
	defer rows.Close()

	modules := make(map[string]uuid.UUID)
	for rows.Next() {
		var id uuid.UUID
		var mp string
		if err := rows.Scan(&id, &mp); err != nil {
			continue
		}
		mp = strings.TrimSuffix(mp, "/")
		modules[mp] = id
	}

	crossRepoCache.set(wsID, modules)
	return modules, nil
}

func (s *PostgresStore) findPackageEntityInRepo(ctx context.Context, tenantID, repoID uuid.UUID, packagePath string) (*uuid.UUID, error) {
	var entityID uuid.UUID
	err := s.pool.QueryRow(ctx, `
		SELECT id FROM entities
		WHERE tenant_id = $1 AND repository_id = $2 
		  AND (package_path = $3 OR package = $3) 
		  AND kind = 'package'
		LIMIT 1
	`, tenantID, repoID, packagePath).Scan(&entityID)
	if err != nil {
		return nil, err
	}
	return &entityID, nil
}

func GenerateCanonicalEntityID(tenantID, workspaceID, repoID uuid.UUID, entity *analyzer.Entity) uuid.UUID {
	// The Go workspace analyzer sets Package (the import path) but not
	// PackagePath. Without a package in the key, every struct named Store
	// (or function named New) in the module got the same ID, and the last
	// one saved took the others' callers and methods: formance ledger's
	// usagestore.Store showed 80 users, most of them users of dal.Store.
	pkg := strings.TrimSpace(entity.PackagePath)
	if pkg == "" {
		pkg = strings.TrimSpace(entity.Package)
	}
	canonicalKey := fmt.Sprintf("%s|%s|%s|%s|%s",
		strings.TrimSpace(entity.ModulePath),
		pkg,
		strings.TrimSpace(string(entity.Kind)),
		strings.TrimSpace(entity.ReceiverType),
		strings.TrimSpace(entity.Name),
	)
	return uuid.NewSHA1(uuid.NameSpaceURL, []byte(
		tenantID.String()+"/"+workspaceID.String()+"/"+repoID.String()+"/"+canonicalKey,
	))
}

// SaveEntities stores entities from an analysis result with line numbers
func (s *PostgresStore) SaveEntities(
	ctx context.Context,
	tenantID, workspaceID, repoID, analysisID uuid.UUID,
	result *analyzer.Result,
	commitSHA string,
) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("failed to begin transaction for SaveEntities: %w", err)
	}
	defer tx.Rollback(ctx)

	for i := range result.Entities {
		entity := &result.Entities[i]
		entityID := GenerateCanonicalEntityID(tenantID, workspaceID, repoID, entity)

		fieldsJSON, err := json.Marshal(entity.Fields)
		if err != nil || len(fieldsJSON) == 0 {
			fieldsJSON = []byte("[]")
		}
		methodsJSON, err := json.Marshal(entity.Methods)
		if err != nil || len(methodsJSON) == 0 {
			methodsJSON = []byte("[]")
		}

		line := entity.Line
		if line == 0 && entity.LineStart > 0 {
			line = entity.LineStart
		}

		_, err = tx.Exec(ctx, `
			INSERT INTO entities (
				id, tenant_id, workspace_id, repository_id, analysis_id,
				name, kind, package, package_path, module_path, receiver_type,
				file_path, commit_sha, line, line_start, line_end,
								signature, fields, methods, is_exported, language, is_generated,
				created_at, updated_at
			) VALUES (
				$1, $2, $3, $4, $5,
				$6, $7, $8, $9, $10, $11,
				$12, $13, $14, $15, $16,
				$17, $18, $19, $20, COALESCE(NULLIF($21, ''), 'go'), $22,
				NOW(), NOW()
			)
			ON CONFLICT (id) DO UPDATE SET
				analysis_id   = EXCLUDED.analysis_id,
				name          = EXCLUDED.name,
				kind          = EXCLUDED.kind,
				package       = EXCLUDED.package,
				package_path  = EXCLUDED.package_path,
				module_path   = EXCLUDED.module_path,
				receiver_type = EXCLUDED.receiver_type,
				language      = EXCLUDED.language,
		    	file_path     = EXCLUDED.file_path,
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
			entityID, tenantID, workspaceID, repoID, analysisID,
			entity.Name, string(entity.Kind), entity.Package,
			entity.PackagePath, entity.ModulePath, entity.ReceiverType,
			entity.File, commitSHA, line, entity.LineStart, entity.LineEnd,
			entity.Signature, fieldsJSON, methodsJSON, entity.Exported, entity.Language,
			entity.Generated || analyzer.IsGeneratedPath(entity.File),
		)
		if err != nil {
			return fmt.Errorf("failed to upsert entity '%s.%s' (%s): %w", entity.Package, entity.Name, entity.Kind, err)
		}
	}

	return tx.Commit(ctx)
}

// parseExternalTargetForClaim splits an external symbol/module reference into
// package path, symbol name, and module path. For IMPORTS claims, dotted Python
// module names like "internal.store" represent the module itself rather than
// package.Symbol, so the full module name is preserved.
func parseExternalTargetForClaim(target, claimType string) (pkgPath, symName, modPath string) {
	if strings.EqualFold(claimType, string(analyzer.RelImports)) && !strings.Contains(target, "/") {
		pkgPath = strings.TrimSpace(target)
		symName = pkgPath
		if !strings.Contains(pkgPath, ".") {
			modPath = "std"
		} else {
			modPath = pkgPath
		}
		return pkgPath, symName, modPath
	}
	return parseExternalTarget(target)
}

// parseExternalTarget splits a symbol reference into package path, symbol name, and module path.
// Standard library packages are grouped under 'std' to avoid repository noise.
func parseExternalTarget(target string) (pkgPath, symName, modPath string) {
	lastSlash := strings.LastIndex(target, "/")
	if lastSlash != -1 {
		pkgPart := target[:lastSlash]
		rest := target[lastSlash+1:]
		if dot := strings.Index(rest, "."); dot != -1 {
			pkgPath = pkgPart + "/" + rest[:dot]
			symName = rest[dot+1:]
		} else {
			pkgPath = target
			symName = rest
		}
	} else if dot := strings.Index(target, "."); dot != -1 {
		pkgPath = target[:dot]
		symName = target[dot+1:]
	} else {
		pkgPath = target
		symName = target
	}

	if !strings.Contains(pkgPath, ".") || strings.HasPrefix(pkgPath, "net/") || strings.HasPrefix(pkgPath, "os/") || strings.HasPrefix(pkgPath, "io/") {
		modPath = "std"
	} else {
		modPath = pkgPath
	}
	return pkgPath, symName, modPath
}

// SaveSemanticGraph stores entities and claims from an analysis result with cross-repo detection
func (s *PostgresStore) SaveSemanticGraph(
	ctx context.Context,
	tenantID, workspaceID, repoID, analysisID uuid.UUID,
	result *analyzer.Result,
	commitSHA string,
) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("failed to begin semantic graph transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	// 1. Populate entityIDMap with UUIDs and all qualified naming permutations, and batch upsert entities
	entityIDMap := make(map[string]uuid.UUID, len(result.Entities)*4)
	entityBatch := &pgx.Batch{}

	const upsertEntitySQL = `
		INSERT INTO entities (
			id, tenant_id, workspace_id, repository_id, analysis_id,
			name, kind, package, package_path, module_path, receiver_type,
			file_path, commit_sha, line, line_start, line_end,
			signature, fields, methods, is_exported, language, is_generated,
			created_at, updated_at
		) VALUES (
			$1, $2, $3, $4, $5,
			$6, $7, $8, $9, $10, $11,
			$12, $13, $14, $15, $16,
			$17, $18, $19, $20, COALESCE(NULLIF($21, ''), 'go'), $22,
			NOW(), NOW()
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
	`

	for i := range result.Entities {
		entity := &result.Entities[i]
		entityID := GenerateCanonicalEntityID(tenantID, workspaceID, repoID, entity)

		fieldsJSON, err := json.Marshal(entity.Fields)
		if err != nil || len(fieldsJSON) == 0 {
			fieldsJSON = []byte("[]")
		}
		methodsJSON, err := json.Marshal(entity.Methods)
		if err != nil || len(methodsJSON) == 0 {
			methodsJSON = []byte("[]")
		}

		line := entity.Line
		if line == 0 && entity.LineStart > 0 {
			line = entity.LineStart
		}

		entityBatch.Queue(
			upsertEntitySQL,
			entityID, tenantID, workspaceID, repoID, analysisID,
			entity.Name, string(entity.Kind), entity.Package,
			entity.PackagePath, entity.ModulePath, entity.ReceiverType,
			entity.File, commitSHA, line, entity.LineStart, entity.LineEnd,
			entity.Signature, fieldsJSON, methodsJSON, entity.Exported, entity.Language,
			entity.Generated || analyzer.IsGeneratedPath(entity.File),
		)

		// Register lookups (external/import placeholder entities must not shadow
		// package/symbol resolution by bare Name, and methods must not overwrite
		// top-level package functions/types sharing the same Package + Name).
		registerEntityLookup(entityIDMap, entity, entityID)
	}

	if entityBatch.Len() > 0 {
		br := tx.SendBatch(ctx, entityBatch)
		for i := 0; i < entityBatch.Len(); i++ {
			if _, err := br.Exec(); err != nil {
				_ = br.Close()
				return fmt.Errorf("failed to upsert entity in batch: %w", err)
			}
		}
		if err := br.Close(); err != nil {
			return fmt.Errorf("failed to close entity batch: %w", err)
		}
	}

	// 2. Batch insert external stubs and relationships
	relBatch := &pgx.Batch{}
	const insertStubSQL = `
		INSERT INTO entities (
			id, tenant_id, workspace_id, repository_id, analysis_id,
			name, kind, package, package_path, module_path, receiver_type,
			file_path, commit_sha, line, line_start, line_end,
			signature, fields, methods, is_exported, language,
			created_at, updated_at
		) VALUES (
			$1, $2, $3, $4, $5,
			$6, 'external', $7, $7, $8, '',
			'', $9, 0, 0, 0,
			'', '[]'::jsonb, '[]'::jsonb, true, 'external',
			NOW(), NOW()
		) ON CONFLICT (id) DO NOTHING
	`
	const upsertClaimSQL = `
		INSERT INTO claims (
			id, tenant_id, workspace_id, repository_id, snapshot_id,
			from_entity_id, to_entity_id, claim_type, epistemic_class, confidence,
			resolution_status, resolution_method, is_type_only,
			file_path, commit_sha, line_start, line_end,
			created_at
		) VALUES (
			$1, $2, $3, $4, $5,
			$6, $7, $8, $9, $10,
			$11, $12, $13,
			$14, $15, $16, $17,
			NOW()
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
	`

	for _, rel := range result.Relationships {
		fromID, fromOk := entityIDMap[rel.From]
		toID, toOk := entityIDMap[rel.To]

		if !fromOk {
			pkgPath, symName, modPath := parseExternalTargetForClaim(rel.From, rel.Type)
			extFromID := externalStubID(tenantID, workspaceID, rel.From)
			relBatch.Queue(insertStubSQL, extFromID, tenantID, workspaceID, repoID, analysisID, symName, pkgPath, modPath, commitSHA)
			fromID = extFromID
			entityIDMap[rel.From] = extFromID
		}

		if !toOk {
			pkgPath, symName, modPath := parseExternalTargetForClaim(rel.To, rel.Type)
			extToID := externalStubID(tenantID, workspaceID, rel.To)
			relBatch.Queue(insertStubSQL, extToID, tenantID, workspaceID, repoID, analysisID, symName, pkgPath, modPath, commitSHA)
			toID = extToID
			entityIDMap[rel.To] = extToID
		}

		epistemicClass := rel.EpistemicClass
		if epistemicClass == "" {
			epistemicClass = "OBSERVATION"
		}
		confidence := rel.Confidence
		if confidence <= 0 {
			confidence = 0.50
		}
		resolutionStatus := rel.ResolutionStatus
		if resolutionStatus == "" {
			resolutionStatus = "AMBIGUOUS"
		}
		resolutionMethod := rel.ResolutionMethod
		if resolutionMethod == "" {
			resolutionMethod = "HEURISTIC"
		}

		filePath := rel.Evidence.File
		lineStart := rel.Evidence.LineStart
		if lineStart == 0 {
			lineStart = rel.Evidence.Line
		}
		lineEnd := rel.Evidence.LineEnd
		if lineEnd == 0 {
			lineEnd = lineStart
		}

		claimID := uuid.New()
		relBatch.Queue(
			upsertClaimSQL,
			claimID, tenantID, workspaceID, repoID, analysisID,
			fromID, toID, rel.Type, epistemicClass, confidence,
			resolutionStatus, resolutionMethod, rel.IsTypeOnly,
			filePath, commitSHA, lineStart, lineEnd,
		)
	}

	if relBatch.Len() > 0 {
		br := tx.SendBatch(ctx, relBatch)
		for i := 0; i < relBatch.Len(); i++ {
			if _, err := br.Exec(); err != nil {
				_ = br.Close()
				return fmt.Errorf("failed to insert claim/stub in batch: %w", err)
			}
		}
		if err := br.Close(); err != nil {
			return fmt.Errorf("failed to close claim batch: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("failed to commit semantic graph transaction: %w", err)
	}

	// 3. Detect cross-repo imports (run after commit so s.pool sees newly committed rows)
	if err := s.detectCrossRepoImports(ctx, tenantID, workspaceID, repoID, analysisID, result); err != nil {
		slog.Warn("Cross-repo detection failed", "error", err)
	}

	return nil
}

// detectCrossRepoImports finds imports that cross repository boundaries
func (s *PostgresStore) detectCrossRepoImports(
	ctx context.Context,
	tenantID, workspaceID, repoID, analysisID uuid.UUID,
	result *analyzer.Result,
) error {
	moduleMap, err := s.getModuleMap(ctx, workspaceID)
	if err != nil {
		return fmt.Errorf("failed to get module map: %w", err)
	}

	var thisModulePath string
	err = s.pool.QueryRow(ctx, `SELECT module_path FROM repositories WHERE id = $1`, repoID).Scan(&thisModulePath)
	if err != nil {
		slog.Warn("Repository missing module_path, skipping cross-repo detection", "repo_id", repoID)
		return nil
	}
	thisModulePath = strings.TrimSuffix(thisModulePath, "/")

	fileEntityMap := make(map[string]uuid.UUID)
	rows, err := s.pool.Query(ctx, `
		SELECT id, file_path FROM entities
		WHERE tenant_id = $1 AND repository_id = $2 AND kind = 'file'
	`, tenantID, repoID)
	if err != nil {
		return fmt.Errorf("failed to query file entities: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var id uuid.UUID
		var filePath string
		if err := rows.Scan(&id, &filePath); err != nil {
			continue
		}
		fileEntityMap[filePath] = id
	}

	importedModules := make(map[string]bool)
	for _, rel := range result.Relationships {
		if rel.Type != string(analyzer.RelImports) {
			continue
		}

		importPath := strings.TrimSuffix(rel.To, "/")
		if importPath == "" || strings.HasPrefix(importPath, thisModulePath) {
			continue
		}

		var targetRepoID uuid.UUID
		var found bool

		for modPath, targetID := range moduleMap {
			modPath = strings.TrimSuffix(modPath, "/")
			if importPath == modPath || strings.HasPrefix(importPath, modPath+"/") {
				targetRepoID = targetID
				found = true
				break
			}
		}

		if !found {
			continue
		}

		dedupKey := targetRepoID.String() + "_" + importPath
		if importedModules[dedupKey] {
			continue
		}
		importedModules[dedupKey] = true

		fromEntityID, ok := fileEntityMap[rel.Evidence.File]
		if !ok {
			var entityID uuid.UUID
			// Fallback: match any entity belonging to the source package or repository
			err := s.pool.QueryRow(ctx, `
                SELECT id FROM entities
                WHERE tenant_id = $1 AND repository_id = $2 
                  AND (package_path = $3 OR package = $3 OR name = $3)
                LIMIT 1
            `, tenantID, repoID, rel.From).Scan(&entityID)
			if err != nil {
				// Second fallback: grab the first entity registered for this repository
				err = s.pool.QueryRow(ctx, `
                    SELECT id FROM entities
                    WHERE tenant_id = $1 AND repository_id = $2
                    LIMIT 1
                `, tenantID, repoID).Scan(&entityID)
			}
			if err != nil {
				slog.Debug("Could not find from entity for cross-repo edge", "from", rel.From)
				continue
			}
			fromEntityID = entityID
		}

		targetPkgID, err := s.findPackageEntityInRepo(ctx, tenantID, targetRepoID, importPath)
		var toEntityID *uuid.UUID
		if err == nil && targetPkgID != nil {
			toEntityID = targetPkgID
		}

		evidenceJSON, err := json.Marshal(rel.Evidence)
		if err != nil {
			slog.Warn("Failed to marshal evidence", "error", err)
			continue
		}

		if toEntityID != nil {
			// The unique index that covers this ON CONFLICT target is
			// partial (WHERE to_entity_id IS NOT NULL). A bare target
			// cannot match a partial index in PostgreSQL; the WHERE
			// clause must mirror the index predicate exactly. Before
			// this fix, every resolved cross-repo edge threw
			// SQLSTATE 42P10 and was swallowed by the Warn below — the
			// table has been empty since it was created.
			_, err = s.pool.Exec(ctx, `
				INSERT INTO cross_repo_edges (
					id, tenant_id, workspace_id, from_repo_id, to_repo_id,
					from_entity_id, to_entity_id, relationship_type, evidence, resolved, created_at, updated_at
				) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, true, NOW(), NOW())
				ON CONFLICT (tenant_id, from_repo_id, to_repo_id, from_entity_id, to_entity_id, relationship_type)
					WHERE to_entity_id IS NOT NULL
				DO UPDATE SET evidence = EXCLUDED.evidence, updated_at = NOW()
			`, uuid.New(), tenantID, workspaceID, repoID, targetRepoID,
				fromEntityID, toEntityID, rel.Type, evidenceJSON)
			if err != nil {
				slog.Warn("Failed to insert cross-repo edge", "error", err)
			}
		} else {
			// Partial unique index on the unresolved case is
			// idx_cross_repo_edges_unique_unresolved, keyed on
			// (tenant_id, from_repo_id, to_repo_id, from_entity_id,
			// relationship_type) WHERE to_entity_id IS NULL. The
			// conflict target must carry the matching predicate.
			//
			// Before this fix the SELECT-then-INSERT was racy under
			// concurrent analysis: two goroutines could both observe
			// "no existing row" and both insert, leaving duplicates
			// that no index prevented. ON CONFLICT moves the check
			// into the write.
			_, err = s.pool.Exec(ctx, `
				INSERT INTO cross_repo_edges (
					id, tenant_id, workspace_id, from_repo_id, to_repo_id,
					from_entity_id, to_entity_id, relationship_type, evidence, resolved, created_at, updated_at
				) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, false, NOW(), NOW())
				ON CONFLICT (tenant_id, from_repo_id, to_repo_id, from_entity_id, relationship_type)
					WHERE to_entity_id IS NULL
				DO UPDATE SET evidence = EXCLUDED.evidence, updated_at = NOW()
			`, uuid.New(), tenantID, workspaceID, repoID, targetRepoID,
				fromEntityID, nil, rel.Type, evidenceJSON)
			if err != nil {
				slog.Warn("Failed to insert unresolved cross-repo edge", "error", err)
			}
		}
	}

	return nil
}

// GetEntity retrieves an entity by package and name within a workspace.
func (s *PostgresStore) GetEntity(ctx context.Context, tenantID, workspaceID uuid.UUID, pkg, name string) (*analyzer.Entity, error) {
	var entity analyzer.Entity
	var entityID, kind, pkgName, pkgPath, modPath, recType, file, signature, language string
	var exported bool
	var fieldsJSON, methodsJSON []byte
	var line, lineStart, lineEnd int

	err := s.pool.QueryRow(ctx, `
		SELECT id::text, name, kind, COALESCE(package, ''), COALESCE(package_path, ''),
		       COALESCE(module_path, ''), COALESCE(receiver_type, ''),
		       COALESCE(file_path, ''), COALESCE(signature, ''),
		       COALESCE(fields, '[]'::jsonb), COALESCE(methods, '[]'::jsonb),
		       COALESCE(is_exported, false), COALESCE(language, 'go'),
		       COALESCE(line, 0), COALESCE(line_start, 0), COALESCE(line_end, 0)
		FROM entities
		WHERE tenant_id = $1 AND workspace_id = $2 AND package = $3 AND name = $4
		LIMIT 1
	`, tenantID, workspaceID, pkg, name).Scan(
		&entityID, &entity.Name, &kind, &pkgName, &pkgPath, &modPath, &recType,
		&file, &signature, &fieldsJSON, &methodsJSON, &exported, &language,
		&line, &lineStart, &lineEnd,
	)
	if err != nil {
		return nil, fmt.Errorf("entity %s.%s not found: %w", pkg, name, err)
	}

	entity.ID = entityID
	entity.Kind = analyzer.EntityKind(kind)
	entity.Package = pkgName
	entity.PackagePath = pkgPath
	entity.ModulePath = modPath
	entity.ReceiverType = recType
	entity.File = file
	entity.Signature = signature
	entity.Exported = exported
	entity.Language = language
	entity.Line = line
	entity.LineStart = lineStart
	entity.LineEnd = lineEnd

	if len(fieldsJSON) > 0 {
		_ = json.Unmarshal(fieldsJSON, &entity.Fields)
	}
	if len(methodsJSON) > 0 {
		_ = json.Unmarshal(methodsJSON, &entity.Methods)
	}
	return &entity, nil
}

// GetEntityRelationships returns incoming and outgoing relationships for an entity.
func (s *PostgresStore) GetEntityRelationships(ctx context.Context, tenantID, workspaceID uuid.UUID, entityID string) ([]analyzer.Relationship, []analyzer.Relationship, error) {
	var incoming, outgoing []analyzer.Relationship

	rows, err := s.pool.Query(ctx, `
		SELECT c.to_entity_id::text, COALESCE(e.name, c.to_entity_id::text),
		       c.claim_type, c.confidence,
		       COALESCE(e.file_path, ''), COALESCE(e.line_start, 0)
		FROM claims c
		LEFT JOIN entities e ON e.id = c.to_entity_id AND e.workspace_id = c.workspace_id
		WHERE c.tenant_id = $1 AND c.workspace_id = $2 AND c.from_entity_id = $3
	`, tenantID, workspaceID, entityID)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var toID, toName, typ, file string
			var conf float64
			var lineStart int
			if err := rows.Scan(&toID, &toName, &typ, &conf, &file, &lineStart); err == nil {
				outgoing = append(outgoing, analyzer.Relationship{
					From:       entityID,
					To:         toName,
					Type:       typ,
					Confidence: conf,
					Evidence: analyzer.Evidence{
						File:      file,
						LineStart: lineStart,
					},
				})
			}
		}
	}

	rows2, err := s.pool.Query(ctx, `
		SELECT c.from_entity_id::text, COALESCE(e.name, c.from_entity_id::text),
		       c.claim_type, c.confidence,
		       COALESCE(e.file_path, ''), COALESCE(e.line_start, 0)
		FROM claims c
		LEFT JOIN entities e ON e.id = c.from_entity_id AND e.workspace_id = c.workspace_id
		WHERE c.tenant_id = $1 AND c.workspace_id = $2 AND c.to_entity_id = $3
	`, tenantID, workspaceID, entityID)
	if err == nil {
		defer rows2.Close()
		for rows2.Next() {
			var fromID, fromName, typ, file string
			var conf float64
			var lineStart int
			if err := rows.Scan(&fromID, &fromName, &typ, &conf, &file, &lineStart); err == nil {
				incoming = append(incoming, analyzer.Relationship{
					From:       fromName,
					To:         entityID,
					Type:       typ,
					Confidence: conf,
					Evidence: analyzer.Evidence{
						File:      file,
						LineStart: lineStart,
					},
				})
			}
		}
	}

	return incoming, outgoing, nil
}

// ListEntities returns all entities in a workspace.
func (s *PostgresStore) ListEntities(ctx context.Context, tenantID, workspaceID uuid.UUID) ([]analyzer.Entity, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id::text, name, kind, COALESCE(package, ''), COALESCE(package_path, ''),
		       COALESCE(module_path, ''), COALESCE(receiver_type, ''),
		       COALESCE(file_path, ''), COALESCE(signature, ''),
		       COALESCE(fields, '[]'::jsonb), COALESCE(methods, '[]'::jsonb),
		       COALESCE(is_exported, false), COALESCE(language, 'go'),
		       COALESCE(line, 0), COALESCE(line_start, 0), COALESCE(line_end, 0)
		FROM entities
		WHERE tenant_id = $1 AND workspace_id = $2
	`, tenantID, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("failed to list entities: %w", err)
	}
	defer rows.Close()

	var entities []analyzer.Entity
	for rows.Next() {
		var id, name, kind, pkg, pkgPath, modPath, recType, file, signature, language string
		var exported bool
		var fieldsJSON, methodsJSON []byte
		var line, lineStart, lineEnd int

		if err := rows.Scan(
			&id, &name, &kind, &pkg, &pkgPath, &modPath, &recType,
			&file, &signature, &fieldsJSON, &methodsJSON, &exported,
			&language, &line, &lineStart, &lineEnd,
		); err != nil {
			return nil, fmt.Errorf("failed to scan entity row: %w", err)
		}

		entity := analyzer.Entity{
			ID:           id,
			Name:         name,
			Kind:         analyzer.EntityKind(kind),
			Package:      pkg,
			PackagePath:  pkgPath,
			ModulePath:   modPath,
			ReceiverType: recType,
			File:         file,
			Signature:    signature,
			Exported:     exported,
			Language:     language,
			Line:         line,
			LineStart:    lineStart,
			LineEnd:      lineEnd,
		}
		if len(fieldsJSON) > 0 {
			_ = json.Unmarshal(fieldsJSON, &entity.Fields)
		}
		if len(methodsJSON) > 0 {
			_ = json.Unmarshal(methodsJSON, &entity.Methods)
		}
		entities = append(entities, entity)
	}
	return entities, nil
}

// GetGraphData returns nodes and edges for graph visualisation.
func (s *PostgresStore) GetGraphData(ctx context.Context, tenantID, workspaceID uuid.UUID) ([]map[string]interface{}, []map[string]interface{}, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id::text, name, kind, COALESCE(package, ''), COALESCE(file_path, ''), COALESCE(is_exported, false)
		FROM entities
		WHERE tenant_id = $1 AND workspace_id = $2
	`, tenantID, workspaceID)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to query entities: %w", err)
	}
	defer rows.Close()

	var nodes []map[string]interface{}
	for rows.Next() {
		var id, name, kind, pkg, file string
		var exported bool
		if err := rows.Scan(&id, &name, &kind, &pkg, &file, &exported); err != nil {
			continue
		}
		nodes = append(nodes, map[string]interface{}{
			"id":       id,
			"label":    name,
			"kind":     kind,
			"package":  pkg,
			"file":     file,
			"exported": exported,
		})
	}

	rows2, err := s.pool.Query(ctx, `
		SELECT from_entity_id::text, to_entity_id::text, claim_type
		FROM claims
		WHERE tenant_id = $1 AND workspace_id = $2
	`, tenantID, workspaceID)
	if err != nil {
		return nodes, nil, fmt.Errorf("failed to query claims: %w", err)
	}
	defer rows2.Close()

	var edges []map[string]interface{}
	for rows2.Next() {
		var from, to, typ string
		if err := rows2.Scan(&from, &to, &typ); err != nil {
			continue
		}
		edges = append(edges, map[string]interface{}{
			"from": from,
			"to":   to,
			"type": typ,
		})
	}

	return nodes, edges, nil
}

// GetEntityByID retrieves an entity by its UUID within a tenant and workspace.
func (s *PostgresStore) GetEntityByID(ctx context.Context, tenantID, workspaceID, entityID uuid.UUID) (*analyzer.Entity, error) {
	var entity analyzer.Entity
	var id, kind, pkgName, pkgPath, modPath, recType, file, signature, language string
	var exported bool
	var fieldsJSON, methodsJSON []byte
	var line, lineStart, lineEnd int

	err := s.pool.QueryRow(ctx, `
		SELECT id::text, name, kind, COALESCE(package, ''), COALESCE(package_path, ''),
		       COALESCE(module_path, ''), COALESCE(receiver_type, ''),
		       COALESCE(file_path, ''), COALESCE(signature, ''),
		       COALESCE(fields, '[]'::jsonb), COALESCE(methods, '[]'::jsonb),
		       COALESCE(is_exported, false), COALESCE(language, 'go'),
		       COALESCE(line, 0), COALESCE(line_start, 0), COALESCE(line_end, 0)
		FROM entities
		WHERE tenant_id = $1 AND workspace_id = $2 AND id = $3
		LIMIT 1
	`, tenantID, workspaceID, entityID).Scan(
		&id, &entity.Name, &kind, &pkgName, &pkgPath, &modPath, &recType,
		&file, &signature, &fieldsJSON, &methodsJSON, &exported, &language,
		&line, &lineStart, &lineEnd,
	)
	if err != nil {
		return nil, fmt.Errorf("entity ID %s not found: %w", entityID, err)
	}

	entity.ID = id
	entity.Kind = analyzer.EntityKind(kind)
	entity.Package = pkgName
	entity.PackagePath = pkgPath
	entity.ModulePath = modPath
	entity.ReceiverType = recType
	entity.File = file
	entity.Signature = signature
	entity.Exported = exported
	entity.Language = language
	entity.Line = line
	entity.LineStart = lineStart
	entity.LineEnd = lineEnd

	if len(fieldsJSON) > 0 {
		_ = json.Unmarshal(fieldsJSON, &entity.Fields)
	}
	if len(methodsJSON) > 0 {
		_ = json.Unmarshal(methodsJSON, &entity.Methods)
	}

	return &entity, nil
}

// FindEntityIDByNameAndPackage resolves an entity UUID given workspace, name, and package.
func (s *PostgresStore) FindEntityIDByNameAndPackage(ctx context.Context, workspaceID uuid.UUID, name, pkg string) (uuid.UUID, error) {
	var entityID uuid.UUID
	err := s.pool.QueryRow(ctx, `
		SELECT id FROM entities 
		WHERE workspace_id = $1 AND name = $2 AND package = $3
		LIMIT 1
	`, workspaceID, name, pkg).Scan(&entityID)
	if err != nil {
		return uuid.Nil, err
	}
	return entityID, nil
}

// externalStubID is the id of the placeholder entity for a symbol outside
// the analyzed code (context.Background, fmt.Errorf, a dependency's type).
// It is scoped to the workspace: a tenant-wide id made every workspace's
// calls to context.Background point at the stub row owned by whichever
// workspace was indexed first, so queries scoped to the other workspaces
// never saw it (rules about library calls read NOT_IN_CALL_GRAPH, and the
// stub showed the first workspace's repository).
func externalStubID(tenantID, workspaceID uuid.UUID, qualifiedName string) uuid.UUID {
	return uuid.NewSHA1(uuid.NameSpaceURL, []byte(tenantID.String()+":"+workspaceID.String()+":stub:"+qualifiedName))
}

// PruneStaleGraph deletes a repository's code entities and edges that the
// latest full analysis did not produce. Saving upserts and never removed
// anything, so a function deleted or moved in the code, or an edge the
// analyzer stopped finding, stayed in the graph forever and every re-index
// could only add to it: re-indexing dlt-hub/dlt twice at the same commit
// grew it from 51,373 to 52,498 edges. Call it after SaveSemanticGraph for
// a full analysis only; an incremental analysis saves part of the graph.
// External library stubs are kept: other repositories may point at them.
// It returns how many edges and entities were removed.
func (s *PostgresStore) PruneStaleGraph(ctx context.Context, workspaceID, repoID, analysisID uuid.UUID) (claims, entities int64, err error) {
	tag, err := s.pool.Exec(ctx, `
		DELETE FROM claims
		 WHERE workspace_id = $1
		   AND repository_id = $2
		   AND snapshot_id IS DISTINCT FROM $3
	`, workspaceID, repoID, analysisID)
	if err != nil {
		return 0, 0, fmt.Errorf("failed to prune stale relationships: %w", err)
	}
	claims = tag.RowsAffected()
	// Entities go in small batches: each one deleted is checked against
	// every table that references it, and a workspace indexed many times
	// can hold tens of thousands of stale symbols. One statement for all of
	// them ran past the statement timeout on a long-lived workspace.
	const batch = 2000
	for {
		tag, err = s.pool.Exec(ctx, `
			DELETE FROM entities
			 WHERE id IN (
				SELECT id FROM entities
				 WHERE workspace_id = $1
				   AND repository_id = $2
				   AND kind <> 'external'
				   AND analysis_id IS DISTINCT FROM $3
				 LIMIT $4)
		`, workspaceID, repoID, analysisID, batch)
		if err != nil {
			return claims, entities, fmt.Errorf("failed to prune stale entities: %w", err)
		}
		entities += tag.RowsAffected()
		if tag.RowsAffected() < batch {
			return claims, entities, nil
		}
	}
}

func registerEntityLookup(entityIDMap map[string]uuid.UUID, entity *analyzer.Entity, entityID uuid.UUID) {
	entityIDMap[entity.ID] = entityID
	if entity.Kind == analyzer.KindExternal {
		return
	}
	if entity.ReceiverType != "" && entity.Name != "" {
		entityIDMap[entity.ReceiverType+"."+entity.Name] = entityID
		if entity.Package != "" {
			entityIDMap[entity.Package+"."+entity.ReceiverType+"."+entity.Name] = entityID
		}
		if entity.PackagePath != "" {
			entityIDMap[entity.PackagePath+"."+entity.ReceiverType+"."+entity.Name] = entityID
		}
		return
	}
	if entity.Name != "" {
		if _, exists := entityIDMap[entity.Name]; !exists {
			entityIDMap[entity.Name] = entityID
		}
	}
	if entity.Package != "" && entity.Name != "" {
		entityIDMap[entity.Package+"."+entity.Name] = entityID
		entityIDMap[entity.Package+":"+entity.Name] = entityID
	}
	if entity.PackagePath != "" && entity.Name != "" {
		entityIDMap[entity.PackagePath+"."+entity.Name] = entityID
		entityIDMap[entity.PackagePath+":"+entity.Name] = entityID
	}
}

// IncrementalSaveStats summarizes database mutations performed during incremental graph persistence.
type IncrementalSaveStats struct {
	EntitiesUpserted int `json:"entities_upserted"`
	EntitiesDeleted  int `json:"entities_deleted"`
	ClaimsUpserted   int `json:"claims_upserted"`
	ClaimsDeleted    int `json:"claims_deleted"`
}

func normalizeRepoRelPath(repoRoot, raw string) string {
	cleaned := strings.TrimSpace(raw)
	if cleaned == "" {
		return ""
	}
	cleaned = filepath.Clean(cleaned)
	if repoRoot != "" && filepath.IsAbs(cleaned) {
		absRoot, err := filepath.Abs(repoRoot)
		if err == nil {
			if rel, rErr := filepath.Rel(absRoot, cleaned); rErr == nil && !strings.HasPrefix(rel, "..") && rel != "." {
				cleaned = rel
			}
		}
	}
	slashed := filepath.ToSlash(cleaned)
	slashed = strings.TrimPrefix(slashed, "./")
	if slashed == "." {
		return ""
	}
	return slashed
}

func buildRepoPathVariants(repoRoot string, files []string) ([]string, map[string]bool) {
	absRoot := ""
	if repoRoot != "" {
		if a, err := filepath.Abs(repoRoot); err == nil {
			absRoot = a
		}
	}
	variantSet := make(map[string]bool, len(files)*4)
	normSet := make(map[string]bool, len(files))
	for _, f := range files {
		rel := normalizeRepoRelPath(absRoot, f)
		if rel == "" {
			continue
		}
		normSet[rel] = true
		variantSet[rel] = true
		variantSet["./"+rel] = true
		if absRoot != "" {
			joined := filepath.Clean(filepath.Join(absRoot, filepath.FromSlash(rel)))
			variantSet[joined] = true
			variantSet[filepath.ToSlash(joined)] = true
		}
	}
	variants := make([]string, 0, len(variantSet))
	for k := range variantSet {
		variants = append(variants, k)
	}
	return variants, normSet
}

// FindDependentFiles returns normalized repository-relative file paths that import,
// call, use, or otherwise depend on entities/packages residing in the given files.
func (s *PostgresStore) FindDependentFiles(
	ctx context.Context,
	workspaceID, repoID uuid.UUID,
	repoRoot string,
	files []string,
) ([]string, error) {
	variants, _ := buildRepoPathVariants(repoRoot, files)
	if len(variants) == 0 {
		return nil, nil
	}

	absRoot := ""
	if repoRoot != "" {
		if a, err := filepath.Abs(repoRoot); err == nil {
			absRoot = a
		}
	}
	importCandidates := make([]string, 0, len(files)*3)
	seenCand := make(map[string]bool)
	for _, f := range files {
		rel := normalizeRepoRelPath(absRoot, f)
		if rel == "" {
			continue
		}
		noExt := strings.TrimSuffix(rel, filepath.Ext(rel))
		dotted := strings.ReplaceAll(noExt, "/", ".")
		dirSlash := filepath.ToSlash(filepath.Dir(rel))
		for _, c := range []string{rel, noExt, dotted, "./" + filepath.Base(noExt), dirSlash} {
			if c != "" && c != "." && !seenCand[c] {
				seenCand[c] = true
				importCandidates = append(importCandidates, c)
			}
		}
	}

	rows, err := s.pool.Query(ctx, `
		SELECT DISTINCT COALESCE(NULLIF(fe.file_path, ''), c.file_path) AS dep_file
		  FROM claims c
		  JOIN entities fe ON c.from_entity_id = fe.id
		  JOIN entities te ON c.to_entity_id = te.id
		 WHERE c.workspace_id = $1
		   AND c.repository_id = $2
		   AND COALESCE(NULLIF(fe.file_path, ''), c.file_path) <> ''
		   AND (
			   te.file_path = ANY($3)
			   OR (
				   c.claim_type = 'IMPORTS'
				   AND (
					   te.package_path IN (
						   SELECT DISTINCT package_path FROM entities
						    WHERE workspace_id = $1
						      AND repository_id = $2
						      AND file_path = ANY($3)
						      AND package_path <> ''
					   )
					   OR te.name = ANY($4)
				   )
			   )
		   )
	`, workspaceID, repoID, variants, importCandidates)
	if err != nil {
		return nil, fmt.Errorf("failed to query dependent files: %w", err)
	}
	defer rows.Close()

	depSet := make(map[string]bool)
	var deps []string
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, fmt.Errorf("failed to scan dependent file: %w", err)
		}
		rel := normalizeRepoRelPath(absRoot, raw)
		if rel != "" && !depSet[rel] {
			depSet[rel] = true
			deps = append(deps, rel)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("dependent file rows error: %w", err)
	}
	return deps, nil
}

// SaveIncrementalSemanticGraph atomically updates ONLY entities and claims affected
// by invalidatedFiles and deletedFiles while preserving unaffected files and incoming
// callers pointing at retained entities.
func (s *PostgresStore) SaveIncrementalSemanticGraph(
	ctx context.Context,
	tenantID, workspaceID, repoID, analysisID uuid.UUID,
	repoRoot string,
	result *analyzer.Result,
	commitSHA string,
	invalidatedFiles, deletedFiles []string,
) (IncrementalSaveStats, error) {
	var stats IncrementalSaveStats
	dirtyAll := make([]string, 0, len(invalidatedFiles)+len(deletedFiles))
	dirtyAll = append(dirtyAll, invalidatedFiles...)
	dirtyAll = append(dirtyAll, deletedFiles...)
	dirtyVariants, dirtySet := buildRepoPathVariants(repoRoot, dirtyAll)
	_, deletedSet := buildRepoPathVariants(repoRoot, deletedFiles)
	if len(dirtyVariants) == 0 {
		return stats, nil
	}

	absRoot := ""
	if repoRoot != "" {
		if a, err := filepath.Abs(repoRoot); err == nil {
			absRoot = a
		}
	}
	isDirtyPath := func(p string) bool {
		rel := normalizeRepoRelPath(absRoot, p)
		return rel != "" && dirtySet[rel]
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return stats, fmt.Errorf("failed to begin incremental semantic graph transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	// 1. Snapshot existing entity UUIDs belonging to invalidated/deleted files so
	// removed symbols can be cleaned up AFTER retained entities are upserted.
	existingDirtyIDs := make([]uuid.UUID, 0)
	existingRows, err := tx.Query(ctx, `
		SELECT id FROM entities
		 WHERE workspace_id = $1
		   AND repository_id = $2
		   AND kind <> 'external'
		   AND file_path = ANY($3)
	`, workspaceID, repoID, dirtyVariants)
	if err != nil {
		return stats, fmt.Errorf("failed to query existing dirty entities: %w", err)
	}
	for existingRows.Next() {
		var id uuid.UUID
		if err := existingRows.Scan(&id); err != nil {
			existingRows.Close()
			return stats, fmt.Errorf("failed to scan dirty entity ID: %w", err)
		}
		existingDirtyIDs = append(existingDirtyIDs, id)
	}
	existingRows.Close()
	if err := existingRows.Err(); err != nil {
		return stats, fmt.Errorf("dirty entity rows error: %w", err)
	}

	// 2. Delete outgoing claims originating from invalidated/deleted files or entities.
	// Incoming claims from unaffected files targeting retained symbols remain intact.
	delTag, err := tx.Exec(ctx, `
		DELETE FROM claims
		 WHERE workspace_id = $1
		   AND repository_id = $2
		   AND (file_path = ANY($3) OR from_entity_id = ANY($4))
	`, workspaceID, repoID, dirtyVariants, existingDirtyIDs)
	if err != nil {
		return stats, fmt.Errorf("failed to delete invalidated outgoing claims: %w", err)
	}
	stats.ClaimsDeleted = int(delTag.RowsAffected())

	// 3. Build complete canonical entityIDMap from result (zero SQL cost) while
	// queueing upserts ONLY for entities in invalidated (non-deleted) files.
	entityIDMap := make(map[string]uuid.UUID, len(result.Entities)*4)
	dirtyEntityKeys := make(map[string]bool)
	keptDirtyIDs := make(map[uuid.UUID]bool)
	entityBatch := &pgx.Batch{}

	const upsertEntitySQL = `
		INSERT INTO entities (
			id, tenant_id, workspace_id, repository_id, analysis_id,
			name, kind, package, package_path, module_path, receiver_type,
			file_path, commit_sha, line, line_start, line_end,
			signature, fields, methods, is_exported, language, is_generated,
			created_at, updated_at
		) VALUES (
			$1, $2, $3, $4, $5,
			$6, $7, $8, $9, $10, $11,
			$12, $13, $14, $15, $16,
			$17, $18, $19, $20, COALESCE(NULLIF($21, ''), 'go'), $22,
			NOW(), NOW()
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
	`

	for i := range result.Entities {
		entity := &result.Entities[i]
		entityID := GenerateCanonicalEntityID(tenantID, workspaceID, repoID, entity)
		registerEntityLookup(entityIDMap, entity, entityID)

		relFile := normalizeRepoRelPath(absRoot, entity.File)
		if deletedSet[relFile] {
			continue
		}
		dirty := isDirtyPath(entity.File)
		if !dirty && entity.File != "" {
			continue
		}

		if dirty {
			dirtyEntityKeys[entity.ID] = true
			if entity.Kind != analyzer.KindExternal {
				keptDirtyIDs[entityID] = true
			}
		}

		fieldsJSON, fErr := json.Marshal(entity.Fields)
		if fErr != nil || len(fieldsJSON) == 0 {
			fieldsJSON = []byte("[]")
		}
		methodsJSON, mErr := json.Marshal(entity.Methods)
		if mErr != nil || len(methodsJSON) == 0 {
			methodsJSON = []byte("[]")
		}
		line := entity.Line
		if line == 0 && entity.LineStart > 0 {
			line = entity.LineStart
		}
		entityBatch.Queue(
			upsertEntitySQL,
			entityID, tenantID, workspaceID, repoID, analysisID,
			entity.Name, string(entity.Kind), entity.Package,
			entity.PackagePath, entity.ModulePath, entity.ReceiverType,
			entity.File, commitSHA, line, entity.LineStart, entity.LineEnd,
			entity.Signature, fieldsJSON, methodsJSON, entity.Exported, entity.Language,
			entity.Generated || analyzer.IsGeneratedPath(entity.File),
		)
		stats.EntitiesUpserted++
	}

	if entityBatch.Len() > 0 {
		br := tx.SendBatch(ctx, entityBatch)
		for i := 0; i < entityBatch.Len(); i++ {
			if _, err := br.Exec(); err != nil {
				_ = br.Close()
				return stats, fmt.Errorf("failed to incrementally upsert entity: %w", err)
			}
		}
		if err := br.Close(); err != nil {
			return stats, fmt.Errorf("failed to close incremental entity batch: %w", err)
		}
	}

	// Lazy DB lookup fallback ONLY if an incremental caller passes a partial result.Entities
	// whose target entity lives in an untouched file not present in result.Entities.
	dbLookupLoaded := false
	ensureDBLookups := func() error {
		if dbLookupLoaded {
			return nil
		}
		dbLookupLoaded = true
		rows, lErr := tx.Query(ctx, `
			SELECT id, name, kind, package, package_path, module_path, receiver_type
			  FROM entities
			 WHERE workspace_id = $1 AND repository_id = $2 AND kind <> 'external'
		`, workspaceID, repoID)
		if lErr != nil {
			return lErr
		}
		defer rows.Close()
		for rows.Next() {
			var (
				id                                          uuid.UUID
				name, kind, pkg, pkgPath, modPath, recvType string
			)
			if sErr := rows.Scan(&id, &name, &kind, &pkg, &pkgPath, &modPath, &recvType); sErr != nil {
				return sErr
			}
			tmp := analyzer.Entity{
				ID:           id.String(),
				Name:         name,
				Kind:         analyzer.EntityKind(kind),
				Package:      pkg,
				PackagePath:  pkgPath,
				ModulePath:   modPath,
				ReceiverType: recvType,
			}
			registerEntityLookup(entityIDMap, &tmp, id)
		}
		return rows.Err()
	}

	// 4. Upsert claims originating from invalidated files.
	relBatch := &pgx.Batch{}
	const insertStubSQL = `
		INSERT INTO entities (
			id, tenant_id, workspace_id, repository_id, analysis_id,
			name, kind, package, package_path, module_path, receiver_type,
			file_path, commit_sha, line, line_start, line_end,
			signature, fields, methods, is_exported, language,
			created_at, updated_at
		) VALUES (
			$1, $2, $3, $4, $5,
			$6, 'external', $7, $7, $8, '',
			'', $9, 0, 0, 0,
			'', '[]'::jsonb, '[]'::jsonb, true, 'external',
			NOW(), NOW()
		) ON CONFLICT (id) DO NOTHING
	`
	const upsertClaimSQL = `
		INSERT INTO claims (
			id, tenant_id, workspace_id, repository_id, snapshot_id,
			from_entity_id, to_entity_id, claim_type, epistemic_class, confidence,
			resolution_status, resolution_method, is_type_only,
			file_path, commit_sha, line_start, line_end,
			created_at
		) VALUES (
			$1, $2, $3, $4, $5,
			$6, $7, $8, $9, $10,
			$11, $12, $13,
			$14, $15, $16, $17,
			NOW()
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
	`

	for _, rel := range result.Relationships {
		evRel := normalizeRepoRelPath(absRoot, rel.Evidence.File)
		if deletedSet[evRel] {
			continue
		}
		if !isDirtyPath(rel.Evidence.File) && !dirtyEntityKeys[rel.From] {
			continue
		}

		fromID, fromOk := entityIDMap[rel.From]
		toID, toOk := entityIDMap[rel.To]
		if !fromOk || !toOk {
			if lErr := ensureDBLookups(); lErr != nil {
				return stats, fmt.Errorf("failed fallback entity lookup: %w", lErr)
			}
			fromID, fromOk = entityIDMap[rel.From]
			toID, toOk = entityIDMap[rel.To]
		}
		if !fromOk {
			pkgPath, symName, modPath := parseExternalTargetForClaim(rel.From, rel.Type)
			extFromID := externalStubID(tenantID, workspaceID, rel.From)
			relBatch.Queue(insertStubSQL, extFromID, tenantID, workspaceID, repoID, analysisID, symName, pkgPath, modPath, commitSHA)
			fromID = extFromID
			entityIDMap[rel.From] = extFromID
		}
		if !toOk {
			pkgPath, symName, modPath := parseExternalTargetForClaim(rel.To, rel.Type)
			extToID := externalStubID(tenantID, workspaceID, rel.To)
			relBatch.Queue(insertStubSQL, extToID, tenantID, workspaceID, repoID, analysisID, symName, pkgPath, modPath, commitSHA)
			toID = extToID
			entityIDMap[rel.To] = extToID
		}

		epistemicClass := rel.EpistemicClass
		if epistemicClass == "" {
			epistemicClass = "OBSERVATION"
		}
		confidence := rel.Confidence
		if confidence <= 0 {
			confidence = 0.50
		}
		resolutionStatus := rel.ResolutionStatus
		if resolutionStatus == "" {
			resolutionStatus = "AMBIGUOUS"
		}
		resolutionMethod := rel.ResolutionMethod
		if resolutionMethod == "" {
			resolutionMethod = "HEURISTIC"
		}
		filePath := rel.Evidence.File
		lineStart := rel.Evidence.LineStart
		if lineStart == 0 {
			lineStart = rel.Evidence.Line
		}
		lineEnd := rel.Evidence.LineEnd
		if lineEnd == 0 {
			lineEnd = lineStart
		}

		claimID := uuid.New()
		relBatch.Queue(
			upsertClaimSQL,
			claimID, tenantID, workspaceID, repoID, analysisID,
			fromID, toID, rel.Type, epistemicClass, confidence,
			resolutionStatus, resolutionMethod, rel.IsTypeOnly,
			filePath, commitSHA, lineStart, lineEnd,
		)
		stats.ClaimsUpserted++
	}

	if relBatch.Len() > 0 {
		br := tx.SendBatch(ctx, relBatch)
		for i := 0; i < relBatch.Len(); i++ {
			if _, err := br.Exec(); err != nil {
				_ = br.Close()
				return stats, fmt.Errorf("failed to incrementally upsert claim: %w", err)
			}
		}
		if err := br.Close(); err != nil {
			return stats, fmt.Errorf("failed to close incremental claim batch: %w", err)
		}
	}

	// 5. Remove ONLY obsolete/deleted symbols inside invalidated/deleted files.
	removedIDs := make([]uuid.UUID, 0)
	for _, oldID := range existingDirtyIDs {
		if !keptDirtyIDs[oldID] {
			removedIDs = append(removedIDs, oldID)
		}
	}
	if len(removedIDs) > 0 {
		rmTag, err := tx.Exec(ctx, `
			DELETE FROM entities
			 WHERE workspace_id = $1
			   AND repository_id = $2
			   AND kind <> 'external'
			   AND id = ANY($3)
		`, workspaceID, repoID, removedIDs)
		if err != nil {
			return stats, fmt.Errorf("failed to remove deleted/renamed entities: %w", err)
		}
		stats.EntitiesDeleted = int(rmTag.RowsAffected())
	}

	if err := tx.Commit(ctx); err != nil {
		return stats, fmt.Errorf("failed to commit incremental semantic graph: %w", err)
	}

	if err := s.detectCrossRepoImports(ctx, tenantID, workspaceID, repoID, analysisID, result); err != nil {
		slog.Warn("Cross-repo detection failed during incremental sync", "error", err)
	}
	return stats, nil
}
