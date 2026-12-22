package integrations

// Google Sheets as a content source (FR-CMS-006). Read only, with a service account the sheet is shared with:
// values.get of the Sheets API v4 (developers.google.com/workspace/sheets/api/reference/rest/v4/spreadsheets.values/get),
// authorised by the service account JWT flow (developers.google.com/identity/protocols/oauth2/service-account).
// Every cell is plain text: nothing is evaluated or rendered as HTML.

import (
	"cmp"
	"context"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/jwt"

	"github.com/kittithon-p/dream-social/internal/locales"
	"github.com/kittithon-p/dream-social/internal/notify"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/safehttp"
	"github.com/kittithon-p/dream-social/internal/posts"
	"github.com/kittithon-p/dream-social/internal/posts/compose"
	"github.com/kittithon-p/dream-social/internal/rbac"
	"github.com/kittithon-p/dream-social/internal/store"
)

// Google's endpoints. Fields of Service replace them in tests only; the token URL of the key file is never used.
const (
	googleTokenURL  = "https://oauth2.googleapis.com/token" //nolint:gosec // G101: a public endpoint
	googleSheetsURL = "https://sheets.googleapis.com"
	sheetsScope     = "https://www.googleapis.com/auth/spreadsheets.readonly"
)

const (
	maxSheetBody     = 2 << 20
	maxSheetRows     = 500
	maxDraftsPerPoll = 50
	previewRows      = 20
)

// A row without a link still needs a unique article address: the sheet itself with the key as anchor. It points at an
// internal document, so it must never leave the workspace: see PublicURL.
const (
	sheetRowURL    = "https://docs.google.com/spreadsheets/d/"
	sheetRowAnchor = "/edit#key="
)

// PublicURL is the address of an article that may be put into posts, prompts and messages; "" when it has none. Use
// it wherever an article's URL leaves the article list.
func PublicURL(a store.Article) string {
	if strings.HasPrefix(a.Url, sheetRowURL) && strings.Contains(a.Url, sheetRowAnchor) {
		return ""
	}
	return a.Url
}

// sheetFields are the columns a mapping may name; key and title are required.
var sheetFields = []string{"key", "title", "text", "url", "tags", "expires_at", "image_url"}

var spreadsheetIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{10,200}$`)

// sheetError is a failure people can act on; the code has a text in errors.codes.
type sheetError string

func (e sheetError) Error() string { return string(e) }

const (
	errSheetKey      sheetError = "sheet_key_invalid"
	errSheetAccess   sheetError = "sheet_access_denied"
	errSheetNotFound sheetError = "sheet_not_found"
	errSheetReach    sheetError = "sheet_unreachable"
	errSheetRate     sheetError = "sheet_rate_limited"
	errSheetTooLarge sheetError = "sheet_too_large"
	errSheetEmpty    sheetError = "sheet_empty"
	errSheetHeader   sheetError = "sheet_header_changed"
	errSheetColumn   sheetError = "sheet_column_missing"
)

var errSourceChanged = errors.New("integrations: the source changed during the poll")

func isSheetCode(s string) bool { return strings.HasPrefix(s, "sheet_") && !strings.Contains(s, " ") }

// spreadsheetID accepts an id or the address of the sheet.
func spreadsheetID(raw string) string {
	raw = strings.TrimSpace(raw)
	if _, rest, ok := strings.Cut(raw, "docs.google.com/spreadsheets/d/"); ok {
		raw, _, _ = strings.Cut(rest, "/")
	}
	if !spreadsheetIDPattern.MatchString(raw) {
		return ""
	}
	return raw
}

// parseServiceAccount keeps the two values of a key file that are used and proves the private key works.
func parseServiceAccount(raw string) (email, key string, err error) {
	var f struct {
		Type        string `json:"type"`
		ClientEmail string `json:"client_email"`
		PrivateKey  string `json:"private_key"`
	}
	if json.Unmarshal([]byte(raw), &f) != nil || f.Type != "service_account" || !strings.Contains(f.ClientEmail, "@") {
		return "", "", errSheetKey
	}
	block, _ := pem.Decode([]byte(f.PrivateKey))
	if block == nil {
		return "", "", errSheetKey
	}
	var parsed any
	if parsed, err = x509.ParsePKCS8PrivateKey(block.Bytes); err != nil {
		parsed, err = x509.ParsePKCS1PrivateKey(block.Bytes)
	}
	if k, ok := parsed.(*rsa.PrivateKey); err != nil || !ok || k.N.BitLen() < 2048 {
		return "", "", errSheetKey
	}
	return f.ClientEmail, f.PrivateKey, nil
}

// sheetValues reads the configured range; the first row holds the headers.
func (s *Service) sheetValues(ctx context.Context, intg store.Integration, cfg intgConfig) (headers []string, rows [][]string, headerRow int, err error) {
	cred, err := s.credentials(intg)
	if err != nil {
		return nil, nil, 0, err
	}
	if cred.ClientEmail == "" || cred.PrivateKey == "" {
		return nil, nil, 0, errSheetKey
	}
	conf := &jwt.Config{Email: cred.ClientEmail, PrivateKey: []byte(cred.PrivateKey), Scopes: []string{sheetsScope},
		TokenURL: cmp.Or(s.GoogleTokenURL, googleTokenURL)}
	token, err := conf.TokenSource(context.WithValue(ctx, oauth2.HTTPClient, s.Fetcher.HTTPClient())).Token()
	if err != nil {
		var re *oauth2.RetrieveError
		if errors.As(err, &re) && re.Response != nil {
			switch re.Response.StatusCode {
			case http.StatusBadRequest, http.StatusUnauthorized:
				return nil, nil, 0, errSheetKey // Google refused the key: deleted, disabled or wrong
			case http.StatusTooManyRequests:
				return nil, nil, 0, errSheetRate
			}
		}
		return nil, nil, 0, errSheetReach
	}
	u := cmp.Or(s.SheetsURL, googleSheetsURL) + "/v4/spreadsheets/" + url.PathEscape(cfg.SpreadsheetID) + "/values/" +
		url.PathEscape(cmp.Or(cfg.Range, "A:ZZ")) + "?majorDimension=ROWS&valueRenderOption=FORMATTED_VALUE"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, nil, 0, err
	}
	req.Header.Set("Authorization", "Bearer "+token.AccessToken)
	res, err := s.Fetcher.Do(req)
	if err != nil {
		return nil, nil, 0, errSheetReach
	}
	defer func() { _ = res.Body.Close() }()
	switch {
	case res.StatusCode == http.StatusUnauthorized, res.StatusCode == http.StatusForbidden:
		return nil, nil, 0, errSheetAccess
	case res.StatusCode == http.StatusNotFound, res.StatusCode == http.StatusBadRequest: // unknown sheet or range
		return nil, nil, 0, errSheetNotFound
	case res.StatusCode == http.StatusTooManyRequests:
		return nil, nil, 0, errSheetRate
	case res.StatusCode != http.StatusOK:
		return nil, nil, 0, errSheetReach
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxSheetBody+1))
	if err != nil {
		return nil, nil, 0, errSheetReach
	}
	if len(body) > maxSheetBody {
		return nil, nil, 0, errSheetTooLarge
	}
	var doc struct {
		Range  string  `json:"range"`
		Values [][]any `json:"values"`
	}
	if json.Unmarshal(body, &doc) != nil {
		return nil, nil, 0, errSheetReach
	}
	if len(doc.Values) == 0 {
		return nil, nil, 0, errSheetEmpty
	}
	if len(doc.Values)-1 > maxSheetRows {
		return nil, nil, 0, errSheetTooLarge
	}
	for i, row := range doc.Values {
		cells := make([]string, len(row))
		for j, v := range row {
			cells[j], _ = v.(string)
		}
		if i == 0 {
			for j := range cells {
				cells[j] = strings.TrimSpace(cells[j])
			}
			headers = cells
		} else {
			rows = append(rows, cells)
		}
	}
	return headers, rows, firstRow(doc.Range), nil
}

// firstRow is the sheet row of the first line of an A1 range such as "Plan!A5:F20".
func firstRow(a1 string) int {
	if i := strings.LastIndex(a1, "!"); i >= 0 {
		a1 = a1[i+1:]
	}
	a1, _, _ = strings.Cut(a1, ":")
	n, err := strconv.Atoi(strings.TrimLeft(a1, "ABCDEFGHIJKLMNOPQRSTUVWXYZ"))
	if err != nil || n < 1 {
		return 1
	}
	return n
}

// columnIndexes finds the mapped headers; missing lists the mapped or required fields that have no column.
func columnIndexes(headers []string, columns map[string]string) (map[string]int, []string) {
	out, missing := map[string]int{}, []string{}
	for _, field := range sheetFields {
		name := strings.TrimSpace(columns[field])
		if name == "" {
			if field == "key" || field == "title" {
				missing = append(missing, field)
			}
			continue
		}
		if i := slices.Index(headers, name); i >= 0 {
			out[field] = i
		} else {
			missing = append(missing, field)
		}
	}
	return out, missing
}

// sheetRow is one mapped row. Reason is the code why it cannot be imported.
type sheetRow struct {
	Number   int // as shown in the sheet
	Incoming Incoming
	Link     string // the url cell; empty when the row has none
	Reason   string
}

// parseDate reads an expiry. Years above 2400 are Buddhist years; a date more than ten years after now is refused,
// which catches typing errors in either calendar.
func parseDate(s string, now time.Time, loc *time.Location) (*time.Time, bool) {
	if year, err := strconv.Atoi(s[:min(4, len(s))]); err == nil && len(s) >= 4 && year > 2400 {
		s = strconv.Itoa(year-543) + s[4:]
	}
	var out time.Time
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		out = t
	} else if t, err := time.ParseInLocation("2006-01-02 15:04", s, loc); err == nil {
		out = t
	} else if t, err := time.ParseInLocation("2006-01-02", s, loc); err == nil {
		out = t.AddDate(0, 0, 1).Add(-time.Second) // a date alone lasts the whole day
	} else {
		return nil, false
	}
	if out.After(now.AddDate(10, 0, 0)) {
		return nil, false
	}
	return &out, true
}

func mapRows(cfg intgConfig, index map[string]int, rows [][]string, headerRow int, now time.Time, loc *time.Location) []sheetRow {
	var out []sheetRow
	keys, links := map[string]bool{}, map[string]bool{}
	for n, cells := range rows {
		cell := func(field string) string {
			if i, ok := index[field]; ok && i < len(cells) {
				return strings.TrimSpace(cells[i])
			}
			return ""
		}
		if !slices.ContainsFunc(cells, func(c string) bool { return strings.TrimSpace(c) != "" }) {
			continue
		}
		key, link := cell("key"), cell("url")
		r := sheetRow{Number: headerRow + 1 + n, Link: link, Incoming: Incoming{ExternalID: key, Title: cell("title"), Body: cell("text"), Excerpt: cell("text"),
			URL: link, ImageURL: cell("image_url"), Tags: strings.Split(cell("tags"), ","), Status: "published"}}
		if link == "" {
			r.Incoming.URL = sheetRowURL + cfg.SpreadsheetID + sheetRowAnchor + url.QueryEscape(key)
		}
		switch {
		case key == "" || len(key) > 200:
			r.Reason = "sheet_row_no_key"
		case keys[key] || (link != "" && links[link]):
			r.Reason = "sheet_row_duplicate"
		case r.Incoming.Title == "":
			r.Reason = "sheet_row_no_title"
		default:
			if _, err := safehttp.ValidateURL(r.Incoming.URL); err != nil {
				r.Reason = "sheet_row_bad_url"
			}
		}
		if v := cell("expires_at"); v != "" && r.Reason == "" {
			t, ok := parseDate(v, now, loc)
			if !ok {
				r.Reason = "sheet_row_bad_date"
			}
			r.Incoming.ExpiresAt = t
		}
		keys[key], links[link] = true, true
		r.Incoming.normalize()
		out = append(out, r)
	}
	return out
}

func (s *Service) brandLocation(ctx context.Context, intg store.Integration) (*time.Location, error) {
	brand, err := s.q().GetBrand(ctx, store.GetBrandParams{WorkspaceID: intg.WorkspaceID, ID: intg.BrandID})
	if err != nil {
		return nil, err
	}
	loc, err := time.LoadLocation(brand.Timezone)
	if err != nil {
		return time.UTC, nil //nolint:nilerr // an unknown zone falls back to UTC
	}
	return loc, nil
}

// sheetDraft creates the DRAFT post of a new row for the chosen accounts. It is never submitted, scheduled or
// published here: the brand's approval policy applies when a person submits it.
func sheetDraft(ctx context.Context, q *store.Queries, intg store.Integration, cfg intgConfig, a store.Article, link string) (bool, error) {
	content := compose.Content{Caption: cmp.Or(a.BodyText, a.Title), ContentKind: "feed", LinkURL: link}
	for _, id := range cfg.AccountIDs {
		acct, err := q.GetSocialAccount(ctx, store.GetSocialAccountParams{WorkspaceID: intg.WorkspaceID, ID: id})
		if db.IsNotFound(err) || (err == nil && (acct.BrandID != intg.BrandID || acct.Status == "disabled")) {
			continue
		}
		if err != nil {
			return false, err
		}
		t := compose.Target{SocialAccountID: acct.ID, Provider: acct.Provider, Format: compose.DefaultFormat(acct.Provider), Options: map[string]any{}}
		probe := content
		probe.Targets = []compose.Target{t}
		if _, issues := compose.Check(probe, "", true); !compose.HasErrors(issues) {
			content.Targets = append(content.Targets, t)
		}
	}
	if len(content.Targets) == 0 {
		return false, nil // no account takes a post like this (media required, too long)
	}
	post, _, err := posts.CreateDraft(ctx, q, posts.Draft{WorkspaceID: intg.WorkspaceID, BrandID: intg.BrandID, Title: a.Title, Author: posts.AuthorSystem,
		Content: content, Note: "Google Sheets " + intg.Name, ExpiresAt: a.ExpiresAt})
	if err != nil {
		return false, err
	}
	return true, LinkPost(ctx, q, a, post.ID)
}

func (s *Service) tellSheet(ctx context.Context, q *store.Queries, intg store.Integration, code, severity string, params map[string]any, link string) error {
	if s.Notifier == nil {
		return nil
	}
	users, err := notify.Members(ctx, q, intg.WorkspaceID, intg.BrandID, rbac.PermPostsDraft)
	if err != nil {
		return err
	}
	brand := intg.BrandID
	_, err = s.Notifier.Send(ctx, q, notify.Message{WorkspaceID: intg.WorkspaceID, BrandID: &brand, Type: "system", Severity: severity, Code: code,
		Params: params, LinkPath: link, Data: map[string]any{"integration_id": intg.ID}}, users)
	return err
}

// pollSheet imports new and changed rows. Until the first pass over the sheet is complete (LastSyncedAt is empty) no
// article events are emitted, so automations do not run over the backlog.
func (s *Service) pollSheet(ctx context.Context, intg store.Integration) (pollResult, error) {
	var res pollResult
	var cfg intgConfig
	_ = json.Unmarshal(intg.Config, &cfg)
	next := s.now().Add(pollEvery(intg.Config))
	record := store.IntgRecordPollParams{ID: intg.ID, Config: intg.Config, Status: "active", NextPollAt: &next}
	fail := func(status, code string) (pollResult, error) {
		res.Error = locales.English("errors.codes", code, nil)
		record.Status, record.LastError = status, &code
		if status != "paused" {
			_, err := s.q().IntgRecordPoll(ctx, record)
			return res, err
		}
		record.NextPollAt = nil
		return res, db.InTx(ctx, s.Pool, func(q *store.Queries) error {
			if n, err := q.IntgRecordPoll(ctx, record); err != nil || n == 0 {
				return err
			}
			return s.tellSheet(ctx, q, intg, "sheet_paused", notify.SeverityWarning, map[string]any{"name": intg.Name,
				"detail": locales.English("errors.codes", code, nil), "detail_code": code}, "/integrations")
		})
	}
	headers, rows, headerRow, err := s.sheetValues(ctx, intg, cfg)
	var se sheetError
	if errors.As(err, &se) {
		return fail("error", string(se))
	}
	if err != nil {
		return res, err
	}
	index, missing := columnIndexes(headers, cfg.Columns)
	if len(missing) > 0 {
		return fail("paused", string(errSheetColumn))
	}
	if !slices.Equal(headers, cfg.Headers) {
		return fail("paused", string(errSheetHeader))
	}
	loc, err := s.brandLocation(ctx, intg)
	if err != nil {
		return res, err
	}
	baseline := intg.LastSyncedAt == nil
	src := source{workspaceID: intg.WorkspaceID, brandID: intg.BrandID, integrationID: &intg.ID, silent: baseline}
	drafting := len(cfg.AccountIDs) > 0 && (!baseline || cfg.ImportExisting)
	drafts, deferred := 0, false
	for _, row := range mapRows(cfg, index, rows, headerRow, s.now(), loc) {
		if row.Reason != "" {
			res.Failed++
			continue
		}
		made := false
		err := db.InTx(ctx, s.Pool, func(q *store.Queries) error {
			// Holds off a pause or a change of the source until this row is done, and stops if one happened.
			if _, err := q.IntgLockUnchanged(ctx, store.IntgLockUnchangedParams{ID: intg.ID, Config: intg.Config}); err != nil {
				if db.IsNotFound(err) {
					return errSourceChanged
				}
				return err
			}
			old, err := findArticle(ctx, q, src, row.Incoming.ExternalID, row.Incoming.URL)
			if err != nil {
				return err
			}
			if old != nil && slices.Equal(old.ContentHash, row.Incoming.hash()) && old.Status == "published" {
				return nil
			}
			// A row that would get the 51st draft is not stored: the next poll finds it as new.
			if old == nil && drafting && drafts >= maxDraftsPerPoll {
				deferred = true
				return nil
			}
			a, event, err := s.upsertArticle(ctx, q, src, row.Incoming)
			if err != nil {
				return err
			}
			if event != "" {
				res.Imported++
			}
			if old == nil && drafting {
				made, err = sheetDraft(ctx, q, intg, cfg, a, row.Link)
			}
			return err
		})
		if errors.Is(err, errSourceChanged) {
			return res, nil
		}
		var bad errInvalidArticle
		if errors.As(err, &bad) || db.IsUniqueViolation(err, "") {
			res.Failed++
			continue
		}
		if err != nil {
			return res, err
		}
		if made {
			drafts++
		}
	}
	res.Drafts = drafts
	now := s.now()
	if !deferred {
		record.LastSyncedAt = &now
	}
	return res, db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		if n, err := q.IntgRecordPoll(ctx, record); err != nil || n == 0 {
			return err
		}
		if drafts == 0 {
			return nil
		}
		return s.tellSheet(ctx, q, intg, "sheet_imported", notify.SeverityInfo, map[string]any{"name": intg.Name, "count": drafts}, "/drafts")
	})
}

func checkAccounts(ctx context.Context, q *store.Queries, workspaceID, brandID uuid.UUID, ids []uuid.UUID) (bool, error) {
	for _, id := range ids {
		acct, err := q.GetSocialAccount(ctx, store.GetSocialAccountParams{WorkspaceID: workspaceID, ID: id})
		if db.IsNotFound(err) || (err == nil && acct.BrandID != brandID) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
	}
	return true, nil
}
