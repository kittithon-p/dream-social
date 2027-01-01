package buffer

import (
	"context"
	"time"

	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/social/adapterkit"
)

// settle is how long a post may be missing from Buffer's list before the search stops.
const settle = 15 * time.Minute

// Reconcile implements social.Provider. It never reports that a post with an unknown outcome does not exist: only a
// person may have it sent again.
func (p *Provider) Reconcile(ctx context.Context, cred social.Credential, req social.PublishRequest) (social.ReconcileResult, error) {
	var none social.ReconcileResult
	key := cred.AccessToken
	st := adapterkit.NewState(req)
	if id := ownPost(st); id != "" {
		post, found, err := p.post(ctx, key, id)
		if err != nil {
			return none, unknown(err)
		}
		if !found {
			return social.ReconcileResult{Reason: CodePostMissing}, nil
		}
		return p.settled(post)
	}
	sent, ok := st.CreateSent()
	if !ok {
		// The marker is saved before createPost is sent, so nothing was sent.
		return adapterkit.NotFound(), nil
	}
	matches, err := p.findSent(ctx, key, req, st, sent)
	switch {
	case err != nil:
		return none, needsPerson("could not look for the post at Buffer", err)
	case len(matches) == 1:
		res, err := p.settled(matches[0])
		res.Searched = true
		return res, err
	case len(matches) == 0 && p.cfg.Clock().Sub(sent) < settle:
		return none, needsPerson("the post is not listed at Buffer yet", nil)
	}
	// A person decides, with "send again" on offer.
	return social.ReconcileResult{Reason: social.CodeResendNeedsConfirmation}, nil
}

// settled answers for a post that was found.
func (p *Provider) settled(x post) (social.ReconcileResult, error) {
	switch x.Status {
	case "sent":
		if !x.published() {
			return social.ReconcileResult{Reason: CodeReminder}, nil
		}
		res := social.ReconcileResult{Found: true, Definitive: true, ExternalID: x.ID, URL: x.ExternalLink}
		if x.SentAt != nil {
			res.PublishedAt = *x.SentAt
		}
		return res, nil
	case "error":
		// Not published. The engine queues the target again and Publish, which looks first, reports the failure.
		return adapterkit.NotFound(), nil
	case "draft", "needs_approval":
		return social.ReconcileResult{Reason: CodeApproval}, nil
	}
	return social.ReconcileResult{}, adapterkit.Unknown(codeProcessing, "Buffer has not finished sending the post")
}
