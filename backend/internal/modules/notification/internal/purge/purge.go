package purge

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/required"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
)

const retentionDays = 180

const batchSize = 500

const SweepInterval = 24 * time.Hour

type Accounts interface {
	ShareLockAccount(ctx context.Context, id ids.AccountID) (deleted bool, err error)

	Account(ctx context.Context, id ids.AccountID) (identity.Account, error)
}

type Deps struct {
	DB            *db.DB
	Jobs          jobs.Enqueuer
	Now           func() time.Time
	Logger        *slog.Logger
	Accounts      Accounts
	Erasable      func(ctx context.Context, accountID ids.AccountID) (bool, error)
	StoreAccounts func(context.Context, []ids.StoreID) (map[ids.StoreID]ids.AccountID, error)
	Preservation  *preservation.Module
}

type Service struct {
	d    Deps
	gate retention.Gate
}

func New(d Deps) *Service {
	required.Deps("purge.New", map[string]bool{"Logger": d.Logger == nil})
	return &Service{d: d, gate: retention.NewStoreGate(d.Preservation, d.StoreAccounts)}
}

var expiryHolds = retention.Policy[expiredRow]{
	Job:      "notification.retention_sweep",
	Accounts: func(r expiredRow) []ids.AccountID { return retention.Optional(r.account) },
	Stores:   func(r expiredRow) []ids.StoreID { return retention.Optional(r.store) },
}

type Swept struct{ Deliveries, Intents, InboxItems int64 }

type expiredRow struct {
	id      uuid.UUID
	account *ids.AccountID
	store   *ids.StoreID
	at      time.Time
}

type expiry struct {
	name string
	n    *int64
	lock func(q *store.Queries, cutoff, afterAt time.Time, afterID uuid.UUID) ([]expiredRow, error)
	drop func(q *store.Queries, ids []uuid.UUID) (int64, error)
}

func (s *Service) Sweep(ctx context.Context) (Swept, error) {
	cutoff := s.d.Now().UTC().Add(-retentionDays * 24 * time.Hour)
	var out Swept
	steps := []expiry{
		{"投遞紀錄", &out.Deliveries, func(q *store.Queries, cutoff, afterAt time.Time, afterID uuid.UUID) ([]expiredRow, error) {
			rows, err := q.LockExpiredDeliveries(ctx, store.LockExpiredDeliveriesParams{Cutoff: cutoff, AfterAt: afterAt, AfterID: afterID, MaxRows: batchSize})
			list := make([]expiredRow, len(rows))
			for i, r := range rows {
				list[i] = expiredRow{r.ID, &r.AccountID, r.StoreID, r.CreatedAt}
			}
			return list, err
		}, func(q *store.Queries, ids []uuid.UUID) (int64, error) { return q.DeleteDeliveriesByID(ctx, ids) }},
		{"意圖", &out.Intents, func(q *store.Queries, cutoff, afterAt time.Time, afterID uuid.UUID) ([]expiredRow, error) {
			rows, err := q.LockExpiredIntents(ctx, store.LockExpiredIntentsParams{Cutoff: cutoff, AfterAt: afterAt, AfterID: afterID, MaxRows: batchSize})
			if err != nil || len(rows) == 0 {
				return nil, err
			}
			locked := make([]uuid.UUID, len(rows))
			for i, r := range rows {
				locked[i] = r.ID
			}
			recipients, err := q.IntentInboxRecipients(ctx, locked)
			if err != nil {
				return nil, err
			}
			accounts := make(map[uuid.UUID]*ids.AccountID, len(recipients))
			stores := make(map[uuid.UUID]*ids.StoreID, len(recipients))
			for _, r := range recipients {
				accounts[r.IntentID], stores[r.IntentID] = &r.AccountID, r.StoreID
			}
			list := make([]expiredRow, len(rows))
			for i, r := range rows {
				list[i] = expiredRow{r.ID, cmp.Or(accounts[r.ID], r.KeptAccountID), cmp.Or(stores[r.ID], r.KeptStoreID), r.CreatedAt}
			}
			return list, nil
		}, func(q *store.Queries, ids []uuid.UUID) (int64, error) { return q.DeleteIntentsByID(ctx, ids) }},
		{"收件匣", &out.InboxItems, func(q *store.Queries, cutoff, afterAt time.Time, afterID uuid.UUID) ([]expiredRow, error) {
			rows, err := q.LockExpiredInboxItems(ctx, store.LockExpiredInboxItemsParams{Cutoff: cutoff, AfterAt: afterAt, AfterID: afterID, MaxRows: batchSize})
			list := make([]expiredRow, len(rows))
			for i, r := range rows {
				list[i] = expiredRow{r.ID, &r.AccountID, r.StoreID, r.UpdatedAt}
			}
			return list, err
		}, func(q *store.Queries, ids []uuid.UUID) (int64, error) { return q.DeleteInboxItemsByID(ctx, ids) }},
	}
	for _, step := range steps {
		if err := s.expire(ctx, cutoff, step); err != nil {
			return out, fmt.Errorf("清除過期的%s：%w", step.name, err)
		}
	}
	return out, nil
}

