package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/kittithon-p/dream-social/internal/app"
	"github.com/kittithon-p/dream-social/internal/platform/rotate"
)

// keys re-encrypts stored secrets with ENCRYPTION_ACTIVE_KEY. Order of a key change: add the new key to
// ENCRYPTION_KEYS, make it active, restart every service, run this, and only then remove the old key.
func keys(ctx context.Context, rt *app.Runtime, args []string) error {
	if len(args) != 1 || args[0] != "rotate" {
		return errors.New("usage: api keys rotate")
	}
	results, err := rotate.Run(ctx, rt.Pool, rt.Keys)
	left := 0
	for _, r := range results {
		fmt.Printf("%-45s re-encrypted %d, left %d\n", r.Place, r.Rotated, r.Left)
		left += r.Left
	}
	if err != nil {
		return err
	}
	if left > 0 {
		return fmt.Errorf("%d values could not be decrypted with any key in ENCRYPTION_KEYS: keep the old keys and check which one is missing", left)
	}
	fmt.Printf("every stored secret is sealed with key %q; older keys can be removed once no backup needs them\n", rt.Cfg.EncryptionActiveKey)
	return nil
}
