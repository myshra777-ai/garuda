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
