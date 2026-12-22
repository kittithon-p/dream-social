package integrations

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/audit"
	"github.com/kittithon-p/dream-social/internal/outbox"
	"github.com/kittithon-p/dream-social/internal/plans"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/store"
)

const maxWebhookBody = 1 << 20

var externalIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// webhookJob is what is kept of an accepted webhook. Ghost and WordPress content is fetched again from the CMS, so
// only the id is stored; generic sources have no API, their signed article is stored.
type webhookJob struct {
	Event      string     `json:"event"`
	ExternalID string     `json:"external_id,omitempty"`
	UpdatedAt  *time.Time `json:"updated_at,omitempty"`
	Article    *Incoming  `json:"article,omitempty"`
}

type ghostPost struct {
	ID        string     `json:"id"`
	UpdatedAt *time.Time `json:"updated_at"`
}

type genericPayload struct {
	Event   string `json:"event"`
	Article struct {
		ID          json.RawMessage `json:"id"`
		URL         string          `json:"url"`
		Title       string          `json:"title"`
		Excerpt     string          `json:"excerpt"`
		Body        string          `json:"body"`
		ImageURL    string          `json:"image_url"`
		Tags        []string        `json:"tags"`
		PublishedAt *time.Time      `json:"published_at"`
		UpdatedAt   *time.Time      `json:"updated_at"`
		ExpiresAt   *time.Time      `json:"expires_at"`
	} `json:"article"`
}

var genericStatus = map[string]string{"article.published": "published", "article.updated": "published",
	"article.unpublished": "unpublished", "article.deleted": "deleted"}

// PublicRoutes mounts the unauthenticated inbound webhook endpoint; the integration id selects the secret, and the
// signature is the authentication. The caller should put a per-IP rate limit in front of it.
func (s *Service) PublicRoutes(r chi.Router) {
	r.Post("/webhooks/inbound/{integrationID}", httpx.Handle(s.handleInbound))
}

func (s *Service) secrets(intg store.Integration) ([][]byte, error) {
	var out [][]byte
	prev := intg.WebhookSecretPrevEnc
	if intg.WebhookSecretPrevExpiresAt == nil || !s.now().Before(*intg.WebhookSecretPrevExpiresAt) {
		prev = nil
	}
	for _, enc := range []*string{intg.WebhookSecretEnc, prev} {
		if enc == nil {
			continue
		}
		b, err := s.Keys.Decrypt(*enc, webhookSecretAAD(intg.ID))
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, nil
}

func (s *Service) handleInbound(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	id, err := uuid.Parse(chi.URLParam(r, "integrationID"))
	if err != nil {
		return httpx.NotFound("webhook not found")
	}
	intg, err := s.q().IntgGetByID(ctx, id)
	if db.IsNotFound(err) || (err == nil && (intg.Status == "paused" || intg.WebhookSecretEnc == nil)) {
		return httpx.NotFound("webhook not found")
	}
	if err != nil {
		return err
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxWebhookBody))
	if err != nil {
		return &httpx.Error{Status: http.StatusRequestEntityTooLarge, Code: "payload_too_large", Message: "webhook body is larger than 1 MiB"}
	}
	secrets, err := s.secrets(intg)
	if err != nil {
		return err
	}
	var stamp string
	if intg.Type == TypeGhost {
		err = verifyGhost(r.Header.Get("X-Ghost-Signature"), body, secrets, s.now())
	} else {
		stamp, err = verifyGeneric(r.Header.Get("X-DS-Signature"), body, secrets, s.now())
	}
	if err != nil {
		if rerr := s.recordRejected(ctx, intg, body, err); rerr != nil {
			return rerr
		}
		return httpx.Unauthorized("invalid_signature", "webhook signature or timestamp is not valid")
	}
	job, dedupe, err := parseWebhook(intg.Type, body, stamp)
	if err != nil {
		return httpx.Unprocessable("invalid_payload", err.Error())
	}
	if err := s.accept(ctx, intg, body, job, dedupe); err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, map[string]string{"status": "accepted"})
	return nil
}

