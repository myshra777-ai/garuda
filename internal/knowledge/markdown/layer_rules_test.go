// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package markdown

import (
	"testing"

	"github.com/myshra777-ai/garuda/internal/knowledge"
)

func TestExtractLayeringRule(t *testing.T) {
	subj, mod, pred, obj, ok := extractLayeringRule("`internal/store` must not import `internal/api`.")
	if !ok || subj != "internal/store" || mod != knowledge.ModalityMustNot || pred != knowledge.PredicateImports || obj != "internal/api" {
		t.Fatalf("unexpected result for Pattern A: ok=%v subj=%q mod=%q pred=%q obj=%q", ok, subj, mod, pred, obj)
	}

	subj, mod, pred, obj, ok = extractLayeringRule("Never import `internal/api` from `internal/store`.")
	if !ok || subj != "internal/store" || mod != knowledge.ModalityMustNot || pred != knowledge.PredicateImports || obj != "internal/api" {
		t.Fatalf("unexpected result for Pattern B: ok=%v subj=%q mod=%q pred=%q obj=%q", ok, subj, mod, pred, obj)
	}

	subj, mod, pred, obj, ok = extractLayeringRule("`controllers/` should not depend on `repository/`.")
	if !ok || subj != "controllers" || mod != knowledge.ModalityShouldNot || pred != knowledge.PredicateDependsOn || obj != "repository" {
		t.Fatalf("unexpected result for depends-on: ok=%v subj=%q mod=%q pred=%q obj=%q", ok, subj, mod, pred, obj)
	}
}
