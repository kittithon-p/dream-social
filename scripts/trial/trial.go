package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kittithon-p/dream-social/internal/audit"
	"github.com/kittithon-p/dream-social/internal/platform/security"
	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/socialaccounts"
	"github.com/kittithon-p/dream-social/internal/store"
)

// Settings names the one account the tool may touch.
type Settings struct {
	Provider string
	Account  string
	Mark     string
}

func (s *Settings) valid() error {
	s.Account = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(s.Account)), "@")
	if s.Provider != social.Bluesky && s.Provider != social.Mastodon {
		return errors.New("set TRIAL_PROVIDER to bluesky or mastodon")
	}
	if s.Account == "" {
		return errors.New("set TRIAL_ACCOUNT to the handle of the test account (Mastodon: user@server)")
	}
	if s.Provider == social.Mastodon && !strings.Contains(s.Account, "@") {
		return errors.New("for Mastodon TRIAL_ACCOUNT is user@server")
	}
	if s.Mark == "" {
		s.Mark = "#dstrial"
	}
	return nil
}

// Account is the trial account as the database has it.
type Account = store.SocialAccount

// Trial is the tool with everything it talks to.
type Trial struct {
	Settings
	Pool           *pgxpool.Pool
	Keys           *security.Keyring
	Registry       *social.Registry
	Out            io.Writer
	RealPublishing bool
	Token          func(context.Context, social.Provider, Account) (social.Credential, error)
	Public         PublicHosts
}

func (t *Trial) say(format string, args ...any) { _, _ = fmt.Fprintf(t.Out, format+"\n", args...) }

// account finds the named account and nothing else.
func (t *Trial) account(ctx context.Context) (Account, error) {
	var ids []uuid.UUID
	rows, err := t.Pool.Query(ctx, `SELECT id FROM social_accounts WHERE deleted_at IS NULL AND provider = $1
		AND (lower(COALESCE(username, '')) = $2 OR lower(external_account_id) = $2)`, t.Provider, t.Account)
	if err != nil {
		return Account{}, err
	}
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return Account{}, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return Account{}, err
	}
	if len(ids) != 1 {
		return Account{}, fmt.Errorf("refusing to go on: %d connected %s accounts are named %q (there must be exactly one)", len(ids), t.Provider, t.Account)
	}
	return store.New(t.Pool).GetSocialAccountByID(ctx, ids[0])
}

