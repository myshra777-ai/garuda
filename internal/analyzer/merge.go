// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package analyzer

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
)

// MergeResults adds a second language's analysis of the same repository to
// the first. A repository such as polarsource/polar is a TypeScript
// monorepo at the root (package.json) with its Python backend in server/;
// analysing only the language found first left the backend out entirely.
// Entities and relationships are appended (each language's IDs are already
// distinct), counts are summed, and the fingerprint covers both.
func MergeResults(primary, secondary *Result) *Result {
	if primary == nil {
		return secondary
	}
	if secondary == nil || (len(secondary.Entities) == 0 && len(secondary.Relationships) == 0) {
		return primary
	}
	seen := make(map[string]bool, len(primary.Entities))
	for _, e := range primary.Entities {
		seen[e.ID] = true
	}
	for _, e := range secondary.Entities {
		if !seen[e.ID] {
			primary.Entities = append(primary.Entities, e)
		}
	}
	primary.Relationships = DeduplicateRelationships(append(primary.Relationships, secondary.Relationships...))
	primary.TypeDiagnostics = append(primary.TypeDiagnostics, secondary.TypeDiagnostics...)
	if len(secondary.UnresolvedImports) > 0 {
		seenUnres := make(map[string]bool, len(primary.UnresolvedImports)+len(secondary.UnresolvedImports))
		for _, u := range primary.UnresolvedImports {
			seenUnres[u] = true
		}
		for _, u := range secondary.UnresolvedImports {
			if !seenUnres[u] {
				seenUnres[u] = true
				primary.UnresolvedImports = append(primary.UnresolvedImports, u)
			}
		}
		sort.Strings(primary.UnresolvedImports)
	}

	s, o := &primary.Stats, secondary.Stats
	s.Files += o.Files
	s.Packages += o.Packages
	s.Structs += o.Structs
	s.Interfaces += o.Interfaces
	s.Functions += o.Functions
	s.Imports += o.Imports
	s.TotalFields += o.TotalFields
	s.TypeErrors += o.TypeErrors
	s.AnalysisComplete = s.AnalysisComplete && o.AnalysisComplete

	CanonicalOrder(primary)
	if secondary.Fingerprint != "" {
		sum := sha256.Sum256([]byte(primary.Fingerprint + "+" + secondary.Fingerprint))
		primary.Fingerprint = hex.EncodeToString(sum[:])
		if primary.BuildContext != nil {
			primary.BuildContext.GraphFingerprint = primary.Fingerprint
			primary.BuildContext.ActiveFilesCount += o.Files
			primary.BuildContext.ReceiptHash = primary.BuildContext.ComputeReceiptHash()
		}
	}
	return primary
}
