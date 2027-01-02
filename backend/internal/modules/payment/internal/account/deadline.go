package account

import (
	"context"
	"fmt"
	"time"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

const (
	deadlineWindow       = 7 * 24 * time.Hour
	deadlineLastDay      = 24 * time.Hour
	deadlineBatch        = 200
	deadlineScanInterval = time.Hour
)

type DeadlineScanArgs struct{}

func (DeadlineScanArgs) Kind() string { return "payment.deadline_scan" }

func (DeadlineScanArgs) InsertOpts() river.InsertOpts { return jobs.SweepOpts(deadlineScanInterval) }

type deadlineScanWorker struct {
	river.WorkerDefaults[DeadlineScanArgs]
	service *Service
}

func (w *deadlineScanWorker) Work(ctx context.Context, _ *river.Job[DeadlineScanArgs]) error {
	_, err := w.service.ScanDeadlines(ctx)
	return err
}

func (w *deadlineScanWorker) Timeout(*river.Job[DeadlineScanArgs]) time.Duration {
	return 5 * time.Minute
}

func TierFor(remaining time.Duration) model.DeadlineTier {
	if remaining > deadlineLastDay {
		return model.DeadlineSevenDays
	}
	return model.DeadlineOneDay
}

func (s *Service) ScanDeadlines(ctx context.Context) (int, error) {
	now := s.d.Now().UTC()
	until := now.Add(deadlineWindow)
	published := 0
	var after ids.StoreID
	for {
		var rows []store.PaymentAccountDeadlinesRow
		err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
			var err error
			rows, err = store.New(s.d.DB.Conn(ctx)).PaymentAccountDeadlines(ctx, store.PaymentAccountDeadlinesParams{
				Now: now, Until: until, AfterStoreID: after, Batch: deadlineBatch,
			})
			if err != nil {
				return fmt.Errorf("讀取補件期限的帳戶：%w", err)
			}
			for _, r := range rows {
				deadline := r.RequirementsDeadline.UTC()
				if err := events.Publish(ctx, s.d.Events, model.PayoutDeadlineApproaching{
					OccurredAt: now, StoreID: r.StoreID, Deadline: deadline, Tier: TierFor(deadline.Sub(now)),
				}); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return published, err
		}
		published += len(rows)
		if len(rows) < deadlineBatch {
			return published, nil
		}
		after = rows[len(rows)-1].StoreID
	}
}
