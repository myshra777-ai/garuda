// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package knowledge

// A small, standard-library-only PDF text extractor for docs ingest.
//
// It reads the text that design docs, ADR exports and specs carry: pages in
// page-tree order, text-showing operators (Tj, TJ, ', "), line breaks from
// text positioning, Flate-compressed and object streams, and fonts with a
// ToUnicode map (what Word, LibreOffice, Google Docs and browsers write) or
// a simple single-byte encoding. It does not do OCR, so scanned PDFs yield
// no text, and it refuses encrypted PDFs.

import (
	"bytes"
	"compress/flate"
	"compress/zlib"
	"encoding/ascii85"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"
)

const (
	maxPDFBytes       = 64 << 20
	maxPDFStreamBytes = 32 << 20
	maxPDFPages       = 2000
)

// ErrPDFNoText means the PDF parsed but held no extractable text (usually a
// scan, which would need OCR).
var ErrPDFNoText = errors.New("the PDF has no extractable text (it may be a scanned image); export it to Markdown, DOCX or text")

// ErrPDFEncrypted is returned for password-protected or encrypted PDFs.
var ErrPDFEncrypted = errors.New("the PDF is encrypted; remove the password or export it to Markdown, DOCX or text")

// ---------------------------------------------------------------------------
// PDF objects

type pdfName string

type pdfRef struct{ num, gen int }

type pdfDict map[string]interface{}

type pdfObject struct {
	value  interface{}
	stream []byte // raw (still encoded) stream bytes, if any
}

type pdfFile struct {
	data    []byte
	objects map[int]*pdfObject
	trailer pdfDict
	decoded map[int][]byte
}

// ExtractPDFText returns the text of a PDF file, one line per text line and
// a blank line between pages.
func ExtractPDFText(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxPDFBytes+1))
	if err != nil {
		return "", err
	}
	if len(data) > maxPDFBytes {
		return "", fmt.Errorf("PDF is larger than %d MB", maxPDFBytes>>20)
	}
	return extractPDFTextBytes(data)
}

func extractPDFTextBytes(data []byte) (text string, err error) {
	// PDFs come from anywhere; a malformed one must never take the caller
	// down with it.
	defer func() {
		if r := recover(); r != nil {
			text, err = "", fmt.Errorf("could not read the PDF (malformed file): %v", r)
		}
	}()
	if !bytes.HasPrefix(bytes.TrimLeft(data, "\x00\t\r\n "), []byte("%PDF")) {
		return "", errors.New("not a PDF file")
	}
	pf := &pdfFile{data: data, objects: map[int]*pdfObject{}, decoded: map[int][]byte{}}
	pf.scanObjects()
	pf.expandObjectStreams()
	if pf.trailer == nil {
		pf.trailer = pdfDict{}
	}
	if _, enc := pf.trailer["Encrypt"]; enc {
		return "", ErrPDFEncrypted
	}

	var out strings.Builder
	for i, page := range pf.pages() {
		if i >= maxPDFPages {
			break
		}
		text := pf.pageText(page)
		if strings.TrimSpace(text) == "" {
			continue
		}
		if out.Len() > 0 {
			out.WriteString("\n")
		}
		out.WriteString(text)
	}
	result := strings.TrimSpace(out.String())
	if result == "" {
		return "", ErrPDFNoText
	}
	return result + "\n", nil
}

var objHeaderRe = regexp.MustCompile(`(?m)(?:^|[\r\n\s])(\d+)\s+(\d+)\s+obj\b`)

