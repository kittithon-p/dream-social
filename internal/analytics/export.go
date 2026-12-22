package analytics

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/xml"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/kittithon-p/dream-social/internal/locales"
)

// Table is what an export shows. Cells are string, int64 or nil (N/A).
type Table struct {
	Title   string
	Lang    string // the reader's language; chooses the shapes of Han characters in PDF
	Notes   []string
	Empty   string   // said when there are no rows
	Keys    []string // stable column keys, the same in every language
	Headers []string // headings in the reader's language
	Rows    [][]any
}

const notAvailable = "N/A"

// WithKeyHeadings heads the columns with the stable keys, for files a program reads.
func (t Table) WithKeyHeadings() Table {
	t.Headers = t.Keys
	return t
}

// postColumns are the column keys of a post export. Programs depend on them: add at the end, never rename.
var postColumns = append([]string{"published_at", "brand", "account", "platform", "format", "campaign", "title", "link", "as_of"}, MetricNames...)

// text renders a report message in the reader's language (English where there is no translation).
func text(locale, key string) string {
	if s, ok := locales.T(locale, "reports.analytics."+key, nil, ""); ok {
		return s
	}
	return key
}

// PostTable lays out the posts of a period in the reader's language.
func PostTable(posts []*Post, from, to time.Time, simulated bool, locale string) Table {
	t := Table{Lang: locales.Normalize(locale), Title: text(locale, "title") + " · " + from.Format(time.DateOnly) + " – " + to.Format(time.DateOnly),
		Notes: []string{text(locale, "note_na")}, Empty: text(locale, "no_data"), Keys: postColumns}
	for _, k := range postColumns {
		t.Headers = append(t.Headers, text(locale, "column."+k))
	}
	if simulated {
		t.Notes = append(t.Notes, text(locale, "note_simulated"))
	}
	if slices.ContainsFunc(posts, func(p *Post) bool { return p.ToDate }) {
		t.Notes = append(t.Notes, text(locale, "note_youtube"))
	}
	for _, p := range posts {
		loc, err := time.LoadLocation(p.zone)
		if err != nil {
			loc = time.UTC
		}
		var campaign, link string
		if p.CampaignName != nil {
			campaign = *p.CampaignName
		}
		if p.URL != nil {
			link = *p.URL
		}
		row := []any{p.PublishedAt.In(loc).Format("2006-01-02 15:04"), p.BrandName, p.AccountName, p.Provider, p.Format, campaign, p.Title, link, p.AsOf}
		for i := range metricCount {
			if p.period[i] == nil {
				row = append(row, nil)
			} else {
				row = append(row, *p.period[i])
			}
		}
		t.Rows = append(t.Rows, row)
	}
	return t
}

func cellText(v any) string {
	switch c := v.(type) {
	case nil:
		return notAvailable
	case int64:
		return strconv.FormatInt(c, 10)
	case string:
		return c
	}
	return ""
}

// spreadsheetSafe stops a text cell from being read as a formula (CSV injection).
func spreadsheetSafe(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

// WriteCSV writes UTF-8 with a byte order mark, so Excel reads Thai correctly.
func WriteCSV(w io.Writer, t Table) error {
	if _, err := io.WriteString(w, "\ufeff"); err != nil {
		return err
	}
	c := csv.NewWriter(w)
	c.UseCRLF = true
	if err := c.Write(t.Headers); err != nil {
		return err
	}
	for _, row := range t.Rows {
		out := make([]string, len(row))
		for i, v := range row {
			out[i] = cellText(v)
			if _, isText := v.(string); isText {
				out[i] = spreadsheetSafe(out[i])
			}
		}
		if err := c.Write(out); err != nil {
			return err
		}
	}
	c.Flush()
	return c.Error()
}

const (
	xlsxHeader = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n"
	xlsxMain   = "http://schemas.openxmlformats.org/spreadsheetml/2006/main"
	xlsxRel    = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
	xlsxPkg    = "http://schemas.openxmlformats.org/package/2006/relationships"
)

// WriteXLSX writes a one-sheet workbook. Text cells are inline strings (never formulas) and numbers stay numbers.
func WriteXLSX(w io.Writer, t Table) error {
	z := zip.NewWriter(w)
	part := func(name, body string) error {
		f, err := z.Create(name)
		if err != nil {
			return err
		}
		_, err = io.WriteString(f, xlsxHeader+body)
		return err
	}
	var sheet bytes.Buffer
	sheet.WriteString(`<worksheet xmlns="` + xlsxMain + `"><sheetData>`)
	row := func(n int, cells []any) {
		sheet.WriteString(`<row r="` + strconv.Itoa(n) + `">`)
		for _, v := range cells {
			if i, ok := v.(int64); ok {
				sheet.WriteString("<c><v>" + strconv.FormatInt(i, 10) + "</v></c>")
				continue
			}
			sheet.WriteString(`<c t="inlineStr"><is><t xml:space="preserve">`)
			_ = xml.EscapeText(&sheet, []byte(cellText(v)))
			sheet.WriteString("</t></is></c>")
		}
		sheet.WriteString("</row>")
	}
	head := make([]any, len(t.Headers))
	for i, h := range t.Headers {
		head[i] = h
	}
	row(1, head)
	for i, r := range t.Rows {
		row(i+2, r)
	}
	n := len(t.Rows) + 3
	for i, note := range t.Notes {
		row(n+i, []any{note})
	}
	sheet.WriteString("</sheetData></worksheet>")
	for _, p := range [][2]string{
		{"[Content_Types].xml", `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
			`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/>` +
			`<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>` +
			`<Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/></Types>`},
		{"_rels/.rels", `<Relationships xmlns="` + xlsxPkg + `"><Relationship Id="rId1" Type="` + xlsxRel + `/officeDocument" Target="xl/workbook.xml"/></Relationships>`},
		{"xl/workbook.xml", `<workbook xmlns="` + xlsxMain + `" xmlns:r="` + xlsxRel + `"><sheets><sheet name="Report" sheetId="1" r:id="rId1"/></sheets></workbook>`},
		{"xl/_rels/workbook.xml.rels", `<Relationships xmlns="` + xlsxPkg + `"><Relationship Id="rId1" Type="` + xlsxRel + `/worksheet" Target="worksheets/sheet1.xml"/></Relationships>`},
		{"xl/worksheets/sheet1.xml", sheet.String()},
	} {
		if err := part(p[0], p[1]); err != nil {
			return err
		}
	}
	return z.Close()
}
