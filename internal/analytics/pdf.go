package analytics

import (
	"bytes"
	"compress/zlib"
	_ "embed" // the Thai font
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf16"

	"github.com/go-text/typesetting/di"
	"github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/language"
	"github.com/go-text/typesetting/shaping"
	"golang.org/x/image/math/fixed"
)

// The PDF is written by hand: text is shaped with HarfBuzz (go-text/typesetting), so Thai vowels and tone marks sit
// where they belong, and every glyph is placed individually with the whole font embedded.

// Sarabun, SIL Open Font License (fonts/OFL.txt).
//
//go:embed fonts/Sarabun-Regular.ttf
var sarabun []byte

var parseFont = sync.OnceValues(func() (*font.Face, error) { return font.ParseTTF(bytes.NewReader(sarabun)) })

const (
	pageW, pageH = 842.0, 595.0 // A4 landscape
	margin       = 28.0
	rowHeight    = 16.0
	textSize     = 8.5
)

type glyph struct {
	id         font.GID
	x, y       float64 // offset from the run origin, points
	text       string  // the characters this glyph stands for (first glyph of its cluster)
	advanceEnd float64
}

type pdfDoc struct {
	face  *font.Face
	upem  float64
	pages []*bytes.Buffer
	used  map[font.GID]string
}

// shape lays out one line at size points.
func (d *pdfDoc) shape(s string, size float64) ([]glyph, float64) {
	runes := []rune(s)
	var (
		out    []glyph
		pen    float64
		shaper shaping.HarfbuzzShaper
	)
	thai := func(r rune) bool { return r >= 0x0E00 && r <= 0x0E7F }
	scale := size / d.upem / 64
	for start := 0; start < len(runes); {
		end := start + 1
		for end < len(runes) && thai(runes[end]) == thai(runes[start]) {
			end++
		}
		script, lang := language.Latin, language.NewLanguage("en")
		if thai(runes[start]) {
			script, lang = language.Thai, language.NewLanguage("th")
		}
		run := shaper.Shape(shaping.Input{Text: runes, RunStart: start, RunEnd: end, Direction: di.DirectionLTR, Face: d.face,
			Size: fixed.I(int(d.upem)), Script: script, Language: lang})
		last := -1
		for _, g := range run.Glyphs {
			gl := glyph{id: g.GlyphID, x: pen + float64(g.XOffset)*scale, y: float64(g.YOffset) * scale}
			if g.TextIndex() != last {
				last = g.TextIndex()
				gl.text = string(runes[last:min(last+g.RunesCount(), len(runes))])
			}
			pen += float64(g.Advance) * scale
			gl.advanceEnd = pen
			out = append(out, gl)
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
	fmt.Fprintf(page, "BT /F1 %.2f Tf\n", size)
	for _, g := range glyphs {
		if _, ok := d.used[g.id]; !ok || d.used[g.id] == "" {
			d.used[g.id] = g.text
		}
		fmt.Fprintf(page, "1 0 0 1 %.3f %.3f Tm <%04X> Tj\n", x+g.x, y+g.y, g.id)
	}
	page.WriteString("ET\n")
}

type column struct {
	header string
	source int // index in Table.Rows
	width  float64
	number bool
}

// WritePDF prints the table with the columns that fit on a landscape page.
func WritePDF(w io.Writer, t Table) error {
	face, err := parseFont()
	if err != nil {
		return err
	}
	d := &pdfDoc{face: face, upem: float64(face.Upem()), used: map[font.GID]string{}}
	cols := []column{{"เผยแพร่", 0, 72, false}, {"แบรนด์", 1, 74, false}, {"บัญชี", 2, 74, false}, {"แพลตฟอร์ม", 3, 54, false},
		{"หัวข้อ", 6, 190, false}, {"reach", 10, 46, true}, {"views", 11, 46, true}, {"likes", 12, 42, true}, {"comments", 13, 48, true},
		{"shares", 14, 42, true}, {"engagements", 19, 58, true}}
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
			d.text(x, y, c.width-4, textSize, c.header)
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
		d.text(margin, y, 0, textSize, "ไม่มีข้อมูลในช่วงนี้")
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
	// 1 catalog, 2 pages, 3 font, 4 CID font, 5 descriptor, 6 font file, 7 ToUnicode, then page/content pairs.
	object("<< /Type /Catalog /Pages 2 0 R >>")
	var kids []string
	for i := range d.pages {
		kids = append(kids, fmt.Sprintf("%d 0 R", 8+2*i))
	}
	object(fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), len(d.pages)))
	object("<< /Type /Font /Subtype /Type0 /BaseFont /Sarabun-Regular /Encoding /Identity-H /DescendantFonts [4 0 R] /ToUnicode 7 0 R >>")
	ids := slices.Sorted(maps.Keys(d.used))
	var widths strings.Builder
	for _, id := range ids {
		fmt.Fprintf(&widths, "%d [%.0f] ", id, float64(d.face.HorizontalAdvance(id))*1000/d.upem)
	}
	object("<< /Type /Font /Subtype /CIDFontType2 /BaseFont /Sarabun-Regular /CIDSystemInfo << /Registry (Adobe) /Ordering (Identity) /Supplement 0 >> " +
		"/FontDescriptor 5 0 R /CIDToGIDMap /Identity /W [" + widths.String() + "] >>")
	object("<< /Type /FontDescriptor /FontName /Sarabun-Regular /Flags 4 /FontBBox [-500 -500 1300 1300] /ItalicAngle 0 /Ascent 1068 /Descent -232 " +
		"/CapHeight 700 /StemV 80 /FontFile2 6 0 R >>")
	stream(fmt.Sprintf("/Length1 %d", len(sarabun)), sarabun)
	var cmap strings.Builder
	cmap.WriteString("/CIDInit /ProcSet findresource begin 12 dict begin begincmap /CMapName /Adobe-Identity-UCS def /CMapType 2 def\n" +
		"1 begincodespacerange <0000> <FFFF> endcodespacerange\n")
	var mapped []font.GID
	for _, id := range ids {
		if d.used[id] != "" {
			mapped = append(mapped, id)
		}
	}
	for chunk := range slices.Chunk(mapped, 100) {
		fmt.Fprintf(&cmap, "%d beginbfchar\n", len(chunk))
		for _, id := range chunk {
			fmt.Fprintf(&cmap, "<%04X> <", id)
			for _, u := range utf16.Encode([]rune(d.used[id])) {
				fmt.Fprintf(&cmap, "%04X", u)
			}
			cmap.WriteString(">\n")
		}
		cmap.WriteString("endbfchar\n")
	}
	cmap.WriteString("endcmap CMapName currentdict /CMap defineresource pop end end\n")
	stream("", []byte(cmap.String()))
	for i, page := range d.pages {
		object(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.0f %.0f] /Resources << /Font << /F1 3 0 R >> >> /Contents %d 0 R >>",
			pageW, pageH, 9+2*i))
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
