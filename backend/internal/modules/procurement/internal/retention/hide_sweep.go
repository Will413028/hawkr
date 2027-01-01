package retention

import (
	"context"
	"time"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

type HideSweepArgs struct{}

func (HideSweepArgs) Kind() string { return KindHideSweep }

func (HideSweepArgs) InsertOpts() river.InsertOpts {
	o := jobs.SweepOpts(ErasureSweepEvery)
	o.MaxAttempts = 1
	return o
}

func (s *Service) SweepHide(ctx context.Context) (int, error) {
	return jobs.EnqueuePages(ctx, s.db, eraseSweepBatch, func(ctx context.Context, after ids.BuyerID) ([]ids.BuyerID, error) {
		found, err := s.q(ctx).ListDeactivatedBuyersWithPublicImages(ctx, store.ListDeactivatedBuyersWithPublicImagesParams{AfterID: after.UUID(), MaxRows: eraseSweepBatch})
		return ids.FromSlice[ids.BuyerID](found), err
	}, s.EnqueueHide)
}

type hideSweepWorker struct {
	river.WorkerDefaults[HideSweepArgs]
	s *Service
}

func (w *hideSweepWorker) Work(ctx context.Context, _ *river.Job[HideSweepArgs]) error {
	_, err := w.s.SweepHide(ctx)
	return err
}

func (w *hideSweepWorker) Timeout(*river.Job[HideSweepArgs]) time.Duration { return time.Minute }
