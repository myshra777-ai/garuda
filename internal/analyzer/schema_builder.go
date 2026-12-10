// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package analyzer

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
)

// generateFingerprint creates a SHA‑256 hash of the canonical representation
func generateFingerprint(result *Result) string {
	CanonicalOrder(result)

	// Build a simplified canonical model
	canonical := struct {
		Entities      []Entity       `json:"entities"`
		Relationships []Relationship `json:"relationships"`
		Stats         Stats          `json:"stats"`
	}{
		Entities:      result.Entities,
		Relationships: result.Relationships,
		Stats:         result.Stats,
	}

	data, _ := json.Marshal(canonical)
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:])
}

// CanonicalOrder sorts a result's entities and relationships into one total
// order, so the same input always serializes to the same bytes.
//
// Sorting relationships by From alone (with an unstable sort) left the order
// of edges that share a source to the order the analyzer happened to produce
// them. The Python analyzer emits one edge per import line, so a module
// imported twice in a file gives two edges that differ only in evidence, and
// three runs over the same commit produced three different reports with the
// same graph.
func CanonicalOrder(result *Result) {
	if result == nil {
		return
	}
	sort.SliceStable(result.Entities, func(i, j int) bool {
		return result.Entities[i].ID < result.Entities[j].ID
	})
	sort.SliceStable(result.Relationships, func(i, j int) bool {
		return relationshipLess(&result.Relationships[i], &result.Relationships[j])
	})
}

// DeduplicateRelationships collapses duplicate (From, To, Type) edges
// deterministically so serialized JSON relationships match unique persisted DB
// claims (preventing single-edge run variance like AGY51-DEF-006). Runtime
// dependencies (IsTypeOnly=false), RESOLVED status, and higher confidence win.
func DeduplicateRelationships(rels []Relationship) []Relationship {
	if len(rels) <= 1 {
		return rels
	}
	ordered := make([]Relationship, len(rels))
	copy(ordered, rels)
	sort.SliceStable(ordered, func(i, j int) bool {
		return relationshipLess(&ordered[i], &ordered[j])
	})
	out := make([]Relationship, 0, len(ordered))
	idxByKey := make(map[string]int, len(ordered))
	for _, r := range ordered {
		key := r.From + "|" + r.To + "|" + r.Type
		if idx, exists := idxByKey[key]; exists {
			existing := &out[idx]
			if existing.IsTypeOnly && !r.IsTypeOnly {
				existing.IsTypeOnly = false
				if r.ResolutionMethod != "" {
					existing.ResolutionMethod = r.ResolutionMethod
				}
			}
			if r.Confidence > existing.Confidence {
				existing.Confidence = r.Confidence
			}
			if existing.ResolutionStatus != "RESOLVED" && r.ResolutionStatus == "RESOLVED" {
				existing.ResolutionStatus = r.ResolutionStatus
				if r.ResolutionMethod != "" {
					existing.ResolutionMethod = r.ResolutionMethod
				}
			}
			continue
		}
		idxByKey[key] = len(out)
		out = append(out, r)
	}
	return out
}

func relationshipLess(a, b *Relationship) bool {
	switch {
	case a.From != b.From:
		return a.From < b.From
	case a.To != b.To:
		return a.To < b.To
	case a.Type != b.Type:
		return a.Type < b.Type
	case a.Evidence.File != b.Evidence.File:
		return a.Evidence.File < b.Evidence.File
	case a.Evidence.LineStart != b.Evidence.LineStart:
		return a.Evidence.LineStart < b.Evidence.LineStart
	case a.Evidence.Line != b.Evidence.Line:
		return a.Evidence.Line < b.Evidence.Line
	case a.Evidence.LineEnd != b.Evidence.LineEnd:
		return a.Evidence.LineEnd < b.Evidence.LineEnd
	case a.Evidence.Analyzer != b.Evidence.Analyzer:
		return a.Evidence.Analyzer < b.Evidence.Analyzer
	case a.ResolutionMethod != b.ResolutionMethod:
		return a.ResolutionMethod < b.ResolutionMethod
	case a.ResolutionStatus != b.ResolutionStatus:
		return a.ResolutionStatus < b.ResolutionStatus
	case a.EpistemicClass != b.EpistemicClass:
		return a.EpistemicClass < b.EpistemicClass
	case a.Confidence != b.Confidence:
		return a.Confidence < b.Confidence
	}
	return a.Evidence.Commit < b.Evidence.Commit
}
