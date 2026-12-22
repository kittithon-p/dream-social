package tcas

// Import of TCAS records (JSON or CSV) with change detection.

import (
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/kittithon-p/dream-social/internal/audit"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/platform/safehttp"
	"github.com/kittithon-p/dream-social/internal/store"
)

const (
	kindApplication = "application"
	statusVerified  = "verified"
	statusChanged   = "changed"
	statusCancelled = "cancelled"
)

// Record is one application window as delivered by a source. Dates are Gregorian "2006-01-02", times "15:04", both
// in Asia/Bangkok. An empty closing time means the announcement does not state one.
type Record struct {
	University         string `json:"university"`
	Faculty            string `json:"faculty"`
	Program            string `json:"program"`
	TcasYear           int    `json:"tcas_year"` // Buddhist era
	TcasRound          string `json:"tcas_round"`
	StartDate          string `json:"application_start_date"`
	StartTime          string `json:"application_start_time"`
	EndDate            string `json:"application_end_date"`
	EndTime            string `json:"application_end_time"`
	AnnouncementURL    string `json:"announcement_url"`
	ArticleURL         string `json:"article_url"`
	ArticlePublishedAt string `json:"article_published_at"` // RFC 3339
	VerificationStatus string `json:"verification_status"`  // only "cancelled" is honoured; verifying is a person's job
	SourceUpdatedAt    string `json:"source_updated_at"`    // RFC 3339
	Notes              string `json:"notes"`
}

type parsed struct {
	rec       Record
	startsOn  pgtype.Date
	startTime pgtype.Time
	endsOn    pgtype.Date
	endTime   pgtype.Time
	published *time.Time
	updated   *time.Time
	hash      []byte
}

func parseDate(s string) (pgtype.Date, bool) {
	t, err := time.Parse(time.DateOnly, s)
	// Years far ahead are Buddhist-era years typed by mistake.
	if err != nil || t.Year() < 2000 || t.Year() > 2200 {
		return pgtype.Date{}, false
	}
	return pgtype.Date{Time: t, Valid: true}, true
}

func parseClock(s string) (pgtype.Time, bool) {
	if s == "" {
		return pgtype.Time{}, true
	}
	t, err := time.Parse("15:04", s)
	if err != nil {
		return pgtype.Time{}, false
	}
	return pgtype.Time{Microseconds: int64(t.Hour()*3600+t.Minute()*60) * 1e6, Valid: true}, true
}

func (r Record) parse() (parsed, error) {
	for _, f := range []*string{&r.University, &r.Faculty, &r.Program, &r.TcasRound, &r.StartDate, &r.StartTime, &r.EndDate, &r.EndTime, &r.AnnouncementURL,
		&r.ArticleURL, &r.ArticlePublishedAt, &r.VerificationStatus, &r.SourceUpdatedAt, &r.Notes} {
		*f = strings.TrimSpace(strings.ReplaceAll(*f, "\x00", ""))
	}
	p := parsed{}
	v := httpx.Validation{}
	length := func(s string) int { return len([]rune(s)) }
	v.Check(length(r.University) >= 1 && length(r.University) <= 300, "university", "required, at most 300 characters")
	v.Check(length(r.Faculty) <= 300, "faculty", "at most 300 characters")
	v.Check(length(r.Program) <= 300, "program", "at most 300 characters")
	v.Check(r.TcasYear >= 2560 && r.TcasYear <= 2700, "tcas_year", "Buddhist-era year, e.g. 2570")
	v.Check(slices.Contains([]string{"1", "2", "3", "4", "other"}, r.TcasRound), "tcas_round", "1, 2, 3, 4 or other")
	var ok bool
	p.endsOn, ok = parseDate(r.EndDate)
	v.Check(ok, "application_end_date", "required, YYYY-MM-DD (Gregorian year)")
	if r.StartDate != "" {
		p.startsOn, ok = parseDate(r.StartDate)
		v.Check(ok, "application_start_date", "YYYY-MM-DD (Gregorian year)")
	}
	v.Check(!p.startsOn.Valid || !p.endsOn.Valid || !p.endsOn.Time.Before(p.startsOn.Time), "application_end_date", "before the start date")
	p.startTime, ok = parseClock(r.StartTime)
	v.Check(ok && (r.StartTime == "" || r.StartDate != ""), "application_start_time", "HH:MM, needs a start date")
	p.endTime, ok = parseClock(r.EndTime)
	v.Check(ok, "application_end_time", "HH:MM, or empty when unknown")
	_, err := safehttp.ValidateURL(r.AnnouncementURL)
	v.Check(err == nil, "announcement_url", "required http(s) URL")
	if r.ArticleURL != "" {
		_, err := safehttp.ValidateURL(r.ArticleURL)
		v.Check(err == nil, "article_url", "must be an http(s) URL")
	}
	instant := func(s, field string) *time.Time {
		if s == "" {
			return nil
		}
		t, err := time.Parse(time.RFC3339, s)
		v.Check(err == nil, field, "RFC 3339 date-time")
		u := t.UTC().Truncate(time.Microsecond)
		return &u
	}
	p.published = instant(r.ArticlePublishedAt, "article_published_at")
	p.updated = instant(r.SourceUpdatedAt, "source_updated_at")
	if err := v.Err(); err != nil {
		return p, err
	}
	p.rec = r
	raw, _ := json.Marshal([]any{r.StartDate, r.StartTime, r.EndDate, r.EndTime, r.AnnouncementURL, r.ArticleURL, r.ArticlePublishedAt, r.Notes})
	sum := sha256.Sum256(raw)
	p.hash = sum[:]
	return p, nil
}

