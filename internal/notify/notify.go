// Package notify creates in-app notifications (and optional e-mails for critical ones) for workspace members, and
// serves the user-scoped notification inbox. Producers call the Notifier inside their own transaction so a
// notification exists exactly when the change that caused it was committed.
package notify

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kittithon-p/dream-social/internal/branding"
	"github.com/kittithon-p/dream-social/internal/identity"
	"github.com/kittithon-p/dream-social/internal/locales"
	"github.com/kittithon-p/dream-social/internal/outbox"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/platform/mail"
	"github.com/kittithon-p/dream-social/internal/platform/security"
	"github.com/kittithon-p/dream-social/internal/rbac"
	"github.com/kittithon-p/dream-social/internal/store"
	"github.com/kittithon-p/dream-social/internal/workspace"
)

// Notification types (CHECK constraint of notifications.type).
const (
	TypeApprovalRequested   = "approval_requested"
	TypeApprovalDecided     = "approval_decided"
	TypePostPublished       = "post_published"
	TypePostFailed          = "post_failed"
	TypePostUnknown         = "post_unknown"
	TypeTokenExpiring       = "token_expiring" //nolint:gosec // G101: notification type name, not a credential
	TypeAccountDisconnected = "account_disconnected"
)

// Severities.
const (
	SeverityInfo     = "info"
	SeverityWarning  = "warning"
	SeverityCritical = "critical"
)

// Notifier creates notifications. EmailCritical additionally queues an e-mail (outbox email.send, encrypted) for
// critical notifications; it needs Keys.
type Notifier struct {
	Pool          *pgxpool.Pool
	Keys          *security.Keyring
	AppURL        string
	EmailCritical bool
}

// New returns a Notifier.
func New(pool *pgxpool.Pool, keys *security.Keyring, appURL string, emailCritical bool) *Notifier {
	return &Notifier{Pool: pool, Keys: keys, AppURL: strings.TrimRight(appURL, "/"), EmailCritical: emailCritical}
}

// Message is one notification addressed to a set of users.
type Message struct {
	WorkspaceID uuid.UUID
	BrandID     *uuid.UUID
	Type        string
	Severity    string
	Title       string
	Body        string
	LinkPath    string
	Data        map[string]any
	// Code and Params name a catalogue message (notify.<code>.title/body). It is rendered again for every reader in
	// their language; Title and Body are stored in English for anything that cannot render it. Codes and parameter
	// names are stored data: add new ones, never rename or change their meaning.
	Code   string
	Params map[string]any
}

