package purge

import (
	"context"
	"fmt"
	"time"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

const StaleTokenDays = 60

func (s *Service) SweepStaleTokens(ctx context.Context) (int64, error) {
	cutoff := s.d.Now().UTC().Add(-StaleTokenDays * 24 * time.Hour)
	n, err := s.batches(ctx, func(q *store.Queries) (int64, error) {
		return q.DeleteStaleDeviceTokens(ctx, store.DeleteStaleDeviceTokensParams{Cutoff: cutoff, MaxRows: batchSize})
	})
	if err != nil {
		return n, fmt.Errorf("清除過期的裝置 token：%w", err)
	}
	return n, nil
}

type TokenSweepArgs struct{}

func (TokenSweepArgs) Kind() string { return "notification.token_sweep" }

func (TokenSweepArgs) InsertOpts() river.InsertOpts {
	o := jobs.SweepOpts(SweepInterval)
	o.MaxAttempts = 3
	return o
}

type tokenSweepWorker struct {
	river.WorkerDefaults[TokenSweepArgs]
	svc *Service
}

func (w *tokenSweepWorker) Work(ctx context.Context, _ *river.Job[TokenSweepArgs]) error {
	n, err := w.svc.SweepStaleTokens(ctx)
	if err != nil {
		return err
	}
	w.svc.d.Logger.InfoContext(ctx, "notification.expired_tokens_purged", "token_count", n)
	return nil
}

func (w *tokenSweepWorker) Timeout(*river.Job[TokenSweepArgs]) time.Duration { return 5 * time.Minute }