// scanObjects finds every "N G obj ... endobj" in the file. Scanning rather
// than trusting the xref table also reads files with a broken xref.
func (pf *pdfFile) scanObjects() {
	for _, m := range objHeaderRe.FindAllSubmatchIndex(pf.data, -1) {
		num, _ := strconv.Atoi(string(pf.data[m[2]:m[3]]))
		start := m[1]
		p := &pdfParser{s: pf.data, pos: start}
		val := p.parseValue()
		obj := &pdfObject{value: val}
		p.skipSpace()
		if p.pos > len(pf.data) {
			p.pos = len(pf.data)
		}
		if bytes.HasPrefix(pf.data[p.pos:], []byte("stream")) {
			sstart := p.pos + len("stream")
			if sstart < len(pf.data) && pf.data[sstart] == '\r' {
				sstart++
			}
			if sstart < len(pf.data) && pf.data[sstart] == '\n' {
				sstart++
			}
			send := -1
			if d, ok := val.(pdfDict); ok {
				if n, ok := d["Length"].(float64); ok && n >= 0 && sstart+int(n) <= len(pf.data) {
					end := sstart + int(n)
					rest := bytes.TrimLeft(pf.data[end:min(end+20, len(pf.data))], "\r\n ")
					if bytes.HasPrefix(rest, []byte("endstream")) {
						send = end
					}
				}
			}
			if send < 0 {
				if i := bytes.Index(pf.data[sstart:], []byte("endstream")); i >= 0 {
					send = sstart + i
					for send > sstart && (pf.data[send-1] == '\n' || pf.data[send-1] == '\r') {
						send--
					}
				}
			}
			if send >= sstart {
				obj.stream = pf.data[sstart:send]
			}
		}
		pf.objects[num] = obj // a later definition (incremental update) wins
	}
	// Trailer: classic "trailer << >>", or the cross-reference stream dict.
	if i := bytes.LastIndex(pf.data, []byte("trailer")); i >= 0 {
		p := &pdfParser{s: pf.data, pos: i + len("trailer")}
		if d, ok := p.parseValue().(pdfDict); ok {
			pf.trailer = d
		}
	}
	for _, o := range pf.objects {
		if d, ok := o.value.(pdfDict); ok && d["Type"] == pdfName("XRef") {
			if pf.trailer == nil {
				pf.trailer = pdfDict{}
			}
			for k, v := range d {
				if _, has := pf.trailer[k]; !has {
					pf.trailer[k] = v
				}
			}
		}
	}
}

// expandObjectStreams adds the objects packed into /Type /ObjStm streams.
func (pf *pdfFile) expandObjectStreams() {
	var nums []int
	for n, o := range pf.objects {
		if d, ok := o.value.(pdfDict); ok && d["Type"] == pdfName("ObjStm") {
			nums = append(nums, n)
		}
	}
	sort.Ints(nums)
	for _, n := range nums {
		d := pf.objects[n].value.(pdfDict)
		data := pf.streamData(n)
		count, _ := d["N"].(float64)
		first, _ := d["First"].(float64)
		if data == nil || int(first) > len(data) {
			continue
		}
		hp := &pdfParser{s: data[:int(first)]}
		for i := 0; i < int(count); i++ {
			on, ok1 := hp.parseValue().(float64)
			off, ok2 := hp.parseValue().(float64)
			if !ok1 || !ok2 {
				break
			}
			pos := int(first) + int(off)
			if pos >= len(data) {
				continue
			}
			if _, exists := pf.objects[int(on)]; exists {
				continue
			}
			p := &pdfParser{s: data, pos: pos}
			pf.objects[int(on)] = &pdfObject{value: p.parseValue()}
		}
	}
}

func (pf *pdfFile) resolve(v interface{}) interface{} {
	for i := 0; i < 32; i++ {
		r, ok := v.(pdfRef)
		if !ok {
			return v
		}
		o := pf.objects[r.num]
		if o == nil {
			return nil
		}
		v = o.value
	}
	return nil
}

func (pf *pdfFile) dict(v interface{}) pdfDict {
	d, _ := pf.resolve(v).(pdfDict)
	return d
}

// streamData returns an object's decoded stream (Flate, or unfiltered).
func (pf *pdfFile) streamData(num int) []byte {
	if b, ok := pf.decoded[num]; ok {
		return b
	}
	o := pf.objects[num]
	if o == nil || o.stream == nil {
		return nil
	}
	d, _ := o.value.(pdfDict)
	var filters []pdfName
	switch f := pf.resolve(d["Filter"]).(type) {
	case pdfName:
		filters = []pdfName{f}
	case []interface{}:
		for _, x := range f {
			if n, ok := pf.resolve(x).(pdfName); ok {
				filters = append(filters, n)
			}
		}
	}
	data := o.stream
	for _, f := range filters {
		switch f {
		case "FlateDecode", "Fl":
			data = inflate(data)
		case "ASCII85Decode", "A85":
			data = decodeASCII85(data)
		case "ASCIIHexDecode", "AHx":
			s := string(data)
			if i := strings.IndexByte(s, '>'); i >= 0 {
				s = s[:i]
			}
			data = hexBytes(s)
		default:
			data = nil // images and other filters carry no text
		}
		if data == nil {
			break
		}
	}
	pf.decoded[num] = data
	return data
}

