package purge

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/crm/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
)

type Kind string

const (
	Buyer Kind = "BUYER"
	Store Kind = "STORE"
)

func (k Kind) Valid() bool { return k == Buyer || k == Store }

const batchSize = 500

const sweepBatch = 100

const SweepInterval = 15 * time.Minute

type Deps struct {
	DB     *db.DB
	Jobs   jobs.Enqueuer
	Buyers Buyers
	Stores Stores
	Now    func() time.Time
	Logger *slog.Logger
}

type Buyers interface {
	AccountIDByBuyerID(ctx context.Context, buyerID int64) (int64, error)
}

type Stores interface {
	Store(ctx context.Context, storeID int64) (seller.Store, error)
}

type Service struct {
	d    Deps
	pres *preservation.Registry
}

func New(d Deps) *Service {
	return &Service{d: d, pres: preservation.New(d.DB, d.Now)}
}

func (s *Service) q(ctx context.Context) *store.Queries { return store.New(s.d.DB.Conn(ctx)) }

type ErasePartyArgs struct {
	PartyKind string `json:"party_kind" river:"unique"`
	PartyID   int64  `json:"party_id" river:"unique"`
}

func (ErasePartyArgs) Kind() string { return "crm.erase_party" }

func (ErasePartyArgs) InsertOpts() river.InsertOpts {
	return jobs.UniqueByArgs(10)
}

func (s *Service) EnqueueErase(ctx context.Context, kind Kind, id int64) error {
	if !kind.Valid() || id <= 0 {
		return fmt.Errorf("crm：可清除的身分 %q/%d 不合法", kind, id)
	}
	return s.enqueue(ctx, kind, id)
}

func (s *Service) enqueue(ctx context.Context, kind Kind, id int64) error {
	opts := ErasePartyArgs{}.InsertOpts()
	return s.d.Jobs.Enqueue(ctx, ErasePartyArgs{PartyKind: string(kind), PartyID: id}, &opts)
}

func (s *Service) Sweep(ctx context.Context) (int, error) {
	total := 0
	afterKind, afterID := "", int64(0)
	for {
		var parties []store.ListErasablePartiesWithDataRow
		err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
			var err error
			parties, err = s.q(ctx).ListErasablePartiesWithData(ctx, store.ListErasablePartiesWithDataParams{AfterKind: afterKind, AfterID: afterID, MaxRows: sweepBatch})
			if err != nil {
				return err
			}
			for _, p := range parties {
				if err := s.enqueue(ctx, Kind(p.Kind), p.PartyID); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return total, err
		}
		total += len(parties)
		if len(parties) < sweepBatch {
			return total, nil
		}
		last := parties[len(parties)-1]
		afterKind, afterID = last.Kind, last.PartyID
	}
}

func (s *Service) Erase(ctx context.Context, kind Kind, id int64) error {
	if !kind.Valid() || id <= 0 {
		return fmt.Errorf("crm：清除的身分 %q/%d 不合法", kind, id)
	}
	var after int64
	for {
		next, n, err := s.eraseCustomerBatch(ctx, kind, id, after)
		if err != nil {
			return err
		}
		if n < batchSize {
			break
		}
		after = next
	}
	if kind != Store {
		return nil
	}
	for {
		n, err := s.eraseTagBatch(ctx, id)
		if err != nil {
			return err
		}
		if n < batchSize {
			return nil
		}
	}
}

