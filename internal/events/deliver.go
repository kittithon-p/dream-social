package events

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kittithon-p/dream-social/internal/notify"
	"github.com/kittithon-p/dream-social/internal/outbox"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/ratelimit"
	"github.com/kittithon-p/dream-social/internal/platform/safehttp"
	"github.com/kittithon-p/dream-social/internal/platform/security"
	"github.com/kittithon-p/dream-social/internal/rbac"
	"github.com/kittithon-p/dream-social/internal/store"
)

const (
	// Timeout bounds one delivery, so that a slow receiver holds a worker only briefly.
	Timeout = 10 * time.Second
	// At most this many deliveries run at once in one worker, and at most perEndpoint of them to one endpoint.
	inFlight    = 4
	perEndpoint = 2
	// A delivery is given up after this many failed tries (about an hour with the waits between them).
	maxTries = 12
	// After this many failures in a row an endpoint is left alone for a growing while.
	pauseAfter = 5
	// An endpoint is switched off only when it failed this often and has been failing this long.
	disableAfterFailures = 50
	disableAfter         = 3 * 24 * time.Hour
	// Reasons an endpoint is switched off.
	ReasonFailing     = "failing"
	ReasonAccessLost  = "creator_lost_access"
	secretOverlap     = 24 * time.Hour
	signatureHeader   = "X-DS-Signature"
	deliveryHeader    = "X-DS-Delivery"
	eventHeader       = "X-DS-Event"
	deliveryUserAgent = "DreamSocial-Webhooks/1"
)

// Doer sends a request; the production value refuses private addresses and redirects.
type Doer interface {
	Do(req *http.Request) (*http.Response, error)
}

// Service delivers events and serves the management API.
type Service struct {
	Pool     *pgxpool.Pool
	Keys     *security.Keyring
	Client   Doer
	Notifier *notify.Notifier // may be nil
	Limiter  ratelimit.Limiter
	Log      *slog.Logger
	Now      func() time.Time

	mu    sync.Mutex
	busy  map[uuid.UUID]int
	total int
}

// New returns a Service that sends through the SSRF-safe client.
func New(pool *pgxpool.Pool, keys *security.Keyring, notifier *notify.Notifier, limiter ratelimit.Limiter, log *slog.Logger) *Service {
	return &Service{Pool: pool, Keys: keys, Client: safehttp.New(safehttp.Options{MaxRedirects: -1, Timeout: Timeout, UserAgent: deliveryUserAgent}),
		Notifier: notifier, Limiter: limiter, Log: log, Now: time.Now, busy: map[uuid.UUID]int{}}
}

func (s *Service) q() *store.Queries { return store.New(s.Pool) }

// SecretAAD binds an endpoint's signing secret to it.
func SecretAAD(id uuid.UUID) string { return "webhook:" + id.String() + ":secret" }

func digest(b []byte) []byte { sum := sha256.Sum256(b); return sum[:] }

func isNoRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

// RegisterHandlers adds the outbox handlers of this module.
func (s *Service) RegisterHandlers(m map[string]outbox.Handler) {
	m[TopicEvent] = s.fanOut
	m[TopicDeliver] = s.deliver
}

// fanOut writes one delivery per subscribed endpoint.
func (s *Service) fanOut(ctx context.Context, ev store.OutboxEvent) error {
	var b Body
	if err := json.Unmarshal(ev.Payload, &b); err != nil {
		return err
	}
	raw, err := json.Marshal(b)
	if err != nil {
		return err
	}
	return db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		hooks, err := q.EventsSubscribers(ctx, store.EventsSubscribersParams{WorkspaceID: b.WorkspaceID, BrandID: &b.BrandID, Event: b.Event})
		if err != nil {
			return err
		}
		for _, h := range hooks {
			if _, err := Queue(ctx, q, h, b.ID.String(), b.Event, raw); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Service) take(hook uuid.UUID) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.total >= inFlight || s.busy[hook] >= perEndpoint {
		return false
	}
	s.total++
	s.busy[hook]++
	return true
}

func (s *Service) release(hook uuid.UUID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.total--
	if s.busy[hook]--; s.busy[hook] == 0 {
		delete(s.busy, hook)
	}
}

