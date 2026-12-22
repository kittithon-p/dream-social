// Package billing keeps the plan of a workspace in step with its subscription at a payment provider. It is off unless
// BILLING_PROVIDER is set. Payment pages are the provider's own: no card data ever reaches this server.
//
// Offering Dream Social as a service to third parties needs the owner's permission (PolyForm Shield 1.0.0).
package billing

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kittithon-p/dream-social/internal/notify"
	"github.com/kittithon-p/dream-social/internal/store"
)

// Event is a verified webhook, reduced to whose subscriptions to read again. Nothing else in it is trusted.
type Event struct {
	ID         string
	Type       string
	CustomerID string // empty for events that do not concern a subscription
}

// Subscription is the current state at the provider.
type Subscription struct {
	ID         string
	CustomerID string
	Status     string
	PriceIDs   []string
	Created    int64
}

// CheckoutRequest opens the provider's payment page for one plan.
type CheckoutRequest struct {
	CustomerID, PriceID, SuccessURL, CancelURL, IdempotencyKey string
}

// Provider is a payment provider.
type Provider interface {
	CreateCustomer(ctx context.Context, name, email, workspaceID, idempotencyKey string) (string, error)
	Checkout(ctx context.Context, req CheckoutRequest) (sessionID, pageURL string, err error)
	// CloseCheckout makes sure a payment page can no longer be paid. It reports true when it had already been paid.
	CloseCheckout(ctx context.Context, sessionID string) (completed bool, err error)
	Portal(ctx context.Context, customerID, returnURL string) (string, error)
	ParseWebhook(payload []byte, signature string, now time.Time) (Event, error)
	// Subscriptions lists every subscription of a customer, ended ones included.
	Subscriptions(ctx context.Context, customerID string) ([]Subscription, error)
}

// ErrSignature means a webhook did not come from the provider, or is too old.
var ErrSignature = errors.New("billing: invalid webhook signature")

// Service is nil while billing is off; its handlers then answer 404 and its jobs do nothing.
type Service struct {
	Pool     *pgxpool.Pool
	Provider Provider
	Notifier *notify.Notifier // optional
	AppURL   string
	// Grace is how long a failed payment keeps the plan.
	Grace time.Duration
	Log   *slog.Logger
	Now   func() time.Time
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Service) log() *slog.Logger {
	if s.Log != nil {
		return s.Log
	}
	return slog.Default()
}

func (s *Service) q() *store.Queries { return store.New(s.Pool) }

// ended reports whether a subscription is over for good; another one may then take its place.
func ended(status string) bool { return status == "canceled" || status == "incomplete_expired" }

func hasLiveSubscription(row store.WorkspaceSubscription) bool {
	return row.SubscriptionID != nil && !ended(row.Status)
}