// parseWebhook reduces a verified body to a job and its replay key. The key is derived only from signed data.
func parseWebhook(typ string, body []byte, stamp string) (webhookJob, string, error) {
	if typ == TypeGhost {
		var p struct {
			Post struct {
				Current  ghostPost `json:"current"`
				Previous ghostPost `json:"previous"`
			} `json:"post"`
		}
		if err := json.Unmarshal(body, &p); err != nil {
			return webhookJob{}, "", errors.New("body is not a Ghost post webhook")
		}
		post, event := p.Post.Current, "post.changed"
		if post.ID == "" {
			post, event = p.Post.Previous, "post.deleted"
		}
		if !externalIDPattern.MatchString(post.ID) {
			return webhookJob{}, "", errors.New("body is not a Ghost post webhook")
		}
		at := ""
		if post.UpdatedAt != nil {
			at = post.UpdatedAt.UTC().Format(time.RFC3339Nano)
		}
		return webhookJob{Event: event, ExternalID: post.ID, UpdatedAt: post.UpdatedAt}, event + ":" + post.ID + ":" + at, nil
	}
	var p genericPayload
	if err := json.Unmarshal(body, &p); err != nil {
		return webhookJob{}, "", errors.New("body is not valid JSON of the documented shape")
	}
	status, ok := genericStatus[p.Event]
	if !ok {
		return webhookJob{}, "", errors.New("unknown event")
	}
	ext := string(p.Article.ID)
	var str string
	if json.Unmarshal(p.Article.ID, &str) == nil {
		ext = str
	}
	sum := sha256.Sum256(append([]byte(stamp+"."), body...))
	dedupe := "sig:" + hex.EncodeToString(sum[:])
	job := webhookJob{Event: p.Event, ExternalID: clipRunes(ext, 2000), UpdatedAt: p.Article.UpdatedAt}
	if typ == TypeWordPress {
		if !externalIDPattern.MatchString(ext) {
			return job, "", errors.New("article.id is required")
		}
		return job, dedupe, nil
	}
	a := p.Article
	in := Incoming{ExternalID: ext, URL: a.URL, Title: a.Title, Excerpt: a.Excerpt, Body: a.Body, ImageURL: a.ImageURL, Tags: a.Tags,
		Status: status, PublishedAt: a.PublishedAt, UpdatedAt: a.UpdatedAt, ExpiresAt: a.ExpiresAt}
	in.normalize()
	if in.ExternalID == "" && in.URL == "" {
		return job, "", errors.New("article.id or article.url is required")
	}
	job.Article = &in
	return job, dedupe, nil
}

// accept stores the delivery and queues its processing in one transaction; a replayed delivery is silently dropped.
func (s *Service) accept(ctx context.Context, intg store.Integration, body []byte, job webhookJob, dedupe string) error {
	raw, err := json.Marshal(job)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(body)
	valid := true
	return db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		id, err := q.IntgInsertInboundDelivery(ctx, store.IntgInsertInboundDeliveryParams{WorkspaceID: intg.WorkspaceID, IntegrationID: &intg.ID,
			Event: job.Event, DedupeKey: dedupe, SignatureValid: &valid, PayloadHash: sum[:], Payload: raw, Status: "received"})
		if db.IsNotFound(err) {
			return nil // duplicate
		}
		if err != nil {
			return err
		}
		_, err = outbox.Enqueue(ctx, q, &intg.WorkspaceID, TopicWebhook, map[string]uuid.UUID{"delivery_id": id}, time.Time{})
		return err
	})
}