// otherLive lists accounts besides the trial account that would post for real.
func (t *Trial) otherLive(ctx context.Context, trial uuid.UUID) ([]string, error) {
	rows, err := t.Pool.Query(ctx, `SELECT provider || ' ' || display_name FROM social_accounts WHERE deleted_at IS NULL AND publish_mode = 'live' AND provider <> 'mock' AND id <> $1`, trial)
	if err != nil {
		return nil, err
	}
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// Preflight says what would happen, and fails when something else could post for real.
func (t *Trial) Preflight(ctx context.Context) error {
	a, err := t.account(ctx)
	if err != nil {
		return err
	}
	t.say("trial account: %s %s, publish mode %s, status %s", a.Provider, t.Account, a.PublishMode, a.Status)
	t.say("ALLOW_REAL_PUBLISHING: %v", t.RealPublishing)
	others, err := t.otherLive(ctx, a.ID)
	if err != nil {
		return err
	}
	if len(others) > 0 {
		return fmt.Errorf("other accounts are in live mode, set them back first: %s", strings.Join(others, "; "))
	}
	t.say("no other account is in live mode")
	return nil
}

// target is one destination of the trial account.
type target struct {
	ID           uuid.UUID
	PostID       uuid.UUID
	WorkspaceID  uuid.UUID
	BrandID      uuid.UUID
	Status       string
	ExternalID   string
	Removed      bool
	Text         string
	FirstComment string
}

func (t *Trial) targets(ctx context.Context, account uuid.UUID) ([]target, error) {
	rows, err := t.Pool.Query(ctx, `SELECT pt.id, pt.post_id, pt.workspace_id, pt.brand_id, pt.status, COALESCE(pt.external_post_id, ''), pt.removed_at IS NOT NULL,
		COALESCE(pt.caption_override, v.caption), COALESCE(pt.first_comment_override, v.first_comment, '')
		FROM post_targets pt JOIN post_versions v ON v.id = pt.post_version_id WHERE pt.social_account_id = $1 ORDER BY pt.created_at`, account)
	if err != nil {
		return nil, err
	}
	var out []target
	for rows.Next() {
		var x target
		if err := rows.Scan(&x.ID, &x.PostID, &x.WorkspaceID, &x.BrandID, &x.Status, &x.ExternalID, &x.Removed, &x.Text, &x.FirstComment); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// Targets prints the destinations with their ids.
func (t *Trial) Targets(ctx context.Context) error {
	a, err := t.account(ctx)
	if err != nil {
		return err
	}
	list, err := t.targets(ctx, a.ID)
	for _, x := range list {
		t.say("%s  %-10s  %s", x.ID, x.Status, short(x.Text))
	}
	return err
}

func short(s string) string {
	r := []rune(strings.Join(strings.Fields(s), " "))
	if len(r) > 60 {
		return string(r[:60]) + "…"
	}
	return string(r)
}

// Check compares what the platform shows the public with the database.
func (t *Trial) Check(ctx context.Context) error {
	a, err := t.account(ctx)
	if err != nil {
		return err
	}
	posts, err := t.publicPosts(ctx, a)
	if err != nil {
		return err
	}
	list, err := t.targets(ctx, a.ID)
	if err != nil {
		return err
	}
	byID := map[string]publicPost{}
	for _, p := range posts {
		byID[p.ID] = p
	}
	problems := 0
	bad := func(format string, args ...any) { problems++; t.say("PROBLEM "+format, args...) }
	known := map[string]bool{}
	for _, x := range list {
		p, public := byID[x.ExternalID]
		if x.ExternalID != "" {
			known[x.ExternalID] = true
		}
		// Posts with this text that are not replies: more than one means it went out twice.
		same := 0
		for _, q := range posts {
			if q.ReplyTo == "" && x.Text != "" && sameText(q.Text, x.Text) {
				same++
			}
		}
		switch {
		case x.Status == "PUBLISHED" && !x.Removed && !public:
			bad("%s is PUBLISHED here but not on the platform: %s", x.ID, short(x.Text))
		case x.Removed && public:
			bad("%s is marked deleted here but still on the platform: %s", x.ID, short(x.Text))
		case x.Status != "PUBLISHED" && same > 0:
			bad("%s is %s here but its text is on the platform %d time(s): %s", x.ID, x.Status, same, short(x.Text))
		case x.Status == "PUBLISHED" && !x.Removed && same > 1:
			bad("%s is on the platform %d times: %s", x.ID, same, short(x.Text))
		case x.Status == "PUBLISHED" && !x.Removed:
			replies := 0
			for _, q := range posts {
				if q.ReplyTo == x.ExternalID {
					known[q.ID] = true
					replies++
				}
			}
			want := 0
			if x.FirstComment != "" {
				want = 1
			}
			if replies != want {
				bad("%s should have %d first comment(s), the platform shows %d: %s", x.ID, want, replies, short(x.Text))
			} else {
				t.say("ok      %s once, %d image(s)%s, %d without alt text: %s", x.ID, p.Images, videoNote(p.Video), p.NoAlt, short(x.Text))
			}
		default:
			t.say("ok      %s %s, nothing public: %s", x.ID, x.Status, short(x.Text))
		}
	}
	for _, p := range posts {
		if !known[p.ID] {
			bad("a post on the platform that the database does not know: %s %s", p.ID, short(p.Text))
		}
	}
	t.say("%d public post(s), %d destination(s), %d problem(s)", len(posts), len(list), problems)
	if problems > 0 {
		return errors.New("the platform and the database disagree")
	}
	return nil
}

func videoNote(v bool) string {
	if v {
		return ", video"
	}
	return ""
}

// sameText ignores how white space was laid out: Mastodon returns HTML.
func sameText(public, ours string) bool {
	squash := func(s string) string { return strings.Join(strings.Fields(s), "") }
	return strings.HasPrefix(squash(public), squash(ours))
}

// Cleanup deletes what the trial put on the platform: posts the database knows, replies to them, and posts carrying
// the trial mark. Anything else on the account is left alone and listed.
func (t *Trial) Cleanup(ctx context.Context, yes bool) error {
	a, err := t.account(ctx)
	if err != nil {
		return err
	}
	if !t.RealPublishing || a.PublishMode != "live" {
		return errors.New("deleting needs what publishing needs: ALLOW_REAL_PUBLISHING=true and the trial account in live mode")
	}
	posts, err := t.publicPosts(ctx, a)
	if err != nil {
		return err
	}
	list, err := t.targets(ctx, a.ID)
	if err != nil {
		return err
	}
	ours := map[string]bool{}
	for _, x := range list {
		if x.ExternalID != "" {
			ours[x.ExternalID] = true
		}
	}
	var del []publicPost
	for _, p := range posts {
		if ours[p.ID] || ours[p.ReplyTo] || strings.Contains(p.Text, t.Mark) {
			del = append(del, p)
		} else {
			t.say("left alone (not from the trial): %s %s", p.ID, short(p.Text))
		}
	}
	// Replies first, so that no thread is left pointing at nothing.
	slices.SortStableFunc(del, func(x, y publicPost) int { return boolRank(x.ReplyTo == "") - boolRank(y.ReplyTo == "") })
	if !yes {
		for _, p := range del {
			t.say("would delete %s %s", p.ID, short(p.Text))
		}
		t.say("%d post(s). Run again with --yes to delete them.", len(del))
		return nil
	}
	provider, ok := t.Registry.Get(a.Provider)
	if !ok {
		return errors.New("the provider is not registered")
	}
	deleter, ok := provider.(social.Deleter)
	if !ok {
		return errors.New("this platform does not let apps delete posts")
	}
	cred, err := t.Token(ctx, provider, a)
	if err != nil {
		return err
	}
	acct := social.Account{ID: a.ID.String(), ExternalAccountID: a.ExternalAccountID}
	if a.InstanceUrl != nil {
		acct.InstanceURL = *a.InstanceUrl
	}
	failed := 0
	for _, p := range del {
		if err := deleter.Delete(ctx, cred, acct, p.ID); err != nil {
			failed++
			t.say("NOT deleted %s: %s", p.ID, social.AsError(err).Message)
			continue
		}
		t.say("deleted %s %s", p.ID, short(p.Text))
		for _, x := range list {
			if x.ExternalID != p.ID || x.Removed {
				continue
			}
			q := store.New(t.Pool)
			if n, err := q.TargetMarkRemoved(ctx, x.ID); err != nil {
				return err
			} else if n > 0 {
				meta := map[string]any{"target_id": x.ID.String(), "by": "scripts/trial"}
				if err := audit.Record(ctx, q, "scripts/trial", audit.Entry{WorkspaceID: &x.WorkspaceID, BrandID: &x.BrandID, Action: "post.delete_published",
					TargetType: "post", TargetID: x.PostID.String(), Metadata: meta}); err != nil {
					return err
				}
			}
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d post(s) could not be deleted: delete them by hand on the platform", failed)
	}
	return nil
}

func boolRank(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (t *Trial) credential(ctx context.Context, a Account) (social.Credential, error) {
	return socialaccounts.LoadCredential(ctx, store.New(t.Pool), t.Keys, a.ID)
}
