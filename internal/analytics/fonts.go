package analytics

// Fonts for the PDF export. Sarabun (Thai and Latin) is built in; fonts for other scripts are read from a directory,
// which the Docker image fills with Noto fonts. Text is split into runs per font, and only the glyphs a document uses
// are embedded.

import (
	"bytes"
	_ "embed" // the built-in font
	"encoding/binary"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"sync"
	"unicode"

	"github.com/go-text/typesetting/font"
	ot "github.com/go-text/typesetting/font/opentype"
	"github.com/go-text/typesetting/language"
)

// Sarabun, SIL Open Font License (fonts/OFL.txt).
//
//go:embed fonts/Sarabun-Regular.ttf
var sarabun []byte

// Files looked for in the font directory.
const (
	fontBuiltIn    = ""
	fontNoto       = "NotoSans-Regular.ttf" // Latin beyond Sarabun, Cyrillic, Greek
	fontDevanagari = "NotoSansDevanagari-Regular.ttf"
	fontSC         = "NotoSansSC-Regular.ttf"
	fontJP         = "NotoSansJP-Regular.ttf"
	fontKR         = "NotoSansKR-Regular.ttf"
)

var cjkFonts = []string{fontSC, fontJP, fontKR}

// FontError says why a PDF cannot be written: a font is missing, or the script cannot be laid out yet.
type FontError struct {
	Script      string
	Unsupported bool // no font would help
}

func (e *FontError) Error() string {
	if e.Unsupported {
		return fmt.Sprintf("analytics: the PDF export cannot lay out %s text", e.Script)
	}
	return fmt.Sprintf("analytics: no font for %s text", e.Script)
}

var parsedFonts sync.Map // path ("" = built in) -> *font.Font

// loadFont returns a new face (faces are not safe for concurrent use) of a parsed font.
func loadFont(dir, name string) (*font.Face, error) {
	key := name
	if name != fontBuiltIn {
		key = dir + "/" + name
	}
	cached, ok := parsedFonts.Load(key)
	if !ok {
		raw := sarabun
		if name != fontBuiltIn {
			if dir == "" {
				return nil, fs.ErrNotExist
			}
			// OpenInRoot keeps the read inside the directory.
			f, err := os.OpenInRoot(dir, name)
			if err != nil {
				return nil, err
			}
			defer func() { _ = f.Close() }()
			var b bytes.Buffer
			if _, err := b.ReadFrom(f); err != nil {
				return nil, err
			}
			raw = b.Bytes()
		}
		face, err := font.ParseTTF(bytes.NewReader(raw))
		if err != nil {
			return nil, fmt.Errorf("analytics: font %s: %w", name, err)
		}
		cached, _ = parsedFonts.LoadOrStore(key, face.Font)
	}
	face := font.NewFace(cached.(*font.Font))
	// Variable fonts may default to a thin weight.
	face.SetVariations([]font.Variation{{Tag: ot.MustNewTag("wght"), Value: 400}})
	return face, nil
}

// rightToLeft scripts need a page layout this export does not have: refusing is better than a wrongly ordered page.
var rightToLeft = []string{"Arabic", "Hebrew", "Syriac", "Thaana", "Nko", "Adlam", "Samaritan", "Mandaic"}

func scriptName(r rune) string {
	for name, table := range unicode.Scripts {
		if name != "Common" && name != "Inherited" && unicode.Is(table, r) {
			return name
		}
	}
	return "this"
}

// fontFor picks the font file of a character the built-in font lacks; "" with a nil error keeps the built-in font
// (symbols and emoji nobody has a glyph for).
func fontFor(r rune, lang string, hasKana, hasHangul bool) (string, *FontError) {
	cjk := func() string {
		switch {
		case unicode.Is(unicode.Hangul, r):
			return fontKR
		case unicode.In(r, unicode.Hiragana, unicode.Katakana):
			return fontJP
		case strings.HasPrefix(lang, "ja") || hasKana:
			return fontJP
		case strings.HasPrefix(lang, "ko") || hasHangul:
			return fontKR
		}
		return fontSC
	}
	for _, name := range rightToLeft {
		if table := unicode.Scripts[name]; table != nil && unicode.Is(table, r) {
			return "", &FontError{Script: name, Unsupported: true}
		}
	}
	switch {
	case unicode.In(r, unicode.Han, unicode.Hangul, unicode.Hiragana, unicode.Katakana, unicode.Bopomofo),
		r >= 0x3000 && r <= 0x30FF, r >= 0xFF00 && r <= 0xFFEF:
		return cjk(), nil
	case unicode.Is(unicode.Devanagari, r), r == 0x0964, r == 0x0965:
		return fontDevanagari, nil
	case !unicode.IsLetter(r) && !unicode.IsMark(r):
		return fontBuiltIn, nil
	case unicode.In(r, unicode.Latin, unicode.Cyrillic, unicode.Greek, unicode.Inherited, unicode.Common):
		return fontNoto, nil
	}
	return "", &FontError{Script: scriptName(r), Unsupported: true}
}

