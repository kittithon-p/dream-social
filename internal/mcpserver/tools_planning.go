package mcpserver

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/kittithon-p/dream-social/internal/oauthserver"
	"github.com/kittithon-p/dream-social/internal/posts/compose"
	"github.com/kittithon-p/dream-social/internal/rbac"
	"github.com/kittithon-p/dream-social/internal/scheduling"
	"github.com/kittithon-p/dream-social/internal/store"
)

// Free slots come from the scheduling engine and media checks from the composer: the same rules the dashboard applies.

const (
	maxSlots = 20
	// slotCandidates is how many free slots of the first account are tried against the other accounts.
	slotCandidates = 60
)

type (
	slotTarget struct {
		wsArgs
		SocialAccountIDs []string `json:"social_account_ids" jsonschema:"accounts that must all be free; one brand"`
		ContentFormat    string   `json:"content_format,omitempty" jsonschema:"feed (default), reel, story, short"`
		ContentKind      string   `json:"content_kind,omitempty" jsonschema:"for example post, reel, poster"`
		After            string   `json:"after,omitempty" jsonschema:"RFC 3339, default now"`
		ExpiresAt        string   `json:"expires_at,omitempty" jsonschema:"RFC 3339: no slot after this time"`
	}
	slotsArgs struct {
		slotTarget
		Count int `json:"count,omitempty" jsonschema:"1-20, default 5"`
	}
	validateTarget struct {
		SocialAccountID string `json:"social_account_id"`
		ContentFormat   string `json:"content_format,omitempty"`
	}
	validateArgs struct {
		wsArgs
		MediaID string           `json:"media_id"`
		Targets []validateTarget `json:"targets"`
	}
)

// account loads a social account of the workspace that the grant's brands cover.
func (s *Server) account(ctx context.Context, g *grant, raw string) (store.SocialAccount, error) {
	id, err := parseID("social_account_id", raw)
	if err != nil {
		return store.SocialAccount{}, err
	}
	a, err := store.New(s.cfg.Pool).GetSocialAccount(ctx, store.GetSocialAccountParams{WorkspaceID: g.WorkspaceID, ID: id})
	if isNotFound(err) || (err == nil && !g.Access.CanAccessBrand(a.BrandID)) {
		return store.SocialAccount{}, errNotFound
	}
	return a, err
}

func optionalTime(field, v string) (*time.Time, error) {
	if v == "" {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339, v)
	if err != nil {
		return nil, errTool("validation_failed", field+" must be RFC 3339")
	}
	return &t, nil
}

// freeSlots returns up to n times that satisfy the rules of every account.
func (s *Server) freeSlots(ctx context.Context, g *grant, in slotTarget, n int) (Result, error) {
	if s.cfg.Slots == nil {
		return Result{}, errTool("not_available", "scheduling is not configured")
	}
	if len(in.SocialAccountIDs) == 0 || len(in.SocialAccountIDs) > 10 {
		return Result{}, errTool("validation_failed", "social_account_ids needs 1 to 10 accounts")
	}
	after := s.now()
	if t, err := optionalTime("after", in.After); err != nil {
		return Result{}, err
	} else if t != nil && t.After(after) {
		after = *t
	}
	expires, err := optionalTime("expires_at", in.ExpiresAt)
	if err != nil {
		return Result{}, err
	}
	format, kind := in.ContentFormat, in.ContentKind
	if format == "" {
		format = "feed"
	}
	if kind == "" {
		kind = "post"
	}
	var targets []scheduling.Target
	for _, raw := range in.SocialAccountIDs {
		a, err := s.account(ctx, g, raw)
		if err != nil {
			return Result{}, err
		}
		if len(targets) > 0 && targets[0].BrandID != a.BrandID {
			return Result{}, errTool("validation_failed", "the accounts must belong to one brand")
		}
		targets = append(targets, scheduling.Target{WorkspaceID: g.WorkspaceID, BrandID: a.BrandID, AccountID: a.ID, Format: format, ContentKind: kind,
			ExpiresAt: expires})
	}
	q := store.New(s.cfg.Pool)
	want := n
	if len(targets) > 1 {
		want = slotCandidates
	}
	candidates, err := s.cfg.Slots.AvailableSlots(ctx, q, targets[0], after, want)
	if err != nil && !errors.Is(err, scheduling.ErrNoSlot) {
		return Result{}, err
	}
	slots := []string{}
	for _, at := range candidates {
		free := true
		for _, t := range targets[1:] {
			violations, err := s.cfg.Slots.Validate(ctx, q, t, at)
			if err != nil {
				return Result{}, err
			}
			free = free && len(violations) == 0
		}
		if free {
			slots = append(slots, at.UTC().Format(time.RFC3339))
		}
		if len(slots) == n {
			break
		}
	}
	return Result{Data: map[string]any{"slots": slots, "note": "free now; a slot is only taken when schedule_post succeeds"}}, nil
}