func decodeASCII85(b []byte) []byte {
	s := bytes.TrimSpace(b)
	s = bytes.TrimPrefix(s, []byte("<~"))
	if i := bytes.Index(s, []byte("~>")); i >= 0 {
		s = s[:i]
	}
	s = bytes.Map(func(r rune) rune {
		if isPDFSpace(byte(r)) {
			return -1
		}
		return r
	}, s)
	out := make([]byte, 4*len(s)/5+8)
	n, _, err := ascii85.Decode(out, s, true)
	if err != nil && n == 0 {
		return nil
	}
	return out[:n]
}

func inflate(b []byte) []byte {
	if zr, err := zlib.NewReader(bytes.NewReader(b)); err == nil {
		out, err := io.ReadAll(io.LimitReader(zr, maxPDFStreamBytes))
		if err == nil || len(out) > 0 {
			return out
		}
	}
	out, _ := io.ReadAll(io.LimitReader(flate.NewReader(bytes.NewReader(b)), maxPDFStreamBytes))
	if len(out) == 0 {
		return nil
	}
	return out
}

// pages returns page dictionaries in page-tree order; if the tree cannot be
// followed, every /Type /Page object in file order.
func (pf *pdfFile) pages() []pdfDict {
	var out []pdfDict
	seen := map[int]bool{}
	var walk func(v interface{}, inherited pdfDict, depth int)
	walk = func(v interface{}, inherited pdfDict, depth int) {
		if depth > 64 || len(out) >= maxPDFPages {
			return
		}
		if r, ok := v.(pdfRef); ok {
			if seen[r.num] {
				return
			}
			seen[r.num] = true
		}
		d := pf.dict(v)
		if d == nil {
			return
		}
		res := inherited
		if r := d["Resources"]; r != nil {
			res = pf.dict(r)
		}
		if kids, ok := pf.resolve(d["Kids"]).([]interface{}); ok {
			for _, k := range kids {
				walk(k, res, depth+1)
			}
			return
		}
		if d["Type"] == pdfName("Page") || d["Contents"] != nil {
			page := pdfDict{}
			for k, v := range d {
				page[k] = v
			}
			if res != nil {
				page["Resources"] = res
			}
			out = append(out, page)
		}
	}
	if root := pf.dict(pf.trailer["Root"]); root != nil {
		walk(root["Pages"], nil, 0)
	}
	if len(out) > 0 {
		return out
	}
	var nums []int
	for n, o := range pf.objects {
		if d, ok := o.value.(pdfDict); ok && d["Type"] == pdfName("Page") {
			nums = append(nums, n)
		}
	}
	sort.Ints(nums)
	for _, n := range nums {
		out = append(out, pf.objects[n].value.(pdfDict))
	}
	return out
}

// ---------------------------------------------------------------------------
// Fonts

type pdfFont struct {
	cmap         map[string]string // code bytes -> text (ToUnicode)
	codeLens     []int             // code lengths in bytes, longest first
	twoByte      bool              // Type0 (CID) font: 2-byte codes
	widths       map[int]float64   // code -> advance in 1/1000 em
	defaultWidth float64
}

func (pf *pdfFile) fontsFor(resources pdfDict) map[string]*pdfFont {
	fonts := map[string]*pdfFont{}
	fd := pf.dict(resources["Font"])
	for name, ref := range fd {
		fonts[name] = pf.loadFont(pf.dict(ref))
	}
	return fonts
}

