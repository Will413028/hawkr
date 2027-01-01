package catalog

import (
	"context"
	"errors"
	"sync"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/restock"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type recordedJobs struct {
	mu     sync.Mutex
	purges []ids.BuyerID
}

func (r *recordedJobs) Enqueue(ctx context.Context, args river.JobArgs, _ *river.InsertOpts) error {
	if _, ok := db.TxFrom(ctx); !ok {
		return errors.New("catalog test: job enqueued outside the write transaction")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	switch a := args.(type) {
	case restock.PurgeBuyerArgs:
		r.purges = append(r.purges, a.BuyerID)
	default:
		return errors.New("catalog test: unexpected job kind " + args.Kind())
	}
	return nil
}