// friendlyScript names a missing font's script the way a reader would.
func friendlyScript(file string, r rune) string {
	switch file {
	case fontSC:
		return "Chinese"
	case fontJP:
		return "Japanese"
	case fontKR:
		return "Korean"
	}
	return scriptName(r)
}

func hbScript(r rune) (language.Script, bool) {
	s := language.LookupScript(r)
	return s, s != language.Common && s != language.Inherited && s != language.Unknown
}

// --- subsetting ----------------------------------------------------------------------------------------------------

type point struct {
	x, y int16
	on   bool
}

// contours converts a glyph outline to TrueType points. Cubic curves (CFF fonts) become two quadratic ones each.
func contours(segments []ot.Segment) [][]point {
	var (
		out  [][]point
		cur  []point
		last ot.SegmentPoint
	)
	at := func(p ot.SegmentPoint, on bool) point {
		return point{int16(max(-32000, min(32000, p.X))), int16(max(-32000, min(32000, p.Y))), on}
	}
	mid := func(a, b ot.SegmentPoint) ot.SegmentPoint {
		return ot.SegmentPoint{X: (a.X + b.X) / 2, Y: (a.Y + b.Y) / 2}
	}
	flush := func() {
		if len(cur) > 1 && cur[len(cur)-1] == cur[0] {
			cur = cur[:len(cur)-1]
		}
		if len(cur) > 0 {
			out = append(out, cur)
		}
		cur = nil
	}
	for _, s := range segments {
		switch s.Op {
		case ot.SegmentOpMoveTo:
			flush()
			cur, last = append(cur, at(s.Args[0], true)), s.Args[0]
		case ot.SegmentOpLineTo:
			cur, last = append(cur, at(s.Args[0], true)), s.Args[0]
		case ot.SegmentOpQuadTo:
			cur, last = append(cur, at(s.Args[0], false), at(s.Args[1], true)), s.Args[1]
		case ot.SegmentOpCubeTo:
			p0, c1, c2, p3 := last, s.Args[0], s.Args[1], s.Args[2]
			q0, q1, q2 := mid(p0, c1), mid(c1, c2), mid(c2, p3)
			r0, r1 := mid(q0, q1), mid(q1, q2)
			m := mid(r0, r1)
			control := func(a, b, c, d ot.SegmentPoint) ot.SegmentPoint {
				return ot.SegmentPoint{X: (3*(b.X+c.X) - a.X - d.X) / 4, Y: (3*(b.Y+c.Y) - a.Y - d.Y) / 4}
			}
			cur = append(cur, at(control(p0, q0, r0, m), false), at(m, true), at(control(m, r1, q2, p3), false), at(p3, true))
			last = p3
		}
	}
	flush()
	return out
}

type be []byte

func (b *be) u16(v ...int) {
	for _, x := range v {
		*b = binary.BigEndian.AppendUint16(*b, uint16(x)) //nolint:gosec // G115: two's complement int16/uint16 fields
	}
}

func (b *be) u32(v ...uint32) {
	for _, x := range v {
		*b = binary.BigEndian.AppendUint32(*b, x)
	}
}

