// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

// A repository rule links only to code it names exactly. On openmeter
// "do not call context.Background" was drawn as governing Access and
// AccessConfig, the first two symbols in alphabetical order.
func TestExactRuleSymbolsLinksOnlyNamedCode(t *testing.T) {
	ents := []EntityRecord{
		{ID: "1", Name: "Access", Package: "example.com/m/auth"},
		{ID: "2", Name: "AccessConfig", Package: "example.com/m/auth"},
		{ID: "3", Name: "Compile", Package: "example.com/m/query"},
	}
	got := exactRuleSymbols(context.Background(), nil, uuid.New(), ents, "*", "context.Background", "CONTRADICTED",
		"ARCHITECTURE CONTRADICTION: 2 production function(s) call 'context.Background', for example Run (cmd/x/main.go:10)")
	if len(got) != 0 {
		t.Errorf("a rule naming only external code linked to %v", got)
	}
	got = exactRuleSymbols(context.Background(), nil, uuid.New(), ents, "Compile", "panic", "UNVERIFIED", "")
	if len(got) != 1 || got[0].ID != "3" {
		t.Errorf("want the exact subject Compile, got %v", got)
	}
}

// A rule does not link to test code: lightdash's unchecked rule about
// `space` was drawn as governing five test helpers named space.
func TestExactRuleSymbolsSkipsTestCode(t *testing.T) {
	ents := []EntityRecord{
		{ID: "1", Name: "space", Package: "packages.cli.src.handlers.validateSpaceFilter.test", Test: true},
		{ID: "2", Name: "SpaceService", Package: "packages.backend.src.services.SpaceService"},
	}
	got := exactRuleSymbols(context.Background(), nil, uuid.New(), ents, "space", "SpaceService", "UNVERIFIED", "")
	if len(got) != 1 || got[0].ID != "2" {
		t.Errorf("want only the production SpaceService, got %v", got)
	}
}

func TestRuleExampleRegex(t *testing.T) {
	m := ruleExampleRegex.FindAllStringSubmatch("37 production function(s) call 'context.Background', for example RegisterRoutes (api/v3/server/server.go:431); main (cmd/balance-worker/main.go:43)", 3)
	if len(m) != 2 || m[0][1] != "RegisterRoutes" || m[0][2] != "api/v3/server/server.go" || m[1][1] != "main" {
		t.Errorf("examples parsed as %v", m)
	}
}