func (s *Service) deliver(ctx context.Context, ev store.OutboxEvent) error {
	var call delivery
	if err := json.Unmarshal(ev.Payload, &call); err != nil {
		return err
	}
	q := s.q()
	d, err := q.EventsGetDelivery(ctx, call.DeliveryID)
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil || d.Status == "delivered" || d.Status == "ignored" || d.WebhookID == nil {
		return err
	}
	hook, err := q.EventsGetHook(ctx, *d.WebhookID)
	if db.IsNotFound(err) {
		return q.EventsSkipDelivery(ctx, d.ID)
	}
	if err != nil {
		return err
	}
	if !hook.Active {
		return q.EventsSkipDelivery(ctx, d.ID)
	}
	if !slices.Contains(hook.Events, Automation) {
		allowed, err := s.creatorStillAllowed(ctx, q, hook)
		if err != nil {
			return err
		}
		if !allowed {
			if err := s.switchOff(ctx, hook, ReasonAccessLost); err != nil {
				return err
			}
			return q.EventsSkipDelivery(ctx, d.ID)
		}
	}
	return s.attempt(ctx, q, hook, d, int(ev.Attempts))
}

// attempt sends a delivery now or puts the same event off: while the endpoint is paused or busy, and after a failure.
// There is one outbox event per delivery, however long it waits. waits counts how often it was run before.
func (s *Service) attempt(ctx context.Context, q *store.Queries, hook store.Webhook, d store.WebhookDelivery, waits int) error {
	// A test by a person is not held back by the pause.
	if d.Event != Ping && hook.RetryAfter != nil && hook.RetryAfter.After(s.Now()) {
		return &outbox.Later{After: hook.RetryAfter.Sub(s.Now()) + outbox.Backoff(0)}
	}
	if !s.take(hook.ID) {
		return outbox.Again(waits - 1) // come back instead of holding a worker
	}
	defer s.release(hook.ID)
	return s.send(ctx, q, hook, d)
}

// DeliverNow records a delivery to a live endpoint and tries to send it in this call, for callers whose outbox event
// stands for it. The same key is sent only once; a *outbox.Later error asks to be called again.
func (s *Service) DeliverNow(ctx context.Context, hook store.Webhook, key, event string, body json.RawMessage, waits int) error {
	q := s.q()
	if _, err := q.EventsInsertDelivery(ctx, store.EventsInsertDeliveryParams{WorkspaceID: hook.WorkspaceID, WebhookID: &hook.ID, Event: event,
		DedupeKey: key, PayloadHash: digest(body), Payload: body, Status: "pending"}); err != nil && !isNoRows(err) {
		return err
	}
	d, err := q.EventsDeliveryByKey(ctx, store.EventsDeliveryByKeyParams{WebhookID: &hook.ID, DedupeKey: key})
	if err != nil || d.Status == "delivered" || d.Attempts >= maxTries {
		return err
	}
	return s.attempt(ctx, q, hook, d, waits)
}

func (s *Service) sign(hook store.Webhook, body []byte) (string, error) {
	ts := strconv.FormatInt(s.Now().Unix(), 10)
	header := "t=" + ts
	secrets := []string{hook.SecretEnc}
	if hook.PreviousSecretEnc != nil && hook.PreviousSecretExpiresAt != nil && hook.PreviousSecretExpiresAt.After(s.Now()) {
		secrets = append(secrets, *hook.PreviousSecretEnc)
	}
	for _, enc := range secrets {
		secret, err := s.Keys.Decrypt(enc, SecretAAD(hook.ID))
		if err != nil {
			return "", err
		}
		mac := hmac.New(sha256.New, secret)
		mac.Write([]byte(ts + "."))
		mac.Write(body)
		header += ",v1=" + hex.EncodeToString(mac.Sum(nil))
	}
	return header, nil
}