// recordRejected keeps at most one row and audit entry per integration and hour, so a flood cannot fill the tables.
func (s *Service) recordRejected(ctx context.Context, intg store.Integration, body []byte, cause error) error {
	sum := sha256.Sum256(body)
	valid := false
	msg := cause.Error()
	return db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		_, err := q.IntgInsertInboundDelivery(ctx, store.IntgInsertInboundDeliveryParams{WorkspaceID: intg.WorkspaceID, IntegrationID: &intg.ID,
			Event: "rejected", DedupeKey: "rejected:" + s.now().UTC().Format("2006010215"), SignatureValid: &valid, PayloadHash: sum[:], Status: "rejected", Error: &msg})
		if db.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return err
		}
		return audit.Record(ctx, q, "", audit.Entry{WorkspaceID: &intg.WorkspaceID, BrandID: &intg.BrandID, Action: "integration.webhook_rejected",
			TargetType: "integration", TargetID: intg.ID.String(), Metadata: map[string]any{"reason": msg}})
	})
}

// deliveryRetention is how long webhook deliveries are kept (docs/SECURITY.md).
const deliveryRetention = 30 * 24 * time.Hour

// Purge deletes old webhook deliveries; run it daily as a scheduler job.
func (s *Service) Purge(ctx context.Context) error {
	_, err := s.q().IntgPurgeDeliveries(ctx, s.now().Add(-deliveryRetention))
	return err
}

// handleWebhookEvent processes an accepted delivery. A returned error makes the outbox retry it.
func (s *Service) handleWebhookEvent(ctx context.Context, ev store.OutboxEvent) error {
	var p struct {
		DeliveryID uuid.UUID `json:"delivery_id"`
	}
	if err := json.Unmarshal(ev.Payload, &p); err != nil {
		return err
	}
	d, err := s.q().IntgGetDelivery(ctx, p.DeliveryID)
	if db.IsNotFound(err) || (err == nil && (d.Status != "received" || d.IntegrationID == nil)) {
		return nil
	}
	if err != nil {
		return err
	}
	intg, err := s.q().IntgGetByID(ctx, *d.IntegrationID)
	if db.IsNotFound(err) {
		return s.q().IntgFinishDelivery(ctx, store.IntgFinishDeliveryParams{Status: "ignored", ID: d.ID})
	}
	if err != nil {
		return err
	}
	if on, err := s.Plans.Allowed(ctx, s.q(), intg.WorkspaceID, plans.FeatureIntegrations); err != nil {
		return err
	} else if !on {
		return s.q().IntgFinishDelivery(ctx, store.IntgFinishDeliveryParams{Status: "ignored", ID: d.ID})
	}
	var job webhookJob
	if err := json.Unmarshal(d.Payload, &job); err != nil {
		return err
	}
	in := job.Article
	removed := ""
	if intg.Type == TypeGhost || intg.Type == TypeWordPress {
		// Never trust the webhook body for content: ask the CMS.
		fetched, err := s.fetchCMS(ctx, intg, job.ExternalID)
		switch {
		case errors.Is(err, errGone):
			removed = "deleted"
		case errors.Is(err, errNotPublic):
			removed = "unpublished"
		case err != nil:
			return err
		default:
			in = &fetched
		}
	}
	src := source{workspaceID: intg.WorkspaceID, brandID: intg.BrandID, integrationID: &intg.ID}
	err = db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		status := "processed"
		var err error
		switch {
		case removed != "":
			// The CMS just answered, so this is current whatever the age of the webhook.
			_, err = s.removeArticle(ctx, q, src, job.ExternalID, "", removed, nil)
		case in == nil:
			status = "ignored"
		case in.Status == "unpublished" || in.Status == "deleted" || in.Status == "draft":
			_, err = s.removeArticle(ctx, q, src, in.ExternalID, in.URL, in.Status, in.UpdatedAt)
		default:
			_, _, err = s.upsertArticle(ctx, q, src, *in)
		}
		if err != nil {
			return err
		}
		return q.IntgFinishDelivery(ctx, store.IntgFinishDeliveryParams{Status: status, ID: d.ID})
	})
	var bad errInvalidArticle
	if errors.As(err, &bad) {
		msg := bad.Error()
		return s.q().IntgFinishDelivery(ctx, store.IntgFinishDeliveryParams{Status: "ignored", Error: &msg, ID: d.ID})
	}
	return err
}

type errInvalidArticle string

func (e errInvalidArticle) Error() string { return string(e) }
