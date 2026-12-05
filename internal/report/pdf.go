// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

// Package report renders Garuda reports as PDF with the standard library
// only: A4 pages, the standard Helvetica fonts, headings, paragraphs,
// bullets and wrapped tables, with page numbers.
package report

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"strings"
	"time"
)

const (
	pageW, pageH = 595.28, 841.89 // A4 in points
	marginX      = 50.0
	marginTop    = 56.0
	marginBottom = 60.0
	contentW     = pageW - 2*marginX
)

// helveticaWidths are the Helvetica advance widths (1/1000 em) for ASCII
// 32..126, from the standard font metrics.
var helveticaWidths = [95]int{
	278, 278, 355, 556, 556, 889, 667, 191, 333, 333, 389, 584, 278, 333, 278, 278,
	556, 556, 556, 556, 556, 556, 556, 556, 556, 556, 278, 278, 584, 584, 584, 556,
	1015, 667, 667, 722, 722, 667, 611, 778, 722, 278, 500, 667, 556, 833, 722, 778,
	667, 778, 722, 667, 611, 722, 667, 944, 667, 667, 611, 278, 278, 278, 469, 556,
	333, 556, 556, 500, 556, 556, 278, 556, 556, 222, 222, 500, 222, 833, 556, 556,
	556, 556, 333, 500, 278, 556, 500, 722, 500, 500, 500, 334, 260, 334, 584,
}

// winAnsi maps characters outside Latin-1 that WinAnsiEncoding can show.
var winAnsi = map[rune]byte{
	'€': 0x80, '‚': 0x82, 'ƒ': 0x83, '„': 0x84, '…': 0x85, '†': 0x86, '‡': 0x87, 'ˆ': 0x88, '‰': 0x89,
	'Š': 0x8A, '‹': 0x8B, 'Œ': 0x8C, 'Ž': 0x8E, '‘': 0x91, '’': 0x92, '“': 0x93, '”': 0x94, '•': 0x95,
	'–': 0x96, '—': 0x97, '˜': 0x98, '™': 0x99, 'š': 0x9A, '›': 0x9B, 'œ': 0x9C, 'ž': 0x9E, 'Ÿ': 0x9F,
}

// encode converts text to WinAnsi bytes; characters it cannot show become
// close ASCII equivalents or '?'.
func encode(s string) []byte {
	var out []byte
	for _, r := range s {
		switch {
		case r >= 32 && r < 127:
			out = append(out, byte(r))
		case r >= 0xA0 && r <= 0xFF:
			out = append(out, byte(r))
		case r == '\t':
			out = append(out, ' ')
		default:
			if b, ok := winAnsi[r]; ok {
				out = append(out, b)
			} else if r == '→' {
				out = append(out, '-', '>')
			} else if r == '×' {
				out = append(out, 0xD7)
			} else if r == '≈' || r == '~' {
				out = append(out, '~')
			} else if r >= 32 {
				out = append(out, '?')
			}
		}
	}
	return out
}

func charWidth(b byte, bold bool) float64 {
	w := 556
	if b >= 32 && b < 127 {
		w = helveticaWidths[b-32]
	}
	f := float64(w)
	if bold {
		f *= 1.06 // Helvetica-Bold is slightly wider; wrap conservatively
	}
	return f
}

// textWidth is the width of s at size points.
func textWidth(s string, size float64, bold bool) float64 {
	var w float64
	for _, b := range encode(s) {
		w += charWidth(b, bold)
	}
	return w / 1000 * size
}

