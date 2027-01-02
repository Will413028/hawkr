package account

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/identity/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/identity/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
)

const releaseMaxAttempts = 5

const releaseSweepBatch int32 = 100

var releaseHolds = retention.Policy[ids.AccountID]{Job: "identity.release_erasure", Accounts: retention.Self[ids.AccountID]}

func (m *Service) ReleaseErasure(ctx context.Context, accountID ids.AccountID) error {
	return m.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := m.q(ctx)
		a, err := q.LockAccountRow(ctx, accountID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("identity：鎖定帳號：%w", err)
		}
		if a.DeletedAt == nil || a.ErasableAt != nil {
			return nil
		}
		now := m.d.Now()
		releasable, err := releaseHolds.Releasable(ctx, retention.NewAccountGate(m.holds), accountID)
		if err != nil {
			return fmt.Errorf("identity：讀取帳號 %s 的保留：%w", accountID, err)
		}
		if !releasable {
			return nil
		}
		if _, err := q.MarkAccountErasable(ctx, store.MarkAccountErasableParams{ID: accountID, Now: now}); err != nil {
			return fmt.Errorf("identity：放行清除帳號 %s：%w", accountID, err)
		}
		if err := q.ScrubIdentitiesOfAccount(ctx, store.ScrubIdentitiesOfAccountParams{AccountID: accountID, Now: now}); err != nil {
			return fmt.Errorf("identity：清除登入身分的個資：%w", err)
		}
		return events.Publish(ctx, m.d.Events, model.AccountErasable{AccountID: accountID, ErasableAt: now})
	})
}

func (m *Service) ReleaseErasureSweep(ctx context.Context) error {
	var cursor ids.AccountID
	var failures []error
	for {
		ids, err := m.q(ctx).ListAccountsAwaitingErasure(ctx, store.ListAccountsAwaitingErasureParams{AfterID: cursor, MaxRows: releaseSweepBatch})
		if err != nil {
			return errors.Join(append(failures, err)...)
		}
		for _, id := range ids {
			if err := m.ReleaseErasure(ctx, id); err != nil {
				failures = append(failures, fmt.Errorf("帳號 %s：%w", id, err))
			}
			cursor = id
		}
		if len(ids) < int(releaseSweepBatch) {
			return errors.Join(failures...)
		}
	}
}

type ReleaseErasureArgs struct {
	AccountID ids.AccountID `json:"account_id" river:"unique"`
}

func (ReleaseErasureArgs) Kind() string { return "identity.release_erasure" }

func (ReleaseErasureArgs) InsertOpts() river.InsertOpts {
	return jobs.UniqueByArgs(releaseMaxAttempts)
}

type ReleaseSweepArgs struct{}

func (ReleaseSweepArgs) Kind() string { return "identity.release_erasure_sweep" }

func (ReleaseSweepArgs) InsertOpts() river.InsertOpts {
	return jobs.SweepOpts(time.Hour)
}

type releaseWorker struct {
	river.WorkerDefaults[ReleaseErasureArgs]
	service *Service
}

func (w *releaseWorker) Work(ctx context.Context, job *river.Job[ReleaseErasureArgs]) error {
	return w.service.ReleaseErasure(ctx, job.Args.AccountID)
}

type releaseSweepWorker struct {
	river.WorkerDefaults[ReleaseSweepArgs]
	service *Service
}

func (w *releaseSweepWorker) Work(ctx context.Context, _ *river.Job[ReleaseSweepArgs]) error {
	return w.service.ReleaseErasureSweep(ctx)
}

func (w *releaseSweepWorker) Timeout(*river.Job[ReleaseSweepArgs]) time.Duration {
	return 5 * time.Minute
}

func (m *Service) AddWorkers(workers *river.Workers) {
	river.AddWorker(workers, &releaseWorker{service: m})
	river.AddWorker(workers, &releaseSweepWorker{service: m})
}

func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(
			river.PeriodicInterval(time.Hour),
			func() (river.JobArgs, *river.InsertOpts) { return ReleaseSweepArgs{}, nil },
			&river.PeriodicJobOpts{ID: "identity.release_erasure_sweep", RunOnStart: true},
		),
	}
}
