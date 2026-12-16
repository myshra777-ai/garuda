// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package policy

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/myshra777-ai/garuda/internal/store"
	"github.com/myshra777-ai/garuda/internal/testsafety"
)

// The analyzer stores an entity's short name and its package separately
// (name "Errorf", package "fmt"). Documented claim_exists patterns are
// package-qualified, such as ^fmt\.Printf$ or ^(database/sql|github.com/jackc/pgx.*)$,
// and never matched. Reduced from a cloudflare/cloudflared replay where a
// rule against fmt.Print* and a crypto/ single-source rule reported nothing.
func TestClaimExistsMatchesPackageQualifiedNames(t *testing.T) {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("DATABASE_URL not set")
	}
	if err := testsafety.RequireDisposableDatabase(dbURL); err != nil {
		t.Fatal(err)
	}
	if err := store.Migrate(dbURL, "../../migrations"); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := pgxpool.New(context.Background(), dbURL)
	if err != nil {
		t.Fatalf("pgxpool: %v", err)
	}
	t.Cleanup(pool.Close)

	ctx := context.Background()
	tenantID := uuid.New()
	wsID := uuid.New()
	repoRoot := "/src/app"
	if _, err := pool.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, $2)`, tenantID, "qualified-"+tenantID.String()[:8]); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO workspaces (id, tenant_id, name, root_path, description) VALUES ($1, $2, $3, $4, 'qualified names')`, wsID, tenantID, "ws-"+wsID.String()[:8], repoRoot); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, q := range []string{
			`DELETE FROM policy_evaluations WHERE tenant_id = $1`,
			`DELETE FROM claims WHERE tenant_id = $1`,
			`DELETE FROM entities WHERE tenant_id = $1`,
			`DELETE FROM workspaces WHERE tenant_id = $1`,
			`DELETE FROM tenants WHERE id = $1`,
		} {
			_, _ = pool.Exec(context.Background(), q, tenantID)
		}
	})

	caller, curve, printf := uuid.New(), uuid.New(), uuid.New()
	for _, e := range []struct {
		id              uuid.UUID
		name, pkg, file string
	}{
		{caller, "probeTLSConfig", "example.com/app/prechecks", repoRoot + "/prechecks/probes.go"},
		{curve, "CurveID", "crypto/tls", ""},
		{printf, "Printf", "fmt", ""},
	} {
		if _, err := pool.Exec(ctx, `
			INSERT INTO entities (id, tenant_id, workspace_id, name, kind, package, file_path, line, is_exported, language)
			VALUES ($1, $2, $3, $4, 'function', $5, $6, 1, true, 'go')
		`, e.id, tenantID, wsID, e.name, e.pkg, e.file); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		to   uuid.UUID
		kind string
	}{{curve, "REFERENCES"}, {printf, "CALLS"}} {
		if _, err := pool.Exec(ctx, `
			INSERT INTO claims (id, tenant_id, workspace_id, from_entity_id, to_entity_id, claim_type, confidence, resolution_status, file_path, line_start)
			VALUES ($1, $2, $3, $4, $5, $6, 1.0, 'RESOLVED', $7, 10)
		`, uuid.New(), tenantID, wsID, caller, c.to, c.kind, repoRoot+"/prechecks/probes.go"); err != nil {
			t.Fatal(err)
		}
	}

	cases := []struct {
		name, claimType, from, to string
		want                      Decision
	}{
		{"qualified from and to", "REFERENCES", `^example\.com/app/prechecks\.`, `^crypto/tls\.CurveID$`, DecisionBlock},
		{"qualified stdlib call", "CALLS", "", `^fmt\.(Print|Printf|Println)$`, DecisionBlock},
		{"short names still match", "CALLS", `^probeTLSConfig$`, `^Printf$`, DecisionBlock},
		{"other package does not match", "REFERENCES", `^example\.com/app/crypto\.`, `^crypto/tls\.CurveID$`, DecisionAllow},
	}
	ev := NewEvaluator(pool)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			params := map[string]any{"claim_type": tc.claimType, "to_name_pattern": tc.to}
			if tc.from != "" {
				params["from_name_pattern"] = tc.from
			}
			p := &Policy{
				ID:    "qualified-" + tc.claimType,
				Title: "qualified names",
				When:  []Predicate{{Type: "claim_exists", Params: params}},
				Then:  Outcome{Decision: DecisionBlock, Reason: "matched"},
			}
			res, err := ev.Evaluate(ctx, p, tenantID, wsID, "workspace", "ws", "tester")
			if err != nil {
				t.Fatalf("evaluate: %v", err)
			}
			if res.Decision != tc.want {
				t.Fatalf("decision = %s, want %s (reason: %s)", res.Decision, tc.want, res.Reason)
			}
		})
	}
}
