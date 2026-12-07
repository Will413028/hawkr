package catalog

import (
	"context"
	"errors"
	"sync"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/screen"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

type recordedJobs struct {
	mu       sync.Mutex
	products []uuid.UUID
}

func (r *recordedJobs) Enqueue(ctx context.Context, args river.JobArgs, _ *river.InsertOpts) error {
	if _, ok := db.TxFrom(ctx); !ok {
		return errors.New("catalog test: job enqueued outside the write transaction")
	}
	a, ok := args.(screen.Args)
	if !ok {
		return errors.New("catalog test: unexpected job kind " + args.Kind())
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.products = append(r.products, a.ProductID)
	return nil
}