func (pf *pdfFile) loadFont(d pdfDict) *pdfFont {
	f := &pdfFont{widths: map[int]float64{}, defaultWidth: 500}
	if d == nil {
		return f
	}
	if d["Subtype"] == pdfName("Type0") {
		f.twoByte = true
		f.defaultWidth = 1000
		if desc, ok := pf.resolve(d["DescendantFonts"]).([]interface{}); ok && len(desc) > 0 {
			cid := pf.dict(desc[0])
			if dw, ok := pf.resolve(cid["DW"]).(float64); ok {
				f.defaultWidth = dw
			}
			if w, ok := pf.resolve(cid["W"]).([]interface{}); ok {
				for i := 0; i < len(w); {
					first, ok := pf.resolve(w[i]).(float64)
					if !ok || i+1 >= len(w) {
						break
					}
					if arr, ok := pf.resolve(w[i+1]).([]interface{}); ok {
						for j, x := range arr {
							if v, ok := pf.resolve(x).(float64); ok {
								f.widths[int(first)+j] = v
							}
						}
						i += 2
						continue
					}
					last, ok1 := pf.resolve(w[i+1]).(float64)
					if i+2 >= len(w) || !ok1 {
						break
					}
					if v, ok := pf.resolve(w[i+2]).(float64); ok && last-first < 65536 {
						for c := int(first); c <= int(last); c++ {
							f.widths[c] = v
						}
					}
					i += 3
				}
			}
		}
	} else {
		first, _ := pf.resolve(d["FirstChar"]).(float64)
		if w, ok := pf.resolve(d["Widths"]).([]interface{}); ok {
			for j, x := range w {
				if v, ok := pf.resolve(x).(float64); ok {
					f.widths[int(first)+j] = v
				}
			}
		}
		if fd := pf.dict(d["FontDescriptor"]); fd != nil {
			if mw, ok := pf.resolve(fd["MissingWidth"]).(float64); ok && mw > 0 {
				f.defaultWidth = mw
			}
		}
	}
	if r, ok := d["ToUnicode"].(pdfRef); ok {
		if cm := parseToUnicode(pf.streamData(r.num)); cm != nil {
			f.cmap = cm.m
			f.codeLens = cm.lens
		}
	}
	return f
}

func (f *pdfFont) width(code int) float64 {
	if w, ok := f.widths[code]; ok {
		return w
	}
	return f.defaultWidth
}

type toUnicodeMap struct {
	m    map[string]string
	lens []int
}

func hexBytes(s string) []byte {
	s = strings.Map(func(r rune) rune {
		if strings.ContainsRune("0123456789abcdefABCDEF", r) {
			return r
		}
		return -1
	}, s)
	if len(s)%2 == 1 {
		s += "0"
	}
	out := make([]byte, len(s)/2)
	for i := range out {
		v, _ := strconv.ParseUint(s[2*i:2*i+2], 16, 8)
		out[i] = byte(v)
	}
	return out
}

func utf16BEToString(b []byte) string {
	if len(b)%2 == 1 {
		b = append(b, 0)
	}
	u := make([]uint16, len(b)/2)
	for i := range u {
		u[i] = uint16(b[2*i])<<8 | uint16(b[2*i+1])
	}
	return string(utf16.Decode(u))
}

var (
	bfcharRe  = regexp.MustCompile(`(?s)beginbfchar(.*?)endbfchar`)
	bfrangeRe = regexp.MustCompile(`(?s)beginbfrange(.*?)endbfrange`)
	hexTokRe  = regexp.MustCompile(`<([0-9A-Fa-f\s]*)>|\[([^\]]*)\]`)
)

func parseToUnicode(data []byte) *toUnicodeMap {
	if data == nil {
		return nil
	}
	cm := &toUnicodeMap{m: map[string]string{}}
	lens := map[int]bool{}
	s := string(data)
	for _, blk := range bfcharRe.FindAllStringSubmatch(s, -1) {
		toks := hexTokRe.FindAllStringSubmatch(blk[1], -1)
		for i := 0; i+1 < len(toks); i += 2 {
			src := hexBytes(toks[i][1])
			cm.m[string(src)] = utf16BEToString(hexBytes(toks[i+1][1]))
			lens[len(src)] = true
		}
	}
	for _, blk := range bfrangeRe.FindAllStringSubmatch(s, -1) {
		toks := hexTokRe.FindAllStringSubmatch(blk[1], -1)
		for i := 0; i+2 < len(toks); i += 3 {
			lo, hi := hexBytes(toks[i][1]), hexBytes(toks[i+1][1])
			if len(lo) == 0 || len(lo) != len(hi) || len(lo) > 4 {
				continue
			}
			loV, hiV := beUint(lo), beUint(hi)
			if hiV < loV || hiV-loV > 65535 {
				continue
			}
			lens[len(lo)] = true
			if toks[i+2][2] != "" { // array of destinations
				arr := hexTokRe.FindAllStringSubmatch(toks[i+2][2], -1)
				for j, a := range arr {
					if uint64(j) > hiV-loV {
						break
					}
					cm.m[string(beBytes(loV+uint64(j), len(lo)))] = utf16BEToString(hexBytes(a[1]))
				}
				continue
			}
			dst := hexBytes(toks[i+2][1])
			for c := loV; c <= hiV; c++ {
				d := append([]byte(nil), dst...)
				if len(d) > 0 {
					inc := c - loV
					for k := len(d) - 1; k >= 0 && inc > 0; k-- {
						sum := uint64(d[k]) + (inc & 0xff)
						d[k] = byte(sum)
						inc = inc>>8 + sum>>8
					}
				}
				cm.m[string(beBytes(c, len(lo)))] = utf16BEToString(d)
			}
		}
	}
	if len(cm.m) == 0 {
		return nil
	}
	for l := range lens {
		cm.lens = append(cm.lens, l)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(cm.lens)))
	return cm
}

