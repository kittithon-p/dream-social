package analytics

import (
	"bytes"
	"cmp"
	"compress/zlib"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"slices"
	"strings"
	"unicode"
	"unicode/utf16"

	"github.com/go-text/typesetting/di"
	"github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/language"
	"github.com/go-text/typesetting/shaping"
	"golang.org/x/image/math/fixed"
)

// The PDF is written by hand: text is shaped with HarfBuzz (go-text/typesetting), so vowels, tone marks and conjuncts
// sit where they belong, and every glyph is placed individually.

const (
	pageW, pageH = 842.0, 595.0 // A4 landscape
	margin       = 28.0
	rowHeight    = 16.0
	textSize     = 8.5
)

type glyph struct {
	font int     // index into pdfDoc.fonts
	cid  int     // glyph number in the embedded subset
	x, y float64 // offset from the run origin, points
}

type pdfFont struct {
	file   string
	face   *font.Face
	glyphs []font.GID // subset, in cid order; cid 0 is .notdef
	cids   map[font.GID]int
	text   map[int]string // the characters a glyph stands for
}

type pdfDoc struct {
	dir, lang string
	fonts     []*pdfFont
	pages     []*bytes.Buffer
	err       error
}

// font returns the index of a font file, loading it on first use.
func (d *pdfDoc) font(file string) (int, error) {
	for i, f := range d.fonts {
		if f.file == file {
			return i, nil
		}
	}
	face, err := loadFont(d.dir, file)
	if err != nil {
		return 0, err
	}
	d.fonts = append(d.fonts, &pdfFont{file: file, face: face, glyphs: []font.GID{0}, cids: map[font.GID]int{0: 0}, text: map[int]string{}})
	return len(d.fonts) - 1, nil
}

// choose picks the font of every character. Marks and punctuation stay with their neighbour's font when it has them.
func (d *pdfDoc) choose(runes []rune) ([]int, error) {
	out := make([]int, len(runes))
	prev := 0
	has := func(i int, r rune) bool { _, ok := d.fonts[i].face.NominalGlyph(r); return ok }
	// Han characters take their shapes from the language of the text: kana or hangul in the same string settle it.
	hasKana := slices.ContainsFunc(runes, func(r rune) bool { return unicode.In(r, unicode.Hiragana, unicode.Katakana) })
	hasHangul := slices.ContainsFunc(runes, func(r rune) bool { return unicode.Is(unicode.Hangul, r) })
	for i, r := range runes {
		switch {
		case (unicode.IsMark(r) || r == 0x200C || r == 0x200D) && has(prev, r):
		case has(0, r):
			prev = 0
		case !unicode.IsLetter(r) && has(prev, r):
		default:
			file, ferr := fontFor(r, d.lang, hasKana, hasHangul)
			if ferr != nil {
				return nil, ferr
			}
			n, err := d.font(file)
			if errors.Is(err, fs.ErrNotExist) {
				return nil, &FontError{Script: friendlyScript(file, r)}
			}
			if err != nil {
				return nil, err
			}
			// A CJK font for one language lacks some characters of the others (simplified Chinese in the Japanese one).
			if !has(n, r) && slices.Contains(cjkFonts, file) {
				for _, other := range cjkFonts {
					if m, err := d.font(other); err == nil && has(m, r) {
						n = m
						break
					}
				}
			}
			// A letter no font has shows as an empty box; a whole missing script was refused above.
			prev = n
		}
		out[i] = prev
	}
	return out, nil
}

// shape lays out one line at size points.
func (d *pdfDoc) shape(s string, size float64) ([]glyph, float64) {
	runes := []rune(s)
	chosen, err := d.choose(runes)
	if err != nil {
		d.err = cmp.Or(d.err, err)
		return nil, 0
	}
	var (
		out    []glyph
		pen    float64
		shaper shaping.HarfbuzzShaper
	)
	for start := 0; start < len(runes); {
		script, known := hbScript(runes[start])
		end := start + 1
		for ; end < len(runes) && chosen[end] == chosen[start]; end++ {
			if next, ok := hbScript(runes[end]); ok {
				if known && next != script {
					break
				}
				script, known = next, true
			}
		}
		if !known {
			script = language.Latin
		}
		f := d.fonts[chosen[start]]
		upem := float64(f.face.Upem())
		scale := size / upem / 64
		run := shaper.Shape(shaping.Input{Text: runes, RunStart: start, RunEnd: end, Direction: di.DirectionLTR, Face: f.face,
			Size: fixed.I(int(upem)), Script: script, Language: language.NewLanguage(cmp.Or(d.lang, "en"))})
		last := -1
		for _, g := range run.Glyphs {
			cid, ok := f.cids[g.GlyphID]
			if !ok {
				cid = len(f.glyphs)
				f.cids[g.GlyphID], f.glyphs = cid, append(f.glyphs, g.GlyphID)
			}
			if g.TextIndex() != last {
				last = g.TextIndex()
				if f.text[cid] == "" {
					f.text[cid] = string(runes[last:min(last+g.RunesCount(), len(runes))])
				}
			}
			out = append(out, glyph{font: chosen[start], cid: cid, x: pen + float64(g.XOffset)*scale, y: float64(g.YOffset) * scale})
			pen += float64(g.Advance) * scale
		}
		start = end
	}
	return out, pen
}