var csvColumns = map[string]func(*Record, string) error{
	"university": func(r *Record, v string) error { r.University = v; return nil },
	"faculty":    func(r *Record, v string) error { r.Faculty = v; return nil },
	"program":    func(r *Record, v string) error { r.Program = v; return nil },
	"tcas_year": func(r *Record, v string) (err error) {
		r.TcasYear, err = strconv.Atoi(strings.TrimSpace(v))
		return err
	},
	"tcas_round":             func(r *Record, v string) error { r.TcasRound = v; return nil },
	"application_start_date": func(r *Record, v string) error { r.StartDate = v; return nil },
	"application_start_time": func(r *Record, v string) error { r.StartTime = v; return nil },
	"application_end_date":   func(r *Record, v string) error { r.EndDate = v; return nil },
	"application_end_time":   func(r *Record, v string) error { r.EndTime = v; return nil },
	"announcement_url":       func(r *Record, v string) error { r.AnnouncementURL = v; return nil },
	"article_url":            func(r *Record, v string) error { r.ArticleURL = v; return nil },
	"article_published_at":   func(r *Record, v string) error { r.ArticlePublishedAt = v; return nil },
	"verification_status":    func(r *Record, v string) error { r.VerificationStatus = v; return nil },
	"source_updated_at":      func(r *Record, v string) error { r.SourceUpdatedAt = v; return nil },
	"notes":                  func(r *Record, v string) error { r.Notes = v; return nil },
}

const maxRecords = 500

// ParseCSV reads records from a CSV file whose header row names the JSON fields. A UTF-8 byte order mark is accepted.
func ParseCSV(src io.Reader) ([]Record, error) {
	cr := csv.NewReader(src)
	cr.FieldsPerRecord = -1
	head, err := cr.Read()
	if err != nil {
		return nil, errors.New("the file has no header row")
	}
	cols := make([]func(*Record, string) error, len(head))
	for i, h := range head {
		h = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(h, "\ufeff")))
		if cols[i] = csvColumns[h]; cols[i] == nil {
			return nil, errors.New("unknown column " + strconv.Quote(h))
		}
	}
	var out []Record
	for {
		row, err := cr.Read()
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return nil, err
		}
		if len(out) == maxRecords {
			return nil, errors.New("more than 500 rows")
		}
		var rec Record
		for i, v := range row {
			if i < len(cols) {
				if err := cols[i](&rec, v); err != nil {
					return nil, errors.New("row " + strconv.Itoa(len(out)+2) + ": invalid value")
				}
			}
		}
		out = append(out, rec)
	}
}

// RowResult is the outcome of one imported record.
type RowResult struct {
	Row    int        `json:"row"`
	ID     *uuid.UUID `json:"id"`
	Result string     `json:"result"` // created | updated | cancelled | unchanged | outdated | invalid
	Error  any        `json:"error,omitempty"`
}

func endsAt(endsOn pgtype.Date, endTime pgtype.Time) *time.Time {
	if !endTime.Valid {
		return nil
	}
	d := endsOn.Time
	t := time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, Bangkok).Add(time.Duration(endTime.Microseconds) * time.Microsecond).UTC()
	return &t
}

