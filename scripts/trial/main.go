// Command trial helps with the first test against a real Bluesky or Mastodon account (docs/REAL_ACCOUNT_TRIAL.md).
//
//	go run ./scripts/trial preflight         which account, which mode, is any other account live
//	go run ./scripts/trial targets           the trial account's destinations in the database
//	go run ./scripts/trial check             compare the account's public posts with the database
//	go run ./scripts/trial cleanup [--yes]   delete the trial posts (only lists them without --yes)
//
// It works on one account only, the one named by TRIAL_PROVIDER (bluesky or mastodon) and TRIAL_ACCOUNT (the handle,
// or user@server). It needs the same environment as the worker. TRIAL_MARK (default #dstrial) marks trial texts.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/kittithon-p/dream-social/internal/app"
	"github.com/kittithon-p/dream-social/internal/publishing"
	"github.com/kittithon-p/dream-social/internal/social"
)

func main() {
	if err := run(context.Background(), os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, out io.Writer) error {
	if len(args) == 0 {
		return errors.New("usage: trial preflight|targets|check|cleanup [--yes]")
	}
	set := Settings{Provider: os.Getenv("TRIAL_PROVIDER"), Account: os.Getenv("TRIAL_ACCOUNT"), Mark: os.Getenv("TRIAL_MARK")}
	if err := set.valid(); err != nil {
		return err
	}
	// The runtime logs to stdout; keep the report readable.
	if os.Getenv("LOG_LEVEL") == "" {
		_ = os.Setenv("LOG_LEVEL", "error")
	}
	rt, err := app.Bootstrap(ctx, "trial")
	if err != nil {
		return err
	}
	defer rt.Close()
	content, err := rt.BuildContent(ctx)
	if err != nil {
		return err
	}
	t := &Trial{Settings: set, Pool: rt.Pool, Keys: rt.Keys, Out: out, RealPublishing: rt.Cfg.Publishing.AllowRealPublishing,
		// The adapter comes with the token: it is the one of the app the token was issued to.
		Token: func(ctx context.Context, a Account) (social.Provider, social.Credential, error) {
			res, err := content.Engine.Tokens().Fresh(ctx, a.ID, time.Minute, nil)
			cred, err := usable(res, err)
			return res.Provider, cred, err
		}}
	switch args[0] {
	case "preflight":
		return t.Preflight(ctx)
	case "targets":
		return t.Targets(ctx)
	case "check":
		return t.Check(ctx)
	case "cleanup":
		return t.Cleanup(ctx, len(args) > 1 && strings.TrimSpace(args[1]) == "--yes")
	}
	return fmt.Errorf("unknown command %q", args[0])
}

func usable(res publishing.FreshToken, err error) (social.Credential, error) {
	switch {
	case err != nil:
		return social.Credential{}, err
	case res.Missing:
		return social.Credential{}, errors.New("the account has no stored credential: connect it again")
	case res.Failure != nil || res.NeedsReconnect:
		return social.Credential{}, errors.New("the account needs to be connected again")
	}
	return res.Credential, nil
}