// Send creates one row per distinct recipient (skipping exclude) and queues e-mails for critical messages. A recipient
// who is no longer an active member with access to the brand is skipped: what is being decided or reported must not fail
// because somebody has left, and nobody outside may read about it.
func (n *Notifier) Send(ctx context.Context, q *store.Queries, m Message, recipients []uuid.UUID, exclude ...uuid.UUID) (int, error) {
	if m.Severity == "" {
		m.Severity = SeverityInfo
	}
	if m.Code != "" {
		if title, body, ok := render(m.Code, m.Params, locales.Default, "UTC"); ok {
			m.Title, m.Body = title, body
		} else if m.Title == "" {
			slog.WarnContext(ctx, "notification code does not render", "code", m.Code)
			m.Title = m.Code
		}
		if m.Data == nil {
			m.Data = map[string]any{}
		}
		m.Data["code"], m.Data["params"] = m.Code, m.Params
	}
	data, err := json.Marshal(m.Data)
	if err != nil || m.Data == nil {
		data = []byte("{}")
	}
	var link *string
	if strings.HasPrefix(m.LinkPath, "/") && !strings.HasPrefix(m.LinkPath, "//") {
		link = &m.LinkPath
	}
	var here []uuid.UUID
	if len(recipients) > 0 {
		if here, err = q.NotifiableMembers(ctx, store.NotifiableMembersParams{WorkspaceID: m.WorkspaceID, UserIds: recipients, BrandID: m.BrandID}); err != nil {
			return 0, fmt.Errorf("notify: recipients: %w", err)
		}
	}
	seen := map[uuid.UUID]bool{}
	sent := 0
	for _, u := range recipients {
		if seen[u] || slices.Contains(exclude, u) || !slices.Contains(here, u) {
			continue
		}
		seen[u] = true
		kind := KindOf(m.Code, m.Type)
		pref, chosen, err := preference(ctx, q, m.WorkspaceID, u, kind)
		if err != nil {
			return sent, fmt.Errorf("notify: preferences: %w", err)
		}
		row, err := q.CreateNotificationReturning(ctx, store.CreateNotificationReturningParams{WorkspaceID: m.WorkspaceID, UserID: u, BrandID: m.BrandID, Type: m.Type,
			Severity: m.Severity, Title: clip(m.Title, 200), Body: clip(m.Body, 2000), LinkPath: link, Data: data})
		if err != nil {
			return sent, fmt.Errorf("notify: create: %w", err)
		}
		sent++
		// The row is kept even when the person does not want to see it: producers count rows to tell only once.
		if err := q.NotificationSetKind(ctx, store.NotificationSetKindParams{Kind: kind, Channels: pref.channels(), ID: row.ID}); err != nil {
			return sent, fmt.Errorf("notify: create: %w", err)
		}
		// Something critical is mailed at once unless the person has said otherwise for its kind.
		urgent := pref.Email == EmailNow || (!chosen && m.Severity == SeverityCritical)
		if urgent && n.EmailCritical && n.Keys != nil {
			if err := n.email(ctx, q, row, m); err != nil {
				return sent, err
			}
		}
	}
	return sent, nil
}

func (n *Notifier) email(ctx context.Context, q *store.Queries, row store.Notification, m Message) error {
	u, err := q.GetUserByID(ctx, row.UserID)
	if err != nil {
		return err
	}
	subject, body := m.Title, m.Body
	if m.Code != "" {
		if title, text, ok := render(m.Code, m.Params, u.Locale, u.Timezone); ok {
			subject, body = title, text
		}
	}
	subject = strings.NewReplacer("\r", " ", "\n", " ").Replace(subject)
	if m.LinkPath != "" && n.AppURL != "" {
		body += "\n\n" + n.AppURL + m.LinkPath
	}
	ws := m.WorkspaceID
	if err := outbox.EnqueueEmail(ctx, q, n.Keys, &ws, mail.Message{To: u.Email, Subject: "[" + branding.Name() + "] " + subject, Body: body}); err != nil {
		return err
	}
	return q.MarkNotificationEmailed(ctx, row.ID)
}

// Members returns active members holding perm with access to brandID.
func Members(ctx context.Context, q *store.Queries, workspaceID, brandID uuid.UUID, perm string) ([]uuid.UUID, error) {
	return q.MembersWithPermission(ctx, store.MembersWithPermissionParams{WorkspaceID: workspaceID, PermissionKey: perm, BrandID: brandID})
}

func postLink(postID uuid.UUID) string { return "/posts/" + postID.String() }

// render writes the title and body of a catalogue message for one reader.
func render(code string, params map[string]any, locale, zone string) (title, body string, ok bool) {
	p := maps.Clone(params)
	if reason, _ := p["detail_code"].(string); reason != "" {
		detailParams, _ := p["detail_params"].(map[string]any)
		if text, found := locales.Text(locale, "statusReasons", reason, detailParams, zone); found {
			p["detail"] = text
		}
	}
	if list, has := p["notes"]; has { // codes of notify.note.<code>, one line each
		var codes []string
		switch x := list.(type) {
		case []string:
			codes = x
		case []any:
			for _, v := range x {
				if code, ok := v.(string); ok {
					codes = append(codes, code)
				}
			}
		}
		lines := make([]string, 0, len(codes))
		for _, code := range codes {
			line, found := locales.T(locale, "notify.note."+code, p, zone)
			if !found {
				return "", "", false
			}
			lines = append(lines, line)
		}
		p["notes"] = strings.Join(lines, "\n")
	}
	if v, has := p["title"]; has && v == "" {
		p["title"], _ = locales.T(locale, "notify.untitled", nil, "")
	}
	title, ok = locales.T(locale, "notify."+code+".title", p, zone)
	if !ok {
		return "", "", false
	}
	if body, ok = locales.T(locale, "notify."+code+".body", p, zone); !ok {
		return "", "", false
	}
	if body == "" {
		body = title
	}
	if comment, _ := p["comment"].(string); comment != "" {
		if line, found := locales.T(locale, "notify.approval_decided.comment", p, zone); found {
			body += "\n" + line
		}
	}
	return title, body, true
}

