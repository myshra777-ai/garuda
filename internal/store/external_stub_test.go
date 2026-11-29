// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package store

import (
	"testing"

	"github.com/google/uuid"
)

// The same library symbol in two workspaces of one tenant must get two
// stub entities, each owned by its own workspace.
func TestExternalStubIDIsPerWorkspace(t *testing.T) {
	tenant := uuid.MustParse("55e9051a-b376-4183-92a0-6c85ca2e2e1a")
	wsA := uuid.MustParse("f4ac553c-8009-5dc6-b4f6-13dba3727cda")
	wsB := uuid.MustParse("a0da5014-63d7-5892-8853-12947a9112c3")
	a := externalStubID(tenant, wsA, "context.Background")
	b := externalStubID(tenant, wsB, "context.Background")
	if a == b {
		t.Fatal("stub ids for two workspaces collide")
	}
	if a != externalStubID(tenant, wsA, "context.Background") {
		t.Fatal("stub id is not deterministic")
	}
	if a == externalStubID(tenant, wsA, "context.TODO") {
		t.Fatal("different symbols share a stub id")
	}
}
