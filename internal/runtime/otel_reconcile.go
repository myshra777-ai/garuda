// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package runtime

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

// StaticSymbol represents a static AST entity (typically an exported function,
// method, or handler) to reconcile against live OpenTelemetry spans.
type StaticSymbol struct {
	Name       string `json:"name"`
	Package    string `json:"package,omitempty"`
	Kind       string `json:"kind,omitempty"`
	File       string `json:"file,omitempty"`
	IsExported bool   `json:"is_exported,omitempty"`
}

// ReconciledEntity summarizes the static/runtime verification state of one symbol.
type ReconciledEntity struct {
	Name          string             `json:"name"`
	Package       string             `json:"package,omitempty"`
	File          string             `json:"file,omitempty"`
	Status        VerificationStatus `json:"status"`
	Reason        VerificationReason `json:"reason"`
	ObservedCount int                `json:"observed_count"`
	ErrorCount    int                `json:"error_count,omitempty"`
	AvgDurationMs float64            `json:"avg_duration_ms,omitempty"`
	MaxDurationMs float64            `json:"max_duration_ms,omitempty"`
	LastTraceID   string             `json:"last_trace_id,omitempty"`
	Contradiction string             `json:"contradiction,omitempty"`
}

// UnmappedSpan records a live runtime span that matched no static symbol in the workspace.
type UnmappedSpan struct {
	ServiceName string  `json:"service_name"`
	Operation   string  `json:"operation"`
	TraceID     string  `json:"trace_id,omitempty"`
	SpanID      string  `json:"span_id,omitempty"`
	DurationMs  float64 `json:"duration_ms,omitempty"`
	StatusCode  string  `json:"status_code,omitempty"`
}

// ReconciliationSummary aggregates static/runtime coverage and discrepancy counts.
type ReconciliationSummary struct {
	StaticSymbols      int     `json:"static_symbols"`
	TotalSpans         int     `json:"total_spans"`
	SupportedCount     int     `json:"supported_count"`
	UnverifiedCount    int     `json:"unverified_count"`
	ContradictedCount  int     `json:"contradicted_count"`
	UnmappedSpanCount  int     `json:"unmapped_span_count"`
	RuntimeCoveragePct float64 `json:"runtime_coverage_pct"`
}

// ReconciliationReport is the full output of P7 static/runtime OTel reconciliation.
type ReconciliationReport struct {
	Workspace     string                `json:"workspace,omitempty"`
	Source        string                `json:"source,omitempty"`
	GeneratedAt   string                `json:"generated_at"`
	Summary       ReconciliationSummary `json:"summary"`
	Supported     []ReconciledEntity    `json:"supported,omitempty"`
	Contradicted  []ReconciledEntity    `json:"contradicted,omitempty"`
	Unverified    []ReconciledEntity    `json:"unverified,omitempty"`
	UnmappedSpans []UnmappedSpan        `json:"unmapped_spans,omitempty"`
}

// OTLP JSON wire structures (OpenTelemetry ExportTraceServiceRequest subset).
type otlpTracePayload struct {
	ResourceSpans []struct {
		Resource struct {
			Attributes []otlpKeyValue `json:"attributes"`
		} `json:"resource"`
		ScopeSpans []struct {
			Spans []otlpSpan `json:"spans"`
		} `json:"scopeSpans"`
	} `json:"resourceSpans"`
}

type otlpKeyValue struct {
	Key   string `json:"key"`
	Value struct {
		StringValue *string  `json:"stringValue"`
		IntValue    any      `json:"intValue"`
		DoubleValue *float64 `json:"doubleValue"`
		BoolValue   *bool    `json:"boolValue"`
	} `json:"value"`
}

type otlpSpan struct {
	TraceID           string         `json:"traceId"`
	SpanID            string         `json:"spanId"`
	ParentSpanID      string         `json:"parentSpanId"`
	Name              string         `json:"name"`
	StartTimeUnixNano any            `json:"startTimeUnixNano"`
	EndTimeUnixNano   any            `json:"endTimeUnixNano"`
	Attributes        []otlpKeyValue `json:"attributes"`
	Status            struct {
		Code    any    `json:"code"`
		Message string `json:"message"`
	} `json:"status"`
}

