package analytics

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/identity"
	"github.com/kittithon-p/dream-social/internal/locales"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/rbac"
	"github.com/kittithon-p/dream-social/internal/scheduling"
	"github.com/kittithon-p/dream-social/internal/store"
	"github.com/kittithon-p/dream-social/internal/workspace"
)

const maxRangeDays = 366

// Routes mounts the workspace-scoped analytics routes (behind workspace.Resolve).
func (r *Reports) Routes(router chi.Router) {
	read := router.With(workspace.Require(rbac.PermAnalyticsRead))
	read.Get("/analytics/overview", httpx.Handle(r.handleOverview))
	read.Get("/analytics/compare", httpx.Handle(r.handleCompare))
	read.Get("/analytics/top-posts", httpx.Handle(r.handleTop))
	read.Get("/analytics/best-times", httpx.Handle(r.handleBest))
	read.Get("/analytics/accounts", httpx.Handle(r.handleAccounts))
	read.Get("/analytics/posts/{postID}", httpx.Handle(r.handlePost))
	read.Get("/analytics/usage", httpx.Handle(r.handleUsage))
	read.Get("/analytics/export", httpx.Handle(r.handleExport))
}

// filter reads the common query parameters and applies the caller's brands.
func (r *Reports) filter(req *http.Request) (Filter, error) {
	a := identity.AccessFrom(req.Context())
	q := req.URL.Query()
	v := httpx.Validation{}
	f := Filter{WorkspaceID: a.WorkspaceID, Brands: a.BrandFilter(), Provider: q.Get("provider"), Simulated: q.Get("simulated") == "true"}
	if s := q.Get("brand_id"); s != "" {
		id, err := uuid.Parse(s)
		if err != nil {
			v.Add("brand_id", "invalid id")
		} else if !a.CanAccessBrand(id) {
			return f, httpx.NotFound("brand not found")
		} else {
			f.Brands = []uuid.UUID{id}
		}
	}
	if s := q.Get("social_account_id"); s != "" {
		id, err := uuid.Parse(s)
		if err != nil {
			v.Add("social_account_id", "invalid id")
		}
		f.AccountID = id
	}
	f.To = day(r.now(), r.viewerZone(req.Context(), a.WorkspaceID))
	f.From = f.To.AddDate(0, 0, -29)
	for name, dst := range map[string]*time.Time{"from": &f.From, "to": &f.To} {
		if s := q.Get(name); s != "" {
			t, err := time.Parse(time.DateOnly, s)
			if err != nil {
				v.Add(name, "must be YYYY-MM-DD")
				continue
			}
			*dst = t
		}
	}
	v.Check(!f.To.Before(f.From), "to", "must not be before from")
	v.Check(f.To.Sub(f.From) < maxRangeDays*24*time.Hour, "to", "range must be at most 366 days")
	return f, v.Err()
}

// viewerZone is the zone "today" is in: the signed-in user's, else the workspace's.
func (r *Reports) viewerZone(ctx context.Context, workspaceID uuid.UUID) string {
	if p := identity.PrincipalFrom(ctx); p != nil && p.Timezone != "" {
		return p.Timezone
	}
	if w, err := store.New(r.Pool).GetWorkspace(ctx, workspaceID); err == nil && w.Timezone != "" {
		return w.Timezone
	}
	return scheduling.DefaultTimezone
}

// exportError tells the reader why a PDF cannot be written and what to do instead.
func exportError(err error, locale string) error {
	var fe *FontError
	if !errors.As(err, &fe) {
		return err
	}
	code := "pdf_font_missing"
	if fe.Unsupported {
		code = "pdf_script_unsupported"
	}
	message, ok := locales.T(locale, "reports.analytics."+code, map[string]any{"detail": fe.Script}, "")
	if !ok {
		message = fe.Error()
	}
	return httpx.Unprocessable(code, message)
}

// viewerLocale is the language of whoever is asking; unknown or empty means English.
func viewerLocale(req *http.Request) string {
	if p := identity.PrincipalFrom(req.Context()); p != nil {
		return p.Locale
	}
	return ""
}

func intParam(req *http.Request, name string, def, maxValue int) (int, error) {
	s := req.URL.Query().Get(name)
	if s == "" {
		return def, nil
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 || n > maxValue {
		return 0, httpx.Validation{name: "must be 1-" + strconv.Itoa(maxValue)}.Err()
	}
	return n, nil
}

type period struct {
	From      string `json:"from"`
	To        string `json:"to"`
	Simulated bool   `json:"is_simulated"`
}

func periodOf(f Filter) period {
	return period{From: f.From.Format(time.DateOnly), To: f.To.Format(time.DateOnly), Simulated: f.Simulated}
}

// Overview is the totals of a period and of the period of the same length before it.
type Overview struct {
	period
	Excluded []string `json:"excluded_providers"`
	Current  Summary  `json:"current"`
	Previous Summary  `json:"previous"`
}

func (r *Reports) handleOverview(w http.ResponseWriter, req *http.Request) error {
	f, err := r.filter(req)
	if err != nil {
		return err
	}
	if r, err = r.scoped(req.Context(), f.WorkspaceID); err != nil {
		return err
	}
	out := Overview{period: periodOf(f), Excluded: r.excluded()}
	if out.Current, err = r.Overview(req.Context(), f); err != nil {
		return err
	}
	previous := f
	previous.To = f.From.AddDate(0, 0, -1)
	previous.From = previous.To.Add(-f.To.Sub(f.From))
	if out.Previous, err = r.Overview(req.Context(), previous); err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, out)
	return nil
}

