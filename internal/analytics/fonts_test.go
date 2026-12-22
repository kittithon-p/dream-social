package analytics

import (
	"bytes"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-text/typesetting/font"

	"github.com/kittithon-p/dream-social/internal/platform/httpx"
)

func pdfOf(t *testing.T, dir, lang string, cells ...string) (int, error) {
	t.Helper()
	rows := [][]any{}
	for _, c := range cells {
		rows = append(rows, []any{"2026-12-01", "Brand", "Account", "facebook", "feed", "", c})
	}
	var out bytes.Buffer
	err := WritePDFFonts(&out, Table{Title: "Report", Lang: lang, Rows: rows}, dir)
	return out.Len(), err
}

func TestPDFFontErrors(t *testing.T) {
	for text, want := range map[string]FontError{
		"Привет":      {Script: "Cyrillic"},
		"नमस्ते":      {Script: "Devanagari"},
		"营业时间":        {Script: "Chinese"},
		"こんにちは":       {Script: "Japanese"},
		"안녕하세요":       {Script: "Korean"},
		"مرحبا":       {Script: "Arabic", Unsupported: true},
		"שלום":        {Script: "Hebrew", Unsupported: true},
		"ສະບາຍດີ":     {Script: "Lao", Unsupported: true},
		"ok مرحبا ok": {Script: "Arabic", Unsupported: true},
	} {
		for _, dir := range []string{"", t.TempDir()} {
			_, err := pdfOf(t, dir, "en", text)
			var fe *FontError
			if !errors.As(err, &fe) || *fe != want {
				t.Errorf("%q: %v, want %+v", text, err, want)
			}
		}
	}
	// Thai, Latin with accents, symbols and emoji need no extra font and never fail.
	if _, err := pdfOf(t, "", "en", "ร้านเปิดแล้ว Tiếng Việt café 🎉 ✓ 12%"); err != nil {
		t.Fatal(err)
	}
}

func TestPDFFontErrorMessages(t *testing.T) {
	for locale, want := range map[string]string{"en": "Download XLSX instead", "th": "XLSX"} {
		for code, fe := range map[string]*FontError{"pdf_font_missing": {Script: "Korean"}, "pdf_script_unsupported": {Script: "Arabic", Unsupported: true}} {
			var he *httpx.Error
			if !errors.As(exportError(fe, locale), &he) || he.Status != http.StatusUnprocessableEntity || he.Code != code ||
				!strings.Contains(he.Message, want) || !strings.Contains(he.Message, fe.Script) {
				t.Errorf("%s %s: %+v", locale, code, he)
			}
		}
	}
}

// A second font is loaded from the directory, and each font embeds only the glyphs used.
func TestPDFSecondFontAndSubset(t *testing.T) {
	dir := t.TempDir()
	// Stands in for a Noto file: the built-in font under its name, used for a script routed there.
	for _, name := range []string{fontDevanagari, fontSC} {
		if err := os.WriteFile(filepath.Join(dir, name), sarabun, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	size, err := pdfOf(t, dir, "zh-Hans", "营业 नम ร้าน")
	if err != nil || size > 30_000 {
		t.Fatalf("size %d, %v (the whole font is %d bytes)", size, err, len(sarabun))
	}
	face, err := loadFont("", fontBuiltIn)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := face.NominalGlyph('A')
	space, _ := face.NominalGlyph(' ')
	thai, _ := face.NominalGlyph('ก')
	sub, err := font.ParseTTF(bytes.NewReader(subsetTTF(face, []font.GID{0, a, space, thai})))
	if err != nil {
		t.Fatal(err)
	}
	for cid, id := range []font.GID{0, a, space, thai} {
		if sub.HorizontalAdvance(font.GID(cid)) < face.HorizontalAdvance(id)-1 || sub.HorizontalAdvance(font.GID(cid)) > face.HorizontalAdvance(id)+1 {
			t.Errorf("advance of glyph %d", cid)
		}
	}
	want, got := face.GlyphData(a).(font.GlyphOutline), sub.GlyphData(1).(font.GlyphOutline)
	if len(got.Segments) != len(want.Segments) {
		t.Fatalf("outline has %d segments, want %d", len(got.Segments), len(want.Segments))
	}
}

// Writes a multilingual page with the real fonts for a visual check.
func TestPDFSample(t *testing.T) {
	fonts, out := os.Getenv("ANALYTICS_FONT_DIR"), os.Getenv("ANALYTICS_SAMPLE_DIR")
	if fonts == "" || out == "" {
		t.Skip("ANALYTICS_FONT_DIR and ANALYTICS_SAMPLE_DIR not set")
	}
	rows := [][]any{}
	for _, c := range []string{"ร้านเปิดแล้ว ผู้ปกครองที่นั่งป้ำ", "Привет, мы открыты Ελληνικά Łódź Tiếng Việt", "नमस्ते, हम खुले हैं — क्षत्रिय श्रृंखला।",
		"我们的营业时间：上午九点。门、直、骨", "営業時間のお知らせ。門、直、骨", "영업 시간 안내입니다"} {
		rows = append(rows, []any{"2026-12-01", "Brand", "Account", "facebook", "feed", "", c, "", "", nil, int64(1234), nil, int64(5)})
	}
	f, err := os.Create(filepath.Join(out, "sample.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	table := PostTable(nil, time.Now(), time.Now(), false, "th")
	table.Rows = rows
	if err := WritePDFFonts(f, table, fonts); err != nil {
		t.Fatal(err)
	}
}