func (s *Service) eraseCustomerBatch(ctx context.Context, kind Kind, id, after int64) (int64, int, error) {
	var next int64
	n := 0
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		next, n = 0, 0
		q := s.q(ctx)
		var others []int64
		var err error
		if kind == Buyer {
			others, err = q.LockCustomersByBuyer(ctx, store.LockCustomersByBuyerParams{BuyerID: id, AfterID: after, MaxRows: batchSize})
		} else {
			others, err = q.LockCustomersByStore(ctx, store.LockCustomersByStoreParams{StoreID: id, AfterID: after, MaxRows: batchSize})
		}
		if err != nil {
			return fmt.Errorf("crm：鎖定客戶列：%w", err)
		}
		if len(others) == 0 {
			return nil
		}
		next, n = others[len(others)-1], len(others)
		if kind == Buyer {
			held, err := s.held(ctx, []int64{id}, others)
			if err != nil || held.Buyers[id] {
				return err
			}
			stores := slices.DeleteFunc(others, func(storeID int64) bool { return held.Stores[storeID] })
			return q.DeleteBuyerCustomers(ctx, store.DeleteBuyerCustomersParams{BuyerID: id, StoreIds: stores})
		}
		held, err := s.held(ctx, others, []int64{id})
		if err != nil || held.Stores[id] {
			return err
		}
		buyers := slices.DeleteFunc(others, func(buyerID int64) bool { return held.Buyers[buyerID] })
		return q.DeleteStoreCustomers(ctx, store.DeleteStoreCustomersParams{StoreID: id, BuyerIds: buyers})
	})
	return next, n, err
}

func (s *Service) eraseTagBatch(ctx context.Context, storeID int64) (int, error) {
	n := 0
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		n = 0
		q := s.q(ctx)
		ids, err := q.LockUnusedTagsByStore(ctx, store.LockUnusedTagsByStoreParams{StoreID: storeID, MaxRows: batchSize})
		if err != nil || len(ids) == 0 {
			return err
		}
		held, err := s.held(ctx, nil, []int64{storeID})
		if err != nil || held.Stores[storeID] {
			return err
		}
		n = len(ids)
		return q.DeleteTags(ctx, ids)
	})
	return n, err
}

func (s *Service) held(ctx context.Context, buyerIDs, storeIDs []int64) (preservation.Parties, error) {
	held, err := s.pres.HeldParties(ctx, preservation.PartyAccounts{Buyer: s.d.Buyers.AccountIDByBuyerID, Store: s.storeAccount}, buyerIDs, storeIDs, s.d.Now().UTC())
	if err != nil {
		return preservation.Parties{}, fmt.Errorf("crm：讀取依法保留：%w", err)
	}
	return held, nil
}

func (s *Service) storeAccount(ctx context.Context, storeID int64) (int64, error) {
	st, err := s.d.Stores.Store(ctx, storeID)
	return st.AccountID, err
}

type worker struct {
	river.WorkerDefaults[ErasePartyArgs]
	svc *Service
}

func (w *worker) Work(ctx context.Context, job *river.Job[ErasePartyArgs]) error {
	return w.svc.Erase(ctx, Kind(job.Args.PartyKind), job.Args.PartyID)
}

func (w *worker) Timeout(*river.Job[ErasePartyArgs]) time.Duration { return 5 * time.Minute }

func AddWorkers(workers *river.Workers, s *Service) {
	river.AddWorker(workers, &worker{svc: s})
	river.AddWorker(workers, &sweepWorker{svc: s})
}

type SweepArgs struct{}

func (SweepArgs) Kind() string { return "crm.erase_sweep" }

func (SweepArgs) InsertOpts() river.InsertOpts {
	o := jobs.SweepOpts(SweepInterval)
	o.MaxAttempts = 1
	return o
}

type sweepWorker struct {
	river.WorkerDefaults[SweepArgs]
	svc *Service
}

func (w *sweepWorker) Work(ctx context.Context, _ *river.Job[SweepArgs]) error {
	_, err := w.svc.Sweep(ctx)
	return err
}

func (w *sweepWorker) Timeout(*river.Job[SweepArgs]) time.Duration { return time.Minute }

func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(
			river.PeriodicInterval(SweepInterval),
			func() (river.JobArgs, *river.InsertOpts) { return SweepArgs{}, nil },
			&river.PeriodicJobOpts{ID: "crm.erase_sweep", RunOnStart: true},
		),
	}
}