// ParseOTLPTraceFile reads an OTLP/JSON trace file (or flat JSON array of
// RuntimeObservations) from disk.
func ParseOTLPTraceFile(path string) ([]RuntimeObservation, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read otel trace file %s: %w", path, err)
	}
	return ParseOTLPTraceBytes(data)
}

// ParseOTLPTraceBytes parses either standard OpenTelemetry OTLP/JSON
// (`resourceSpans`) or a flat JSON array of RuntimeObservation objects.
func ParseOTLPTraceBytes(data []byte) ([]RuntimeObservation, error) {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" {
		return nil, fmt.Errorf("empty trace payload")
	}

	// 1. Flat array of RuntimeObservation objects
	if strings.HasPrefix(trimmed, "[") {
		var flat []RuntimeObservation
		if err := json.Unmarshal([]byte(trimmed), &flat); err != nil {
			return nil, fmt.Errorf("parse span array: %w", err)
		}
		for i := range flat {
			if flat[i].Source == "" {
				flat[i].Source = "otel-json"
			}
			if flat[i].Attributes == nil {
				flat[i].Attributes = map[string]interface{}{}
			}
		}
		return flat, nil
	}

	// 2. Standard OTLP/JSON (`resourceSpans`)
	var otlp otlpTracePayload
	if err := json.Unmarshal([]byte(trimmed), &otlp); err != nil {
		return nil, fmt.Errorf("parse OTLP/JSON trace: %w", err)
	}
	if len(otlp.ResourceSpans) == 0 {
		// Try single RuntimeObservation object fallback
		var single RuntimeObservation
		if err := json.Unmarshal([]byte(trimmed), &single); err == nil && (single.Operation != "" || single.TraceID != "") {
			if single.Source == "" {
				single.Source = "otel-json"
			}
			return []RuntimeObservation{single}, nil
		}
		return []RuntimeObservation{}, nil
	}

	var out []RuntimeObservation
	for _, rs := range otlp.ResourceSpans {
		resAttrs := flattenOTLPAttrs(rs.Resource.Attributes)
		svcName, _ := resAttrs["service.name"].(string)
		if svcName == "" {
			svcName = "unknown-service"
		}
		for _, ss := range rs.ScopeSpans {
			for _, sp := range ss.Spans {
				attrs := flattenOTLPAttrs(sp.Attributes)
				startNs := parseUnixNano(sp.StartTimeUnixNano)
				endNs := parseUnixNano(sp.EndTimeUnixNano)
				var startedAt time.Time
				if startNs > 0 {
					startedAt = time.Unix(0, startNs).UTC()
				} else {
					startedAt = time.Now().UTC()
				}
				var durMs float64
				if endNs > startNs && startNs > 0 {
					durMs = float64(endNs-startNs) / 1e6
				}
				out = append(out, RuntimeObservation{
					TraceID:      sp.TraceID,
					SpanID:       sp.SpanID,
					ParentSpanID: sp.ParentSpanID,
					ServiceName:  svcName,
					Operation:    sp.Name,
					StartedAt:    startedAt,
					DurationMs:   math.Round(durMs*100) / 100,
					StatusCode:   normalizeOTLPStatus(sp.Status.Code),
					Source:       "otlp-json",
					Attributes:   attrs,
				})
			}
		}
	}
	return out, nil
}

func flattenOTLPAttrs(kvs []otlpKeyValue) map[string]interface{} {
	out := make(map[string]interface{}, len(kvs))
	for _, kv := range kvs {
		switch {
		case kv.Value.StringValue != nil:
			out[kv.Key] = *kv.Value.StringValue
		case kv.Value.DoubleValue != nil:
			out[kv.Key] = *kv.Value.DoubleValue
		case kv.Value.BoolValue != nil:
			out[kv.Key] = *kv.Value.BoolValue
		case kv.Value.IntValue != nil:
			out[kv.Key] = kv.Value.IntValue
		}
	}
	return out
}