// ApprovalRequested notifies every reviewer of the brand (posts.approve) except the submitter.
func (n *Notifier) ApprovalRequested(ctx context.Context, q *store.Queries, workspaceID, brandID, postID uuid.UUID, title string, submitter *uuid.UUID) (int, error) {
	users, err := Members(ctx, q, workspaceID, brandID, rbac.PermPostsApprove)
	if err != nil {
		return 0, err
	}
	var exclude []uuid.UUID
	if submitter != nil {
		exclude = append(exclude, *submitter)
	}
	b := brandID
	return n.Send(ctx, q, Message{WorkspaceID: workspaceID, BrandID: &b, Type: TypeApprovalRequested, Severity: SeverityWarning, LinkPath: postLink(postID),
		Code: "approval_requested", Params: map[string]any{"title": strings.TrimSpace(title)}, Data: map[string]any{"post_id": postID}}, users, exclude...)
}

// ApprovalDecided tells the submitter (and post creator) about a decision: approved, rejected, changes_requested,
// revoked, auto_approved or released (published by somebody who needs no approval).
func (n *Notifier) ApprovalDecided(ctx context.Context, q *store.Queries, workspaceID, brandID, postID uuid.UUID, title, decision, comment string, recipients []uuid.UUID, actor *uuid.UUID) (int, error) {
	sev := SeverityInfo
	if decision == "rejected" || decision == "changes_requested" || decision == "revoked" {
		sev = SeverityWarning
	}
	var exclude []uuid.UUID
	if actor != nil {
		exclude = append(exclude, *actor)
	}
	b := brandID
	return n.Send(ctx, q, Message{WorkspaceID: workspaceID, BrandID: &b, Type: TypeApprovalDecided, Severity: sev, LinkPath: postLink(postID),
		Code: "approval_decided." + decision, Params: map[string]any{"title": strings.TrimSpace(title), "comment": comment},
		Data: map[string]any{"post_id": postID, "decision": decision}}, recipients, exclude...)
}

// PublishResult implements the publishing engine's Notifier interface. status is PUBLISHED, PARTIALLY_PUBLISHED,
// FAILED or UNKNOWN; detail is the reason in English or in a platform's own words, detailCode and detailParams its
// statusReasons code when it has one. Failures go to everyone who can schedule posts in the brand
// (critical, e-mailed when enabled); successes only to the post's creator.
func (n *Notifier) PublishResult(ctx context.Context, q *store.Queries, workspaceID, brandID, postID, targetID uuid.UUID, status, detail, detailCode string, detailParams map[string]any) error {
	post, err := q.GetPost(ctx, store.GetPostParams{WorkspaceID: workspaceID, ID: postID})
	if err != nil {
		return err
	}
	var creator []uuid.UUID
	if post.CreatedByUserID != nil {
		creator = append(creator, *post.CreatedByUserID)
	}
	b := brandID
	params := map[string]any{"title": strings.TrimSpace(post.Title), "detail": detail}
	if detailCode != "" {
		params["detail_code"], params["detail_params"] = detailCode, detailParams
	}
	m := Message{WorkspaceID: workspaceID, BrandID: &b, LinkPath: postLink(postID), Params: params,
		Data: map[string]any{"post_id": postID, "target_id": targetID, "status": status}}
	recipients := creator
	switch status {
	case "PUBLISHED":
		m.Type, m.Severity, m.Code = TypePostPublished, SeverityInfo, "post_published"
	case "PARTIALLY_PUBLISHED":
		m.Type, m.Severity, m.Code = TypePostFailed, SeverityWarning, "post_partial"
	case "FAILED":
		m.Type, m.Severity, m.Code = TypePostFailed, SeverityCritical, "post_failed"
	case "UNKNOWN":
		m.Type, m.Severity, m.Code = TypePostUnknown, SeverityCritical, "post_unknown"
	default:
		return nil
	}
	if status != "PUBLISHED" {
		others, err := Members(ctx, q, workspaceID, brandID, rbac.PermPostsSchedule)
		if err != nil {
			return err
		}
		recipients = append(recipients, others...)
	}
	_, err = n.Send(ctx, q, m, recipients)
	return err
}