// text draws s at (x, y), cut to width points.
func (d *pdfDoc) text(x, y, width, size float64, s string) {
	glyphs, w := d.shape(s, size)
	if width > 0 && w > width {
		cut := []rune(s)
		for len(cut) > 0 && w > width {
			// Drop a whole character: a base letter leaves together with its vowels and tone marks.
			for len(cut) > 1 && unicode.Is(unicode.Mn, cut[len(cut)-1]) {
				cut = cut[:len(cut)-1]
			}
			cut = cut[:len(cut)-1]
			glyphs, w = d.shape(string(cut)+"…", size)
		}
	}
	page := d.pages[len(d.pages)-1]
	page.WriteString("BT\n")
	current := -1
	for _, g := range glyphs {
		if g.font != current {
			current = g.font
			fmt.Fprintf(page, "/F%d %.2f Tf\n", current+1, size)
		}
		fmt.Fprintf(page, "1 0 0 1 %.3f %.3f Tm <%04X> Tj\n", x+g.x, y+g.y, g.cid)
	}
	page.WriteString("ET\n")
}

type column struct {
	source int // index in Table.Headers and Table.Rows
	width  float64
	number bool
}

// WritePDF prints the table with the columns that fit on a landscape page, using only the built-in font (Thai and
// Latin). It returns a *FontError for other scripts.
func WritePDF(w io.Writer, t Table) error { return WritePDFFonts(w, t, "") }

// WritePDFFonts is WritePDF with more fonts read from fontDir.
func WritePDFFonts(w io.Writer, t Table, fontDir string) error {
	d := &pdfDoc{dir: fontDir, lang: t.Lang}
	if _, err := d.font(fontBuiltIn); err != nil {
		return err
	}
	// source is the column's place in postColumns.
	cols := []column{{0, 72, false}, {1, 74, false}, {2, 74, false}, {3, 54, false}, {6, 190, false}, {10, 46, true}, {11, 46, true},
		{12, 42, true}, {13, 48, true}, {14, 42, true}, {19, 58, true}}
	var y float64
	newPage := func() {
		d.pages = append(d.pages, &bytes.Buffer{})
		y = pageH - margin - 14
		d.text(margin, y, pageW-2*margin, 13, t.Title)
		y -= rowHeight
		for _, n := range t.Notes {
			d.text(margin, y, pageW-2*margin, 8, n)
			y -= 12
		}
		y -= 6
		x := margin
		for _, c := range cols {
			if c.source < len(t.Headers) {
				d.text(x, y, c.width-4, textSize, t.Headers[c.source])
			}
			x += c.width
		}
		fmt.Fprintf(d.pages[len(d.pages)-1], "0.5 w %.1f %.1f m %.1f %.1f l S\n", margin, y-5, pageW-margin, y-5)
		y -= rowHeight + 2
	}
	newPage()
	for _, row := range t.Rows {
		if y < margin {
			newPage()
		}
		x := margin
		for _, c := range cols {
			if c.source < len(row) {
				s := strings.Join(strings.Fields(cellText(row[c.source])), " ")
				px := x
				if c.number {
					_, width := d.shape(s, textSize)
					px = x + c.width - 6 - width
				}
				d.text(px, y, c.width-4, textSize, s)
			}
			x += c.width
		}
		y -= rowHeight
	}
	if len(t.Rows) == 0 {
		d.text(margin, y, 0, textSize, t.Empty)
	}
	if d.err != nil {
		return d.err
	}
	return d.write(w)
}

