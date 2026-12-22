package events

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/audit"
	"github.com/kittithon-p/dream-social/internal/identity"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/platform/idempotency"
	"github.com/kittithon-p/dream-social/internal/platform/ratelimit"
	"github.com/kittithon-p/dream-social/internal/platform/safehttp"
	"github.com/kittithon-p/dream-social/internal/platform/security"
	"github.com/kittithon-p/dream-social/internal/rbac"
	"github.com/kittithon-p/dream-social/internal/store"
	"github.com/kittithon-p/dream-social/internal/workspace"
)

// maxEndpoints per workspace.
const maxEndpoints = 20

var manualRule = ratelimit.Rule{Name: "webhook_manual", Max: 20, Window: time.Minute}

// Routes mounts the workspace-scoped routes. AI agents may not manage where data is sent.
func (s *Service) Routes(r chi.Router) {
	r.Route("/event-webhooks", func(r chi.Router) {
		r.Use(workspace.Require(rbac.PermIntegrationsManage), peopleAndSystems)
		r.Get("/", httpx.Handle(s.handleList))
		r.Post("/", httpx.Handle(s.handleCreate))
		r.Delete("/{webhookID}", httpx.Handle(s.handleDelete))
		r.Post("/{webhookID}/rotate-secret", httpx.Handle(s.handleRotate))
		r.Post("/{webhookID}/enable", httpx.Handle(s.handleEnable))
		r.Post("/{webhookID}/ping", httpx.Handle(s.handlePing))
		r.Get("/{webhookID}/deliveries", httpx.Handle(s.handleDeliveries))
		r.Post("/{webhookID}/deliveries/{deliveryID}/redeliver", httpx.Handle(s.handleRedeliver))
	})
}

func peopleAndSystems(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if p := identity.PrincipalFrom(r.Context()); p == nil || p.IsAIAgent {
			httpx.WriteError(w, r, httpx.Coded(http.StatusForbidden, "ai_agent_forbidden", nil))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// EndpointDTO is one event endpoint.
type EndpointDTO struct {
	ID             uuid.UUID  `json:"id"`
	BrandID        *uuid.UUID `json:"brand_id"` // null: every brand of the workspace
	Name           string     `json:"name"`
	URL            string     `json:"url"`
	Events         []string   `json:"events"`
	Active         bool       `json:"active"`
	FailureCount   int32      `json:"failure_count"`
	FailingSince   *time.Time `json:"failing_since"`
	DisabledAt     *time.Time `json:"disabled_at"`
	DisabledReason *string    `json:"disabled_reason"`
	CreatedAt      time.Time  `json:"created_at"`
	// Secret is present only in the answer that creates or rotates it.
	Secret string `json:"secret,omitempty"`
}

func dto(h store.Webhook) EndpointDTO {
	return EndpointDTO{ID: h.ID, BrandID: h.BrandID, Name: h.Name, URL: h.Url, Events: h.Events, Active: h.Active, FailureCount: h.FailureCount,
		FailingSince: h.FailingSince, DisabledAt: h.DisabledAt, DisabledReason: h.DisabledReason, CreatedAt: h.CreatedAt}
}

// hook loads an event endpoint the caller may manage.
func (s *Service) hook(r *http.Request, q *store.Queries) (store.Webhook, error) {
	a := identity.AccessFrom(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "webhookID"))
	if err != nil {
		return store.Webhook{}, httpx.NotFound("webhook not found")
	}
	h, err := q.EventsGetHook(r.Context(), id)
	if db.IsNotFound(err) || (err == nil && (h.WorkspaceID != a.WorkspaceID || slices.Contains(h.Events, Automation) ||
		(h.BrandID == nil && !a.AllBrands) || (h.BrandID != nil && !a.CanAccessBrand(*h.BrandID)))) {
		return h, httpx.NotFound("webhook not found")
	}
	return h, err
}

func (s *Service) record(r *http.Request, q *store.Queries, h store.Webhook, action string) error {
	a := identity.AccessFrom(r.Context())
	return audit.Record(r.Context(), q, r.UserAgent(), audit.Entry{WorkspaceID: &a.WorkspaceID, BrandID: h.BrandID, Action: action,
		TargetType: "webhook", TargetID: h.ID.String()})
}

func (s *Service) handleList(w http.ResponseWriter, r *http.Request) error {
	a := identity.AccessFrom(r.Context())
	rows, err := s.q().EventsListHooks(r.Context(), store.EventsListHooksParams{WorkspaceID: a.WorkspaceID, BrandIds: a.BrandFilter()})
	if err != nil {
		return err
	}
	out := make([]EndpointDTO, len(rows))
	for i, h := range rows {
		out[i] = dto(h)
	}
	httpx.Data(w, http.StatusOK, out)
	return nil
}

func (s *Service) newSecret(id uuid.UUID) (plain, enc string, err error) {
	plain = security.RandomToken(32)
	enc, err = s.Keys.Encrypt([]byte(plain), SecretAAD(id))
	return plain, enc, err
}

func (s *Service) handleCreate(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		BrandID *uuid.UUID `json:"brand_id"`
		Name    string     `json:"name"`
		URL     string     `json:"url"`
		Events  []string   `json:"events"`
	}
	if err := httpx.DecodeJSON(w, r, &body); err != nil {
		return err
	}
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	if body.BrandID == nil && !a.AllBrands {
		return httpx.Coded(http.StatusForbidden, "all_brands_required", nil)
	}
	if body.BrandID != nil && !a.CanAccessBrand(*body.BrandID) {
		return httpx.NotFound("brand not found")
	}
	v := httpx.Validation{}
	name := strings.TrimSpace(body.Name)
	v.Check(name != "" && len([]rune(name)) <= 120, "name", "required, at most 120 characters")
	u, err := safehttp.ValidateURL(body.URL)
	v.Check(err == nil && u.Scheme == "https", "url", "must be an https URL")
	slices.Sort(body.Events)
	body.Events = slices.Compact(body.Events)
	v.Check(len(body.Events) > 0 && !slices.ContainsFunc(body.Events, func(e string) bool { return !slices.Contains(Names, e) }),
		"events", "choose from "+strings.Join(Names, ", "))
	if err := v.Err(); err != nil {
		return err
	}
	id := uuid.Must(uuid.NewV7())
	secret, enc, err := s.newSecret(id)
	if err != nil {
		return err
	}
	uid := identity.PrincipalFrom(ctx).UserID
	var h store.Webhook
	err = db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		if body.BrandID != nil {
			if _, err := q.GetBrand(ctx, store.GetBrandParams{WorkspaceID: a.WorkspaceID, ID: *body.BrandID}); db.IsNotFound(err) {
				return httpx.NotFound("brand not found")
			} else if err != nil {
				return err
			}
		}
		n, err := q.EventsCountHooks(ctx, a.WorkspaceID)
		if err != nil {
			return err
		}
		if n >= maxEndpoints {
			return httpx.Coded(http.StatusConflict, "webhook_limit", map[string]any{"max": maxEndpoints})
		}
		if h, err = q.EventsCreateHook(ctx, store.EventsCreateHookParams{ID: id, WorkspaceID: a.WorkspaceID, BrandID: body.BrandID, Name: name,
			Url: u.String(), Events: body.Events, SecretEnc: enc, CreatedBy: &uid}); err != nil {
			return err
		}
		return s.record(r, q, h, "webhook.create")
	})
	if err != nil {
		return err
	}
	out := dto(h)
	out.Secret = secret
	idempotency.MarkSensitive(w)
	httpx.Data(w, http.StatusCreated, out)
	return nil
}

