// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package runtime

import (
	"strings"
	"testing"
)

func TestParseOTLPAndReconcileStaticRuntime(t *testing.T) {
	otlpJSON := []byte(`{
		"resourceSpans": [{
			"resource": {
				"attributes": [{"key": "service.name", "value": {"stringValue": "payments-api"}}]
			},
			"scopeSpans": [{
				"spans": [
					{
						"traceId": "trace-ok-1",
						"spanId": "span-1",
						"name": "POST /v1/charges",
						"startTimeUnixNano": "1700000000000000000",
						"endTimeUnixNano": "1700000000025000000",
						"status": {"code": 1},
						"attributes": [
							{"key": "code.function", "value": {"stringValue": "ChargeHandler"}},
							{"key": "code.namespace", "value": {"stringValue": "github.com/acme/pay/internal/api"}}
						]
					},
					{
						"traceId": "trace-bad-2",
						"spanId": "span-2",
						"name": "RefundHandler",
						"startTimeUnixNano": "1700000001000000000",
						"endTimeUnixNano": "1700000001040000000",
						"status": {"code": 2},
						"attributes": [
							{"key": "code.function", "value": {"stringValue": "RefundHandler"}},
							{"key": "code.namespace", "value": {"stringValue": "github.com/acme/pay/internal/api"}},
							{"key": "rpc.target_endpoint", "value": {"stringValue": "direct-database-driver-bypass"}}
						]
					},
					{
						"traceId": "trace-shadow-3",
						"spanId": "span-3",
						"name": "LegacyShadowWorker",
						"startTimeUnixNano": "1700000002000000000",
						"endTimeUnixNano": "1700000002010000000",
						"status": {"code": 1}
					}
				]
			}]
		}]
	}`)

	obs, err := ParseOTLPTraceBytes(otlpJSON)
	if err != nil {
		t.Fatalf("ParseOTLPTraceBytes: %v", err)
	}
	if len(obs) != 3 {
		t.Fatalf("expected 3 observations, got %d", len(obs))
	}
	if obs[0].ServiceName != "payments-api" || obs[0].DurationMs != 25 {
		t.Fatalf("unexpected first observation: %+v", obs[0])
	}

	staticSyms := []StaticSymbol{
		{Name: "ChargeHandler", Package: "github.com/acme/pay/internal/api", IsExported: true},
		{Name: "RefundHandler", Package: "github.com/acme/pay/internal/api", IsExported: true},
		{Name: "UnusedExport", Package: "github.com/acme/pay/internal/api", IsExported: true},
	}

	report := ReconcileStaticAndRuntime("default", "otlp-test", staticSyms, obs)
	if report.Summary.SupportedCount != 1 {
		t.Errorf("expected 1 SUPPORTED symbol, got %d", report.Summary.SupportedCount)
	}
	if report.Summary.ContradictedCount != 1 {
		t.Errorf("expected 1 CONTRADICTED symbol, got %d", report.Summary.ContradictedCount)
	}
	if report.Summary.UnverifiedCount != 1 {
		t.Errorf("expected 1 UNVERIFIED symbol, got %d", report.Summary.UnverifiedCount)
	}
	if report.Summary.UnmappedSpanCount != 1 {
		t.Errorf("expected 1 unmapped span, got %d", report.Summary.UnmappedSpanCount)
	}
	md := FormatReconciliationMarkdown(report)
	if !strings.Contains(md, "ChargeHandler") || !strings.Contains(md, "RefundHandler") || !strings.Contains(md, "LegacyShadowWorker") {
		t.Errorf("markdown missing expected reconciliation details:\n%s", md)
	}
}
