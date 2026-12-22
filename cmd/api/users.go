package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/kittithon-p/dream-social/internal/app"
	"github.com/kittithon-p/dream-social/internal/auth"
	"github.com/kittithon-p/dream-social/internal/platform/ratelimit"
)

// users runs operator actions on accounts.
func users(ctx context.Context, rt *app.Runtime, args []string) error {
	if len(args) != 2 || args[0] != "reset-2fa" {
		return errors.New("usage: api users reset-2fa <email>")
	}
	s := &auth.Service{Pool: rt.Pool, Cfg: rt.Cfg, Keys: rt.Keys, Limiter: ratelimit.NewRedis(rt.Redis), Log: rt.Log}
	if err := s.ResetTwoFactor(ctx, args[1]); err != nil {
		return err
	}
	fmt.Println("two-factor authentication turned off; every session of this account has ended")
	return nil
}