func beUint(b []byte) uint64 {
	var v uint64
	for _, x := range b {
		v = v<<8 | uint64(x)
	}
	return v
}

func beBytes(v uint64, n int) []byte {
	out := make([]byte, n)
	for i := n - 1; i >= 0; i-- {
		out[i] = byte(v)
		v >>= 8
	}
	return out
}

// cp1252 high range, for simple fonts without a ToUnicode map.
var cp1252 = map[byte]rune{
	0x80: '€', 0x82: '‚', 0x83: 'ƒ', 0x84: '„', 0x85: '…', 0x86: '†', 0x87: '‡', 0x88: 'ˆ', 0x89: '‰',
	0x8A: 'Š', 0x8B: '‹', 0x8C: 'Œ', 0x8E: 'Ž', 0x91: '‘', 0x92: '’', 0x93: '“', 0x94: '”', 0x95: '•',
	0x96: '–', 0x97: '—', 0x98: '˜', 0x99: '™', 0x9A: 'š', 0x9B: '›', 0x9C: 'œ', 0x9E: 'ž', 0x9F: 'Ÿ',
}

// decode returns the text of a shown string and its advance in 1/1000 em.
func (f *pdfFont) decode(b []byte) (string, float64) {
	if f == nil {
		f = &pdfFont{defaultWidth: 500}
	}
	var sb strings.Builder
	var adv float64
	step := 1
	if f.twoByte {
		step = 2
	}
	for i := 0; i < len(b); {
		if f.cmap != nil {
			matched := false
			for _, l := range f.codeLens {
				if i+l <= len(b) {
					if s, ok := f.cmap[string(b[i:i+l])]; ok {
						sb.WriteString(s)
						adv += f.width(int(beUint(b[i : i+l])))
						i += l
						matched = true
						break
					}
				}
			}
			if matched {
				continue
			}
		}
		end := min(i+step, len(b))
		code := int(beUint(b[i:end]))
		adv += f.width(code)
		if f.cmap == nil && !f.twoByte {
			c := b[i]
			switch {
			case c == '\t' || c == '\n' || c == '\r':
				sb.WriteByte(' ')
			case c < 0x20:
			case c >= 0x80 && c <= 0x9F:
				if r, ok := cp1252[c]; ok {
					sb.WriteRune(r)
				}
			default:
				sb.WriteRune(rune(c))
			}
		}
		i = end
	}
	return sb.String(), adv
}

// ---------------------------------------------------------------------------
// Content streams

func (pf *pdfFile) pageText(page pdfDict) string {
	res := pf.dict(page["Resources"])
	var content []byte
	switch c := page["Contents"].(type) {
	case pdfRef:
		if arr, ok := pf.resolve(c).([]interface{}); ok {
			for _, x := range arr {
				if r, ok := x.(pdfRef); ok {
					content = append(content, pf.streamData(r.num)...)
					content = append(content, '\n')
				}
			}
		} else {
			content = pf.streamData(c.num)
		}
	case []interface{}:
		for _, x := range c {
			if r, ok := x.(pdfRef); ok {
				content = append(content, pf.streamData(r.num)...)
				content = append(content, '\n')
			}
		}
	}
	var tw textWriter
	pf.runContent(content, res, &tw, 0)
	return tw.String()
}

type textWriter struct {
	lines []string
	cur   strings.Builder
}