func (s *Server) validateMedia(ctx context.Context, g *grant, in validateArgs) (Result, error) {
	id, err := parseID("media_id", in.MediaID)
	if err != nil {
		return Result{}, err
	}
	m, err := store.New(s.cfg.Pool).GetMediaAsset(ctx, store.GetMediaAssetParams{WorkspaceID: g.WorkspaceID, ID: id})
	if isNotFound(err) || (err == nil && !g.Access.CanAccessBrand(m.BrandID)) {
		return Result{}, errNotFound
	}
	if err != nil {
		return Result{}, err
	}
	if len(in.Targets) == 0 || len(in.Targets) > 20 {
		return Result{}, errTool("validation_failed", "targets needs 1 to 20 entries")
	}
	c := compose.Content{ContentKind: "post", Media: []compose.Media{{AssetID: m.ID, Kind: m.Kind, Status: m.Status, MimeType: m.MimeType,
		SizeBytes: m.SizeBytes}}}
	for _, t := range in.Targets {
		a, err := s.account(ctx, g, t.SocialAccountID)
		if err != nil {
			return Result{}, err
		}
		if a.BrandID != m.BrandID {
			return Result{}, errNotFound // media and accounts never cross brands
		}
		format := t.ContentFormat
		if format == "" {
			format = "feed"
		}
		c.Targets = append(c.Targets, compose.Target{SocialAccountID: a.ID, Provider: a.Provider, Format: format, AccountName: a.DisplayName,
			AccountStatus: a.Status})
	}
	_, issues := compose.Check(c, "", true)
	if issues == nil {
		issues = []compose.Issue{}
	}
	return Result{Data: map[string]any{"valid": !compose.HasErrors(issues), "issues": slices.Clip(issues),
		"note": "checks readiness, format support and attachment counts for this one file; platform limits on size, dimensions, " +
			"duration and codec are only enforced at publish time"}}, nil
}

func (s *Server) registerPlanningTools() {
	read := func(name, title, desc, perm string) spec {
		return spec{name: name, title: title, desc: desc, scope: oauthserver.ScopeRead, perm: perm, readOnly: true}
	}
	register(s, tool[slotsArgs]{spec: read("get_available_slots", "Get available slots", "Free posting times that satisfy the rules of every account.", rbac.PermPostsRead),
		run: func(ctx context.Context, g *grant, in slotsArgs) (Result, error) {
			n := in.Count
			if n <= 0 {
				n = 5
			}
			return s.freeSlots(ctx, g, in.slotTarget, min(n, maxSlots))
		}})
	register(s, tool[slotTarget]{spec: read("get_next_available_slot", "Get next available slot", "The next free posting time for all the accounts.", rbac.PermPostsRead),
		run: func(ctx context.Context, g *grant, in slotTarget) (Result, error) { return s.freeSlots(ctx, g, in, 1) }})
	register(s, tool[validateArgs]{spec: read("validate_media", "Validate media", "Check whether a media file can be used for accounts and formats. Changes nothing.", rbac.PermMediaRead),
		run: s.validateMedia})
}