// wrap breaks s into lines no wider than width.
func wrap(s string, size, width float64, bold bool) []string {
	var lines []string
	for _, para := range strings.Split(s, "\n") {
		words := strings.Fields(para)
		if len(words) == 0 {
			lines = append(lines, "")
			continue
		}
		line := ""
		for _, w := range words {
			for textWidth(w, size, bold) > width && len([]rune(w)) > 1 {
				// A single word longer than the line: prefer splitting on '/' or '-' boundaries
				// so file paths wrap cleanly instead of tearing extensions like '.t' / 's'.
				rs := []rune(w)
				n := len(rs)
				for n > 1 && textWidth(string(rs[:n]), size, bold) > width {
					n--
				}
				splitAt := n
				minBreak := n / 2
				if minBreak < 4 {
					minBreak = 4
				}
				for k := n; k >= minBreak; k-- {
					if rs[k-1] == '/' || rs[k-1] == '-' || rs[k-1] == '_' {
						splitAt = k
						break
					}
				}
				if line != "" {
					lines = append(lines, line)
					line = ""
				}
				lines = append(lines, string(rs[:splitAt]))
				w = string(rs[splitAt:])
			}
			try := w
			if line != "" {
				try = line + " " + w
			}
			if textWidth(try, size, bold) <= width {
				line = try
			} else {
				lines = append(lines, line)
				line = w
			}
		}
		lines = append(lines, line)
	}
	return lines
}

func pdfString(s string) string {
	var b strings.Builder
	b.WriteByte('(')
	for _, c := range encode(s) {
		switch c {
		case '(', ')', '\\':
			b.WriteByte('\\')
			b.WriteByte(c)
		default:
			b.WriteByte(c)
		}
	}
	b.WriteByte(')')
	return b.String()
}

// Doc is a PDF being written top to bottom.
type Doc struct {
	Title   string
	Footer  string
	pages   []*bytes.Buffer
	y       float64
	created time.Time
}

// New starts a document.
func New(title, footer string) *Doc {
	d := &Doc{Title: title, Footer: footer, created: time.Now().UTC()}
	d.newPage()
	return d
}

func (d *Doc) cur() *bytes.Buffer { return d.pages[len(d.pages)-1] }

func (d *Doc) newPage() {
	d.pages = append(d.pages, &bytes.Buffer{})
	d.y = pageH - marginTop
}

// need starts a new page when fewer than h points are left.
func (d *Doc) need(h float64) {
	if d.y-h < marginBottom {
		d.newPage()
	}
}

func (d *Doc) text(x, y, size float64, bold bool, s string, gray float64) {
	font := "F1"
	if bold {
		font = "F2"
	}
	fmt.Fprintf(d.cur(), "BT %.3f g /%s %.1f Tf %.2f %.2f Td %s Tj ET\n", gray, font, size, x, y, pdfString(s))
}

// Heading writes a heading; level 1 is the largest.
func (d *Doc) Heading(s string, level int) {
	size := map[int]float64{1: 20, 2: 14, 3: 11.5}[level]
	if size == 0 {
		size = 11.5
	}
	lines := wrap(s, size, contentW, true)
	gap := size * 0.9
	d.need(gap + float64(len(lines))*size*1.25 + 30) // keep a heading with what follows
	d.y -= gap
	for _, l := range lines {
		d.y -= size * 1.15
		d.text(marginX, d.y, size, true, l, 0.1)
	}
	d.y -= size * 0.35
}

// Paragraph writes wrapped body text.
func (d *Doc) Paragraph(s string) { d.para(s, 10, 0.15, marginX, contentW) }

// Note writes smaller grey text.
func (d *Doc) Note(s string) { d.para(s, 8.5, 0.42, marginX, contentW) }

func (d *Doc) para(s string, size, gray, x, width float64) {
	for _, l := range wrap(s, size, width, false) {
		d.need(size * 1.4)
		d.y -= size * 1.4
		d.text(x, d.y, size, false, l, gray)
	}
	d.y -= size * 0.5
}

// Bullet writes one bulleted item.
func (d *Doc) Bullet(s string) {
	size := 10.0
	lines := wrap(s, size, contentW-14, false)
	for i, l := range lines {
		d.need(size * 1.4)
		d.y -= size * 1.4
		if i == 0 {
			d.text(marginX+2, d.y, size, false, "•", 0.15)
		}
		d.text(marginX+14, d.y, size, false, l, 0.15)
	}
	d.y -= 2
}

