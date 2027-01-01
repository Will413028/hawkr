package purge

import (
	"context"
	"time"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/review/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

type HideSweepArgs struct{}

func (HideSweepArgs) Kind() string { return "review.hide_sweep" }

func (HideSweepArgs) InsertOpts() river.InsertOpts {
	o := jobs.SweepOpts(SweepInterval)
	o.MaxAttempts = 1
	return o
}

func (s *Service) SweepHide(ctx context.Context) (int, error) {
	return jobs.EnqueuePages(ctx, s.d.DB, sweepBatch, func(ctx context.Context, after ids.BuyerID) ([]ids.BuyerID, error) {
		return s.q(ctx).ListDeactivatedBuyersWithPublicImages(ctx, store.ListDeactivatedBuyersWithPublicImagesParams{AfterID: after.UUID(), MaxRows: sweepBatch})
	}, s.EnqueueHide)
}

type hideSweepWorker struct {
	river.WorkerDefaults[HideSweepArgs]
	svc *Service
}

func (w *hideSweepWorker) Work(ctx context.Context, _ *river.Job[HideSweepArgs]) error {
	_, err := w.svc.SweepHide(ctx)
	return err
}

func (w *hideSweepWorker) Timeout(*river.Job[HideSweepArgs]) time.Duration { return time.Minute }