func parseUnixNano(v any) int64 {
	switch x := v.(type) {
	case string:
		n, _ := strconv.ParseInt(strings.TrimSpace(x), 10, 64)
		return n
	case float64:
		return int64(x)
	case int64:
		return x
	}
	return 0
}

func normalizeOTLPStatus(code any) string {
	switch x := code.(type) {
	case string:
		u := strings.ToUpper(strings.TrimSpace(x))
		if strings.Contains(u, "ERROR") {
			return "ERROR"
		}
		if strings.Contains(u, "OK") {
			return "OK"
		}
		return u
	case float64:
		switch int(x) {
		case 1:
			return "OK"
		case 2:
			return "ERROR"
		default:
			return "UNSET"
		}
	}
	return "OK"
}

// ReconcileStaticAndRuntime matches static AST symbols against observed OpenTelemetry
// spans, classifying each symbol as SUPPORTED, CONTRADICTED, or UNVERIFIED, and
// reporting live runtime spans that do not map to any static symbol.
func ReconcileStaticAndRuntime(workspace, source string, staticSymbols []StaticSymbol, observations []RuntimeObservation) *ReconciliationReport {
	type symBucket struct {
		sym           StaticSymbol
		count         int
		errors        int
		totalDur      float64
		maxDur        float64
		lastTrace     string
		contradiction string
	}

	buckets := make([]*symBucket, len(staticSymbols))
	byExact := map[string]*symBucket{}
	byName := map[string][]*symBucket{}

	for i, s := range staticSymbols {
		b := &symBucket{sym: s}
		buckets[i] = b
		if s.Package != "" {
			byExact[s.Package+"."+s.Name] = b
			if idx := strings.LastIndex(s.Package, "/"); idx >= 0 {
				byExact[s.Package[idx+1:]+"."+s.Name] = b
			}
		}
		byName[s.Name] = append(byName[s.Name], b)
	}

	var unmapped []UnmappedSpan
	for i := range observations {
		obs := &observations[i]
		fnName, ns := spanFunctionName(obs)
		var matched *symBucket
		if fnName != "" {
			if ns != "" {
				if b, ok := byExact[ns+"."+fnName]; ok {
					matched = b
				} else if idx := strings.LastIndex(ns, "/"); idx >= 0 {
					matched = byExact[ns[idx+1:]+"."+fnName]
				}
			}
			if matched == nil && len(byName[fnName]) > 0 {
				matched = byName[fnName][0]
			}
		}

		if matched == nil {
			unmapped = append(unmapped, UnmappedSpan{
				ServiceName: obs.ServiceName,
				Operation:   obs.Operation,
				TraceID:     obs.TraceID,
				SpanID:      obs.SpanID,
				DurationMs:  obs.DurationMs,
				StatusCode:  obs.StatusCode,
			})
			continue
		}

		matched.count++
		matched.totalDur += obs.DurationMs
		if obs.DurationMs > matched.maxDur {
			matched.maxDur = obs.DurationMs
		}
		if obs.TraceID != "" {
			matched.lastTrace = obs.TraceID
		}
		if strings.EqualFold(obs.StatusCode, "ERROR") {
			matched.errors++
		}
		if targetRaw, ok := obs.Attributes["rpc.target_endpoint"].(string); ok && ContainsContradictionMarker(strings.ToLower(targetRaw)) {
			matched.contradiction = fmt.Sprintf("runtime target %q triggered contradiction marker (trace %s)", targetRaw, obs.TraceID)
		} else if ContainsContradictionMarker(strings.ToLower(obs.Operation)) {
			matched.contradiction = fmt.Sprintf("runtime operation %q triggered contradiction marker (trace %s)", obs.Operation, obs.TraceID)
		}
	}

	report := &ReconciliationReport{
		Workspace:     workspace,
		Source:        source,
		GeneratedAt:   time.Now().UTC().Format(time.RFC3339),
		UnmappedSpans: unmapped,
	}

	for _, b := range buckets {
		rec := ReconciledEntity{
			Name:          b.sym.Name,
			Package:       b.sym.Package,
			File:          b.sym.File,
			ObservedCount: b.count,
			ErrorCount:    b.errors,
			MaxDurationMs: math.Round(b.maxDur*100) / 100,
			LastTraceID:   b.lastTrace,
		}
		if b.count > 0 {
			rec.AvgDurationMs = math.Round((b.totalDur/float64(b.count))*100) / 100
		}
		switch {
		case b.contradiction != "":
			rec.Status = StatusContradicted
			rec.Reason = ReasonArchitecturalDeviation
			rec.Contradiction = b.contradiction
			report.Contradicted = append(report.Contradicted, rec)
		case b.count > 0:
			rec.Status = StatusSupported
			rec.Reason = ReasonDirectExecutionMatch
			report.Supported = append(report.Supported, rec)
		default:
			rec.Status = StatusUnverified
			rec.Reason = ReasonNoRuntimeObservation
			report.Unverified = append(report.Unverified, rec)
		}
	}

	sort.Slice(report.Supported, func(i, j int) bool { return report.Supported[i].ObservedCount > report.Supported[j].ObservedCount })
	sort.Slice(report.Contradicted, func(i, j int) bool { return report.Contradicted[i].Name < report.Contradicted[j].Name })
	sort.Slice(report.Unverified, func(i, j int) bool { return report.Unverified[i].Name < report.Unverified[j].Name })

	cov := 0.0
	if len(staticSymbols) > 0 {
		cov = math.Round((float64(len(report.Supported))/float64(len(staticSymbols)))*1000) / 10
	}
	report.Summary = ReconciliationSummary{
		StaticSymbols:      len(staticSymbols),
		TotalSpans:         len(observations),
		SupportedCount:     len(report.Supported),
		UnverifiedCount:    len(report.Unverified),
		ContradictedCount:  len(report.Contradicted),
		UnmappedSpanCount:  len(unmapped),
		RuntimeCoveragePct: cov,
	}
	return report
}

