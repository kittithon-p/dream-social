package notify

// The daily digest: one e-mail per person, workspace and local day, about what they may see. It is composed from the
// state at that moment; nothing to say means no mail.

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/kittithon-p/dream-social/internal/branding"
	"github.com/kittithon-p/dream-social/internal/locales"
	"github.com/kittithon-p/dream-social/internal/outbox"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/platform/mail"
	"github.com/kittithon-p/dream-social/internal/rbac"
	"github.com/kittithon-p/dream-social/internal/store"
)

const (
	digestBatch = 200
	// unsubscribeAAD makes the sealed token good for one thing only.
	unsubscribeAAD = "digest:unsubscribe:v1"
)

// SendDigests mails the digests that are due at now. The scheduler calls it every few minutes.
func (n *Notifier) SendDigests(ctx context.Context, now time.Time) error {
	if n.Keys == nil {
		return nil
	}
	q := store.New(n.Pool)
	var errs []error
	after := uuid.Nil
	for ctx.Err() == nil {
		page, err := q.DigestCandidates(ctx, store.DigestCandidatesParams{Now: now, AfterMember: after, RowLimit: digestBatch})
		if err != nil {
			return err
		}
		for _, d := range page {
			after = d.MemberID
			day, due := dueDay(d, now)
			if !due {
				continue
			}
			// The claim and the mail are written together: after a crash or a restart the day is either done or still open.
			err := db.InTx(ctx, n.Pool, func(q *store.Queries) error {
				claimed, err := q.DigestClaim(ctx, store.DigestClaimParams{WorkspaceID: d.WorkspaceID, UserID: d.UserID, LocalDate: day, Now: now})
				if err != nil || claimed == 0 {
					return err
				}
				return n.digest(ctx, q, d, day, now)
			})
			if err != nil {
				errs = append(errs, fmt.Errorf("digest for member %s: %w", d.MemberID, err))
			}
		}
		if len(page) < digestBatch {
			break
		}
	}
	return errors.Join(append(errs, q.DigestForget(ctx, now.Add(-30*24*time.Hour)))...)
}

// zoneOf is the person's time zone; one that this system does not know counts as UTC.
func zoneOf(name string) *time.Location {
	if zone, err := time.LoadLocation(name); err == nil && name != "Local" {
		return zone
	}
	return time.UTC
}

// dueDay says whether a person's hour has come (and is less than twelve hours ago) on a local day not yet looked at.
func dueDay(d store.DigestCandidatesRow, now time.Time) (pgtype.Date, bool) {
	local := now.In(zoneOf(d.Timezone))
	day := pgtype.Date{Time: time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC), Valid: true}
	late := local.Hour() - int(d.Hour)
	return day, late >= 0 && late < 12 && (!d.LookedAt.Valid || d.LookedAt.Time.Before(day.Time))
}

