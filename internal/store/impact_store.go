// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

// Evidence defines the physical provenance backing a claim edge.
type Evidence struct {
	RepositoryID   uuid.UUID `json:"repository_id"`
	CommitSHA      string    `json:"commit_sha"`
	FilePath       string    `json:"file_path"`
	Symbol         string    `json:"symbol"`
	LineStart      int       `json:"line_start"`
	LineEnd        int       `json:"line_end"`
	ContentSnippet string    `json:"content_snippet"`
	ContentHash    string    `json:"content_hash"`
	Analyzer       string    `json:"analyzer"`
	AnalyzerVer    string    `json:"analyzer_version"`
	CapturedAt     time.Time `json:"captured_at"`
}

// EntityMetadata holds entity information for graph traversal
type EntityMetadata struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Package      string    `json:"package"`
	Kind         string    `json:"kind"`
	FilePath     string    `json:"file_path"`
	RepositoryID uuid.UUID `json:"repository_id"`
}

// ConsumerEdge represents an incoming dependency where TargetEntity is consumed by ConsumerEntityID.
type ConsumerEdge struct {
	ConsumerEntityID string   `json:"consumer_entity_id"`
	ClaimType        string   `json:"claim_type"`
	EpistemicClass   string   `json:"epistemic_class"`
	Confidence       float64  `json:"confidence"`
	Evidence         Evidence `json:"evidence"`
}

// DependencyEdge represents an outgoing dependency from SourceEntity to DependentEntityID.
type DependencyEdge struct {
	DependentEntityID string   `json:"dependent_entity_id"`
	ClaimType         string   `json:"claim_type"`
	EpistemicClass    string   `json:"epistemic_class"`
	Confidence        float64  `json:"confidence"`
	Evidence          Evidence `json:"evidence"`
}

// ImpactIndex holds O(1) in-memory adjacency lookups for workspace-level traversal.
type ImpactIndex struct {
	mu           sync.RWMutex
	workspaceID  uuid.UUID
	consumers    map[string][]ConsumerEdge   // TargetID -> Inbound consumers
	dependencies map[string][]DependencyEdge // SourceID -> Outbound dependencies
	entityLookup map[string]EntityMetadata
	builtAt      time.Time
}

// ImpactIndexSnapshot is a Gob/JSON-serializable projection of ImpactIndex.
type ImpactIndexSnapshot struct {
	WorkspaceID  uuid.UUID                   `json:"workspace_id"`
	Consumers    map[string][]ConsumerEdge   `json:"consumers"`
	Dependencies map[string][]DependencyEdge `json:"dependencies"`
	EntityLookup map[string]EntityMetadata   `json:"entity_lookup"`
	BuiltAt      time.Time                   `json:"built_at"`
}

// Snapshot returns a deep copy of the index suitable for persistence.
func (idx *ImpactIndex) Snapshot() ImpactIndexSnapshot {
	idx.mu.RLock()
	defer idx.mu.RUnlock()

	snap := ImpactIndexSnapshot{
		WorkspaceID:  idx.workspaceID,
		Consumers:    make(map[string][]ConsumerEdge, len(idx.consumers)),
		Dependencies: make(map[string][]DependencyEdge, len(idx.dependencies)),
		EntityLookup: make(map[string]EntityMetadata, len(idx.entityLookup)),
		BuiltAt:      idx.builtAt,
	}
	for k, v := range idx.consumers {
		cp := make([]ConsumerEdge, len(v))
		copy(cp, v)
		snap.Consumers[k] = cp
	}
	for k, v := range idx.dependencies {
		cp := make([]DependencyEdge, len(v))
		copy(cp, v)
		snap.Dependencies[k] = cp
	}
	for k, v := range idx.entityLookup {
		snap.EntityLookup[k] = v
	}
	return snap
}