func (s *Service) handleDelete(w http.ResponseWriter, r *http.Request) error {
	err := db.InTx(r.Context(), s.Pool, func(q *store.Queries) error {
		h, err := s.hook(r, q)
		if err != nil {
			return err
		}
		if _, err := q.EventsDeleteHook(r.Context(), store.EventsDeleteHookParams{WorkspaceID: h.WorkspaceID, ID: h.ID}); err != nil {
			return err
		}
		return s.record(r, q, h, "webhook.delete")
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Service) handleRotate(w http.ResponseWriter, r *http.Request) error {
	var out EndpointDTO
	err := db.InTx(r.Context(), s.Pool, func(q *store.Queries) error {
		h, err := s.hook(r, q)
		if err != nil {
			return err
		}
		secret, enc, err := s.newSecret(h.ID)
		if err != nil {
			return err
		}
		until := s.Now().Add(secretOverlap)
		if err := q.EventsRotateSecret(r.Context(), store.EventsRotateSecretParams{ExpiresAt: &until, SecretEnc: enc, ID: h.ID}); err != nil {
			return err
		}
		out = dto(h)
		out.Secret = secret
		return s.record(r, q, h, "webhook.rotate_secret")
	})
	if err != nil {
		return err
	}
	idempotency.MarkSensitive(w)
	httpx.Data(w, http.StatusOK, out)
	return nil
}

// handleEnable switches an endpoint on again; whoever does it becomes the person it acts for.
func (s *Service) handleEnable(w http.ResponseWriter, r *http.Request) error {
	uid := identity.PrincipalFrom(r.Context()).UserID
	var out EndpointDTO
	err := db.InTx(r.Context(), s.Pool, func(q *store.Queries) error {
		h, err := s.hook(r, q)
		if err != nil {
			return err
		}
		if _, err := q.EventsEnable(r.Context(), store.EventsEnableParams{CreatedBy: &uid, WorkspaceID: h.WorkspaceID, ID: h.ID}); err != nil {
			return err
		}
		if h, err = q.EventsGetHook(r.Context(), h.ID); err != nil {
			return err
		}
		out = dto(h)
		return s.record(r, q, h, "webhook.enable")
	})
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, out)
	return nil
}

// allowManual limits the deliveries a person can ask for by hand.
func (s *Service) allowManual(r *http.Request) error {
	if s.Limiter == nil {
		return nil
	}
	res, err := s.Limiter.Allow(r.Context(), manualRule, identity.AccessFrom(r.Context()).WorkspaceID.String())
	if err != nil { // the limiter being down does not block the action
		return nil //nolint:nilerr // fail open, like every other limit
	}
	if !res.Allowed {
		return &httpx.Error{Status: http.StatusTooManyRequests, Code: "rate_limited", Message: "too many requests", RetryAfter: int(res.RetryAfter / time.Second)}
	}
	return nil
}

func (s *Service) handlePing(w http.ResponseWriter, r *http.Request) error {
	if err := s.allowManual(r); err != nil {
		return err
	}
	var delivery uuid.UUID
	err := db.InTx(r.Context(), s.Pool, func(q *store.Queries) error {
		h, err := s.hook(r, q)
		if err != nil {
			return err
		}
		if !h.Active {
			return httpx.Coded(http.StatusConflict, "webhook_disabled", nil)
		}
		body := Body{ID: uuid.Must(uuid.NewV7()), Event: Ping, Time: s.Now().UTC(), WorkspaceID: h.WorkspaceID}
		if h.BrandID != nil {
			body.BrandID = *h.BrandID
		}
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		delivery, err = Queue(r.Context(), q, h, body.ID.String(), Ping, raw)
		return err
	})
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusAccepted, map[string]any{"delivery_id": delivery})
	return nil
}

