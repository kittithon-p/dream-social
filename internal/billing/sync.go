package billing

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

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
	EventID    string `json:"event_id,omitempty"`
	CustomerID string `json:"customer_id"`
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

// sync stores the current state of a customer's subscriptions. The event only says that something changed, so order and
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
		subs, err := s.subscriptions(ctx, row.CustomerID)
		if err != nil {
			return err
		}
		return s.store(ctx, q, row, subs)
	})
}

// subscriptions asks the provider and drops anything that is not this customer's.
func (s *Service) subscriptions(ctx context.Context, customerID string) ([]Subscription, error) {
	subs, err := s.Provider.Subscriptions(ctx, customerID)
	return slices.DeleteFunc(subs, func(x Subscription) bool { return x.CustomerID != customerID }), err
}

// charging reports whether a subscription can take money, whether or not it gives a plan now.
func charging(status string) bool {
	return status == "active" || status == "trialing" || status == "past_due" || status == "unpaid" || status == "paused"
}

// store picks the subscription that counts and writes it: one that is paid for before one that is overdue, one whose
// price a plan names before one that no plan names, anything alive before an ended one.
func (s *Service) store(ctx context.Context, q *store.Queries, row store.WorkspaceSubscription, subs []Subscription) error {
	if len(subs) == 0 {
		return nil
	}
	planOf := map[string]string{}
	var best Subscription
	bestScore := []int64{-1}
	paying := 0
	for _, sub := range subs {
		// Exactly one price that a plan names.
		if len(sub.PriceIDs) == 1 {
			code, err := q.BillingPlanByPrice(ctx, sub.PriceIDs[0])
			if err != nil && !db.IsNotFound(err) {
				return err
			}
			planOf[sub.ID] = code
		}
		if charging(sub.Status) {
			paying++
		}
		var rank int64
		switch {
		case sub.Status == "active" || sub.Status == "trialing":
			rank = 3
		case sub.Status == "past_due":
			rank = 2
		case !ended(sub.Status):
			rank = 1
		}
		if rank >= 2 && planOf[sub.ID] != "" {
			rank += 2
		}
		stored := int64(0)
		if value(row.SubscriptionID) == sub.ID {
			stored = 1
		}
		if score := []int64{rank, stored, sub.Created}; slices.Compare(score, bestScore) > 0 {
			best, bestScore = sub, score
		}
	}
	if paying > 1 {
		if err := s.tellTwice(ctx, q, row, paying); err != nil {
			return err
		}
	}
	return s.apply(ctx, q, row, best, planOf[best.ID])
}

// tellTwice warns the people who pay, once a month, that they pay more than once.
func (s *Service) tellTwice(ctx context.Context, q *store.Queries, row store.WorkspaceSubscription, n int) error {
	s.log().ErrorContext(ctx, "billing: a customer has more than one paying subscription; cancel the spare ones at the provider",
		"workspace_id", row.WorkspaceID, "subscriptions", n)
	now := s.now().UTC()
	first, err := q.PlanNotice(ctx, store.PlanNoticeParams{WorkspaceID: row.WorkspaceID, LimitKey: "billing_twice",
		Month: pgtype.Date{Time: time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC), Valid: true}})
	if err != nil || first == 0 {
		return err
	}
	return s.tell(ctx, q, row.WorkspaceID, "billing_twice", map[string]any{})
}

func (s *Service) tell(ctx context.Context, q *store.Queries, workspaceID uuid.UUID, code string, params map[string]any) error {
	if s.Notifier == nil {
		return nil
	}
	users, err := notify.Members(ctx, q, workspaceID, uuid.Nil, rbac.PermBillingManage)
	if err != nil {
		return err
	}
	_, err = s.Notifier.Send(ctx, q, notify.Message{WorkspaceID: workspaceID, Type: "system", Severity: notify.SeverityCritical, Code: code, Params: params,
		LinkPath: "/settings"}, users)
	return err
}

func (s *Service) apply(ctx context.Context, q *store.Queries, row store.WorkspaceSubscription, sub Subscription, code string) error {
	up := store.BillingUpdateParams{WorkspaceID: row.WorkspaceID, SubscriptionID: &sub.ID, PlanCode: row.PlanCode, Status: sub.Status}
	if code != "" {
		up.PlanCode = &code
	} else if !ended(sub.Status) {
		// The plan that was there stays.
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
	if row.Status != sub.Status || value(row.PlanCode) != value(up.PlanCode) || value(row.SubscriptionID) != sub.ID {
		if err := audit.Record(ctx, q, "billing", audit.Entry{WorkspaceID: &row.WorkspaceID, Action: "billing.sync", TargetType: "subscription", TargetID: sub.ID,
			Metadata: map[string]any{"status": sub.Status, "previous_status": row.Status, "plan_code": value(up.PlanCode)}}); err != nil {
			return err
		}
	}
	if !newlyOverdue {
		return nil
	}
	return s.tell(ctx, q, row.WorkspaceID, "billing_past_due", map[string]any{"at": up.GraceUntil.UTC().Format(time.RFC3339)})
}

func value(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// Reconcile reads the subscriptions of every customer again, because a provider can stop delivering or never start, and
// forgets old event ids. The scheduler calls it once a day.
func (s *Service) Reconcile(ctx context.Context) error {
	if s == nil {
		return nil
	}
	rows, err := s.q().BillingCustomers(ctx)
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
