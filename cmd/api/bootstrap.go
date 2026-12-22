package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/kittithon-p/dream-social/internal/app"
	"github.com/kittithon-p/dream-social/internal/auth"
	"github.com/kittithon-p/dream-social/internal/branding"
	"github.com/kittithon-p/dream-social/internal/locales"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/security"
	"github.com/kittithon-p/dream-social/internal/scheduling"
	"github.com/kittithon-p/dream-social/internal/store"
	"github.com/kittithon-p/dream-social/internal/workspace"
	"github.com/kittithon-p/dream-social/internal/workspace/slug"
)

// brandColors gives each bootstrapped brand its own colour, so the calendar can tell them apart.
var brandColors = []string{"#354FCC", "#0F8A5F", "#B4530A", "#A21CAF", "#0E7490", "#BE123C"}

// bootstrap creates the first super-admin/owner, the first workspace and any brands listed in BOOTSTRAP_BRANDS (none by
// default: they can be created in the dashboard). BOOTSTRAP_TIMEZONE and BOOTSTRAP_LOCALE (en or th) set the owner's and
// the workspace's defaults. It refuses to run when any user exists, so it is safe to leave in scripts.
func bootstrap(ctx context.Context, rt *app.Runtime, getenv func(string) string) error {
	email := auth.NormalizeEmail(getenv("BOOTSTRAP_EMAIL"))
	password := getenv("BOOTSTRAP_PASSWORD")
	name := strings.TrimSpace(getenv("BOOTSTRAP_NAME"))
	wsName := strings.TrimSpace(getenv("BOOTSTRAP_WORKSPACE"))
	brandList := getenv("BOOTSTRAP_BRANDS")
	if name == "" {
		name = "Owner"
	}
	if wsName == "" {
		wsName = branding.Name()
	}
	tz, locale := strings.TrimSpace(getenv("BOOTSTRAP_TIMEZONE")), strings.TrimSpace(getenv("BOOTSTRAP_LOCALE"))
	if tz == "" {
		tz = "UTC"
	}
	if !auth.ValidTimezone(tz) {
		return errors.New("BOOTSTRAP_TIMEZONE must be an IANA time zone such as Asia/Bangkok")
	}
	if locale == "" {
		locale = "en"
	}
	locale, ok := locales.ResolveEnabled(locale)
	if !ok {
		return errors.New("BOOTSTRAP_LOCALE must be a supported language code such as en or th")
	}
	if email == "" {
		return errors.New("BOOTSTRAP_EMAIL must be a valid e-mail address")
	}
	if reason := security.ValidatePassword(password, email); reason != "" {
		return fmt.Errorf("BOOTSTRAP_PASSWORD %s", reason)
	}
	hash, err := security.HashPassword(ctx, password)
	if err != nil {
		return err
	}
	return db.InTx(ctx, rt.Pool, func(q *store.Queries) error {
		if n, err := q.CountUsers(ctx); err != nil {
			return err
		} else if n > 0 {
			return errors.New("bootstrap refused: users already exist")
		}
		now := time.Now()
		u, err := q.CreateUser(ctx, store.CreateUserParams{Email: email, PasswordHash: &hash, DisplayName: name, Locale: locale, Timezone: tz, IsSuperAdmin: true, EmailVerifiedAt: &now, PasswordChangedAt: &now})
		if err != nil {
			return err
		}
		ws, err := auth.CreateWorkspaceWithOwner(ctx, q, wsName, slug.Make(wsName), tz, locale, u.ID)
		if err != nil {
			return err
		}
		rules, _ := json.Marshal(workspace.DefaultPublishingRules())
		policy, _ := json.Marshal(workspace.DefaultApprovalPolicy())
		for i, b := range strings.Split(brandList, ",") {
			b = strings.TrimSpace(b)
			if b == "" {
				continue
			}
			created, err := q.CreateBrand(ctx, store.CreateBrandParams{WorkspaceID: ws.ID, Name: b, Slug: slug.Make(b), Color: brandColors[i%len(brandColors)], Timezone: tz, DefaultLanguage: locale,
				AiSettings: json.RawMessage(`{"forbidden_words":[]}`), PublishingRules: rules, ApprovalPolicy: policy})
			if err != nil {
				return fmt.Errorf("create brand %s: %w", b, err)
			}
			d := workspace.DefaultPublishingRules()
			if err := scheduling.SaveBrandRules(ctx, q, ws.ID, created.ID, scheduling.BrandRules{Timezone: created.Timezone, MinIntervalMinutes: d.MinIntervalMinutes,
				DailyPostLimit: d.DailyPostLimit, ReelsMinLeadMinutes: d.ReelsMinLeadMinutes, DuplicateCheck: d.DuplicateCheck, BlockExpiredContent: d.BlockExpiredContent}); err != nil {
				return fmt.Errorf("posting rules of %s: %w", b, err)
			}
		}
		fmt.Printf("created owner %s and workspace %q (%s)\n", u.Email, ws.Name, ws.ID)
		return nil
	})
}
