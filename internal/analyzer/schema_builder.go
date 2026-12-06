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
