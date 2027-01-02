package purge

import (
	"context"
	"fmt"
	"log/slog"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/crm/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
)

type Kind string

const (
	Buyer Kind = "BUYER"
	Store Kind = "STORE"
)

func (k Kind) Valid() bool { return k == Buyer || k == Store }

func (k Kind) store(id uuid.UUID) (ids.StoreID, bool) {
	if k != Store {
		return ids.StoreID{}, false
	}
	return ids.From[ids.StoreID](id), true
}

const batchSize = 500

const sweepBatch = 100

const SweepInterval = 15 * time.Minute

type Deps struct {
	DB           *db.DB
	Jobs         jobs.Enqueuer
	Parties      retention.PartyAccounts
	Now          func() time.Time
	Logger       *slog.Logger
	Preservation *preservation.Module
}

type Service struct {
	d    Deps
	gate retention.Gate
}

func New(d Deps) *Service {
	return &Service{d: d, gate: retention.NewGate(d.Preservation, d.Parties)}
}

func (s *Service) q(ctx context.Context) *store.Queries { return store.New(s.d.DB.Conn(ctx)) }

type ErasePartyArgs struct {
	PartyKind string    `json:"party_kind" river:"unique"`
	PartyID   uuid.UUID `json:"party_id" river:"unique"`
}

func (ErasePartyArgs) Kind() string { return "crm.erase_party" }

func (ErasePartyArgs) InsertOpts() river.InsertOpts {
	return jobs.UniqueByArgs(10)
}

func (s *Service) EnqueueErase(ctx context.Context, kind Kind, id uuid.UUID) error {
	if !kind.Valid() || id == uuid.Nil() {
		return fmt.Errorf("crm：可清除的身分 %q/%s 不合法", kind, id)
	}
	return s.enqueue(ctx, kind, id)
}

func (s *Service) enqueue(ctx context.Context, kind Kind, id uuid.UUID) error {
	opts := ErasePartyArgs{}.InsertOpts()
	return s.d.Jobs.Enqueue(ctx, ErasePartyArgs{PartyKind: string(kind), PartyID: id}, &opts)
}

func (s *Service) Sweep(ctx context.Context) (int, error) {
	return jobs.EnqueuePages(ctx, s.d.DB, sweepBatch, func(ctx context.Context, after store.ListErasablePartiesWithDataRow) ([]store.ListErasablePartiesWithDataRow, error) {
		return s.q(ctx).ListErasablePartiesWithData(ctx, store.ListErasablePartiesWithDataParams{AfterKind: after.Kind, AfterID: after.PartyID, MaxRows: sweepBatch})
	}, func(ctx context.Context, p store.ListErasablePartiesWithDataRow) error {
		return s.enqueue(ctx, Kind(p.Kind), p.PartyID)
	})
}

type customer struct {
	buyerID ids.BuyerID
	storeID ids.StoreID
}

var eraseHolds = retention.Policy[customer]{
	Job:    "crm.erase_party",
	Buyers: func(c customer) []ids.BuyerID { return nonZero(c.buyerID) },
	Stores: func(c customer) []ids.StoreID { return nonZero(c.storeID) },
}

func nonZero[I comparable](id I) []I {
	var zero I
	if id == zero {
		return nil
	}
	return []I{id}
}

func (s *Service) Erase(ctx context.Context, kind Kind, id uuid.UUID) error {
	if !kind.Valid() || id == uuid.Nil() {
		return fmt.Errorf("crm：清除的身分 %q/%s 不合法", kind, id)
	}
	_, err := retention.Drain(ctx, s.d.DB, s.gate, eraseHolds, batchSize,
		func(ctx context.Context, after customer) ([]customer, error) {
			return s.lockCustomers(ctx, kind, id, after)
		},
		func(c customer) customer { return c },
		func(ctx context.Context, free, _ []customer) (int64, error) {
			return int64(len(free)), s.deleteCustomers(ctx, kind, id, free)
		})
	storeID, isStore := kind.store(id)
	if err != nil || !isStore {
		return err
	}
	for {
		n, err := s.eraseTagBatch(ctx, storeID)
		if err != nil {
			return err
		}
		if n < batchSize {
			return nil
		}
	}
}

func (s *Service) lockCustomers(ctx context.Context, kind Kind, id uuid.UUID, after customer) ([]customer, error) {
	q := s.q(ctx)
	var others []uuid.UUID
	var err error
	storeID, _ := kind.store(id)
	if kind == Buyer {
		var stores []ids.StoreID
		stores, err = q.LockCustomersByBuyer(ctx, store.LockCustomersByBuyerParams{BuyerID: ids.From[ids.BuyerID](id), AfterID: after.storeID.UUID(), MaxRows: batchSize})
		others = ids.UUIDs(stores)
	} else {
		var buyers []ids.BuyerID
		buyers, err = q.LockCustomersByStore(ctx, store.LockCustomersByStoreParams{StoreID: storeID, AfterID: after.buyerID.UUID(), MaxRows: batchSize})
		others = ids.UUIDs(buyers)
	}
	if err != nil {
		return nil, fmt.Errorf("crm：鎖定客戶列：%w", err)
	}
	out := make([]customer, len(others))
	for i, other := range others {
		if kind == Buyer {
			out[i] = customer{buyerID: ids.From[ids.BuyerID](id), storeID: ids.From[ids.StoreID](other)}
		} else {
			out[i] = customer{buyerID: ids.From[ids.BuyerID](other), storeID: storeID}
		}
	}
	return out, nil
}

func (s *Service) deleteCustomers(ctx context.Context, kind Kind, id uuid.UUID, rows []customer) error {
	if len(rows) == 0 {
		return nil
	}
	others := make([]uuid.UUID, len(rows))
	for i, c := range rows {
		if kind == Buyer {
			others[i] = c.storeID.UUID()
		} else {
			others[i] = c.buyerID.UUID()
		}
	}
	if kind == Buyer {
		return s.q(ctx).DeleteBuyerCustomers(ctx, store.DeleteBuyerCustomersParams{BuyerID: ids.From[ids.BuyerID](id), StoreIds: others})
	}
	storeID, _ := kind.store(id)
	return s.q(ctx).DeleteStoreCustomers(ctx, store.DeleteStoreCustomersParams{StoreID: storeID, BuyerIds: others})
}

func (s *Service) eraseTagBatch(ctx context.Context, storeID ids.StoreID) (int, error) {
	n := 0
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		n = 0
		q := s.q(ctx)
		ids, err := q.LockUnusedTagsByStore(ctx, store.LockUnusedTagsByStoreParams{StoreID: storeID, MaxRows: batchSize})
		if err != nil || len(ids) == 0 {
			return err
		}
		releasable, err := eraseHolds.Releasable(ctx, s.gate, customer{storeID: storeID})
		if err != nil || !releasable {
			return err
		}
		n = len(ids)
		return q.DeleteTags(ctx, ids)
	})
	return n, err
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
