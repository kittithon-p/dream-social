package security

import (
	"context"
	"errors"
	"time"

	"golang.org/x/crypto/argon2"
)

// Every password hash takes argonMemoryKiB (19 MiB). Callers who are not signed in can ask for them, so only a few run
// at once and the rest wait: without this a burst of sign-in requests decides how much memory the process uses.
const hashConcurrency = 4

// ErrBusy means no hashing slot came free in time.
var ErrBusy = errors.New("security: too many password checks at once")

var (
	hashSlots = make(chan struct{}, hashConcurrency)
	hashWait  = 10 * time.Second
	// onHash is a test hook called while a slot is held.
	onHash func() (done func())
)

// derive is the only place that runs argon2.
func derive(ctx context.Context, password, salt []byte, iterations, memory uint32, threads uint8, length uint32) ([]byte, error) {
	wait := time.NewTimer(hashWait)
	defer wait.Stop()
	select {
	case hashSlots <- struct{}{}:
		defer func() { <-hashSlots }()
	case <-wait.C:
		return nil, ErrBusy
	case <-ctx.Done():
		return nil, ErrBusy
	}
	if onHash != nil {
		defer onHash()()
	}
	return argon2.IDKey(password, salt, iterations, memory, threads, length), nil
}