func (w *textWriter) write(s string) { w.cur.WriteString(s) }
func (w *textWriter) space() {
	if w.cur.Len() > 0 && !strings.HasSuffix(w.cur.String(), " ") {
		w.cur.WriteByte(' ')
	}
}
func (w *textWriter) newline() {
	line := strings.Join(strings.Fields(w.cur.String()), " ")
	if line != "" {
		w.lines = append(w.lines, line)
	}
	w.cur.Reset()
}
func (w *textWriter) String() string {
	w.newline()
	return strings.Join(w.lines, "\n")
}

// textState follows where text is drawn, to decide where spaces and line
// breaks fall: many PDF writers place each word, or each glyph, separately.
type textState struct {
	font         *pdfFont
	size, scale  float64 // font size and text-matrix scale
	lineX, lineY float64 // start of the current line (Tm, Td)
	curX         float64 // where the next glyph goes
	leading      float64
	lastEndX     float64
	lastY        float64
	shown        bool
	ctm          [6]float64 // current transformation matrix
	ctmStack     [][6]float64
}

func mulMatrix(m, n [6]float64) [6]float64 {
	return [6]float64{
		m[0]*n[0] + m[1]*n[2], m[0]*n[1] + m[1]*n[3],
		m[2]*n[0] + m[3]*n[2], m[2]*n[1] + m[3]*n[3],
		m[4]*n[0] + m[5]*n[2] + n[4], m[4]*n[1] + m[5]*n[3] + n[5],
	}
}

// page maps a text-space position to page coordinates through the CTM.
func (st *textState) page(x, y float64) (float64, float64) {
	m := st.ctm
	return x*m[0] + y*m[2] + m[4], x*m[1] + y*m[3] + m[5]
}

func (st *textState) ctmScale() float64 {
	s := abs(st.ctm[3])
	if s == 0 {
		s = abs(st.ctm[0])
	}
	if s == 0 {
		s = 1
	}
	return s
}

func (st *textState) em() float64 {
	e := st.size * st.scale
	if e <= 0 {
		e = 10
	}
	return e
}

// show writes text drawn at the current position, inserting a line break
// or a space when it does not continue the previous text.
func (st *textState) show(tw *textWriter, text string, adv float64) {
	em := st.em() * st.ctmScale()
	x, y := st.page(st.curX, st.lineY)
	if st.shown {
		switch {
		case abs(y-st.lastY) > 0.4*em:
			tw.newline()
		case x-st.lastEndX > 0.18*em || st.lastEndX-x > 2*em:
			tw.space()
		}
	}
	tw.write(text)
	st.curX += adv / 1000 * st.em()
	endX, _ := st.page(st.curX, st.lineY)
	st.lastEndX, st.lastY, st.shown = endX, y, true
}