// digest composes and queues the mail of one person, when there is anything to say.
func (n *Notifier) digest(ctx context.Context, q *store.Queries, d store.DigestCandidatesRow, day pgtype.Date, now time.Time) error {
	perms, err := q.DigestPermissions(ctx, d.MemberID)
	if err != nil {
		return err
	}
	may := func(p string) bool { return slices.Contains(perms, p) }
	if !may(rbac.PermPostsRead) {
		return nil
	}
	brands, err := q.DigestBrands(ctx, store.DigestBrandsParams{WorkspaceID: d.WorkspaceID, AllBrands: d.AllBrands, MemberID: d.MemberID})
	if err != nil || len(brands) == 0 {
		return err
	}
	ids := make([]uuid.UUID, len(brands))
	names := map[uuid.UUID]string{}
	for i, b := range brands {
		ids[i], names[b.ID] = b.ID, b.Name
	}
	zone := zoneOf(d.Timezone)
	local := now.In(zone)
	today := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, zone)
	lang := locales.Normalize(d.Locale)
	var sections []string
	say := func(key string, params map[string]any) string {
		text, _ := locales.T(lang, "digest."+key, params, d.Timezone)
		return text
	}
	section := func(lines ...string) { sections = append(sections, strings.Join(lines, "\n")) }

	posts, err := q.DigestToday(ctx, store.DigestTodayParams{WorkspaceID: d.WorkspaceID, BrandIds: ids, FromTime: now, ToTime: today.AddDate(0, 0, 1)})
	if err != nil {
		return err
	}
	if len(posts) > 0 {
		lines := []string{say("today", map[string]any{"count": posts[0].Total})}
		for _, p := range posts {
			title := strings.TrimSpace(p.Title)
			if title == "" {
				title, _ = locales.T(lang, "notify.untitled", nil, "")
			}
			at, _ := locales.Format(lang, "{at, time}", map[string]any{"at": p.ScheduledAt}, zone.String())
			lines = append(lines, "• "+at+" · "+names[p.BrandID]+" · "+clip(title, 80))
		}
		if more := posts[0].Total - int64(len(posts)); more > 0 {
			lines = append(lines, say("more", map[string]any{"count": more}))
		}
		section(lines...)
	}
	c, err := q.DigestCounts(ctx, store.DigestCountsParams{WorkspaceID: d.WorkspaceID, BrandIds: ids, DayAgo: now.Add(-24 * time.Hour), Yesterday: today.AddDate(0, 0, -1), Today: today})
	if err != nil {
		return err
	}
	var counts []string
	if c.Waiting > 0 && may(rbac.PermPostsApprove) {
		counts = append(counts, say("waiting", map[string]any{"count": c.Waiting}))
	}
	if c.Failed > 0 {
		counts = append(counts, say("failed", map[string]any{"count": c.Failed}))
	}
	if c.Late > 0 {
		counts = append(counts, say("late", map[string]any{"count": c.Late}))
	}
	if len(counts) > 0 {
		section(counts...)
	}
	if may(rbac.PermSocialAccountsManage) {
		accounts, err := q.DigestReconnect(ctx, store.DigestReconnectParams{WorkspaceID: d.WorkspaceID, BrandIds: ids})
		if err != nil {
			return err
		}
		if len(accounts) > 0 {
			lines := []string{say("reconnect", map[string]any{"count": len(accounts)})}
			for _, a := range accounts {
				lines = append(lines, "• "+names[a.BrandID]+" · "+a.DisplayName)
			}
			section(lines...)
		}
	}
	since := now.Add(-24 * time.Hour)
	last, err := q.DigestLastSent(ctx, store.DigestLastSentParams{WorkspaceID: d.WorkspaceID, UserID: d.UserID})
	first := db.IsNotFound(err)
	if err != nil && !first {
		return err
	}
	if !first && last.After(now.Add(-7*24*time.Hour)) {
		since = last
	}
	notices, err := q.DigestNotices(ctx, store.DigestNoticesParams{WorkspaceID: d.WorkspaceID, UserID: d.UserID, Since: since, BrandIds: ids})
	if err != nil {
		return err
	}
	if len(notices) > 0 {
		lines := []string{say("notices", map[string]any{"count": notices[0].Total})}
		for _, x := range notices {
			title, _ := localized(store.Notification{Title: x.Title, Body: x.Body, Data: x.Data}, lang, d.Timezone)
			lines = append(lines, "• "+clip(title, 120))
		}
		if more := notices[0].Total - int64(len(notices)); more > 0 {
			lines = append(lines, say("more", map[string]any{"count": more}))
		}
		section(lines...)
	}
	if c.PublishedYesterday > 0 || c.FailedYesterday > 0 {
		section(say("yesterday", map[string]any{"published": c.PublishedYesterday, "failed": c.FailedYesterday}))
	}
	if len(sections) == 0 {
		return nil
	}

	token, err := n.unsubscribeToken(d.WorkspaceID, d.UserID)
	if err != nil {
		return err
	}
	stop := n.AppURL + "/unsubscribe?t=" + token
	if first {
		sections = append([]string{say("first", map[string]any{"workspace": d.WorkspaceName})}, sections...)
	}
	sections = append(sections, say("open", map[string]any{"link": n.AppURL + "/dashboard"}), say("unsubscribe", map[string]any{"link": stop}))
	subject := say("subject", map[string]any{"workspace": d.WorkspaceName})
	subject = strings.NewReplacer("\r", " ", "\n", " ").Replace("[" + branding.Name() + "] " + subject)
	ws := d.WorkspaceID
	if err := outbox.EnqueueEmail(ctx, q, n.Keys, &ws, mail.Message{To: d.Email, Subject: subject, Body: strings.Join(sections, "\n\n"),
		Headers: map[string]string{"List-Unsubscribe": "<" + n.AppURL + "/api/v1/unsubscribe?t=" + token + ">", "List-Unsubscribe-Post": "List-Unsubscribe=One-Click"}}); err != nil {
		return err
	}
	return q.DigestSent(ctx, store.DigestSentParams{WorkspaceID: d.WorkspaceID, UserID: d.UserID, LocalDate: day})
}