// FormatReconciliationMarkdown renders a clean Markdown summary of P7 reconciliation results.
func FormatReconciliationMarkdown(r *ReconciliationReport) string {
	var b strings.Builder
	b.WriteString("## Garuda P7 Live Runtime OTel Reconciliation\n\n")
	fmt.Fprintf(&b, "- **Static symbols evaluated:** %d | **OTel spans ingested:** %d\n", r.Summary.StaticSymbols, r.Summary.TotalSpans)
	fmt.Fprintf(&b, "- **Runtime coverage:** **%.1f%%** (`SUPPORTED`: %d, `UNVERIFIED`: %d, `CONTRADICTED`: %d)\n",
		r.Summary.RuntimeCoveragePct, r.Summary.SupportedCount, r.Summary.UnverifiedCount, r.Summary.ContradictedCount)
	fmt.Fprintf(&b, "- **Unmapped live spans:** %d\n\n", r.Summary.UnmappedSpanCount)

	if len(r.Contradicted) > 0 {
		b.WriteString("### Contradicted Runtime Observations\n")
		for _, c := range r.Contradicted {
			fmt.Fprintf(&b, "- **`%s`** (%s): %s\n", c.Name, c.Package, c.Contradiction)
		}
		b.WriteString("\n")
	}
	if len(r.Supported) > 0 {
		b.WriteString("### Verified Runtime Symbols (Top)\n| Symbol | Package | Spans | Avg (ms) | Errors | Last Trace |\n|---|---|---|---|---|---|\n")
		for i, s := range r.Supported {
			if i == 15 {
				break
			}
			fmt.Fprintf(&b, "| `%s` | `%s` | %d | %.2f | %d | `%s` |\n", s.Name, s.Package, s.ObservedCount, s.AvgDurationMs, s.ErrorCount, s.LastTraceID)
		}
		b.WriteString("\n")
	}
	if len(r.UnmappedSpans) > 0 {
		b.WriteString("### Unmapped Live Spans (No Matching Static Symbol)\n")
		for i, u := range r.UnmappedSpans {
			if i == 10 {
				fmt.Fprintf(&b, "- _and %d more unmapped spans_\n", len(r.UnmappedSpans)-10)
				break
			}
			fmt.Fprintf(&b, "- `%s` · `%s` (trace `%s`)\n", u.ServiceName, u.Operation, u.TraceID)
		}
	}
	return b.String()
}
