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
)

const departedBatch = 500

type DepartedCursor struct {
	Stores bool  `json:"stores"`
	After  int64 `json:"after"`
}

func (s *Service) SweepDepartedPage(ctx context.Context, c DepartedCursor) (*DepartedCursor, error) {
	if c.Stores {
		return s.sweepRetiredStores(ctx, c)
	}
	rows, err := store.New(s.d.DB.Conn(ctx)).ListAccountsHoldingData(ctx, store.ListAccountsHoldingDataParams{AfterAccountID: c.After, MaxRows: departedBatch})
	if err != nil {
		return nil, fmt.Errorf("找出還有資料的帳號：%w", err)
	}
	var failures []error
	for _, r := range rows {
		if err := ctx.Err(); err != nil {
			return nil, errors.Join(append(failures, err)...)
		}
		if err := s.sweepAccount(ctx, r); err != nil {
			failures = append(failures, fmt.Errorf("帳號 %d：%w", r.AccountID, err))
		}
	}
	if len(rows) < departedBatch {
		return &DepartedCursor{Stores: true}, errors.Join(failures...)
	}
	return &DepartedCursor{After: rows[len(rows)-1].AccountID}, errors.Join(failures...)
}

func (s *Service) sweepAccount(ctx context.Context, r store.ListAccountsHoldingDataRow) error {
	audience := model.AudienceStore
	if r.HasBuyer {
		audience = model.AudienceBuyer
	}
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		departure, err := s.d.Departed(ctx, audience, r.AccountID)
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
		}
		return s.enqueue(ctx, a)
	})
}

func (s *Service) sweepRetiredStores(ctx context.Context, c DepartedCursor) (*DepartedCursor, error) {
	q := store.New(s.d.DB.Conn(ctx))
	ids, err := q.ListRetiredStoresAfter(ctx, store.ListRetiredStoresAfterParams{AfterStoreID: c.After, MaxRows: departedBatch})
	if err != nil {
		return nil, fmt.Errorf("找出已退場的店家：%w", err)
	}
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := q.ListStoreRecipientsHoldingData(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("找出已退場店家的收件人：%w", err)
	}
	var failures []error
	for _, r := range rows {
		if err := ctx.Err(); err != nil {
			return nil, errors.Join(append(failures, err)...)
		}
		err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
			return s.enqueue(ctx, RecipientArgs{AccountID: r.AccountID, Audience: string(model.AudienceStore), StoreID: r.StoreID})
		})
		if err != nil {
			failures = append(failures, fmt.Errorf("帳號 %d 的店家 %d：%w", r.AccountID, r.StoreID, err))
		}
	}
	if len(ids) < departedBatch {
		return nil, errors.Join(failures...)
	}
	return &DepartedCursor{Stores: true, After: ids[len(ids)-1]}, errors.Join(failures...)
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
	return jobs.WorkPages(ctx, w.svc.log(), job.JobRow, w.svc.SweepDepartedPage)
}

func (w *departedSweepWorker) Timeout(*river.Job[DepartedSweepArgs]) time.Duration {
	return 5 * time.Minute
}