// upsert stores one record inside the transaction of q.
func upsert(ctx context.Context, q *store.Queries, wsID, brandID uuid.UUID, p parsed) (uuid.UUID, string, error) {
	r := p.rec
	year := int16(r.TcasYear) //nolint:gosec // G115: validated 2560-2700
	old, err := q.TcasGetProgramByKey(ctx, store.TcasGetProgramByKeyParams{BrandID: brandID, TcasYear: year, TcasRound: r.TcasRound,
		University: r.University, Faculty: r.Faculty, Program: r.Program})
	isNew := db.IsNotFound(err)
	if err != nil && !isNew {
		return uuid.Nil, "", err
	}
	cancelled := r.VerificationStatus == statusCancelled
	var article *string
	if r.ArticleURL != "" {
		article = &r.ArticleURL
	}
	if isNew {
		status := "unverified"
		if cancelled {
			status = statusCancelled
		}
		prog, err := q.TcasInsertProgram(ctx, store.TcasInsertProgramParams{WorkspaceID: wsID, BrandID: brandID, University: r.University, Faculty: r.Faculty,
			Program: r.Program, TcasYear: year, TcasRound: r.TcasRound, AnnouncementUrl: r.AnnouncementURL, ArticleUrl: article, ArticlePublishedAt: p.published,
			VerificationStatus: status, SourceUpdatedAt: p.updated, SourceHash: p.hash, Notes: r.Notes})
		if err != nil {
			return uuid.Nil, "", err
		}
		_, err = q.TcasInsertDeadline(ctx, store.TcasInsertDeadlineParams{WorkspaceID: wsID, BrandID: brandID, TcasProgramID: prog.ID, Kind: kindApplication,
			StartsOn: p.startsOn, StartTime: p.startTime, EndsOn: p.endsOn, EndTime: p.endTime, Timezone: "Asia/Bangkok", EndsAt: endsAt(p.endsOn, p.endTime)})
		return prog.ID, "created", err
	}
	if old.SourceUpdatedAt != nil && p.updated != nil && p.updated.Before(*old.SourceUpdatedAt) {
		return old.ID, "outdated", nil
	}
	same := slices.Equal(old.SourceHash, p.hash)
	if same && (!cancelled || old.VerificationStatus == statusCancelled) {
		return old.ID, "unchanged", nil
	}
	status, result := old.VerificationStatus, "updated"
	switch {
	case cancelled:
		status, result = statusCancelled, "cancelled"
	case status == statusVerified:
		status = statusChanged
	}
	updated := p.updated
	if updated == nil {
		updated = old.SourceUpdatedAt
	}
	// In the same transaction as the change: the engine publishes only approved versions, so nothing with the old data
	// can go out while the reminders are being held, even if holding them has to be retried.
	if err := q.TcasWithdrawReminderApprovals(ctx, old.ID); err != nil {
		return old.ID, "", err
	}
	if _, err := q.TcasUpdateProgramData(ctx, store.TcasUpdateProgramDataParams{ArticleID: old.ArticleID, AnnouncementUrl: r.AnnouncementURL, ArticleUrl: article,
		ArticlePublishedAt: p.published, VerificationStatus: status, SourceUpdatedAt: updated, SourceHash: p.hash, Notes: r.Notes, ID: old.ID}); err != nil {
		return old.ID, "", err
	}
	d, err := q.TcasGetDeadline(ctx, store.TcasGetDeadlineParams{TcasProgramID: old.ID, Kind: kindApplication})
	if err != nil {
		return old.ID, "", err
	}
	// A closing time the source no longer states is dropped and asked for again: it is never carried over.
	endTime := p.endTime
	if d.StartsOn != p.startsOn || d.StartTime != p.startTime || !d.EndsOn.Time.Equal(p.endsOn.Time) || d.EndTime != endTime {
		if _, err := q.TcasUpdateDeadline(ctx, store.TcasUpdateDeadlineParams{StartsOn: p.startsOn, StartTime: p.startTime, EndsOn: p.endsOn, EndTime: endTime,
			Timezone: "Asia/Bangkok", EndsAt: endsAt(p.endsOn, endTime), ID: d.ID}); err != nil {
			return old.ID, "", err
		}
	}
	return old.ID, result, nil
}

// Import stores records for a brand one by one (a bad row does not stop the others), then reconciles the reminders of
// every program that changed.
func (s *Service) Import(ctx context.Context, userAgent string, wsID, brandID uuid.UUID, records []Record) ([]RowResult, error) {
	out := make([]RowResult, 0, len(records))
	for i, rec := range records {
		res := RowResult{Row: i + 1, Result: "invalid"}
		p, err := rec.parse()
		if err != nil {
			var he *httpx.Error
			if errors.As(err, &he) {
				res.Error = he.Details
			}
			out = append(out, res)
			continue
		}
		var id uuid.UUID
		var result string
		save := func() error {
			return db.InTx(ctx, s.Pool, func(q *store.Queries) (err error) {
				if id, result, err = upsert(ctx, q, wsID, brandID, p); err != nil {
					return err
				}
				if result == "unchanged" || result == "outdated" {
					return nil
				}
				return audit.Record(ctx, q, userAgent, audit.Entry{WorkspaceID: &wsID, BrandID: &brandID, Action: "tcas." + result, TargetType: "tcas_program", TargetID: id.String()})
			})
		}
		// Two imports of the same new programme at once: the second finds it there when it tries again.
		if err = save(); db.IsUniqueViolation(err, "tcas_programs_identity_key") {
			err = save()
		}
		if err != nil {
			return out, err
		}
		res.ID, res.Result = &id, result
		out = append(out, res)
		if result != "outdated" {
			if err := s.Reconcile(ctx, wsID, id); err != nil && !isConflict(err) {
				return out, err
			}
		}
	}
	return out, nil
}
