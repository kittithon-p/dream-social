// Package pubtest builds publishing fixtures (workspace, brands, social accounts, approved posts with targets) for
// integration tests of the scheduling and publishing engines. Test-only: it is never imported by production code.
package pubtest

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kittithon-p/dream-social/internal/store"
)

var seq atomic.Int64

func uniq() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return fmt.Sprintf("%d%s", seq.Add(1), hex.EncodeToString(b))
}

// Fixture owns one workspace and its owner.
type Fixture struct {
	Pool        *pgxpool.Pool
	Q           *store.Queries
	UserID      uuid.UUID
	WorkspaceID uuid.UUID
}

// New creates a user and a workspace.
func New(t testing.TB, pool *pgxpool.Pool) *Fixture {
	t.Helper()
	ctx := context.Background()
	q := store.New(pool)
	u, err := q.CreateUser(ctx, store.CreateUserParams{Email: "owner-" + uniq() + "@example.com", DisplayName: "Owner", Locale: "th", Timezone: "Asia/Bangkok"})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	ws, err := q.CreateWorkspace(ctx, store.CreateWorkspaceParams{Name: "Dream", Slug: "ws-" + uniq(), Timezone: "Asia/Bangkok", Locale: "th", Currency: "THB", CreatedBy: &u.ID})
	if err != nil {
		t.Fatalf("create workspace: %v", err)
	}
	return &Fixture{Pool: pool, Q: q, UserID: u.ID, WorkspaceID: ws.ID}
}

// Brand creates an active brand; approvalPolicy is the JSON policy ("" = default, approval required).
func (f *Fixture) Brand(t testing.TB, name, approvalPolicy string) store.Brand {
	t.Helper()
	if approvalPolicy == "" {
		approvalPolicy = "{}"
	}
	b, err := f.Q.CreateBrand(context.Background(), store.CreateBrandParams{WorkspaceID: f.WorkspaceID, Name: name, Slug: strings.ToLower(name) + "-" + uniq(),
		Color: "#354FCC", Timezone: "Asia/Bangkok", DefaultLanguage: "th", AiSettings: json.RawMessage("{}"), PublishingRules: json.RawMessage("{}"),
		ApprovalPolicy: json.RawMessage(approvalPolicy)})
	if err != nil {
		t.Fatalf("create brand: %v", err)
	}
	return b
}

// Account connects a social account to the brand (mode: validate_only | live).
func (f *Fixture) Account(t testing.TB, b store.Brand, provider, mode string) store.SocialAccount {
	t.Helper()
	if mode == "" {
		mode = "validate_only"
	}
	a, err := f.Q.CreateSocialAccount(context.Background(), store.CreateSocialAccountParams{WorkspaceID: f.WorkspaceID, BrandID: b.ID, Provider: provider,
		ExternalAccountID: "ext-" + uniq(), DisplayName: provider + " " + b.Name, PublishMode: mode, CapabilityFlags: json.RawMessage("{}"), ConnectedBy: &f.UserID})
	if err != nil {
		t.Fatalf("create account: %v", err)
	}
	return a
}

// PostSpec describes a post to create.
type PostSpec struct {
	Brand         store.Brand
	Accounts      []store.SocialAccount
	Caption       string
	FirstComment  string
	ContentKind   string // default feed
	Format        string // target content_format, default feed
	ExpiresAt     *time.Time
	Unapproved    bool       // leave the post DRAFT (no approved version)
	TargetStatus  string     // default APPROVED (DRAFT when Unapproved)
	ScheduledAt   *time.Time // target scheduled_at
	TargetOptions []string   // per-account options JSON, e.g. {"mock":"fail"}
}

// Post is a created post with its version and targets (in account order).
type Post struct {
	Post    store.Post
	Version store.PostVersion
	Targets []store.PostTarget
}

// Post creates a post, one version, the approval (unless Unapproved) and one target per account.
func (f *Fixture) Post(t testing.TB, s PostSpec) Post {
	t.Helper()
	ctx := context.Background()
	if s.ContentKind == "" {
		s.ContentKind = "feed"
	}
	if s.Format == "" {
		s.Format = "feed"
	}
	if s.Caption == "" {
		s.Caption = "โพสต์ทดสอบ " + uniq()
	}
	p, err := f.Q.CreatePost(ctx, store.CreatePostParams{WorkspaceID: f.WorkspaceID, BrandID: s.Brand.ID, Title: "test", ContentKind: s.ContentKind,
		ExpiresAt: s.ExpiresAt, Source: "manual", CreatedByType: "user", CreatedByUserID: &f.UserID})
	if err != nil {
		t.Fatalf("create post: %v", err)
	}
	sum := sha256.Sum256([]byte(s.Caption))
	v, err := f.Q.CreatePostVersion(ctx, store.CreatePostVersionParams{WorkspaceID: f.WorkspaceID, BrandID: s.Brand.ID, PostID: p.ID, VersionNo: 1,
		Caption: s.Caption, FirstComment: s.FirstComment, Utm: json.RawMessage("{}"), Hashtags: []string{}, PlatformOverrides: json.RawMessage("{}"),
		ContentHash: sum[:], CreatedByType: "user", CreatedByUserID: &f.UserID})
	if err != nil {
		t.Fatalf("create version: %v", err)
	}
	if err := f.Q.SetPostCurrentVersion(ctx, store.SetPostCurrentVersionParams{VersionID: &v.ID, ID: p.ID}); err != nil {
		t.Fatalf("set current version: %v", err)
	}
	status := s.TargetStatus
	if !s.Unapproved {
		if err := f.Q.SetPostApprovedVersion(ctx, store.SetPostApprovedVersionParams{VersionID: &v.ID, ID: p.ID}); err != nil {
			t.Fatalf("approve: %v", err)
		}
		if status == "" {
			status = "APPROVED"
		}
	} else if status == "" {
		status = "DRAFT"
	}
	out := Post{Version: v}
	for i, a := range s.Accounts {
		opts := "{}"
		if i < len(s.TargetOptions) && s.TargetOptions[i] != "" {
			opts = s.TargetOptions[i]
		}
		tg, err := f.Q.CreatePostTarget(ctx, store.CreatePostTargetParams{WorkspaceID: f.WorkspaceID, BrandID: s.Brand.ID, PostID: p.ID, PostVersionID: v.ID,
			SocialAccountID: a.ID, Provider: a.Provider, ContentFormat: s.Format, Options: json.RawMessage(opts), Status: status, ScheduledAt: s.ScheduledAt})
		if err != nil {
			t.Fatalf("create target: %v", err)
		}
		out.Targets = append(out.Targets, tg)
	}
	if out.Post, err = f.Q.GetPost(ctx, store.GetPostParams{WorkspaceID: f.WorkspaceID, ID: p.ID}); err != nil {
		t.Fatalf("reload post: %v", err)
	}
	return out
}

// Exec runs raw SQL (test manipulation such as expiring leases).
func (f *Fixture) Exec(t testing.TB, sql string, args ...any) {
	t.Helper()
	if _, err := f.Pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("exec %q: %v", sql, err)
	}
}