// Table writes a table; widths are fractions of the content width.
func (d *Doc) Table(headers []string, rows [][]string, widths []float64) {
	const size, pad = 8.5, 4.0
	cols := len(headers)
	if len(widths) != cols {
		widths = make([]float64, cols)
		for i := range widths {
			widths[i] = 1 / float64(cols)
		}
	}
	colW := make([]float64, cols)
	for i, f := range widths {
		colW[i] = f * contentW
	}
	drawRow := func(cells []string, bold bool, shade bool) {
		wrapped := make([][]string, cols)
		maxLines := 1
		for i := 0; i < cols; i++ {
			cell := ""
			if i < len(cells) {
				cell = cells[i]
			}
			wrapped[i] = wrap(cell, size, colW[i]-2*pad, bold)
			if len(wrapped[i]) > maxLines {
				maxLines = len(wrapped[i])
			}
		}
		h := float64(maxLines)*size*1.3 + 2*pad
		d.need(h)
		top := d.y
		if shade {
			fmt.Fprintf(d.cur(), "0.94 g %.2f %.2f %.2f %.2f re f\n", marginX, top-h, contentW, h)
		}
		x := marginX
		for i := 0; i < cols; i++ {
			for j, l := range wrapped[i] {
				d.text(x+pad, top-pad-size-float64(j)*size*1.3+1.5, size, bold, l, 0.12)
			}
			x += colW[i]
		}
		fmt.Fprintf(d.cur(), "0.8 G 0.5 w %.2f %.2f m %.2f %.2f l S\n", marginX, top-h, marginX+contentW, top-h)
		d.y = top - h
	}
	d.need(size * 4)
	drawRow(headers, true, true)
	for _, r := range rows {
		drawRow(r, false, false)
	}
	d.y -= 10
}

// Space adds vertical space.
func (d *Doc) Space(h float64) { d.y -= h }

// Bytes renders the PDF.
func (d *Doc) Bytes() []byte {
	var out bytes.Buffer
	var offsets []int
	obj := func(body string) int {
		offsets = append(offsets, out.Len())
		n := len(offsets)
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", n, body)
		return n
	}
	out.WriteString("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")

	n := len(d.pages)
	// Object layout: 1 catalog, 2 pages, 3 F1, 4 F2, 5 info, then for each
	// page a page object and its content stream.
	firstPage := 6
	kids := make([]string, n)
	for i := range kids {
		kids[i] = fmt.Sprintf("%d 0 R", firstPage+2*i)
	}
	obj("<< /Type /Catalog /Pages 2 0 R >>")
	obj(fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), n))
	obj("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>")
	obj("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Bold /Encoding /WinAnsiEncoding >>")
	obj(fmt.Sprintf("<< /Title %s /Producer (Garuda) /CreationDate (D:%s) >>", pdfString(d.Title), d.created.Format("20060102150405Z")))
	for i, p := range d.pages {
		footer := &bytes.Buffer{}
		fmt.Fprintf(footer, "BT 0.5 g /F1 8 Tf %.2f %.2f Td %s Tj ET\n", marginX, 30.0, pdfString(d.Footer))
		pg := fmt.Sprintf("Page %d of %d", i+1, n)
		fmt.Fprintf(footer, "BT 0.5 g /F1 8 Tf %.2f %.2f Td %s Tj ET\n", pageW-marginX-textWidth(pg, 8, false), 30.0, pdfString(pg))
		content := append(p.Bytes(), footer.Bytes()...)
		var z bytes.Buffer
		zw := zlib.NewWriter(&z)
		_, _ = zw.Write(content)
		_ = zw.Close()
		obj(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.2f %.2f] /Resources << /Font << /F1 3 0 R /F2 4 0 R >> >> /Contents %d 0 R >>", pageW, pageH, firstPage+2*i+1))
		offsets = append(offsets, out.Len())
		fmt.Fprintf(&out, "%d 0 obj\n<< /Length %d /Filter /FlateDecode >>\nstream\n", len(offsets), z.Len())
		out.Write(z.Bytes())
		out.WriteString("\nendstream\nendobj\n")
	}
	xref := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(offsets)+1)
	for _, o := range offsets {
		fmt.Fprintf(&out, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R /Info 5 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets)+1, xref)
	return out.Bytes()
}
