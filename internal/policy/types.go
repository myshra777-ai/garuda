// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

// Package policy implements a declarative, deterministic enforcement layer
// on top of the semantic graph. Policies are inspectable YAML, evaluations
// are pure functions, and every decision is Merkle-anchored.
package policy

import (
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/myshra777-ai/garuda/internal/analyzer"
)

// Decision is the outcome of evaluating a policy against a workspace.
type Decision string

const (
	DecisionAllow        Decision = "ALLOW"
	DecisionInconclusive Decision = "INCONCLUSIVE"
	DecisionWarn         Decision = "WARN"
	DecisionReview       Decision = "REVIEW"
	DecisionBlock        Decision = "BLOCK"
)

// Severity returns a numeric rank for decision precedence.
// When multiple policies fire, the highest-severity decision wins.
func (d Decision) Severity() int {
	switch d {
	case DecisionBlock:
		return 5
	case DecisionReview:
		return 4
	case DecisionWarn:
		return 3
	case DecisionAllow:
		return 2
	case DecisionInconclusive:
		return 1
	default:
		return 0
	}
}

// Policy is the parsed form of a policy YAML file.
type Policy struct {
	ID          string      `yaml:"id"          json:"id"`
	Version     string      `yaml:"version"     json:"version"`
	Title       string      `yaml:"title"       json:"title"`
	Description string      `yaml:"description" json:"description"`
	Priority    int         `yaml:"priority"    json:"priority"`  // higher = evaluated first
	Language    string      `yaml:"language"    json:"language"`  // "go", "python", "typescript", "any"
	Authority   string      `yaml:"authority"   json:"authority"` // who approved the policy
	Scope       Scope       `yaml:"scope"       json:"scope"`
	When        []Predicate `yaml:"when"        json:"when"` // all must match (AND)
	Then        Outcome     `yaml:"then"        json:"then"`
	ExpiresAt   *time.Time  `yaml:"expires_at,omitempty" json:"expires_at,omitempty"`
}

// Scope narrows the entities/claims the policy applies to.
// Empty fields mean "any".
type Scope struct {
	Domain  string `yaml:"domain,omitempty"   json:"domain,omitempty"`
	System  string `yaml:"system,omitempty"   json:"system,omitempty"`
	Package string `yaml:"package,omitempty"  json:"package,omitempty"`
	Pattern string `yaml:"pattern,omitempty"  json:"pattern,omitempty"` // regex on entity names
}

// Predicate is a single deterministic check.
type Predicate struct {
	Type   string         `yaml:"type"   json:"type"`
	Params map[string]any `yaml:"params" json:"params"`
}

// Outcome is what happens when all predicates match.
type Outcome struct {
	Decision Decision `yaml:"decision" json:"decision"`
	Reason   string   `json:"reason"`
}

// DiffScopeFilter restricts policy evaluation to net-new violations touching
// the active git diff or explicit target symbol/file set, while still tracking
// pre-existing baseline violations separately.
type DiffScopeFilter struct {
	TouchedEntityIDs map[uuid.UUID]bool `json:"touched_entity_ids,omitempty"`
	TouchedPackages  map[string]bool    `json:"touched_packages,omitempty"`
	// AddedImports holds the import paths the diff adds. When non-nil, a
	// package-level IMPORTS violation is net-new only if the diff adds that
	// import; an import that was already in the package stays baseline even
	// though the package is touched.
	AddedImports    map[string]bool `json:"added_imports,omitempty"`
	OnlyNetNew      bool            `json:"only_net_new"`
	IncludeFixtures bool            `json:"include_fixtures,omitempty"`
}

// MatchesEntity returns true if the filter is inactive or the entity/package
// is part of the touched diff scope.
func (f *DiffScopeFilter) MatchesEntity(entityID uuid.UUID, pkg string) bool {
	if f == nil || !f.OnlyNetNew {
		return true
	}
	if len(f.TouchedEntityIDs) > 0 && f.TouchedEntityIDs[entityID] {
		return true
	}
	if pkg != "" && len(f.TouchedPackages) > 0 && f.TouchedPackages[pkg] {
		return true
	}
	return false
}

// Evaluation is the immutable record of a policy run.
type Evaluation struct {
	ID                      uuid.UUID              `json:"id"`
	TenantID                uuid.UUID              `json:"tenant_id"`
	WorkspaceID             uuid.UUID              `json:"workspace_id"`
	PolicyID                uuid.UUID              `json:"policy_id"`
	PolicyExternalID        string                 `json:"policy_external_id,omitempty"`
	PolicyTitle             string                 `json:"policy_title,omitempty"`
	PolicyVersion           string                 `json:"policy_version"`
	Decision                Decision               `json:"decision"`
	Reason                  string                 `json:"reason"`
	ScopedEntityCount       int                    `json:"scoped_entity_count"`
	Evidence                Evidence               `json:"evidence"`
	NetNewViolationsCount   int                    `json:"net_new_violations_count"`
	BaselineViolationsCount int                    `json:"baseline_violations_count"`
	EvaluatedAt             time.Time              `json:"evaluated_at"`
	MerkleBlockHeight       *int64                 `json:"merkle_block_height,omitempty"`
	MerkleProof             []byte                 `json:"merkle_proof,omitempty"`
	SubjectKind             string                 `json:"subject_kind,omitempty"`
	SubjectID               string                 `json:"subject_id,omitempty"`
	Actor                   string                 `json:"actor,omitempty"`
	BuildContext            *analyzer.BuildContext `json:"build_context,omitempty"`
}

// Evidence is the set of graph objects and build provenance that justified the decision.
type Evidence struct {
	ClaimIDs          []uuid.UUID            `json:"claim_ids,omitempty"`
	EntityIDs         []uuid.UUID            `json:"entity_ids,omitempty"`
	ContradictionIDs  []uuid.UUID            `json:"contradiction_ids,omitempty"`
	MatchedPredicates []string               `json:"matched_predicates"`
	ScopedEntityCount int                    `json:"scoped_entity_count"`
	SnapshotID        *uuid.UUID             `json:"snapshot_id,omitempty"`
	ReasoningNotes    []string               `json:"reasoning_notes,omitempty"`
	BaselineNotes     []string               `json:"baseline_notes,omitempty"`
	BuildContext      *analyzer.BuildContext `json:"build_context,omitempty"`
}

// ImportAdded reports whether the diff adds an import of target, the
// right-hand side of an IMPORTS note ("store -> api", "polar.kit -> polar.models",
// "src/models -> src/routers"). A nil AddedImports means imports were not
// tracked (a file list, not a diff), and every target counts as added.
func (f *DiffScopeFilter) ImportAdded(target string) bool {
	if f == nil || f.AddedImports == nil {
		return true
	}
	want := lastImportSegment(target)
	if want == "" {
		return true
	}
	for imp := range f.AddedImports {
		for _, seg := range strings.FieldsFunc(imp, func(r rune) bool { return r == '/' || r == '.' }) {
			if seg == want {
				return true
			}
		}
	}
	return false
}

func lastImportSegment(target string) string {
	segs := strings.FieldsFunc(strings.TrimSpace(target), func(r rune) bool { return r == '/' || r == '.' })
	if len(segs) == 0 {
		return ""
	}
	return segs[len(segs)-1]
}