// NewImpactIndexFromSnapshot reconstructs a live ImpactIndex from a cached snapshot.
func NewImpactIndexFromSnapshot(snap ImpactIndexSnapshot) *ImpactIndex {
	consumers := snap.Consumers
	if consumers == nil {
		consumers = make(map[string][]ConsumerEdge)
	}
	dependencies := snap.Dependencies
	if dependencies == nil {
		dependencies = make(map[string][]DependencyEdge)
	}
	entityLookup := snap.EntityLookup
	if entityLookup == nil {
		entityLookup = make(map[string]EntityMetadata)
	}
	return &ImpactIndex{
		workspaceID:  snap.WorkspaceID,
		consumers:    consumers,
		dependencies: dependencies,
		entityLookup: entityLookup,
		builtAt:      snap.BuiltAt,
	}
}

// NewImpactIndex initializes an empty in-memory index.
func NewImpactIndex(workspaceID uuid.UUID) *ImpactIndex {
	return &ImpactIndex{
		workspaceID:  workspaceID,
		consumers:    make(map[string][]ConsumerEdge),
		dependencies: make(map[string][]DependencyEdge),
		entityLookup: make(map[string]EntityMetadata),
		builtAt:      time.Now().UTC(),
	}
}

// AddEdge registers an observed or inferred claim between two entities.
func (idx *ImpactIndex) AddEdge(source EntityMetadata, target EntityMetadata, claimType, epistemicClass string, conf float64, ev Evidence) {
	idx.mu.Lock()
	defer idx.mu.Unlock()

	idx.entityLookup[source.ID] = mergeEntityMetadata(idx.entityLookup[source.ID], source)
	idx.entityLookup[target.ID] = mergeEntityMetadata(idx.entityLookup[target.ID], target)

	// Inbound link: target is consumed by source
	idx.consumers[target.ID] = append(idx.consumers[target.ID], ConsumerEdge{
		ConsumerEntityID: source.ID,
		ClaimType:        claimType,
		EpistemicClass:   epistemicClass,
		Confidence:       conf,
		Evidence:         ev,
	})

	// Outbound link: source depends on target
	idx.dependencies[source.ID] = append(idx.dependencies[source.ID], DependencyEdge{
		DependentEntityID: target.ID,
		ClaimType:         claimType,
		EpistemicClass:    epistemicClass,
		Confidence:        conf,
		Evidence:          ev,
	})
}

// mergeEntityMetadata keeps what is already known about an entity and fills
// in fields that were empty. An entity appears on many edges; without this,
// whichever row came last decided its metadata, so a file path seen on one
// edge could be wiped by another edge that did not carry it.
func mergeEntityMetadata(prev, next EntityMetadata) EntityMetadata {
	if prev.ID == "" {
		return next
	}
	if prev.Name == "" {
		prev.Name = next.Name
	}
	if prev.Package == "" {
		prev.Package = next.Package
	}
	if prev.Kind == "" {
		prev.Kind = next.Kind
	}
	if prev.FilePath == "" {
		prev.FilePath = next.FilePath
	}
	if prev.RepositoryID == uuid.Nil {
		prev.RepositoryID = next.RepositoryID
	}
	return prev
}

// GetConsumers returns all upstream callers/consumers of a given entity ID.
func (idx *ImpactIndex) GetConsumers(entityID string) []ConsumerEdge {
	idx.mu.RLock()
	defer idx.mu.RUnlock()
	return idx.consumers[entityID]
}

// GetEntityMeta retrieves metadata for a registered entity.
func (idx *ImpactIndex) GetEntityMeta(entityID string) (EntityMetadata, bool) {
	idx.mu.RLock()
	defer idx.mu.RUnlock()
	meta, exists := idx.entityLookup[entityID]
	return meta, exists
}

