package media

import (
	"context"
	"sync"

	"github.com/google/uuid"
)

// completing holds the uploads this process is checking right now. Checking copies the whole file, so several calls for
// one upload wait for the first instead of each making a copy of their own.
var completing sync.Map // uuid.UUID → chan struct{}, closed when done

func lockUpload(ctx context.Context, id uuid.UUID) (unlock func(), err error) {
	mine := make(chan struct{})
	for {
		other, busy := completing.LoadOrStore(id, mine)
		if !busy {
			return func() {
				completing.Delete(id)
				close(mine)
			}, nil
		}
		select {
		case <-other.(chan struct{}):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}
