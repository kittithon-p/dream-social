package automation

// Inbound webhooks of rules with trigger webhook_received. The signature is the authentication.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/audit"
	"github.com/kittithon-p/dream-social/internal/integrations"
	"github.com/kittithon-p/dream-social/internal/outbox"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/platform/idempotency"
	"github.com/kittithon-p/dream-social/internal/platform/security"
	"github.com/kittithon-p/dream-social/internal/store"
)

// TopicFire runs one rule for one received event.
const TopicFire = "automation.fire"

const maxInboundBody = 1 << 20

// Payload is what a received webhook may say. Every value is text from outside: a post made from it is always reviewed
// by a person.
type Payload struct {
	Title string   `json:"title,omitempty"`
	Text  string   `json:"text,omitempty"`
	URL   string   `json:"url,omitempty"`
	Tags  []string `json:"tags,omitempty"`
}

type fireTask struct {
	AutomationID uuid.UUID `json:"automation_id"`
	Event        Event     `json:"event"`
}

// PublicRoutes mounts the unauthenticated receiver; put a per-IP rate limit in front of it.
func (s *Service) PublicRoutes(r chi.Router) {
	r.Post("/webhooks/automations/{automationID}", httpx.Handle(s.handleInbound))
}

func secretAAD(id uuid.UUID) string { return "automation:" + id.String() + ":webhook_secret" }

// previousSecretTTL is how long a replaced secret still works, as for the other webhooks.
const previousSecretTTL = 24 * time.Hour

// issueSecret stores a new secret for the rule and returns it; it is shown only this once. The secret it replaces keeps
// working for previousSecretTTL. Rotating twice ends a leaked one at once.
func (s *Service) issueSecret(ctx context.Context, q *store.Queries, a *store.Automation) (string, error) {
	secret := security.RandomToken(32)
	enc, err := s.Keys.Encrypt([]byte(secret), secretAAD(a.ID))
	if err != nil {
		return "", err
	}
	a.WebhookSecretEnc = &enc
	expires := s.Now().Add(previousSecretTTL)
	return secret, q.AutoSetWebhookSecret(ctx, store.AutoSetWebhookSecretParams{WebhookSecretEnc: &enc, PreviousExpiresAt: &expires, ID: a.ID})
}

// ensureSecret gives a webhook rule its first secret.
func (s *Service) ensureSecret(ctx context.Context, q *store.Queries, a *store.Automation) (string, error) {
	if a.TriggerType != TriggerWebhook || a.WebhookSecretEnc != nil {
		return "", nil
	}
	return s.issueSecret(ctx, q, a)
}

// handleRotateSecret replaces the secret; the old one works for another day.
func (s *Service) handleRotateSecret(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	var out DTO
	err := db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		x, err := s.load(r, q, true)
		if err != nil {
			return err
		}
		if x.TriggerType != TriggerWebhook {
			return httpx.Conflict("no_webhook", "this rule is not triggered by a webhook")
		}
		secret, err := s.issueSecret(ctx, q, &x)
		if err != nil {
			return err
		}
		out = toDTO(x)
		out.WebhookSecret = secret
		return record(ctx, q, r, x, "automation.rotate_secret")
	})
	if err != nil {
		return err
	}
	idempotency.MarkSensitive(w)
	httpx.Data(w, http.StatusOK, out)
	return nil
}

func (s *Service) handleInbound(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	id, err := uuid.Parse(chi.URLParam(r, "automationID"))
	if err != nil {
		return httpx.NotFound("webhook not found")
	}
	a, err := s.q().AutoGetByID(ctx, id)
	if db.IsNotFound(err) || (err == nil && (a.Status != "active" || a.TriggerType != TriggerWebhook || a.WebhookSecretEnc == nil)) {
		return httpx.NotFound("webhook not found")
	}
	if err != nil {
		return err
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxInboundBody))
	if err != nil {
		return &httpx.Error{Status: http.StatusRequestEntityTooLarge, Code: "payload_too_large", Message: "webhook body is larger than 1 MiB"}
	}
	accepted := []string{*a.WebhookSecretEnc}
	if a.WebhookSecretPrevEnc != nil && a.WebhookSecretPrevExpiresAt != nil && a.WebhookSecretPrevExpiresAt.After(s.Now()) {
		accepted = append(accepted, *a.WebhookSecretPrevEnc)
	}
	var stamp string
	for i, sealed := range accepted {
		secret, derr := s.Keys.Decrypt(sealed, secretAAD(a.ID))
		if derr != nil {
			if i == 0 {
				return derr
			}
			// An unreadable replaced secret must not turn every wrong signature into a server error.
			slog.WarnContext(ctx, "previous webhook secret cannot be read", "automation", a.ID, "err", derr)
			break
		}
		if stamp, err = integrations.VerifySignature(r.Header.Get("X-DS-Signature"), body, secret, s.Now()); err == nil {
			break
		}
	}
	if err != nil {
		return httpx.Unauthorized("invalid_signature", "webhook signature or timestamp is not valid")
	}
	var p Payload
	if err := json.Unmarshal(body, &p); err != nil {
		return httpx.Unprocessable("invalid_payload", "body must be a JSON object with title, text, url and tags")
	}
	// Zero bytes are dropped as for CMS webhooks: a correctly signed event is not lost over them.
	clean := func(v string, n int) string { return clip(strings.ReplaceAll(v, "\x00", ""), n) }
	p.Title, p.Text, p.URL = clean(p.Title, 500), clean(p.Text, 5000), clean(p.URL, 2000)
	if len(p.Tags) > 30 {
		p.Tags = p.Tags[:30]
	}
	for i := range p.Tags {
		p.Tags[i] = clean(p.Tags[i], 100)
	}
	// Only signed data makes the key, so a replay is the same event.
	sum := sha256.Sum256(append([]byte(stamp+"."), body...))
	ev := Event{WorkspaceID: a.WorkspaceID, BrandID: a.BrandID, Trigger: TriggerWebhook, Key: "webhook:" + hex.EncodeToString(sum[:]), Data: &p}
	err = db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		if _, err := outbox.Enqueue(ctx, q, &a.WorkspaceID, TopicFire, fireTask{AutomationID: a.ID, Event: ev}, time.Time{}); err != nil {
			return err
		}
		return audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &a.WorkspaceID, BrandID: &a.BrandID, Action: "automation.webhook_received",
			TargetType: "automation", TargetID: a.ID.String()})
	})
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, map[string]string{"status": "accepted"})
	return nil
}

func (s *Service) handleFire(ctx context.Context, ev store.OutboxEvent) error {
	var t fireTask
	if err := json.Unmarshal(ev.Payload, &t); err != nil {
		return err
	}
	a, err := s.q().AutoGet(ctx, store.AutoGetParams{WorkspaceID: t.Event.WorkspaceID, ID: t.AutomationID})
	if db.IsNotFound(err) || (err == nil && a.TriggerType != t.Event.Trigger) {
		return nil
	}
	if err != nil {
		return err
	}
	return s.Fire(ctx, a, t.Event)
}