func (r *Reports) handleCompare(w http.ResponseWriter, req *http.Request) error {
	f, err := r.filter(req)
	if err != nil {
		return err
	}
	if r, err = r.scoped(req.Context(), f.WorkspaceID); err != nil {
		return err
	}
	by := req.URL.Query().Get("by")
	switch by {
	case "":
		by = "platform"
	case "platform", "brand", "campaign", "account":
	default:
		return httpx.Validation{"by": "must be platform, brand, campaign or account"}.Err()
	}
	groups, err := r.Compare(req.Context(), f, by)
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, map[string]any{"period": periodOf(f), "by": by, "groups": groups, "excluded_providers": r.excluded()})
	return nil
}

func (r *Reports) handleTop(w http.ResponseWriter, req *http.Request) error {
	f, err := r.filter(req)
	if err != nil {
		return err
	}
	if r, err = r.scoped(req.Context(), f.WorkspaceID); err != nil {
		return err
	}
	limit, err := intParam(req, "limit", 10, 50)
	if err != nil {
		return err
	}
	metric := req.URL.Query().Get("metric")
	if metric == "" {
		metric = "engagements"
	}
	if !isMetric(metric) {
		return httpx.Validation{"metric": "unknown metric"}.Err()
	}
	posts, err := r.Top(req.Context(), f, metric, limit)
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, map[string]any{"period": periodOf(f), "metric": metric, "posts": nonNil(posts), "excluded_providers": r.excluded()})
	return nil
}

func (r *Reports) handleBest(w http.ResponseWriter, req *http.Request) error {
	f, err := r.filter(req)
	if err != nil {
		return err
	}
	if r, err = r.scoped(req.Context(), f.WorkspaceID); err != nil {
		return err
	}
	lookback, err := intParam(req, "lookback_days", DefaultLookbackDays, 365)
	if err != nil {
		return err
	}
	best, err := r.Best(req.Context(), f, lookback)
	if err != nil {
		return err
	}
	best.Excluded = r.excluded()
	best.Message = text(viewerLocale(req), "best_times."+best.MessageCode)
	httpx.Data(w, http.StatusOK, best)
	return nil
}

func (r *Reports) handleAccounts(w http.ResponseWriter, req *http.Request) error {
	f, err := r.filter(req)
	if err != nil {
		return err
	}
	if r, err = r.scoped(req.Context(), f.WorkspaceID); err != nil {
		return err
	}
	days, err := r.Accounts(req.Context(), f)
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, map[string]any{"period": periodOf(f), "days": days})
	return nil
}

func (r *Reports) handlePost(w http.ResponseWriter, req *http.Request) error {
	f, err := r.filter(req)
	if err != nil {
		return err
	}
	if r, err = r.scoped(req.Context(), f.WorkspaceID); err != nil {
		return err
	}
	id, err := uuid.Parse(chi.URLParam(req, "postID"))
	if err != nil {
		return httpx.NotFound("post not found")
	}
	f.PostID = id
	posts, err := r.PostNumbers(req.Context(), f)
	if err != nil {
		return err
	}
	// An unpublished post and a post of another brand look the same.
	if len(posts) == 0 {
		return httpx.NotFound("no published post found")
	}
	httpx.Data(w, http.StatusOK, map[string]any{"post_id": id, "is_simulated": f.Simulated, "targets": posts})
	return nil
}

func (r *Reports) handleUsage(w http.ResponseWriter, req *http.Request) error {
	f, err := r.filter(req)
	if err != nil {
		return err
	}
	if r, err = r.scoped(req.Context(), f.WorkspaceID); err != nil {
		return err
	}
	lines, err := r.Usage(req.Context(), f)
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, map[string]any{"period": periodOf(f), "lines": lines,
		"note": "cost_usd comes from list prices, not the invoice, and is null when the platform publishes none"})
	return nil
}

func (r *Reports) handleExport(w http.ResponseWriter, req *http.Request) error {
	f, err := r.filter(req)
	if err != nil {
		return err
	}
	if r, err = r.scoped(req.Context(), f.WorkspaceID); err != nil {
		return err
	}
	format := req.URL.Query().Get("format")
	writers := map[string]struct {
		contentType string
		write       func(*bytes.Buffer, Table) error
	}{
		"csv":  {"text/csv; charset=utf-8", func(b *bytes.Buffer, t Table) error { return WriteCSV(b, t) }},
		"xlsx": {"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", func(b *bytes.Buffer, t Table) error { return WriteXLSX(b, t) }},
		"pdf":  {"application/pdf", func(b *bytes.Buffer, t Table) error { return WritePDFFonts(b, t, r.FontDir) }},
	}
	kind, ok := writers[format]
	if !ok {
		return httpx.Validation{"format": "must be csv, xlsx or pdf"}.Err()
	}
	posts, err := r.Posts(req.Context(), f)
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	table := PostTable(posts, f.From, f.To, f.Simulated, viewerLocale(req))
	switch req.URL.Query().Get("headings") {
	case "":
	case "keys":
		table = table.WithKeyHeadings()
	default:
		return httpx.Validation{"headings": "must be keys or left out"}.Err()
	}
	if err := kind.write(&buf, table); err != nil {
		return exportError(err, viewerLocale(req))
	}
	w.Header().Set("Content-Type", kind.contentType)
	w.Header().Set("Content-Disposition", `attachment; filename="dream-social-`+f.From.Format(time.DateOnly)+"_"+f.To.Format(time.DateOnly)+"."+format+`"`)
	w.Header().Set("Cache-Control", "no-store")
	_, err = w.Write(buf.Bytes())
	return err
}
