package integrations

// RSS 2.0 and Atom polling with conditional requests.

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/net/html/charset"

	"github.com/kittithon-p/dream-social/internal/plans"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/store"
)

const (
	maxFeedBody     = 2 << 20
	maxFeedItems    = 50
	defaultPollMins = 15
	minPollMins     = 5
	maxPollMins     = 24 * 60
)

type intgConfig struct {
	PollMinutes int `json:"poll_minutes,omitempty"`

	// Google Sheets.
	SpreadsheetID string            `json:"spreadsheet_id,omitempty"` // id or address of the sheet
	Range         string            `json:"range,omitempty"`          // tab name or A1 range; default every column of the first tab
	Columns       map[string]string `json:"columns,omitempty"`        // field -> header
	AccountIDs    []uuid.UUID       `json:"account_ids,omitempty"`    // drafts are made for these accounts
	// Set by the server.
	ClientEmail    string   `json:"client_email,omitempty"` // share the sheet with this address
	Headers        []string `json:"headers,omitempty"`
	ImportExisting bool     `json:"import_existing,omitempty"`
}

func pollEvery(raw json.RawMessage) time.Duration {
	var c intgConfig
	_ = json.Unmarshal(raw, &c)
	if c.PollMinutes == 0 {
		c.PollMinutes = defaultPollMins
	}
	return time.Duration(min(max(c.PollMinutes, minPollMins), maxPollMins)) * time.Minute
}

type rssItem struct {
	Title   string   `xml:"title"`
	Link    string   `xml:"link"`
	GUID    string   `xml:"guid"`
	Desc    string   `xml:"description"`
	Content string   `xml:"http://purl.org/rss/1.0/modules/content/ encoded"`
	PubDate string   `xml:"pubDate"`
	Tags    []string `xml:"category"`
}

type atomEntry struct {
	Title string `xml:"title"`
	ID    string `xml:"id"`
	Links []struct {
		Href string `xml:"href,attr"`
		Rel  string `xml:"rel,attr"`
	} `xml:"link"`
	Summary   string `xml:"summary"`
	Content   string `xml:"content"`
	Published string `xml:"published"`
	Updated   string `xml:"updated"`
	Tags      []struct {
		Term string `xml:"term,attr"`
	} `xml:"category"`
}

func feedTime(s string) *time.Time {
	s = strings.TrimSpace(s)
	for _, layout := range []string{time.RFC1123Z, time.RFC1123, time.RFC3339, "Mon, 2 Jan 2006 15:04:05 -0700", "Mon, 2 Jan 2006 15:04:05 MST"} {
		if t, err := time.Parse(layout, s); err == nil {
			u := t.UTC()
			return &u
		}
	}
	return nil
}

// parseFeed returns the newest items of an RSS 2.0 or Atom document.
func parseFeed(body []byte) ([]Incoming, error) {
	var doc struct {
		XMLName xml.Name
		Items   []rssItem   `xml:"channel>item"`
		Entries []atomEntry `xml:"entry"`
	}
	d := xml.NewDecoder(bytes.NewReader(body))
	d.CharsetReader = charset.NewReaderLabel
	d.Strict = false
	d.Entity = xml.HTMLEntity
	if err := d.Decode(&doc); err != nil {
		return nil, fmt.Errorf("not a readable feed: %w", err)
	}
	if doc.XMLName.Local != "rss" && doc.XMLName.Local != "feed" {
		return nil, errors.New("not an RSS or Atom feed")
	}
	var out []Incoming
	for _, it := range doc.Items {
		body := it.Content
		if body == "" {
			body = it.Desc
		}
		id := strings.TrimSpace(it.GUID)
		if id == "" {
			id = strings.TrimSpace(it.Link)
		}
		out = append(out, Incoming{ExternalID: id, URL: it.Link, Title: htmlText(it.Title), Excerpt: htmlText(it.Desc), Body: htmlText(body),
			Tags: it.Tags, Status: "published", PublishedAt: feedTime(it.PubDate)})
	}
	for _, e := range doc.Entries {
		in := Incoming{ExternalID: strings.TrimSpace(e.ID), Title: htmlText(e.Title), Excerpt: htmlText(e.Summary), Body: htmlText(e.Content),
			Status: "published", PublishedAt: feedTime(e.Published), UpdatedAt: feedTime(e.Updated)}
		for _, l := range e.Links {
			if l.Rel == "" || l.Rel == "alternate" {
				in.URL = l.Href
				break
			}
		}
		for _, t := range e.Tags {
			in.Tags = append(in.Tags, t.Term)
		}
		out = append(out, in)
	}
	if len(out) > maxFeedItems {
		out = out[:maxFeedItems]
	}
	return out, nil
}

