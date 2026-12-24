package purge

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

type Departure int

const (
	Present Departure = iota
	DepartedAccount
	DepartedBuyer
	DepartedStore
)

const departedBatch = 500

func (s *Service) SweepDeparted(ctx context.Context) (int, error) {
	total := 0
	var after store.ListRecipientsHoldingDataRow
	var failures []error
	for {
		rows, err := store.New(s.d.DB.Conn(ctx)).ListRecipientsHoldingData(ctx, store.ListRecipientsHoldingDataParams{
			AfterAccountID: after.AccountID, AfterAudience: after.Audience, AfterStoreID: after.StoreID, MaxRows: departedBatch,
		})
		if err != nil {
			return total, errors.Join(append(failures, fmt.Errorf("找出還有資料的收件人：%w", err))...)
		}
		for _, r := range rows {
			if err := ctx.Err(); err != nil {
				return total, errors.Join(append(failures, err)...)
			}
			queued, err := s.sweepRecipient(ctx, r)
			if err != nil {
				failures = append(failures, fmt.Errorf("帳號 %d 的 %s：%w", r.AccountID, r.Audience, err))
				continue
			}
			if queued {
				total++
			}
		}
		if len(rows) < departedBatch {
			return total, errors.Join(failures...)
		}
		after = rows[len(rows)-1]
	}
}

func (s *Service) sweepRecipient(ctx context.Context, r store.ListRecipientsHoldingDataRow) (bool, error) {
	queued := false
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		queued = false
		departure, err := s.d.Departed(ctx, model.Audience(r.Audience), r.AccountID, r.StoreID)
		if err != nil {
			return err
		}
		a := RecipientArgs{AccountID: r.AccountID}
		switch departure {
		case Present:
			return nil
		case DepartedAccount:
		case DepartedBuyer:
			a.Audience = string(model.AudienceBuyer)
		case DepartedStore:
			a.Audience, a.StoreID = string(model.AudienceStore), r.StoreID
		}
		queued = true
		return s.enqueue(ctx, a)
	})
	return queued, err
}

type DepartedSweepArgs struct{}

func (DepartedSweepArgs) Kind() string { return "notification.departed_sweep" }

func (DepartedSweepArgs) InsertOpts() river.InsertOpts {
	o := jobs.SweepOpts(SweepInterval)
	o.MaxAttempts = 3
	return o
}

type departedSweepWorker struct {
	river.WorkerDefaults[DepartedSweepArgs]
	svc *Service
}

func (w *departedSweepWorker) Work(ctx context.Context, _ *river.Job[DepartedSweepArgs]) error {
	_, err := w.svc.SweepDeparted(ctx)
	return err
}

func (w *departedSweepWorker) Timeout(*river.Job[DepartedSweepArgs]) time.Duration {
	return 5 * time.Minute
}
