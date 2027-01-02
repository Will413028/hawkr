package purge

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

const departedBatch = 500

type DepartedCursor struct {
	Stores         bool          `json:"stores"`
	AfterAccountID ids.AccountID `json:"after_account_id,omitzero"`
	AfterStoreID   ids.StoreID   `json:"after_store_id"`
}

func (s *Service) SweepDepartedPage(ctx context.Context, c DepartedCursor) (*DepartedCursor, error) {
	if c.Stores {
		return s.sweepRetiredStores(ctx, c)
	}
	rows, err := store.New(s.d.DB.Conn(ctx)).ListAccountsHoldingData(ctx, store.ListAccountsHoldingDataParams{AfterAccountID: c.AfterAccountID.UUID(), MaxRows: departedBatch})
	if err != nil {
		return nil, fmt.Errorf("找出還有資料的帳號：%w", err)
	}
	var failures []error
	for _, accountID := range rows {
		if err := ctx.Err(); err != nil {
			return nil, errors.Join(append(failures, err)...)
		}
		if err := s.sweepAccount(ctx, accountID); err != nil {
			failures = append(failures, fmt.Errorf("帳號 %s：%w", accountID, err))
		}
	}
	if len(rows) < departedBatch {
		return &DepartedCursor{Stores: true}, errors.Join(failures...)
	}
	return &DepartedCursor{AfterAccountID: rows[len(rows)-1]}, errors.Join(failures...)
}

func (s *Service) sweepAccount(ctx context.Context, accountID ids.AccountID) error {
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		erasable, err := s.d.Erasable(ctx, accountID)
		if err != nil || !erasable {
			return err
		}
		return s.enqueue(ctx, RecipientArgs{AccountID: accountID})
	})
}

func (s *Service) sweepRetiredStores(ctx context.Context, c DepartedCursor) (*DepartedCursor, error) {
	q := store.New(s.d.DB.Conn(ctx))
	storeIDs, err := q.ListRetiredStoresAfter(ctx, store.ListRetiredStoresAfterParams{AfterStoreID: c.AfterStoreID.UUID(), MaxRows: departedBatch})
	if err != nil {
		return nil, fmt.Errorf("找出已退場的店家：%w", err)
	}
	if len(storeIDs) == 0 {
		return nil, nil
	}
	rows, err := q.ListStoreRecipientsHoldingData(ctx, ids.UUIDs(storeIDs))
	if err != nil {
		return nil, fmt.Errorf("找出已退場店家的收件人：%w", err)
	}
	var failures []error
	for _, r := range rows {
		if err := ctx.Err(); err != nil {
			return nil, errors.Join(append(failures, err)...)
		}
		err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
			return s.enqueue(ctx, RecipientArgs{AccountID: r.AccountID, Audience: string(model.AudienceStore), StoreID: ids.From[ids.StoreID](r.StoreID)})
		})
		if err != nil {
			failures = append(failures, fmt.Errorf("帳號 %s 的店家 %s：%w", r.AccountID, r.StoreID, err))
		}
	}
	if len(storeIDs) < departedBatch {
		return nil, errors.Join(failures...)
	}
	return &DepartedCursor{Stores: true, AfterStoreID: storeIDs[len(storeIDs)-1]}, errors.Join(failures...)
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

func (w *departedSweepWorker) Work(ctx context.Context, job *river.Job[DepartedSweepArgs]) error {
	return jobs.WorkPages(ctx, w.svc.d.Logger, w.svc.SweepDepartedPage)
}

func (w *departedSweepWorker) Timeout(*river.Job[DepartedSweepArgs]) time.Duration {
	return 5 * time.Minute
}