// BuildImpactIndex fetches workspace claims from PostgreSQL and projects the in-memory graph.
func (s *PostgresStore) BuildImpactIndex(ctx context.Context, workspaceID uuid.UUID) (*ImpactIndex, error) {
	idx := NewImpactIndex(workspaceID)

	// Fetch claims joined with source/target entity data
	query := `
		SELECT 
			c.from_entity_id, 
			se.name as source_name, 
			se.kind as source_kind, 
			se.package as source_package, 
			se.repository_id as source_repo,
			COALESCE(se.file_path, '') as source_file,
			c.to_entity_id, 
			te.name as target_name, 
			te.kind as target_kind, 
			te.package as target_package, 
			te.repository_id as target_repo,
			c.claim_type, 
			c.confidence,
			COALESCE(te.file_path, '') as target_file,
			te.commit_sha,
			COALESCE(c.epistemic_class, ''),
			COALESCE(c.resolution_method, '')
		FROM claims c
		JOIN entities se ON c.from_entity_id = se.id
		JOIN entities te ON c.to_entity_id = te.id
		WHERE c.workspace_id = $1
		  -- A type DEFINES its methods; changing a method does not reach
		  -- every user of the type through that edge.
		  AND c.claim_type <> 'DEFINES'
	`
	rows, err := s.pool.Query(ctx, query, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("failed to query claims for impact index: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var (
			srcID, tgtID     uuid.UUID
			srcName, tgtName string
			srcKind, tgtKind string
			srcPkg, tgtPkg   string
			srcRepo, tgtRepo uuid.UUID
			srcFile          string
			claimType        string
			confidence       float64
			filePath         string
			commitSHA        string
			claimEpistemic   string
			resolutionMethod string
		)

		if err := rows.Scan(
			&srcID, &srcName, &srcKind, &srcPkg, &srcRepo, &srcFile,
			&tgtID, &tgtName, &tgtKind, &tgtPkg, &tgtRepo,
			&claimType, &confidence,
			&filePath, &commitSHA,
			&claimEpistemic, &resolutionMethod,
		); err != nil {
			return nil, fmt.Errorf("failed to scan claim row: %w", err)
		}

		epistemicClass := EdgeEpistemicClass(claimEpistemic, resolutionMethod)

		// Build evidence from entity data
		evidence := Evidence{
			RepositoryID: tgtRepo,
			CommitSHA:    commitSHA,
			FilePath:     filePath,
			Symbol:       tgtName,
			LineStart:    0,
			LineEnd:      0,
			ContentHash:  "",
			Analyzer:     "garuda",
			AnalyzerVer:  "1.0",
			CapturedAt:   time.Now().UTC(),
		}

		// Create source entity metadata
		srcMeta := EntityMetadata{
			ID:           srcID.String(),
			Name:         srcName,
			Package:      srcPkg,
			Kind:         srcKind,
			FilePath:     srcFile,
			RepositoryID: srcRepo,
		}

		// Create target entity metadata
		tgtMeta := EntityMetadata{
			ID:           tgtID.String(),
			Name:         tgtName,
			Package:      tgtPkg,
			Kind:         tgtKind,
			FilePath:     filePath,
			RepositoryID: tgtRepo,
		}

		idx.AddEdge(srcMeta, tgtMeta, claimType, epistemicClass, confidence, evidence)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error during claim row iteration: %w", err)
	}

	return idx, nil
}

// EdgeEpistemicClass says whether an edge was observed or inferred.
// Edges resolved by name-matching heuristics (HEURISTIC) or derived from
// other edges (GRAPH_DERIVED), or stored with an inferred epistemic class,
// are INFERENCE; edges the compiler, type checker or import resolution
// established are OBSERVATION. Blast-radius queries with IncludeInferred
// off follow observed edges only.
func EdgeEpistemicClass(epistemicClass, resolutionMethod string) string {
	switch strings.ToUpper(strings.TrimSpace(resolutionMethod)) {
	case "HEURISTIC", "GRAPH_DERIVED":
		return "INFERENCE"
	}
	if strings.HasPrefix(strings.ToUpper(strings.TrimSpace(epistemicClass)), "INFER") {
		return "INFERENCE"
	}
	return "OBSERVATION"
}
