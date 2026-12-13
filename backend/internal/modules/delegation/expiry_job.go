package delegation

import (
	"context"
	"time"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

const ExpirySweepInterval = time.Minute

type ExpirySweepArgs struct{}

func (ExpirySweepArgs) Kind() string { return "delegation.expire_sessions" }

func (ExpirySweepArgs) InsertOpts() river.InsertOpts {
	o := jobs.SweepOpts(ExpirySweepInterval)
	o.MaxAttempts = 3
	return o
}

type expiryWorker struct {
	river.WorkerDefaults[ExpirySweepArgs]
	m *Module
}

func (w *expiryWorker) Work(ctx context.Context, _ *river.Job[ExpirySweepArgs]) error {
	_, err := w.m.SweepExpiredDelegations(ctx)
	return err
}

func (w *expiryWorker) Timeout(*river.Job[ExpirySweepArgs]) time.Duration { return time.Minute }
