package security

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestFewPasswordHashesRunAtOnce(t *testing.T) {
	ctx := context.Background()
	hash, err := HashPassword(ctx, "a long enough password")
	if err != nil {
		t.Fatal(err)
	}
	var running, most atomic.Int32
	onHash = func() func() {
		n := running.Add(1)
		for old := most.Load(); n > old && !most.CompareAndSwap(old, n); old = most.Load() {
		}
		return func() { running.Add(-1) }
	}
	hashWait = 5 * time.Minute // the race detector makes each hash slow
	defer func() { onHash, hashWait = nil, 10*time.Second }()
	var wg sync.WaitGroup
	for i := range 50 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if i%2 == 0 {
				if err := BurnPasswordCheck(ctx, "guess"); err != nil {
					t.Error(err)
				}
			} else if _, _, err := VerifyPassword(ctx, hash, "guess"); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if most.Load() > hashConcurrency || most.Load() < 2 {
		t.Fatalf("%d hashes ran at once", most.Load())
	}
}

func TestPasswordCheckGivesUpWhenNoSlotComesFree(t *testing.T) {
	for range hashConcurrency {
		hashSlots <- struct{}{}
	}
	hashWait = 10 * time.Millisecond
	defer func() {
		hashWait = 10 * time.Second
		for range hashConcurrency {
			<-hashSlots
		}
	}()
	// The unknown-address path must fail the same way as a real check.
	if err := BurnPasswordCheck(context.Background(), "x"); !errors.Is(err, ErrBusy) {
		t.Fatalf("err = %v", err)
	}
}