// PollDue polls every RSS integration whose time has come. Run it as a scheduler job (the scheduler holds a lock).
func (s *Service) PollDue(ctx context.Context) error {
	now := s.now()
	due, err := s.q().IntgListDuePolls(ctx, store.IntgListDuePollsParams{Types: []string{TypeRSS, TypeGoogleSheets}, Now: &now, RowLimit: 20})
	if err != nil {
		return err
	}
	var errs []error
	for _, intg := range due {
		// A feed that fails is recorded on the integration; only database errors are returned.
		if _, err := s.poll(ctx, intg); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

type pollResult struct {
	Imported int    `json:"new_or_changed"`
	Failed   int    `json:"failed"`
	Error    string `json:"error,omitempty"`
	Drafts   int    `json:"drafts,omitempty"`
}

func (s *Service) poll(ctx context.Context, intg store.Integration) (pollResult, error) {
	// A plan without integrations keeps the sources but does not read them; they are looked at again later.
	if on, err := s.Plans.Allowed(ctx, s.q(), intg.WorkspaceID, plans.FeatureIntegrations); err != nil || !on {
		if err != nil {
			return pollResult{}, err
		}
		next := s.now().Add(pollEvery(intg.Config))
		_, err = s.q().IntgRecordPoll(ctx, store.IntgRecordPollParams{ID: intg.ID, Config: intg.Config, Status: intg.Status, NextPollAt: &next,
			LastSyncedAt: intg.LastSyncedAt})
		return pollResult{}, err
	}
	if intg.Type == TypeGoogleSheets {
		return s.pollSheet(ctx, intg)
	}
	var res pollResult
	record := store.IntgRecordPollParams{ID: intg.ID, Config: intg.Config, Etag: intg.Etag, LastModified: intg.LastModified, Status: "active"}
	next := s.now().Add(pollEvery(intg.Config))
	record.NextPollAt = &next
	items, etag, modified, err := s.fetchFeed(ctx, intg)
	if err != nil {
		msg := clipRunes(err.Error(), 500)
		res.Error, record.LastError, record.Status = msg, &msg, "error"
		_, err := s.q().IntgRecordPoll(ctx, record)
		return res, err
	}
	// The first sync stores the backlog without events, so connecting a feed does not create a post for every old item.
	src := source{workspaceID: intg.WorkspaceID, brandID: intg.BrandID, integrationID: &intg.ID, silent: intg.LastSyncedAt == nil}
	for i := len(items) - 1; i >= 0; i-- { // oldest first
		err := db.InTx(ctx, s.Pool, func(q *store.Queries) error {
			_, event, err := s.upsertArticle(ctx, q, src, items[i])
			if err == nil && event != "" {
				res.Imported++
			}
			return err
		})
		var bad errInvalidArticle
		if errors.As(err, &bad) || db.IsUniqueViolation(err, "") {
			res.Failed++
			continue
		}
		if err != nil {
			return res, err // keep the old validators so the items are read again
		}
	}
	now := s.now()
	record.LastSyncedAt = &now
	if etag != "" || modified != "" {
		record.Etag, record.LastModified = strOrNil(etag), strOrNil(modified)
	}
	_, err = s.q().IntgRecordPoll(ctx, record)
	return res, err
}

// fetchFeed returns no items when the server answers 304.
func (s *Service) fetchFeed(ctx context.Context, intg store.Integration) (items []Incoming, etag, modified string, err error) {
	if intg.BaseUrl == nil {
		return nil, "", "", errors.New("the integration has no feed URL")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, *intg.BaseUrl, nil)
	if err != nil {
		return nil, "", "", err
	}
	if intg.Etag != nil {
		req.Header.Set("If-None-Match", *intg.Etag)
	}
	if intg.LastModified != nil {
		req.Header.Set("If-Modified-Since", *intg.LastModified)
	}
	resp, err := s.Fetcher.Do(req)
	if err != nil {
		return nil, "", "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusNotModified {
		return nil, "", "", nil
	}
	if resp.StatusCode != http.StatusOK {
		return nil, "", "", fmt.Errorf("the feed answered HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxFeedBody+1))
	if err != nil {
		return nil, "", "", err
	}
	if len(body) > maxFeedBody {
		return nil, "", "", errors.New("the feed is larger than 2 MiB")
	}
	items, err = parseFeed(body)
	return items, resp.Header.Get("ETag"), resp.Header.Get("Last-Modified"), err
}
