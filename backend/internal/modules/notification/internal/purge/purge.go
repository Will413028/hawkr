package purge

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"slices"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
)

const retentionDays = 180

const batchSize = 500

const SweepInterval = 24 * time.Hour

type Deps struct {
	DB           *db.DB
	Jobs         jobs.Enqueuer
	Now          func() time.Time
	Logger       *slog.Logger
	Erasable     func(ctx context.Context, accountID int64) (bool, error)
	StoreAccount func(ctx context.Context, storeID int64) (int64, error)
}

type Service struct {
	d    Deps
	pres *preservation.Registry
}

func New(d Deps) *Service { return &Service{d: d, pres: preservation.New(d.DB, d.Now)} }

type Swept struct{ Deliveries, Intents, InboxItems int64 }

type expiredRow struct {
	id      uuid.UUID
	account *int64
	store   *int64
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
			list := make([]expiredRow, len(rows))
			for i, r := range rows {
				list[i] = expiredRow{r.ID, cmp.Or(r.AccountID, r.KeptAccountID), cmp.Or(r.StoreID, r.KeptStoreID), r.CreatedAt}
			}
			return list, err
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
	var after expiredRow
	for {
		var listed int
		var next expiredRow
		var dropped int64
		err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
			next, dropped = expiredRow{}, 0
			q := store.New(s.d.DB.Conn(ctx))
			rows, err := step.lock(q, cutoff, after.at, after.id)
			if err != nil {
				return err
			}
			if listed = len(rows); listed == 0 {
				return nil
			}
			next = rows[listed-1]
			var accounts, stores []int64
			for _, r := range rows {
				if r.account != nil {
					accounts = append(accounts, *r.account)
				}
				if r.store != nil {
					stores = append(stores, *r.store)
				}
			}
			held, err := s.held(ctx, accounts, stores)
			if err != nil {
				return err
			}
			var ids []uuid.UUID
			for _, r := range rows {
				if (r.account == nil || !held.accounts[*r.account]) && (r.store == nil || !held.stores[*r.store]) {
					ids = append(ids, r.id)
				}
			}
			if len(ids) == 0 {
				return nil
			}
			dropped, err = step.drop(q, ids)
			return err
		})
		if err != nil {
			return err
		}
		*step.n += dropped
		if listed < batchSize {
			return nil
		}
		after = next
	}
}

type holdState struct{ accounts, stores map[int64]bool }

func (s *Service) held(ctx context.Context, accountIDs, storeIDs []int64) (holdState, error) {
	now := s.d.Now().UTC()
	slices.Sort(accountIDs)
	accounts, err := s.pres.HeldSubjects(ctx, preservation.SubjectAccount, slices.Compact(accountIDs), now)
	if err != nil {
		return holdState{}, fmt.Errorf("讀取帳號的依法保留：%w", err)
	}
	parties, err := s.pres.HeldParties(ctx, preservation.PartyAccounts{Store: s.d.StoreAccount}, nil, storeIDs, now)
	if err != nil {
		return holdState{}, fmt.Errorf("讀取店家的依法保留：%w", err)
	}
	return holdState{accounts: accounts, stores: parties.Stores}, nil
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
	w.svc.log().InfoContext(ctx, "通知保留期清除完成", "deliveries", swept.Deliveries, "intents", swept.Intents, "inbox_items", swept.InboxItems)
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

func (s *Service) log() *slog.Logger {
	if s.d.Logger != nil {
		return s.d.Logger
	}
	return slog.Default()
}

func AddWorkers(workers *river.Workers, s *Service) {
	river.AddWorker(workers, &sweepWorker{svc: s})
	river.AddWorker(workers, &recipientWorker{svc: s})
	river.AddWorker(workers, &tokenSweepWorker{svc: s})
	river.AddWorker(workers, &departedSweepWorker{svc: s})
}
