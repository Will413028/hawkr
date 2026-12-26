//go:build integration

package jobsfixture

import (
	"context"
	"errors"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

type Transactional struct{ Queue jobs.Enqueuer }

func (q Transactional) Enqueue(ctx context.Context, args river.JobArgs, opts *river.InsertOpts) error {
	if _, ok := db.TxFrom(ctx); !ok {
		return errors.New("enqueue outside transaction")
	}
	return q.Queue.Enqueue(ctx, args, opts)
}