func (d *pdfDoc) write(w io.Writer) error {
	var out bytes.Buffer
	var offsets []int
	out.WriteString("%PDF-1.7\n%\xe2\xe3\xcf\xd3\n")
	object := func(body string) {
		offsets = append(offsets, out.Len())
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", len(offsets), body)
	}
	stream := func(dict string, data []byte) {
		var z bytes.Buffer
		zw := zlib.NewWriter(&z)
		_, _ = zw.Write(data)
		_ = zw.Close()
		offsets = append(offsets, out.Len())
		fmt.Fprintf(&out, "%d 0 obj\n<< %s /Filter /FlateDecode /Length %d >>\nstream\n", len(offsets), dict, z.Len())
		out.Write(z.Bytes())
		out.WriteString("\nendstream\nendobj\n")
	}
	// 1 catalog, 2 pages, then five objects per font, then page/content pairs.
	const perFont = 5
	firstPage := 3 + perFont*len(d.fonts)
	object("<< /Type /Catalog /Pages 2 0 R >>")
	var kids, resources []string
	for i := range d.pages {
		kids = append(kids, fmt.Sprintf("%d 0 R", firstPage+2*i))
	}
	object(fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), len(d.pages)))
	for i, f := range d.fonts { // a font only tried as a fallback embeds just its .notdef glyph
		base := 3 + perFont*i
		name := fmt.Sprintf("AAAAA%c+Font%d", 'A'+i, i+1)
		resources = append(resources, fmt.Sprintf("/F%d %d 0 R", i+1, base))
		object(fmt.Sprintf("<< /Type /Font /Subtype /Type0 /BaseFont /%s /Encoding /Identity-H /DescendantFonts [%d 0 R] /ToUnicode %d 0 R >>",
			name, base+1, base+4))
		upem := float64(f.face.Upem())
		var widths strings.Builder
		for cid, id := range f.glyphs {
			fmt.Fprintf(&widths, "%d [%.0f] ", cid, float64(f.face.HorizontalAdvance(id))*1000/upem)
		}
		object(fmt.Sprintf("<< /Type /Font /Subtype /CIDFontType2 /BaseFont /%s /CIDSystemInfo << /Registry (Adobe) /Ordering (Identity) /Supplement 0 >> "+
			"/FontDescriptor %d 0 R /CIDToGIDMap /Identity /W [%s] >>", name, base+2, widths.String()))
		object(fmt.Sprintf("<< /Type /FontDescriptor /FontName /%s /Flags 4 /FontBBox [-500 -500 1300 1300] /ItalicAngle 0 /Ascent 1068 /Descent -232 "+
			"/CapHeight 700 /StemV 80 /FontFile2 %d 0 R >>", name, base+3))
		subset := subsetTTF(f.face, f.glyphs)
		stream(fmt.Sprintf("/Length1 %d", len(subset)), subset)
		stream("", toUnicode(f))
	}
	for i, page := range d.pages {
		object(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.0f %.0f] /Resources << /Font << %s >> >> /Contents %d 0 R >>",
			pageW, pageH, strings.Join(resources, " "), firstPage+2*i+1))
		stream("", page.Bytes())
	}
	xref := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(offsets)+1)
	for _, o := range offsets {
		fmt.Fprintf(&out, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets)+1, xref)
	_, err := w.Write(out.Bytes())
	return err
}

// toUnicode maps the subset's glyph numbers back to text, for copying and searching.
func toUnicode(f *pdfFont) []byte {
	var cmap bytes.Buffer
	cmap.WriteString("/CIDInit /ProcSet findresource begin 12 dict begin begincmap /CMapName /Adobe-Identity-UCS def /CMapType 2 def\n" +
		"1 begincodespacerange <0000> <FFFF> endcodespacerange\n")
	mapped := slices.Sorted(maps.Keys(f.text))
	for chunk := range slices.Chunk(mapped, 100) {
		fmt.Fprintf(&cmap, "%d beginbfchar\n", len(chunk))
		for _, cid := range chunk {
			fmt.Fprintf(&cmap, "<%04X> <", cid)
			for _, u := range utf16.Encode([]rune(f.text[cid])) {
				fmt.Fprintf(&cmap, "%04X", u)
			}
			cmap.WriteString(">\n")
		}
		cmap.WriteString("endbfchar\n")
	}
	cmap.WriteString("endcmap CMapName currentdict /CMap defineresource pop end end\n")
	return cmap.Bytes()
}