func (pf *pdfFile) runContent(content []byte, res pdfDict, tw *textWriter, depth int) {
	if depth > 8 || len(content) == 0 {
		return
	}
	fonts := pf.fontsFor(res)
	st := &textState{size: 10, scale: 1, ctm: [6]float64{1, 0, 0, 1, 0, 0}}
	p := &pdfParser{s: content, content: true}
	var ops []interface{}
	for {
		p.skipSpace()
		if p.pos >= len(p.s) {
			break
		}
		v := p.parseValue()
		op, isOp := v.(pdfOperator)
		if !isOp {
			if v != nil {
				ops = append(ops, v)
			}
			if len(ops) > 64 {
				ops = ops[len(ops)-64:]
			}
			continue
		}
		num := func(i int) float64 {
			if i < len(ops) {
				if f, ok := ops[i].(float64); ok {
					return f
				}
			}
			return 0
		}
		str := func() (pdfString, bool) {
			if len(ops) == 0 {
				return "", false
			}
			s, ok := ops[len(ops)-1].(pdfString)
			return s, ok
		}
		switch op {
		case "q":
			if len(st.ctmStack) < 64 {
				st.ctmStack = append(st.ctmStack, st.ctm)
			}
		case "Q":
			if n := len(st.ctmStack); n > 0 {
				st.ctm = st.ctmStack[n-1]
				st.ctmStack = st.ctmStack[:n-1]
			}
		case "cm":
			if len(ops) >= 6 {
				st.ctm = mulMatrix([6]float64{num(0), num(1), num(2), num(3), num(4), num(5)}, st.ctm)
			}
		case "BT":
			st.scale, st.lineX, st.lineY, st.curX = 1, 0, 0, 0
		case "Tf":
			if len(ops) >= 2 {
				if n, ok := ops[0].(pdfName); ok {
					st.font = fonts[string(n)]
				}
				st.size = abs(num(1))
			}
		case "TL":
			st.leading = num(0)
		case "Tm":
			if len(ops) >= 6 {
				a, b := num(0), num(1)
				st.scale = abs(a)
				if st.scale == 0 {
					st.scale = abs(b)
				}
				if st.scale == 0 {
					st.scale = 1
				}
				st.lineX, st.lineY = num(4), num(5)
				st.curX = st.lineX
			}
		case "Td", "TD":
			if len(ops) >= 2 {
				st.lineX += num(0) * st.scale
				st.lineY += num(1) * st.scale
				st.curX = st.lineX
				if op == "TD" {
					st.leading = -num(1)
				}
			}
		case "T*":
			st.lineY -= st.leading * st.scale
			if st.leading == 0 {
				st.lineY -= st.em()
			}
			st.curX = st.lineX
		case "Tj":
			if s, ok := str(); ok {
				text, adv := st.font.decode([]byte(s))
				st.show(tw, text, adv)
			}
		case "'", "\"":
			st.lineY -= st.leading * st.scale
			if st.leading == 0 {
				st.lineY -= st.em()
			}
			st.curX = st.lineX
			if s, ok := str(); ok {
				text, adv := st.font.decode([]byte(s))
				st.show(tw, text, adv)
			}
		case "TJ":
			if len(ops) >= 1 {
				if arr, ok := ops[len(ops)-1].([]interface{}); ok {
					for _, el := range arr {
						switch e := el.(type) {
						case pdfString:
							text, adv := st.font.decode([]byte(e))
							st.show(tw, text, adv)
						case float64:
							st.curX -= e / 1000 * st.em()
						}
					}
				}
			}
		case "Do":
			if len(ops) >= 1 {
				if n, ok := ops[0].(pdfName); ok {
					xo := pf.dict(res["XObject"])
					if r, ok := xo[string(n)].(pdfRef); ok {
						if d := pf.dict(r); d != nil && d["Subtype"] == pdfName("Form") {
							sub := res
							if d["Resources"] != nil {
								sub = pf.dict(d["Resources"])
							}
							tw.newline()
							pf.runContent(pf.streamData(r.num), sub, tw, depth+1)
							tw.newline()
						}
					}
				}
			}
		}
		ops = ops[:0]
	}
}

func abs(f float64) float64 {
	if f < 0 {
		return -f
	}
	return f
}

// ---------------------------------------------------------------------------
// Tokenizer and value parser

type pdfString string
type pdfOperator string

type pdfParser struct {
	s       []byte
	pos     int
	content bool // in a content stream: bare words are operators
}

func isPDFSpace(c byte) bool {
	return c == ' ' || c == '\n' || c == '\r' || c == '\t' || c == '\f' || c == 0
}

func isPDFDelim(c byte) bool {
	return strings.IndexByte("()<>[]{}/%", c) >= 0
}

func (p *pdfParser) skipSpace() {
	for p.pos < len(p.s) {
		c := p.s[p.pos]
		if isPDFSpace(c) {
			p.pos++
		} else if c == '%' {
			for p.pos < len(p.s) && p.s[p.pos] != '\n' && p.s[p.pos] != '\r' {
				p.pos++
			}
		} else {
			return
		}
	}
}

func (p *pdfParser) word() string {
	start := p.pos
	for p.pos < len(p.s) && !isPDFSpace(p.s[p.pos]) && !isPDFDelim(p.s[p.pos]) {
		p.pos++
	}
	return string(p.s[start:p.pos])
}

func (p *pdfParser) parseValue() interface{} {
	return p.parseValueDepth(0)
}

