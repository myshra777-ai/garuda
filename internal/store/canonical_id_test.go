// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package store

import (
	"testing"

	"github.com/google/uuid"
	"github.com/myshra777-ai/garuda/internal/analyzer"
)

// Two types with the same name in different packages are different
// entities. The Go analyzer fills Package, not PackagePath; the ID used to
// ignore Package, so formance ledger's usagestore.Store, dal.Store and
// readstore.Store were stored as one entity.
func TestCanonicalEntityID_SeparatesPackages(t *testing.T) {
	tenant, ws, repo := uuid.New(), uuid.New(), uuid.New()
	a := analyzer.Entity{Name: "Store", Kind: analyzer.KindStruct, Package: "example.com/m/internal/storage/dal"}
	b := analyzer.Entity{Name: "Store", Kind: analyzer.KindStruct, Package: "example.com/m/internal/storage/usagestore"}
	if GenerateCanonicalEntityID(tenant, ws, repo, &a) == GenerateCanonicalEntityID(tenant, ws, repo, &b) {
		t.Fatal("same-named types in different packages got the same entity ID")
	}
	// A language that fills PackagePath keeps its ID.
	c := analyzer.Entity{Name: "Store", Kind: analyzer.KindClass, Package: "pkg.store", PackagePath: "pkg.store"}
	d := c
	if GenerateCanonicalEntityID(tenant, ws, repo, &c) != GenerateCanonicalEntityID(tenant, ws, repo, &d) {
		t.Fatal("ID is not stable")
	}
}
