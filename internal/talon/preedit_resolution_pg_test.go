// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package talon

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/myshra777-ai/garuda/internal/store"
	"github.com/myshra777-ai/garuda/internal/testsafety"
)

func TestPreEditTargetResolution(t *testing.T) {
	dsn := os.Getenv("GARUDA_TEST_DATABASE_URL")
	if dsn == "" {
		dsn = os.Getenv("DATABASE_URL")
	}
	if dsn == "" {
		t.Skip("disposable database required")
	}
	if err := testsafety.RequireDisposableDatabase(dsn); err != nil {
		t.Fatal(err)
	}
	st, err := store.NewPostgresStore(dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()
	tenant := uuid.New()
	name := "preedit-" + tenant.String()[:8]
	if _, err := st.Pool().Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, $2)`, tenant, name); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	ws, err := st.RegisterWorkspace(ctx, tenant, name, root, false)
	if err != nil {
		t.Fatal(err)
	}
	entity := uuid.New()
	if _, err := st.Pool().Exec(ctx, `INSERT INTO entities (id, tenant_id, workspace_id, name, kind, package, file_path, line, is_exported, language) VALUES ($1, $2, $3, 'KnownPreEditSymbol', 'function', 'internal/sample', 'internal/sample/known.go', 1, true, 'go')`, entity, tenant, ws); err != nil {
		t.Fatal(err)
	}
	policyDir := t.TempDir()
	for _, target := range []string{"KnownPreEditSymbol", "internal/sample/known.go"} {
		t.Run(target, func(t *testing.T) {
			brief, err := BuildPreEditBriefing(ctx, st, tenant, ws, name, target, policyDir)
			if err != nil {
				t.Fatal(err)
			}
			if len(brief.MatchedEntities) != 1 || brief.MatchedEntities[0].ID != entity.String() {
				t.Fatalf("target %q did not resolve to seeded entity: %+v", target, brief.MatchedEntities)
			}
			if brief.PolicyDecision != "ALLOW" {
				t.Fatalf("known target decision: %s", brief.PolicyDecision)
			}
		})
	}
	brief, err := BuildPreEditBriefing(ctx, st, tenant, ws, name, "UnknownPreEditSymbol", policyDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(brief.MatchedEntities) != 0 || brief.PolicyDecision != "REVIEW" {
		t.Fatalf("unknown target: matches=%d decision=%s, want no matches and REVIEW", len(brief.MatchedEntities), brief.PolicyDecision)
	}
}
