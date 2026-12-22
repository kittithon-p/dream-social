package adapterkit

import (
	"context"
	"time"

	"github.com/kittithon-p/dream-social/internal/social"
)

// Platforms without a reliable idempotency key need a marker saved before the request that creates the post: a later
// attempt that finds it must look the post up before creating it again.

const keyCreateSent = social.StateCreateSent

// Creating checkpoints that the post-creating request is about to be sent. The time of the first request whose outcome
// is still unknown is kept: platforms forget keys counting from then, and a later attempt must look the post up.
// A person's permission to send that request again is used up here, before it is sent, so that it cannot authorise a
// later automatic repeat as well.
func (s *State) Creating(ctx context.Context, now time.Time) error {
	if s.Str(keyCreateSent) != "" {
		if s.ResendRequested() {
			return s.Delete(ctx, social.StateResendFor)
		}
		return nil
	}
	return s.Save(ctx, map[string]any{keyCreateSent: now.UTC().Format(time.RFC3339Nano)})
}

// forgetUnsent removes the marker after a request that provably created nothing, unless an earlier request may have.
func (s *State) forgetUnsent(ctx context.Context) {
	if !s.earlier {
		_ = s.Delete(ctx, keyCreateSent)
	}
}

// ResendRequested reports that a person chose to send again after the create request recorded in the state.
func (s *State) ResendRequested() bool {
	sent := s.Str(keyCreateSent)
	return sent != "" && s.Str(social.StateResendFor) == sent
}

// ForgetCreate drops the "request sent" marker and the given keys so the request is made afresh.
func (s *State) ForgetCreate(ctx context.Context, keys ...string) error {
	s.earlier = false
	return s.Delete(ctx, append(keys, keyCreateSent, social.StateResendFor)...)
}

// CreateSent reports when the post-creating request was sent without a known outcome.
func (s *State) CreateSent() (time.Time, bool) { return s.Time(keyCreateSent) }

// CreateFailed handles a failed create request. When err proves that nothing was created the marker is removed and
// err is returned unchanged; otherwise the error becomes Unknown so the engine reconciles instead of retrying.
func (s *State) CreateFailed(ctx context.Context, err error) error {
	if !MayHaveCreated(err) {
		s.forgetUnsent(ctx)
	}
	return NonRepeatable(err)
}

// CreateFailedRepeatable is CreateFailed for platforms where the same request may safely be sent again (idempotency
// key, chosen record key): the error keeps its kind, only the marker is removed when nothing was created.
func (s *State) CreateFailedRepeatable(ctx context.Context, err error) error {
	if !MayHaveCreated(err) {
		s.forgetUnsent(ctx)
	}
	return err
}

// MayHaveCreated reports whether a failed create request may still have created the post.
func MayHaveCreated(err error) bool {
	e := social.AsError(err)
	return e.Kind == social.Unknown || (e.Kind == social.Retryable && e.HTTPStatus >= 500)
}

// NonRepeatable is for create/publish calls that would duplicate the post if sent again: a failure that may have
// created it (timeout, 5xx) becomes Unknown so the engine reconciles before any retry.
func NonRepeatable(err error) error {
	if err == nil || !MayHaveCreated(err) {
		return err
	}
	cp := *social.AsError(err)
	cp.Kind = social.Unknown
	return &cp
}

// LookupError keeps a failed "was it created?" lookup from failing the target for good: the post may exist.
func LookupError(err error) error {
	e := social.AsError(err)
	if e.Kind != social.Permanent {
		return e
	}
	cp := *e
	cp.Kind = social.Unknown
	return &cp
}