// AttemptDTO is one try to deliver.
type AttemptDTO struct {
	At             time.Time `json:"at"`
	OK             bool      `json:"ok"`
	ResponseStatus *int32    `json:"response_status"`
	DurationMs     int32     `json:"duration_ms"`
	Error          *string   `json:"error"`
}

// DeliveryDTO is one event sent (or skipped) to an endpoint.
type DeliveryDTO struct {
	ID         uuid.UUID       `json:"id"`
	DeliveryID string          `json:"delivery_id"` // the X-DS-Delivery value
	Event      string          `json:"event"`
	Status     string          `json:"status"` // pending, delivered, failed, ignored (skipped)
	CreatedAt  time.Time       `json:"created_at"`
	Payload    json.RawMessage `json:"payload"`
	Attempts   []AttemptDTO    `json:"attempts"`
}

func (s *Service) handleDeliveries(w http.ResponseWriter, r *http.Request) error {
	q := s.q()
	h, err := s.hook(r, q)
	if err != nil {
		return err
	}
	const limit = 25
	var cursor *uuid.UUID
	if v := r.URL.Query().Get("cursor"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			return httpx.Validation{"cursor": "not a cursor"}.Err()
		}
		cursor = &id
	}
	rows, err := q.EventsListDeliveries(r.Context(), store.EventsListDeliveriesParams{WebhookID: &h.ID, CursorID: cursor, RowLimit: limit + 1})
	if err != nil {
		return err
	}
	var next *uuid.UUID
	if len(rows) > limit {
		rows = rows[:limit]
		next = &rows[limit-1].ID
	}
	ids := make([]uuid.UUID, len(rows))
	for i, d := range rows {
		ids[i] = d.ID
	}
	attempts, err := q.EventsListAttempts(r.Context(), ids)
	if err != nil {
		return err
	}
	byDelivery := map[uuid.UUID][]AttemptDTO{}
	for _, a := range attempts {
		byDelivery[a.DeliveryID] = append(byDelivery[a.DeliveryID], AttemptDTO{At: a.At, OK: a.Ok, ResponseStatus: a.ResponseStatus,
			DurationMs: a.DurationMs, Error: a.Error})
	}
	out := make([]DeliveryDTO, len(rows))
	for i, d := range rows {
		out[i] = DeliveryDTO{ID: d.ID, DeliveryID: d.DedupeKey, Event: d.Event, Status: d.Status, CreatedAt: d.ReceivedAt, Payload: d.Payload,
			Attempts: append([]AttemptDTO{}, byDelivery[d.ID]...)}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"data": out, "next_cursor": next})
	return nil
}

func (s *Service) handleRedeliver(w http.ResponseWriter, r *http.Request) error {
	if err := s.allowManual(r); err != nil {
		return err
	}
	id, err := uuid.Parse(chi.URLParam(r, "deliveryID"))
	if err != nil {
		return httpx.NotFound("delivery not found")
	}
	err = db.InTx(r.Context(), s.Pool, func(q *store.Queries) error {
		h, err := s.hook(r, q)
		if err != nil {
			return err
		}
		if !h.Active {
			return httpx.Coded(http.StatusConflict, "webhook_disabled", nil)
		}
		d, err := q.EventsGetDelivery(r.Context(), id)
		if db.IsNotFound(err) || (err == nil && (d.WebhookID == nil || *d.WebhookID != h.ID)) {
			return httpx.NotFound("delivery not found")
		}
		if err != nil {
			return err
		}
		if err := q.EventsReopenDelivery(r.Context(), d.ID); err != nil {
			return err
		}
		return requeue(r.Context(), q, h.WorkspaceID, d.ID)
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusAccepted)
	return nil
}
