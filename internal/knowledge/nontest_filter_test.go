// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package knowledge_test

import (
	"testing"

	"github.com/myshra777-ai/garuda/internal/knowledge"
	"github.com/myshra777-ai/garuda/internal/store"
)

// The rule evaluator's copy of the test-code filter must match the store's,
// so a rule never resolves its subject or object to a test symbol.
func TestNonTestFilterMatchesStore(t *testing.T) {
	if got, want := knowledge.NonTestCodeSQLForTest(), store.NonTestCodeSQL("e"); got != want {
		t.Fatalf("evaluator test filter drifted from store:\n got %s\nwant %s", got, want)
	}
}
