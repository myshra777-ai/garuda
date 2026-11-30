// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package report

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestWrapRespectsWidth(t *testing.T) {
	s := "Garuda maps your codebase and the rules your team already wrote down, then checks each change against them, supercalifragilisticexpialidociousword."
	for _, w := range []float64{60, 120, 300} {
		for _, l := range wrap(s, 10, w, false) {
			if textWidth(l, 10, false) > w+0.01 {
				t.Errorf("width %.0f: line %q is %.1f wide", w, l, textWidth(l, 10, false))
			}
		}
	}
	if got := strings.Join(wrap(s, 10, 300, false), " "); strings.Join(strings.Fields(got), " ") != s {
		t.Errorf("wrapping lost text: %q", got)
	}
}

func TestEncodeAndEscape(t *testing.T) {
	if got := string(encode("a–b “c” ü 中")); got != "a\x96b \x93c\x94 \xfc ?" {
		t.Errorf("encode: %q", got)
	}
	if got := pdfString(`a(b)\c`); got != `(a\(b\)\\c)` {
		t.Errorf("escape: %q", got)
	}
}

func TestDocStructure(t *testing.T) {
	d := New("Test", "footer")
	d.Heading("Title", 1)
	for i := 0; i < 120; i++ {
		d.Paragraph("Line of text that repeats to fill more than one page of the document.")
	}
	d.Table([]string{"A", "B"}, [][]string{{"1", "two"}, {"3", "four"}}, nil)
	pdf := d.Bytes()
	if !bytes.HasPrefix(pdf, []byte("%PDF-1.4")) || !bytes.HasSuffix(pdf, []byte("%%EOF\n")) {
		t.Fatal("not a PDF")
	}
	if len(d.pages) < 2 {
		t.Fatalf("expected several pages, got %d", len(d.pages))
	}
	if !bytes.Contains(pdf, []byte("/Count "+itoa(len(d.pages)))) {
		t.Error("page count missing")
	}
}

func itoa(n int) string { return strings.TrimSpace(strings.Repeat(" ", 0) + fmtInt(n)) }

func TestRenderWorkspaceMinimal(t *testing.T) {
	pdf, err := RenderWorkspace(WorkspaceInputs{
		Stats:     []byte(`{"workspace":"acme","repositories":1,"entities":1200,"relationships":3400,"files":90,"repo_stats":[{"name":"acme","current_commit":"0123456789abcdef","languages":[{"name":"Go","percentage":100}]}]}`),
		TalonHub:  []byte(`{"risk_hubs":[{"name":"Store","kind":"struct","package":"acme/store","inbound_callers":80,"transitive_radius":200,"risk_score":95,"risk_tier":"CRITICAL"}],"critical_hubs_count":1}`),
		DocsGraph: []byte(`{"stats":{"total_documents":3,"total_components":1},"components":[{"doc_path":"AGENTS.md","line":12,"modality":"MUST_NOT","subject":"*","predicate":"CALLS","object":"panic","status":"CONTRADICTED","reason":"18 functions"}]}`),
		Version:   "v1.9.14",
		Generated: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC),
	})
	if err != nil || !bytes.HasPrefix(pdf, []byte("%PDF")) {
		t.Fatalf("render: %v", err)
	}
	if _, err := RenderWorkspace(WorkspaceInputs{Stats: []byte("{bad")}); err == nil {
		t.Error("bad stats JSON accepted")
	}
	if _, err := RenderWorkspace(WorkspaceInputs{}); err != nil {
		t.Errorf("empty inputs: %v", err)
	}
}