// unsubscribeToken is sealed with the installation's key for this purpose only: it can switch off one digest and
// nothing else, and cannot be forged or altered.
func (n *Notifier) unsubscribeToken(workspaceID, userID uuid.UUID) (string, error) {
	sealed, err := n.Keys.Encrypt(append(workspaceID[:], userID[:]...), unsubscribeAAD)
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString([]byte(sealed)), nil
}

func (n *Notifier) openToken(token string) (workspaceID, userID uuid.UUID, ok bool) {
	sealed, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || n.Keys == nil {
		return workspaceID, userID, false
	}
	plain, err := n.Keys.Decrypt(string(sealed), unsubscribeAAD)
	if err != nil || len(plain) != 32 {
		return workspaceID, userID, false
	}
	return uuid.UUID(plain[:16]), uuid.UUID(plain[16:]), true
}

// PublicRoutes mounts the one thing that works without signing in: switching the digest off with its token. There is
// no GET: mail scanners follow links, and following one must change nothing.
func (n *Notifier) PublicRoutes(r chi.Router) {
	r.Post("/api/v1/unsubscribe", httpx.Handle(n.handleUnsubscribe))
}

func (n *Notifier) handleUnsubscribe(w http.ResponseWriter, r *http.Request) error {
	// A mail client posts a form to the address of the List-Unsubscribe header (RFC 8058); the web page posts JSON.
	token := r.URL.Query().Get("t")
	if token == "" && strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		var req struct {
			Token string `json:"token"`
		}
		if err := httpx.DecodeJSON(w, r, &req); err != nil {
			return err
		}
		token = req.Token
	}
	if unescaped, err := url.QueryUnescape(token); err == nil {
		token = unescaped
	}
	invalid := &httpx.Error{Status: http.StatusNotFound, Code: "invalid_token", Message: "this link is not valid"}
	workspaceID, userID, ok := n.openToken(token)
	if !ok {
		return invalid
	}
	ctx := r.Context()
	var name string
	err := db.InTx(ctx, n.Pool, func(q *store.Queries) error {
		ws, err := q.GetWorkspace(ctx, workspaceID)
		if db.IsNotFound(err) {
			return invalid
		}
		if err != nil {
			return err
		}
		name = ws.Name
		hour := int16(DefaultDigestHour)
		if s, err := q.DigestSettingsGet(ctx, store.DigestSettingsGetParams{WorkspaceID: workspaceID, UserID: userID}); err == nil {
			hour = s.Hour
		} else if !db.IsNotFound(err) {
			return err
		}
		err = q.DigestSettingsSet(ctx, store.DigestSettingsSetParams{WorkspaceID: workspaceID, UserID: userID, Enabled: false, Hour: hour})
		if db.IsForeignKeyViolation(err) { // no longer a member: there is nothing left to switch off
			return invalid
		}
		return err
	})
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, map[string]string{"workspace_name": name})
	return nil
}