// glyfEntry encodes one simple glyph; an empty outline (a space) has no data.
func glyfEntry(cs [][]point) (data be, xMin, yMin, xMax, yMax int16, points int) {
	if len(cs) == 0 {
		return nil, 0, 0, 0, 0, 0
	}
	xMin, yMin, xMax, yMax = 32767, 32767, -32768, -32768
	var all []point
	var ends []int
	for _, c := range cs {
		for _, p := range c {
			xMin, yMin, xMax, yMax = min(xMin, p.x), min(yMin, p.y), max(xMax, p.x), max(yMax, p.y)
		}
		all = append(all, c...)
		ends = append(ends, len(all)-1)
	}
	data.u16(len(cs), int(xMin), int(yMin), int(xMax), int(yMax))
	data.u16(ends...)
	data.u16(0) // no instructions
	for _, p := range all {
		flag := byte(0)
		if p.on {
			flag = 1
		}
		data = append(data, flag)
	}
	var px, py int16
	for _, p := range all {
		data.u16(int(p.x - px))
		px = p.x
	}
	for _, p := range all {
		data.u16(int(p.y - py))
		py = p.y
	}
	for len(data)%4 != 0 {
		data = append(data, 0)
	}
	return data, xMin, yMin, xMax, yMax, len(all)
}

// subsetTTF builds a TrueType font holding the given glyphs of face, numbered in that order.
func subsetTTF(face *font.Face, glyphs []font.GID) []byte {
	var (
		glyf, loca, hmtx       be
		box                    = [4]int16{}
		maxPoints, maxContours int
		advanceMax             int
	)
	for _, id := range glyphs {
		var cs [][]point
		switch g := face.GlyphData(id).(type) {
		case font.GlyphOutline:
			cs = contours(g.Segments)
		case font.GlyphSVG:
			cs = contours(g.Outline.Segments)
		}
		data, x0, y0, x1, y1, n := glyfEntry(cs)
		loca.u32(uint32(len(glyf))) //nolint:gosec // G115: bounded by the glyph count
		glyf = append(glyf, data...)
		advance := int(face.HorizontalAdvance(id) + 0.5)
		hmtx.u16(advance, int(x0))
		box = [4]int16{min(box[0], x0), min(box[1], y0), max(box[2], x1), max(box[3], y1)}
		maxPoints, maxContours, advanceMax = max(maxPoints, n), max(maxContours, len(cs)), max(advanceMax, advance)
	}
	loca.u32(uint32(len(glyf))) //nolint:gosec // G115: bounded by the glyph count

	upem := int(face.Upem())
	var head, hhea, maxp be
	head.u32(0x00010000, 0x00010000, 0, 0x5F0F3CF5)
	head.u16(0x0003, upem)
	head.u32(0, 0, 0, 0) // created, modified
	head.u16(int(box[0]), int(box[1]), int(box[2]), int(box[3]), 0, 8, 2, 1 /* long loca */, 0)
	hhea.u32(0x00010000)
	hhea.u16(upem, -upem/4, 0, advanceMax, int(box[0]), 0, int(box[2]), 1, 0, 0, 0, 0, 0, 0, 0, len(glyphs))
	maxp.u32(0x00010000)
	maxp.u16(len(glyphs), maxPoints, maxContours, 0, 0, 2, 0, 0, 0, 0, 0, 0, 0, 0)

	// A cmap that maps nothing: PDF addresses glyphs by number, but some readers expect the table.
	var cmap be
	cmap.u16(0, 1, 3, 1)
	cmap.u32(12)
	cmap.u16(4, 24, 0, 2, 2, 0, 0, 0xFFFF, 0, 0xFFFF, 1, 0)

	tables := []struct {
		tag  string
		data be
	}{{"cmap", cmap}, {"glyf", glyf}, {"head", head}, {"hhea", hhea}, {"hmtx", hmtx}, {"loca", loca}, {"maxp", maxp}} // sorted by tag
	var out be
	out.u32(0x00010000)
	out.u16(len(tables), 64, 2, len(tables)*16-64) // searchRange for 4 to 7 tables
	offset := 12 + 16*len(tables)
	for _, t := range tables {
		var sum uint32
		for i := 0; i < len(t.data); i += 4 {
			var word [4]byte
			copy(word[:], t.data[i:])
			sum += uint32(word[0])<<24 | uint32(word[1])<<16 | uint32(word[2])<<8 | uint32(word[3])
		}
		out = append(out, t.tag...)
		out.u32(sum, uint32(offset), uint32(len(t.data))) //nolint:gosec // G115: a font subset is small
		offset += (len(t.data) + 3) &^ 3
	}
	for _, t := range tables {
		out = append(out, t.data...)
		for len(out)%4 != 0 {
			out = append(out, 0)
		}
	}
	return out
}
