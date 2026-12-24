package purge

import (
	"context"
	"time"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/review/internal/store"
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
	total := 0
	var after int64
	for {
		var ids []int64
		err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
			var err error
			ids, err = s.q(ctx).ListDeactivatedBuyersWithPublicImages(ctx, store.ListDeactivatedBuyersWithPublicImagesParams{AfterID: after, MaxRows: sweepBatch})
			if err != nil {
				return err
			}
			for _, id := range ids {
				if err := s.EnqueueHide(ctx, id); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return total, err
		}
		total += len(ids)
		if len(ids) < sweepBatch {
			return total, nil
		}
		after = ids[len(ids)-1]
	}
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
