// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package api

import "testing"

// The caller counts of blnkfinance/blnk's top risk hubs. With the old
// formula every one scored 98 / CRITICAL.
func TestScoreRiskHubsSeparatesHubs(t *testing.T) {
	hubs := []RiskHubDTO{
		{Name: "NewAPIError", InboundCallers: 116},
		{Name: "respondCode", InboundCallers: 62},
		{Name: "Fetch", InboundCallers: 36},
		{Name: "NotifyError", InboundCallers: 14},
		{Name: "rare", InboundCallers: 2},
	}
	critical, high := scoreRiskHubs(hubs)
	if hubs[0].RiskScore != 98 || hubs[0].RiskTier != "CRITICAL" {
		t.Errorf("top hub = %d %s, want 98 CRITICAL", hubs[0].RiskScore, hubs[0].RiskTier)
	}
	for i := 1; i < len(hubs); i++ {
		if hubs[i].RiskScore >= hubs[i-1].RiskScore {
			t.Errorf("%s (%d callers) scored %d, not below %s's %d", hubs[i].Name, hubs[i].InboundCallers, hubs[i].RiskScore, hubs[i-1].Name, hubs[i-1].RiskScore)
		}
	}
	if critical == len(hubs) {
		t.Error("every hub is CRITICAL; the score does not discriminate")
	}
	if critical+high == 0 {
		t.Error("no hub is CRITICAL or HIGH")
	}
	if hubs[0].BlastRadiusSummary == "" || hubs[0].TransitiveRadius != 0 {
		t.Errorf("unexpected summary %q / radius %d", hubs[0].BlastRadiusSummary, hubs[0].TransitiveRadius)
	}
}

// In a small repository the most-used symbol still scores high relative to
// the rest, but a handful of callers is not CRITICAL or HIGH.
func TestScoreRiskHubsNeedsAbsoluteCallers(t *testing.T) {
	hubs := []RiskHubDTO{
		{Name: "Config", InboundCallers: 8},
		{Name: "Logger", InboundCallers: 3},
	}
	critical, high := scoreRiskHubs(hubs)
	if critical != 0 || high != 0 {
		t.Fatalf("small repository: %d critical, %d high; want none (tiers %s, %s)", critical, high, hubs[0].RiskTier, hubs[1].RiskTier)
	}
	if hubs[0].RiskTier != "MEDIUM" || hubs[0].RiskScore != 74 {
		t.Errorf("Config = %d %s, want 74 MEDIUM", hubs[0].RiskScore, hubs[0].RiskTier)
	}

	mid := []RiskHubDTO{{Name: "Top", InboundCallers: 200}, {Name: "Helper", InboundCallers: 20}}
	scoreRiskHubs(mid)
	if mid[0].RiskTier != "CRITICAL" {
		t.Errorf("200 callers = %s, want CRITICAL", mid[0].RiskTier)
	}
	if mid[1].RiskTier == "CRITICAL" {
		t.Errorf("20 callers must not be CRITICAL, got score %d", mid[1].RiskScore)
	}
}
