// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package knowledge

import (
	"errors"
	"os"
	"strings"
	"testing"
)

// Fixtures: reportlab.pdf (ASCII85 + Flate streams, standard fonts, two
// pages) and libreoffice-objstm.pdf (embedded subset fonts with ToUnicode,
// object and cross-reference streams), both checked against pdftotext.
func TestExtractPDFText(t *testing.T) {
	for _, c := range []struct {
		file string
		want []string
	}{
		{"testdata/pdf/reportlab.pdf", []string{
			"ADR 0008: Queue workers",
			"Workers MUST NOT import the API layer.",
			"Page two: RefundHandler MUST call IdempotencyStore.",
		}},
		{"testdata/pdf/libreoffice-objstm.pdf", []string{
			"# ADR 0007: Payments must go through the ledger",
			"- Services MUST NOT call `DirectBankAPI` directly.",
			"- RefundHandler MUST call IdempotencyStore before writing.",
			"(café, naïve,",
			"“quotes”).",
		}},
	} {
		got, err := ExtractPDFText(c.file)
		if err != nil {
			t.Fatalf("%s: %v", c.file, err)
		}
		for _, w := range c.want {
			if !strings.Contains(got, w) {
				t.Errorf("%s: missing %q in:\n%s", c.file, w, got)
			}
		}
	}
	// Page order and line structure.
	got, _ := ExtractPDFText("testdata/pdf/reportlab.pdf")
	if strings.Index(got, "ADR 0008") > strings.Index(got, "Page two") {
		t.Error("pages out of order")
	}
	lines := strings.Split(strings.TrimSpace(got), "\n")
	if lines[0] != "ADR 0008: Queue workers" {
		t.Errorf("first line %q", lines[0])
	}
}

func TestExtractPDFTextRefusals(t *testing.T) {
	if _, err := ExtractPDFText("testdata/pdf/encrypted.pdf"); !errors.Is(err, ErrPDFEncrypted) {
		t.Errorf("encrypted: %v", err)
	}
	if _, err := extractPDFTextBytes([]byte("hello")); err == nil {
		t.Error("non-PDF accepted")
	}
}

// Truncated or corrupted files must never panic.
func TestExtractPDFTextDamagedFiles(t *testing.T) {
	for _, f := range []string{"testdata/pdf/reportlab.pdf", "testdata/pdf/libreoffice-objstm.pdf"} {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for cut := 0; cut < len(data); cut += 97 {
			_, _ = extractPDFTextBytes(data[:cut])
			damaged := append([]byte(nil), data...)
			damaged[cut] ^= 0xFF
			_, _ = extractPDFTextBytes(damaged)
		}
	}
}

func TestNormalizeDocumentReadsPDF(t *testing.T) {
	got, err := NormalizeDocument("testdata/pdf/libreoffice-objstm.pdf")
	if err != nil || !strings.Contains(got, "MUST NOT call `DirectBankAPI`") {
		t.Fatalf("NormalizeDocument(pdf): %v\n%s", err, got)
	}
}
