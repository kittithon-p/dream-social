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
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/security"
	"github.com/kittithon-p/dream-social/internal/store"
	"github.com/kittithon-p/dream-social/internal/workspace"
	"github.com/kittithon-p/dream-social/internal/workspace/slug"
)

// bootstrap creates the first super-admin/owner, the first workspace and the brands listed in BOOTSTRAP_BRANDS
// (default "SunnyBooks,Green4Living"). It refuses to run when any user exists, so it is safe to leave in scripts.
// Brands added later are created from the dashboard without code changes.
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
		wsName = "Dream Social"
	}
	if brandList == "" {
		brandList = "SunnyBooks,Green4Living"
	}
	if email == "" {
		return errors.New("BOOTSTRAP_EMAIL must be a valid e-mail address")
	}
	if reason := security.ValidatePassword(password, email); reason != "" {
		return fmt.Errorf("BOOTSTRAP_PASSWORD %s", reason)
	}
	hash, err := security.HashPassword(password)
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
		u, err := q.CreateUser(ctx, store.CreateUserParams{Email: email, PasswordHash: &hash, DisplayName: name, Locale: "th", Timezone: "Asia/Bangkok", IsSuperAdmin: true, EmailVerifiedAt: &now, PasswordChangedAt: &now})
		if err != nil {
			return err
		}
		ws, err := auth.CreateWorkspaceWithOwner(ctx, q, wsName, slug.Make(wsName), "Asia/Bangkok", u.ID)
		if err != nil {
			return err
		}
		rules, _ := json.Marshal(workspace.DefaultPublishingRules())
		policy, _ := json.Marshal(workspace.DefaultApprovalPolicy())
		for _, b := range strings.Split(brandList, ",") {
			b = strings.TrimSpace(b)
			if b == "" {
				continue
			}
			if _, err := q.CreateBrand(ctx, store.CreateBrandParams{WorkspaceID: ws.ID, Name: b, Slug: slug.Make(b), Color: "#354FCC", Timezone: "Asia/Bangkok", DefaultLanguage: "th",
				AiSettings: json.RawMessage(`{"forbidden_words":[]}`), PublishingRules: rules, ApprovalPolicy: policy}); err != nil {
				return fmt.Errorf("create brand %s: %w", b, err)
			}
		}
		fmt.Printf("created owner %s and workspace %q (%s)\n", u.Email, ws.Name, ws.ID)
		return nil
	})
}