func (s *Service) send(ctx context.Context, q *store.Queries, hook store.Webhook, d store.WebhookDelivery) error {
	signature, err := s.sign(hook, d.Payload)
	if err != nil {
		return err
	}
	sendCtx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(sendCtx, http.MethodPost, hook.Url, bytes.NewReader(d.Payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(signatureHeader, signature)
	req.Header.Set(deliveryHeader, d.DedupeKey)
	req.Header.Set(eventHeader, d.Event)
	began := time.Now()
	var status *int32
	var failure *string // a fixed code: the transport's words can hold the address
	res, err := s.Client.Do(req)
	switch {
	case err != nil:
		failure = ptr("unreachable")
	default:
		_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 4096))
		_ = res.Body.Close()
		code := int32(res.StatusCode) //nolint:gosec // G115: HTTP status
		status = &code
		if res.StatusCode < 200 || res.StatusCode > 299 {
			failure = ptr("http_status")
		}
	}
	// The answer is recorded even when the worker is shutting down.
	ctx, done := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer done()
	state := "delivered"
	if failure != nil {
		state = "failed"
	}
	if err := q.EventsInsertAttempt(ctx, store.EventsInsertAttemptParams{DeliveryID: d.ID, Ok: failure == nil, ResponseStatus: status,
		DurationMs: int32(min(time.Since(began), time.Hour).Milliseconds()), Error: failure}); err != nil { //nolint:gosec // G115: capped at an hour
		return err
	}
	if err := q.EventsFinishDelivery(ctx, store.EventsFinishDeliveryParams{Status: state, ResponseStatus: status, Error: failure, ID: d.ID}); err != nil {
		return err
	}
	if failure == nil {
		return q.EventsDeliveryOK(ctx, hook.ID)
	}
	health, err := q.EventsDeliveryFailed(ctx, hook.ID)
	if err != nil {
		return err
	}
	if health.FailureCount >= disableAfterFailures && health.FailingSince != nil && s.Now().Sub(*health.FailingSince) >= disableAfter {
		return s.switchOff(ctx, hook, ReasonFailing)
	}
	if health.FailureCount >= pauseAfter {
		until := s.Now().Add(outbox.Backoff(int(health.FailureCount) - pauseAfter))
		if err := q.EventsPause(ctx, store.EventsPauseParams{RetryAfter: &until, ID: hook.ID}); err != nil {
			return err
		}
	}
	tries := int(d.Attempts) + 1 // d was read before this try was recorded
	if tries >= maxTries {
		return nil // given up: the delivery log shows it and a person can send it again
	}
	return outbox.Again(tries - 1)
}

// creatorStillAllowed reports whether the person who subscribed the endpoint may still receive this: a
// workspace-wide endpoint needs access to every brand, including brands created later.
func (s *Service) creatorStillAllowed(ctx context.Context, q *store.Queries, hook store.Webhook) (bool, error) {
	if hook.CreatedBy == nil {
		return false, nil
	}
	if hook.BrandID == nil {
		return q.EventsMemberHasAllBrands(ctx, store.EventsMemberHasAllBrandsParams{WorkspaceID: hook.WorkspaceID, UserID: *hook.CreatedBy,
			PermissionKey: rbac.PermIntegrationsManage})
	}
	members, err := notify.Members(ctx, q, hook.WorkspaceID, *hook.BrandID, rbac.PermIntegrationsManage)
	return slices.Contains(members, *hook.CreatedBy), err
}

// switchOff disables an endpoint once and tells the workspace owners. The notice is sent in its own transaction so
// that trouble with it cannot leave a dead or unauthorised endpoint switched on.
func (s *Service) switchOff(ctx context.Context, hook store.Webhook, reason string) error {
	n, err := s.q().EventsDisable(ctx, store.EventsDisableParams{Reason: &reason, ID: hook.ID})
	if err != nil || n == 0 || s.Notifier == nil {
		return err
	}
	err = db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		var brand uuid.UUID
		if hook.BrandID != nil {
			brand = *hook.BrandID
		}
		owners, err := notify.Members(ctx, q, hook.WorkspaceID, brand, rbac.PermWorkspaceDelete) // owners only
		if err != nil || len(owners) == 0 {
			return err
		}
		_, err = s.Notifier.Send(ctx, q, notify.Message{WorkspaceID: hook.WorkspaceID, BrandID: hook.BrandID, Type: "system",
			Severity: notify.SeverityWarning, Code: "webhook_disabled_" + reason, Params: map[string]any{"name": hook.Name},
			LinkPath: "/integrations", Data: map[string]any{"webhook_id": hook.ID}}, owners)
		return err
	})
	if err != nil {
		s.Log.WarnContext(ctx, "webhook switched off but its owners were not told", "err", err)
	}
	return nil
}

func ptr[T any](v T) *T { return &v }