func (p *pdfParser) parseValueDepth(depth int) interface{} {
	p.skipSpace()
	if p.pos >= len(p.s) || depth > 64 {
		return nil
	}
	c := p.s[p.pos]
	switch {
	case c == '/':
		p.pos++
		return pdfName(decodeNameEscapes(p.word()))
	case c == '(':
		return p.literalString()
	case c == '<' && p.pos+1 < len(p.s) && p.s[p.pos+1] == '<':
		p.pos += 2
		d := pdfDict{}
		for {
			p.skipSpace()
			if p.pos >= len(p.s) {
				return d
			}
			if p.s[p.pos] == '>' && p.pos+1 < len(p.s) && p.s[p.pos+1] == '>' {
				p.pos += 2
				return d
			}
			k, ok := p.parseValueDepth(depth + 1).(pdfName)
			if !ok {
				p.pos++
				continue
			}
			d[string(k)] = p.parseValueDepth(depth + 1)
		}
	case c == '<':
		p.pos++
		end := bytes.IndexByte(p.s[p.pos:], '>')
		if end < 0 {
			p.pos = len(p.s)
			return pdfString("")
		}
		h := string(p.s[p.pos : p.pos+end])
		p.pos += end + 1
		return pdfString(hexBytes(h))
	case c == '[':
		p.pos++
		var arr []interface{}
		for {
			p.skipSpace()
			if p.pos >= len(p.s) {
				return arr
			}
			if p.s[p.pos] == ']' {
				p.pos++
				return arr
			}
			before := p.pos
			v := p.parseValueDepth(depth + 1)
			if p.pos == before {
				p.pos++
				continue
			}
			arr = append(arr, v)
		}
	case c == ']' || c == '>' || c == ')' || c == '{' || c == '}':
		p.pos++
		return nil
	default:
		w := p.word()
		if w == "" {
			p.pos++
			return nil
		}
		if f, err := strconv.ParseFloat(w, 64); err == nil {
			// "N G R" is a reference outside content streams.
			if !p.content {
				save := p.pos
				p.skipSpace()
				g := p.word()
				if gen, err := strconv.Atoi(g); err == nil {
					p.skipSpace()
					if p.pos < len(p.s) && p.s[p.pos] == 'R' && (p.pos+1 == len(p.s) || isPDFSpace(p.s[p.pos+1]) || isPDFDelim(p.s[p.pos+1])) {
						p.pos++
						return pdfRef{num: int(f), gen: gen}
					}
				}
				p.pos = save
			}
			return f
		}
		switch w {
		case "true":
			return true
		case "false":
			return false
		case "null":
			return nil
		}
		if p.content {
			if w == "BI" {
				// Inline image: skip its binary data up to "EI".
				if i := bytes.Index(p.s[p.pos:], []byte("EI")); i >= 0 {
					p.pos += i + 2
				} else {
					p.pos = len(p.s)
				}
				return nil
			}
			return pdfOperator(w)
		}
		return pdfOperator(w)
	}
}

func decodeNameEscapes(s string) string {
	if !strings.Contains(s, "#") {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '#' && i+2 < len(s) {
			if v, err := strconv.ParseUint(s[i+1:i+3], 16, 8); err == nil {
				b.WriteByte(byte(v))
				i += 2
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func (p *pdfParser) literalString() pdfString {
	p.pos++ // (
	var b []byte
	depth := 1
	for p.pos < len(p.s) {
		c := p.s[p.pos]
		p.pos++
		switch c {
		case '\\':
			if p.pos >= len(p.s) {
				return pdfString(b)
			}
			e := p.s[p.pos]
			p.pos++
			switch e {
			case 'n':
				b = append(b, '\n')
			case 'r':
				b = append(b, '\r')
			case 't':
				b = append(b, '\t')
			case 'b':
				b = append(b, '\b')
			case 'f':
				b = append(b, '\f')
			case '\r':
				if p.pos < len(p.s) && p.s[p.pos] == '\n' {
					p.pos++
				}
			case '\n':
			default:
				if e >= '0' && e <= '7' {
					v := int(e - '0')
					for k := 0; k < 2 && p.pos < len(p.s) && p.s[p.pos] >= '0' && p.s[p.pos] <= '7'; k++ {
						v = v*8 + int(p.s[p.pos]-'0')
						p.pos++
					}
					b = append(b, byte(v))
				} else {
					b = append(b, e)
				}
			}
		case '(':
			depth++
			b = append(b, c)
		case ')':
			depth--
			if depth == 0 {
				return pdfString(b)
			}
			b = append(b, c)
		default:
			b = append(b, c)
		}
	}
	return pdfString(b)
}
