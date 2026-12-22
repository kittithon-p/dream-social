package integrations

// Preview and activation of a Google Sheets source. A source is created paused; a person looks at what would happen
// and then turns it on.

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/kittithon-p/dream-social/internal/locales"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/store"
)

// PreviewRow is one row as it would be imported.
type PreviewRow struct {
	Row   int    `json:"row"`
	Key   string `json:"key"`
	Title string `json:"title"`
	Text  string `json:"text"`
	URL   string `json:"url"`
	// ExpiresAt is the date as understood, so a converted Buddhist year can be seen.
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
	State     string     `json:"state"` // new | changed | unchanged | invalid
	Reason    string     `json:"reason,omitempty"`
}

// Preview tells what activating the source would do. Nothing is written.
type Preview struct {
	Headers []string `json:"headers"`
	// Missing lists the fields whose column is not mapped or not found; rows are not read until it is empty.
	Missing []string     `json:"missing_fields"`
	Rows    []PreviewRow `json:"rows"`
	Total   int          `json:"total"`
	New     int          `json:"new"`
	Changed int          `json:"changed"`
	Invalid int          `json:"invalid"`
	// DraftsIfImportExisting is how many drafts importing the existing rows would create; none are created for them
	// when only rows added later are imported.
	DraftsIfImportExisting int `json:"drafts_if_import_existing"`
	DraftsPerPoll          int `json:"drafts_per_poll"`
}

func sheetHTTPError(err error) error {
	var se sheetError
	if errors.As(err, &se) {
		return &httpx.Error{Status: http.StatusUnprocessableEntity, Code: string(se), Message: locales.English("errors.codes", string(se), nil)}
	}
	return err
}

func (s *Service) loadSheet(r *http.Request) (store.Integration, intgConfig, error) {
	var cfg intgConfig
	i, err := s.load(r, s.q(), false)
	if err != nil {
		return i, cfg, err
	}
	if i.Type != TypeGoogleSheets {
		return i, cfg, httpx.Conflict("sheet_only", locales.English("errors.codes", "sheet_only", nil))
	}
	return i, cfg, json.Unmarshal(i.Config, &cfg)
}

func (s *Service) handlePreview(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	i, cfg, err := s.loadSheet(r)
	if err != nil {
		return err
	}
	headers, rows, headerRow, err := s.sheetValues(ctx, i, cfg)
	if err != nil {
		return sheetHTTPError(err)
	}
	index, missing := columnIndexes(headers, cfg.Columns)
	out := Preview{Headers: headers, Missing: missing, Rows: []PreviewRow{}, DraftsPerPoll: maxDraftsPerPoll}
	if len(missing) == 0 {
		loc, err := s.brandLocation(ctx, i)
		if err != nil {
			return err
		}
		src := source{workspaceID: i.WorkspaceID, brandID: i.BrandID, integrationID: &i.ID}
		for _, row := range mapRows(cfg, index, rows, headerRow, s.now(), loc) {
			p := PreviewRow{Row: row.Number, Key: row.Incoming.ExternalID, Title: row.Incoming.Title, Text: clipRunes(row.Incoming.Body, 300), URL: row.Link,
				ExpiresAt: row.Incoming.ExpiresAt,
				State:     "invalid", Reason: row.Reason}
			if row.Reason == "" {
				old, err := findArticle(ctx, s.q(), src, row.Incoming.ExternalID, row.Incoming.URL)
				if err != nil {
					return err
				}
				switch {
				case old == nil:
					p.State = "new"
					out.New++
				case slices.Equal(old.ContentHash, row.Incoming.hash()):
					p.State = "unchanged"
				default:
					p.State = "changed"
					out.Changed++
				}
			} else {
				out.Invalid++
			}
			out.Total++
			if len(out.Rows) < previewRows {
				out.Rows = append(out.Rows, p)
			}
		}
		if len(cfg.AccountIDs) > 0 {
			out.DraftsIfImportExisting = out.New
		}
	}
	httpx.Data(w, http.StatusOK, out)
	return nil
}

type activateRequest struct {
	// ImportExisting also makes drafts of the rows that are there now; the default takes only rows added later.
	ImportExisting bool `json:"import_existing"`
}

// handleActivate turns a source on with the header row the person has seen.
func (s *Service) handleActivate(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	var req activateRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	i, cfg, err := s.loadSheet(r)
	if err != nil {
		return err
	}
	headers, _, _, err := s.sheetValues(ctx, i, cfg)
	if err != nil {
		return sheetHTTPError(err)
	}
	if _, missing := columnIndexes(headers, cfg.Columns); len(missing) > 0 {
		return sheetHTTPError(errSheetColumn)
	}
	var out store.Integration
	err = db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		cur, err := s.load(r, q, true)
		if err != nil {
			return err
		}
		var now intgConfig
		if err := json.Unmarshal(cur.Config, &now); err != nil {
			return err
		}
		if now.SpreadsheetID != cfg.SpreadsheetID || now.Range != cfg.Range {
			return httpx.Conflict("version_conflict", locales.English("errors.codes", "version_conflict", nil))
		}
		now.Headers = headers
		if cur.LastSyncedAt == nil {
			now.ImportExisting = req.ImportExisting
		}
		cur.Config, _ = json.Marshal(now)
		at := s.now()
		cur.Status, cur.NextPollAt = "active", &at
		if err := q.IntgClearPollError(ctx, cur.ID); err != nil {
			return err
		}
		if out, err = q.IntgUpdate(ctx, updateParams(cur)); err != nil {
			return err
		}
		return recordIntg(ctx, q, r, out, "integration.activate")
	})
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, toDTO(out))
	return nil
}
