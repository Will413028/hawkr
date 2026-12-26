package catalog

import (
	"context"
	"errors"
	"sync"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/restock"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/screen"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

type recordedJobs struct {
	mu       sync.Mutex
	products []uuid.UUID
	purges   []int64
}

func (r *recordedJobs) Enqueue(ctx context.Context, args river.JobArgs, _ *river.InsertOpts) error {
	if _, ok := db.TxFrom(ctx); !ok {
		return errors.New("catalog test: job enqueued outside the write transaction")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	switch a := args.(type) {
	case screen.Args:
		r.products = append(r.products, a.ProductID)
	case restock.PurgeBuyerArgs:
		r.purges = append(r.purges, a.BuyerID)
	default:
		return errors.New("catalog test: unexpected job kind " + args.Kind())
	}
	return nil
}
