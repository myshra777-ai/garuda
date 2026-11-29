// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/google/uuid"
	"github.com/myshra777-ai/garuda/internal/store"
)

// Direct production callers a symbol needs before it can be tiered
// CRITICAL or HIGH, whatever its relative score.
const (
	minCriticalCallers = 25
	minHighCallers     = 10
)

// riskHubDepth is how many hops of callers the risk hub counts as a
// symbol's transitive reach.
const riskHubDepth = 3

// measureTransitiveCallers sets each hub's TransitiveRadius to the number of
// distinct production entities that reach it within riskHubDepth hops. It replaces an
// estimate (3 x direct callers + callees) that was shown as "~N transitive":
// on blnkfinance/blnk it said ~72 for database.parseBigInt, where the
// measured reach is 127. If the query fails or times out the radius stays 0
// and the page shows direct callers only.
func measureTransitiveCallers(ctx context.Context, pgStore *store.PostgresStore, workspaceID uuid.UUID, hubs []RiskHubDTO) {
	if pgStore == nil || pgStore.Pool() == nil || len(hubs) == 0 {
		return
	}
	ids := make([]string, 0, len(hubs))
	for _, h := range hubs {
		ids = append(ids, h.ID)
	}
	qctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	// Reach counts production code only, like the direct-caller count: a
	// test that calls a helper, or a generated type that implements an
	// interface, is not part of what a change breaks in production.
	rows, err := pgStore.Pool().Query(qctx, `
		WITH RECURSIVE prod AS MATERIALIZED (
			SELECT pe.id FROM entities pe
			 WHERE pe.workspace_id = $1
			   AND pe.kind NOT IN ('external', 'package', 'file', 'module')`+store.ProductionCodeSQL("pe")+`
		),
		up(hub, ent, depth) AS (
			SELECT h.id, c.from_entity_id, 1
			  FROM unnest($2::uuid[]) AS h(id)
			  JOIN claims c ON c.to_entity_id = h.id AND c.workspace_id = $1 AND c.claim_type <> 'DEFINES'
			  JOIN prod p ON p.id = c.from_entity_id
			UNION
			SELECT u.hub, c.from_entity_id, u.depth + 1
			  FROM up u
			  JOIN claims c ON c.to_entity_id = u.ent AND c.workspace_id = $1 AND c.claim_type <> 'DEFINES'
			  JOIN prod p ON p.id = c.from_entity_id
			 WHERE u.depth < $3
		)
		SELECT hub::text, COUNT(DISTINCT ent)::int
		  FROM up
		 WHERE ent <> hub
		 GROUP BY hub
	`, workspaceID, ids, riskHubDepth)
	if err != nil {
		return
	}
	defer rows.Close()
	reach := map[string]int{}
	for rows.Next() {
		var id string
		var n int
		if rows.Scan(&id, &n) == nil {
			reach[id] = n
		}
	}
	if rows.Err() != nil {
		return
	}
	for i := range hubs {
		hubs[i].TransitiveRadius = reach[hubs[i].ID]
	}
}

// scoreRiskHubs ranks the hubs by dependency centrality: direct production
// callers relative to the workspace's most depended-on symbol, on a log scale, so the scores separate hubs instead of saturating
// (the old formula capped every symbol with 16 or more callers at 98, and
// all 15 Blnk hubs read "98 · CRITICAL"). It returns the CRITICAL and HIGH
// counts.
func scoreRiskHubs(hubs []RiskHubDTO) (critical, high int) {
	maxIn := 0
	for _, h := range hubs {
		if h.InboundCallers > maxIn {
			maxIn = h.InboundCallers
		}
	}
	for i := range hubs {
		h := &hubs[i]
		score := 35
		if maxIn > 0 && h.InboundCallers > 0 {
			score += int(math.Round(63 * math.Log1p(float64(h.InboundCallers)) / math.Log1p(float64(maxIn))))
		}
		h.RiskScore = score
		// The score is relative to the workspace's most-used symbol, so in
		// a small repository even a symbol with a handful of callers would
		// score 98. Tiers also need an absolute number of direct callers.
		if score >= 90 && h.InboundCallers < minCriticalCallers {
			score = 89
		}
		if score >= 75 && h.InboundCallers < minHighCallers {
			score = 74
		}
		h.RiskScore = score
		switch {
		case score >= 90:
			h.RiskTier = "CRITICAL"
			critical++
		case score >= 75:
			h.RiskTier = "HIGH"
			high++
		case score >= 55:
			h.RiskTier = "MEDIUM"
		default:
			h.RiskTier = "LOW"
		}
		if h.TransitiveRadius > 0 {
			h.BlastRadiusSummary = fmt.Sprintf("%d direct callers · %d within %d hops · %s", h.InboundCallers, h.TransitiveRadius, riskHubDepth, shortenString(h.Package, 32))
		} else {
			h.BlastRadiusSummary = fmt.Sprintf("%d direct callers · %s", h.InboundCallers, shortenString(h.Package, 32))
		}
	}
	return critical, high
}
