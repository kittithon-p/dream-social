package publishing

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/store"
)

// errAttemptClosed stops a stale worker: "saved before sending" must really hold.
var errAttemptClosed = errors.New("publishing: the attempt is no longer in flight")

type humanDecisionKey struct{}

// WithHumanDecision marks a request in which a person (never an AI agent) decided about one specific target. Only
// then may RetryTarget and ResolveTarget(published=false) let an adapter repeat a request whose outcome nobody could
// check (social.StateResendFor).
func WithHumanDecision(ctx context.Context) context.Context {
	return context.WithValue(ctx, humanDecisionKey{}, true)
}

// HumanDecision reports whether ctx carries WithHumanDecision.
func HumanDecision(ctx context.Context) bool {
	v, _ := ctx.Value(humanDecisionKey{}).(bool)
	return v
}

// withoutHumanDecision is used by bulk actions: nobody looked at each target.
func withoutHumanDecision(ctx context.Context) context.Context {
	return context.WithValue(ctx, humanDecisionKey{}, false)
}

func stampResend(ctx context.Context, q *store.Queries, targetID uuid.UUID) error {
	if !HumanDecision(ctx) {
		return nil
	}
	return q.MarkHumanResend(ctx, targetID)
}
