// Package notify creates in-app notifications (and optional e-mails for critical ones) for workspace members, and
// serves the user-scoped notification inbox. Producers call the Notifier inside their own transaction so a
// notification exists exactly when the change that caused it was committed.
package notify

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kittithon-p/dream-social/internal/identity"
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
}

// Send creates one row per distinct recipient (skipping exclude) and queues e-mails for critical messages.
func (n *Notifier) Send(ctx context.Context, q *store.Queries, m Message, recipients []uuid.UUID, exclude ...uuid.UUID) (int, error) {
	if m.Severity == "" {
		m.Severity = SeverityInfo
	}
	data, err := json.Marshal(m.Data)
	if err != nil || m.Data == nil {
		data = []byte("{}")
	}
	var link *string
	if strings.HasPrefix(m.LinkPath, "/") && !strings.HasPrefix(m.LinkPath, "//") {
		link = &m.LinkPath
	}
	seen := map[uuid.UUID]bool{}
	sent := 0
	for _, u := range recipients {
		if u == uuid.Nil || seen[u] || slices.Contains(exclude, u) {
			continue
		}
		seen[u] = true
		row, err := q.CreateNotificationReturning(ctx, store.CreateNotificationReturningParams{WorkspaceID: m.WorkspaceID, UserID: u, BrandID: m.BrandID, Type: m.Type,
			Severity: m.Severity, Title: clip(m.Title, 200), Body: clip(m.Body, 2000), LinkPath: link, Data: data})
		if err != nil {
			return sent, fmt.Errorf("notify: create: %w", err)
		}
		sent++
		if m.Severity == SeverityCritical && n.EmailCritical && n.Keys != nil {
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
	body := m.Body
	if m.LinkPath != "" && n.AppURL != "" {
		body += "\n\n" + n.AppURL + m.LinkPath
	}
	ws := m.WorkspaceID
	if err := outbox.EnqueueEmail(ctx, q, n.Keys, &ws, mail.Message{To: u.Email, Subject: "[Dream Social] " + m.Title, Body: body}); err != nil {
		return err
	}
	return q.MarkNotificationEmailed(ctx, row.ID)
}

// Members returns active members holding perm with access to brandID.
func Members(ctx context.Context, q *store.Queries, workspaceID, brandID uuid.UUID, perm string) ([]uuid.UUID, error) {
	return q.MembersWithPermission(ctx, store.MembersWithPermissionParams{WorkspaceID: workspaceID, PermissionKey: perm, BrandID: brandID})
}

func postLink(postID uuid.UUID) string { return "/posts/" + postID.String() }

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
	return n.Send(ctx, q, Message{WorkspaceID: workspaceID, BrandID: &b, Type: TypeApprovalRequested, Severity: SeverityWarning,
		Title: "มีโพสต์รออนุมัติ: " + titleOr(title), Body: "โพสต์ \"" + titleOr(title) + "\" ถูกส่งมาให้ตรวจและอนุมัติ", LinkPath: postLink(postID),
		Data: map[string]any{"post_id": postID}}, users, exclude...)
}

// ApprovalDecided tells the submitter (and post creator) about a decision: approved, rejected, changes_requested,
// revoked or auto_approved.
func (n *Notifier) ApprovalDecided(ctx context.Context, q *store.Queries, workspaceID, brandID, postID uuid.UUID, title, decision, comment string, recipients []uuid.UUID, actor *uuid.UUID) (int, error) {
	th := map[string]string{"approved": "อนุมัติแล้ว", "rejected": "ถูกปฏิเสธ", "changes_requested": "ขอให้แก้ไข", "revoked": "ถูกถอนการอนุมัติ", "auto_approved": "อนุมัติอัตโนมัติ"}[decision]
	if th == "" {
		th = decision
	}
	sev := SeverityInfo
	if decision == "rejected" || decision == "changes_requested" || decision == "revoked" {
		sev = SeverityWarning
	}
	body := "โพสต์ \"" + titleOr(title) + "\" " + th
	if comment != "" {
		body += "\nความเห็น: " + comment
	}
	var exclude []uuid.UUID
	if actor != nil {
		exclude = append(exclude, *actor)
	}
	b := brandID
	return n.Send(ctx, q, Message{WorkspaceID: workspaceID, BrandID: &b, Type: TypeApprovalDecided, Severity: sev, Title: "ผลการอนุมัติ: " + th, Body: body,
		LinkPath: postLink(postID), Data: map[string]any{"post_id": postID, "decision": decision}}, recipients, exclude...)
}

// PublishResult implements the publishing engine's Notifier interface. status is PUBLISHED, PARTIALLY_PUBLISHED,
// FAILED or UNKNOWN; detail is a Thai message. Failures go to everyone who can schedule posts in the brand (critical,
// e-mailed when enabled); successes only to the post's creator.
func (n *Notifier) PublishResult(ctx context.Context, q *store.Queries, workspaceID, brandID, postID, targetID uuid.UUID, status, detail string) error {
	post, err := q.GetPost(ctx, store.GetPostParams{WorkspaceID: workspaceID, ID: postID})
	if err != nil {
		return err
	}
	var creator []uuid.UUID
	if post.CreatedByUserID != nil {
		creator = append(creator, *post.CreatedByUserID)
	}
	b := brandID
	m := Message{WorkspaceID: workspaceID, BrandID: &b, LinkPath: postLink(postID), Body: detail,
		Data: map[string]any{"post_id": postID, "target_id": targetID, "status": status}}
	recipients := creator
	switch status {
	case "PUBLISHED":
		m.Type, m.Severity, m.Title = TypePostPublished, SeverityInfo, "เผยแพร่สำเร็จ: "+titleOr(post.Title)
	case "PARTIALLY_PUBLISHED":
		m.Type, m.Severity, m.Title = TypePostFailed, SeverityWarning, "เผยแพร่ได้บางบัญชี: "+titleOr(post.Title)
	case "FAILED":
		m.Type, m.Severity, m.Title = TypePostFailed, SeverityCritical, "เผยแพร่ไม่สำเร็จ: "+titleOr(post.Title)
	case "UNKNOWN":
		m.Type, m.Severity, m.Title = TypePostUnknown, SeverityCritical, "ไม่ทราบผลการเผยแพร่ (ต้องตรวจสอบ): "+titleOr(post.Title)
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
	if m.Body == "" {
		m.Body = m.Title
	}
	_, err = n.Send(ctx, q, m, recipients)
	return err
}

// FormatDateTime writes t for one reader: in their time zone (UTC when unknown), with the Buddhist year in Thai only.
func FormatDateTime(t time.Time, zone, locale string) string {
	loc, err := time.LoadLocation(zone)
	if err != nil || zone == "" || zone == "Local" {
		loc = time.UTC
	}
	l := t.In(loc)
	if locale == "th" {
		return fmt.Sprintf("%02d/%02d/%d %02d:%02d น. (%s)", l.Day(), int(l.Month()), l.Year()+543, l.Hour(), l.Minute(), loc)
	}
	return l.Format("2 Jan 2006 15:04") + " (" + loc.String() + ")"
}

// ExpiryDate identifies the day of an expiry, whoever reads about it.
func ExpiryDate(t time.Time) string { return t.UTC().Format(time.DateOnly) }

// TokenExpiring warns account managers of the brand that a connection must be reconnected before expiresAt, each in
// their own language and time zone.
func (n *Notifier) TokenExpiring(ctx context.Context, q *store.Queries, workspaceID, brandID, accountID uuid.UUID, accountName, provider string, expiresAt time.Time, daysBefore int) (int, error) {
	users, err := Members(ctx, q, workspaceID, brandID, rbac.PermSocialAccountsManage)
	if err != nil {
		return 0, err
	}
	b := brandID
	sent := 0
	for _, id := range users {
		u, err := q.GetUserByID(ctx, id)
		if err != nil {
			return sent, err
		}
		when := FormatDateTime(expiresAt, u.Timezone, u.Locale)
		title := "The connection of " + accountName + " is about to expire"
		body := "Access to " + accountName + " (" + provider + ") expires on " + when + ". Please reconnect the account."
		if u.Locale == "th" {
			title = "การเชื่อมต่อ " + accountName + " ใกล้หมดอายุ"
			body = "สิทธิ์เข้าถึงบัญชี " + accountName + " (" + provider + ") จะหมดอายุ " + when + " กรุณาเชื่อมต่อใหม่"
		}
		k, err := n.Send(ctx, q, Message{WorkspaceID: workspaceID, BrandID: &b, Type: TypeTokenExpiring, Severity: SeverityCritical, Title: title, Body: body,
			LinkPath: "/social-accounts/" + accountID.String(), Data: map[string]any{"social_account_id": accountID, "expires_at": expiresAt,
				"expiry_date": ExpiryDate(expiresAt), "days_before": daysBefore}}, []uuid.UUID{id})
		sent += k
		if err != nil {
			return sent, err
		}
	}
	return sent, nil
}

// AccountDisconnected tells account managers that an account needs to be reconnected.
func (n *Notifier) AccountDisconnected(ctx context.Context, q *store.Queries, workspaceID, brandID, accountID uuid.UUID, accountName, reason string) (int, error) {
	users, err := Members(ctx, q, workspaceID, brandID, rbac.PermSocialAccountsManage)
	if err != nil {
		return 0, err
	}
	b := brandID
	return n.Send(ctx, q, Message{WorkspaceID: workspaceID, BrandID: &b, Type: TypeAccountDisconnected, Severity: SeverityCritical,
		Title: "ต้องเชื่อมต่อบัญชี " + accountName + " ใหม่", Body: reason, LinkPath: "/social-accounts/" + accountID.String(),
		Data: map[string]any{"social_account_id": accountID}}, users)
}

func titleOr(t string) string {
	if strings.TrimSpace(t) == "" {
		return "(ไม่มีชื่อ)"
	}
	return t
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
}

// DTO is the API view of a notification.
type DTO struct {
	ID        uuid.UUID       `json:"id"`
	BrandID   *uuid.UUID      `json:"brand_id"`
	Type      string          `json:"type"`
	Severity  string          `json:"severity"`
	Title     string          `json:"title"`
	Body      string          `json:"body"`
	LinkPath  *string         `json:"link_path"`
	Data      json.RawMessage `json:"data"`
	ReadAt    *time.Time      `json:"read_at"`
	CreatedAt time.Time       `json:"created_at"`
}

func (n *Notifier) handleList(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	p := identity.PrincipalFrom(ctx)
	unread := r.URL.Query().Get("unread") == "true"
	q := store.New(n.Pool)
	rows, err := q.ListNotifications(ctx, store.ListNotificationsParams{WorkspaceID: a.WorkspaceID, UserID: p.UserID, UnreadOnly: unread})
	if err != nil {
		return err
	}
	out := make([]DTO, 0, len(rows))
	unreadCount := 0
	for _, x := range rows {
		if x.BrandID != nil && !a.CanAccessBrand(*x.BrandID) {
			continue // brand access may have been narrowed since the notification was created
		}
		if x.ReadAt == nil {
			unreadCount++
		}
		out = append(out, DTO{ID: x.ID, BrandID: x.BrandID, Type: x.Type, Severity: x.Severity, Title: x.Title, Body: x.Body, LinkPath: x.LinkPath, Data: x.Data,
			ReadAt: x.ReadAt, CreatedAt: x.CreatedAt})
	}
	total, err := q.CountUnreadNotifications(ctx, store.CountUnreadNotificationsParams{WorkspaceID: a.WorkspaceID, UserID: p.UserID})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"data": out, "unread_count": max(total, int64(unreadCount))})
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