// ExpiryDate identifies the day of an expiry, whoever reads about it.
func ExpiryDate(t time.Time) string { return t.UTC().Format(time.DateOnly) }

// TokenExpiring warns account managers of the brand that a connection must be reconnected before expiresAt.
func (n *Notifier) TokenExpiring(ctx context.Context, q *store.Queries, workspaceID, brandID, accountID uuid.UUID, accountName, provider string, expiresAt time.Time, daysBefore int) (int, error) {
	users, err := Members(ctx, q, workspaceID, brandID, rbac.PermSocialAccountsManage)
	if err != nil {
		return 0, err
	}
	b := brandID
	return n.Send(ctx, q, Message{WorkspaceID: workspaceID, BrandID: &b, Type: TypeTokenExpiring, Severity: SeverityCritical,
		LinkPath: "/social-accounts/" + accountID.String(), Code: "token_expiring",
		Params: map[string]any{"account": accountName, "provider": provider, "at": expiresAt.UTC().Format(time.RFC3339)},
		Data:   map[string]any{"social_account_id": accountID, "expires_at": expiresAt, "expiry_date": ExpiryDate(expiresAt), "days_before": daysBefore}}, users)
}

// AccountDisconnected tells account managers that an account needs to be reconnected. reason is kept in the data; the
// text is the same for every cause.
func (n *Notifier) AccountDisconnected(ctx context.Context, q *store.Queries, workspaceID, brandID, accountID uuid.UUID, accountName, reason string) (int, error) {
	users, err := Members(ctx, q, workspaceID, brandID, rbac.PermSocialAccountsManage)
	if err != nil {
		return 0, err
	}
	b := brandID
	return n.Send(ctx, q, Message{WorkspaceID: workspaceID, BrandID: &b, Type: TypeAccountDisconnected, Severity: SeverityCritical,
		LinkPath: "/social-accounts/" + accountID.String(), Code: "account_disconnected", Params: map[string]any{"account": accountName},
		Data: map[string]any{"social_account_id": accountID, "reason": reason}}, users)
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

// Routes mounts GET /notifications and POST /notifications/read (workspace-scoped, per signed-in user).
func (n *Notifier) Routes(r chi.Router) {
	r.With(workspace.Require(rbac.PermWorkspaceRead)).Get("/notifications", httpx.Handle(n.handleList))
	r.With(workspace.Require(rbac.PermWorkspaceRead)).Post("/notifications/read", httpx.Handle(n.handleRead))
	r.With(workspace.RequireSession, workspace.Require(rbac.PermWorkspaceRead)).Get("/notification-preferences", httpx.Handle(n.handlePreferences))
	r.With(workspace.RequireSession, workspace.Require(rbac.PermWorkspaceRead)).Put("/notification-preferences", httpx.Handle(n.handleSetPreferences))
}

// DTO is the API view of a notification.
type DTO struct {
	ID        uuid.UUID       `json:"id"`
	BrandID   *uuid.UUID      `json:"brand_id"`
	Type      string          `json:"type"`
	Kind      string          `json:"kind"`
	Severity  string          `json:"severity"`
	Title     string          `json:"title"`
	Body      string          `json:"body"`
	LinkPath  *string         `json:"link_path"`
	Data      json.RawMessage `json:"data"`
	ReadAt    *time.Time      `json:"read_at"`
	CreatedAt time.Time       `json:"created_at"`
}

// localized renders a stored notification in the reader's language; rows without a code (and codes or parameters this
// version cannot render) show the stored text.
func localized(x store.Notification, locale, zone string) (title, body string) {
	var data struct {
		Code   string         `json:"code"`
		Params map[string]any `json:"params"`
	}
	if json.Unmarshal(x.Data, &data) == nil && data.Code != "" {
		if t, b, ok := render(data.Code, data.Params, locale, zone); ok {
			return t, b
		}
	}
	return x.Title, x.Body
}

// handleList is a page of the person's notices, newest first. Notices of brands the person cannot see (any more) are
// left out by the query, so that pages stay full.
func (n *Notifier) handleList(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	p := identity.PrincipalFrom(ctx)
	query := r.URL.Query()
	arg := store.NotificationPageParams{WorkspaceID: a.WorkspaceID, UserID: p.UserID, UnreadOnly: query.Get("unread") == "true", AllBrands: a.AllBrands, BrandIds: a.BrandIDs, RowLimit: 30}
	v := httpx.Validation{}
	if kind := query.Get("kind"); kind != "" {
		_, ok := kindByName(kind)
		v.Check(ok, "kind", "unknown kind")
		arg.Kind = &kind
	}
	id := func(name string) *uuid.UUID {
		raw := query.Get(name)
		if raw == "" {
			return nil
		}
		u, err := uuid.Parse(raw)
		v.Check(err == nil, name, "not an id")
		return &u
	}
	arg.BrandID, arg.Before = id("brand_id"), id("before")
	if raw := query.Get("limit"); raw != "" {
		l, err := strconv.Atoi(raw)
		v.Check(err == nil && l >= 1 && l <= 100, "limit", "must be 1-100")
		arg.RowLimit = int32(l) //nolint:gosec // G115: checked
	}
	if err := v.Err(); err != nil {
		return err
	}
	limit := int(arg.RowLimit)
	arg.RowLimit++ // one more tells whether there is a next page
	q := store.New(n.Pool)
	rows, err := q.NotificationPage(ctx, arg)
	if err != nil {
		return err
	}
	var next *uuid.UUID
	if len(rows) > limit {
		rows = rows[:limit]
		next = &rows[limit-1].ID
	}
	out := make([]DTO, 0, len(rows))
	for _, x := range rows {
		title, body := localized(x, p.Locale, p.Timezone)
		out = append(out, DTO{ID: x.ID, BrandID: x.BrandID, Type: x.Type, Kind: x.Kind, Severity: x.Severity, Title: title, Body: body, LinkPath: x.LinkPath, Data: x.Data,
			ReadAt: x.ReadAt, CreatedAt: x.CreatedAt})
	}
	unread, err := q.NotificationUnreadVisible(ctx, store.NotificationUnreadVisibleParams{WorkspaceID: a.WorkspaceID, UserID: p.UserID, AllBrands: a.AllBrands, BrandIds: a.BrandIDs})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"data": out, "unread_count": unread, "next_cursor": next})
	return nil
}

type readRequest struct {
	IDs []uuid.UUID `json:"ids"` // empty or absent = mark all read
}

func (n *Notifier) handleRead(w http.ResponseWriter, r *http.Request) error {
	var req readRequest
	if r.ContentLength != 0 {
		if err := httpx.DecodeJSON(w, r, &req); err != nil {
			return err
		}
	}
	if len(req.IDs) > 500 {
		return httpx.Validation{"ids": "at most 500 ids"}.Err()
	}
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	p := identity.PrincipalFrom(ctx)
	arg := store.MarkNotificationsReadParams{WorkspaceID: a.WorkspaceID, UserID: p.UserID}
	if len(req.IDs) > 0 {
		arg.Ids = req.IDs
	}
	n2, err := store.New(n.Pool).MarkNotificationsRead(ctx, arg)
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, map[string]any{"marked": n2})
	return nil
}
