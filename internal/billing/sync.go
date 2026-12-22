package billing

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/audit"
	"github.com/kittithon-p/dream-social/internal/notify"
	"github.com/kittithon-p/dream-social/internal/outbox"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/rbac"
	"github.com/kittithon-p/dream-social/internal/store"
)

// TopicSync is the outbox topic that reads one subscription again.
const TopicSync = "billing.sync"

// eventRetention is far longer than the provider retries a delivery.
const eventRetention = 30 * 24 * time.Hour

type syncJob struct {
	EventID        string `json:"event_id,omitempty"`
	CustomerID     string `json:"customer_id"`
	SubscriptionID string `json:"subscription_id,omitempty"`
}

// RegisterHandlers adds the sync handler; it does nothing while billing is off.
func (s *Service) RegisterHandlers(m map[string]outbox.Handler) {
	if s == nil {
		return
	}
	m[TopicSync] = func(ctx context.Context, ev store.OutboxEvent) error {
		var job syncJob
		if err := json.Unmarshal(ev.Payload, &job); err != nil {
			return err
		}
		return s.sync(ctx, job)
	}
}

// sync stores the current state of a customer's subscription. The event only says that something changed, so order and
// repetition of events do not matter.
func (s *Service) sync(ctx context.Context, job syncJob) error {
	return db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		row, err := q.BillingByCustomerForUpdate(ctx, job.CustomerID)
		if db.IsNotFound(err) {
			return nil // not a customer of this installation
		}
		if err != nil {
			return err
		}
		if job.EventID != "" {
			seen, err := q.BillingEventSeen(ctx, job.EventID)
			if err != nil || seen {
				return err
			}
			// In the same transaction as the result: a failed attempt leaves no mark.
			if err := q.BillingEventRecord(ctx, job.EventID); err != nil {
				return err
			}
		}
		id := job.SubscriptionID
		switch {
		case hasLiveSubscription(row):
			if id != "" && id != *row.SubscriptionID {
				// Paying twice: the operator has to cancel the spare one at the provider.
				s.log().ErrorContext(ctx, "billing: a second subscription of a customer is ignored", "workspace_id", row.WorkspaceID, "subscription_id", id)
			}
			id = *row.SubscriptionID
		case id == "" && row.SubscriptionID != nil:
			id = *row.SubscriptionID
		}
		if id == "" {
			return nil
		}
		sub, err := s.Provider.Subscription(ctx, id)
		if err != nil {
			return err
		}
		if sub.CustomerID != row.CustomerID {
			s.log().ErrorContext(ctx, "billing: subscription of another customer ignored", "workspace_id", row.WorkspaceID, "subscription_id", sub.ID)
			return nil
		}
		if row.SubscriptionID != nil && sub.ID != *row.SubscriptionID && ended(sub.Status) {
			return nil // a late event of an older subscription
		}
		return s.apply(ctx, q, row, sub)
	})
}

func (s *Service) apply(ctx context.Context, q *store.Queries, row store.WorkspaceSubscription, sub Subscription) error {
	up := store.BillingUpdateParams{WorkspaceID: row.WorkspaceID, SubscriptionID: &sub.ID, PlanCode: row.PlanCode, Status: sub.Status}
	// Exactly one price that a plan names. Anything else keeps the plan that was there.
	code := ""
	if len(sub.PriceIDs) == 1 {
		c, err := q.BillingPlanByPrice(ctx, sub.PriceIDs[0])
		if err != nil && !db.IsNotFound(err) {
			return err
		}
		code = c
	}
	if code != "" {
		up.PlanCode = &code
	} else if !ended(sub.Status) {
		s.log().ErrorContext(ctx, "billing: no plan has the price of a subscription", "workspace_id", row.WorkspaceID, "subscription_id", sub.ID, "prices", sub.PriceIDs)
	}
	newlyOverdue := false
	if sub.Status == "past_due" {
		// Set once: every retry of the payment sends another event, which must not move the end of the grace period.
		up.GraceUntil = row.GraceUntil
		if row.Status != "past_due" || row.GraceUntil == nil {
			until := s.now().Add(s.Grace)
			up.GraceUntil, newlyOverdue = &until, true
		}
	}
	if err := q.BillingUpdate(ctx, up); err != nil {
		return err
	}
	changed := row.Status != sub.Status || value(row.PlanCode) != value(up.PlanCode) || value(row.SubscriptionID) != sub.ID
	if changed {
		if err := audit.Record(ctx, q, "billing", audit.Entry{WorkspaceID: &row.WorkspaceID, Action: "billing.sync", TargetType: "subscription", TargetID: sub.ID,
			Metadata: map[string]any{"status": sub.Status, "previous_status": row.Status, "plan_code": value(up.PlanCode)}}); err != nil {
			return err
		}
	}
	if !newlyOverdue || s.Notifier == nil {
		return nil
	}
	users, err := notify.Members(ctx, q, row.WorkspaceID, uuid.Nil, rbac.PermBillingManage)
	if err != nil {
		return err
	}
	_, err = s.Notifier.Send(ctx, q, notify.Message{WorkspaceID: row.WorkspaceID, Type: "system", Severity: notify.SeverityCritical, Code: "billing_past_due",
		Params: map[string]any{"at": up.GraceUntil.UTC().Format(time.RFC3339)}, LinkPath: "/settings"}, users)
	return err
}

func value(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// Reconcile reads every subscription that is not over again, because a provider can stop delivering, and forgets old
// event ids. The scheduler calls it once a day.
func (s *Service) Reconcile(ctx context.Context) error {
	if s == nil {
		return nil
	}
	rows, err := s.q().BillingLive(ctx)
	if err != nil {
		return err
	}
	var errs []error
	for _, row := range rows {
		errs = append(errs, s.sync(ctx, syncJob{CustomerID: row.CustomerID}))
	}
	_, err = s.q().BillingEventsPurge(ctx, s.now().Add(-eventRetention))
	return errors.Join(append(errs, err)...)
}