func (s *Service) expire(ctx context.Context, cutoff time.Time, step expiry) error {
	done, err := retention.Drain(ctx, s.d.DB, s.gate, expiryHolds, batchSize,
		func(ctx context.Context, after expiredRow) ([]expiredRow, error) {
			return step.lock(store.New(s.d.DB.Conn(ctx)), cutoff, after.at, after.id)
		},
		func(r expiredRow) expiredRow { return r },
		func(ctx context.Context, free, _ []expiredRow) (int64, error) {
			if len(free) == 0 {
				return 0, nil
			}
			ids := make([]uuid.UUID, len(free))
			for i, r := range free {
				ids[i] = r.id
			}
			return step.drop(store.New(s.d.DB.Conn(ctx)), ids)
		})
	*step.n += done.Cleared
	return err
}

func (s *Service) batches(ctx context.Context, run func(q *store.Queries) (int64, error)) (int64, error) {
	var total int64
	for {
		var n int64
		err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
			var err error
			n, err = run(store.New(s.d.DB.Conn(ctx)))
			return err
		})
		if err != nil {
			return total, err
		}
		total += n
		if n < batchSize {
			return total, nil
		}
	}
}

type SweepArgs struct{}

func (SweepArgs) Kind() string { return "notification.retention_sweep" }

func (SweepArgs) InsertOpts() river.InsertOpts {
	o := jobs.SweepOpts(SweepInterval)
	o.MaxAttempts = 3
	return o
}

type sweepWorker struct {
	river.WorkerDefaults[SweepArgs]
	svc *Service
}

func (w *sweepWorker) Work(ctx context.Context, _ *river.Job[SweepArgs]) error {
	swept, err := w.svc.Sweep(ctx)
	if err != nil {
		return err
	}
	w.svc.d.Logger.InfoContext(ctx, "notification.retention_purged", "deliveries", swept.Deliveries, "intents", swept.Intents, "inbox_items", swept.InboxItems)
	return nil
}

func (w *sweepWorker) Timeout(*river.Job[SweepArgs]) time.Duration { return 5 * time.Minute }

func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(
			river.PeriodicInterval(SweepInterval),
			func() (river.JobArgs, *river.InsertOpts) { return SweepArgs{}, nil },
			&river.PeriodicJobOpts{ID: "notification.retention_sweep", RunOnStart: true},
		),
		river.NewPeriodicJob(
			river.PeriodicInterval(SweepInterval),
			func() (river.JobArgs, *river.InsertOpts) { return TokenSweepArgs{}, nil },
			&river.PeriodicJobOpts{ID: "notification.token_sweep", RunOnStart: true},
		),
		river.NewPeriodicJob(
			river.PeriodicInterval(SweepInterval),
			func() (river.JobArgs, *river.InsertOpts) { return DepartedSweepArgs{}, nil },
			&river.PeriodicJobOpts{ID: "notification.departed_sweep", RunOnStart: true},
		),
	}
}

func AddWorkers(workers *river.Workers, s *Service) {
	river.AddWorker(workers, &sweepWorker{svc: s})
	river.AddWorker(workers, &recipientWorker{svc: s})
	river.AddWorker(workers, &suspendedTokensWorker{svc: s})
	river.AddWorker(workers, &tokenSweepWorker{svc: s})
	river.AddWorker(workers, &departedSweepWorker{svc: s})
}
