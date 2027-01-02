package purge

import (
	"context"
	"errors"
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

type Party struct {
	buyerID ids.BuyerID
	storeID ids.StoreID
}

func BuyerParty(id ids.BuyerID) Party { return Party{buyerID: id} }

func StoreParty(id ids.StoreID) Party { return Party{storeID: id} }

func ParseParty(kind Kind, id uuid.UUID) (Party, error) {
	if id != uuid.Nil() {
		switch kind {
		case Buyer:
			return BuyerParty(ids.From[ids.BuyerID](id)), nil
		case Store:
			return StoreParty(ids.From[ids.StoreID](id)), nil
		}
	}
	return Party{}, fmt.Errorf("crm：可清除的身分 %q/%s 不合法", kind, id)
}

func (p Party) Buyer() (ids.BuyerID, bool) { return p.buyerID, !p.buyerID.IsZero() }

func (p Party) Store() (ids.StoreID, bool) { return p.storeID, !p.storeID.IsZero() }

var errNoParty = errors.New("crm：沒有指定可清除的身分")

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

func (s *Service) EnqueueErase(ctx context.Context, party Party) error {
	args := ErasePartyArgs{}
	if buyerID, ok := party.Buyer(); ok {
		args = ErasePartyArgs{PartyKind: string(Buyer), PartyID: buyerID.UUID()}
	} else if storeID, ok := party.Store(); ok {
		args = ErasePartyArgs{PartyKind: string(Store), PartyID: storeID.UUID()}
	} else {
		return errNoParty
	}
	opts := args.InsertOpts()
	return s.d.Jobs.Enqueue(ctx, args, &opts)
}

func (s *Service) Sweep(ctx context.Context) (int, error) {
	return jobs.EnqueuePages(ctx, s.d.DB, sweepBatch, func(ctx context.Context, after store.ListErasablePartiesWithDataRow) ([]store.ListErasablePartiesWithDataRow, error) {
		return s.q(ctx).ListErasablePartiesWithData(ctx, store.ListErasablePartiesWithDataParams{AfterKind: after.Kind, AfterID: after.PartyID, MaxRows: sweepBatch})
	}, func(ctx context.Context, p store.ListErasablePartiesWithDataRow) error {
		party, err := ParseParty(Kind(p.Kind), p.PartyID)
		if err != nil {
			return err
		}
		return s.EnqueueErase(ctx, party)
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

func (s *Service) Erase(ctx context.Context, party Party) error {
	if party == (Party{}) {
		return errNoParty
	}
	_, err := retention.Drain(ctx, s.d.DB, s.gate, eraseHolds, batchSize,
		func(ctx context.Context, after customer) ([]customer, error) {
			return s.lockCustomers(ctx, party, after)
		},
		func(c customer) customer { return c },
		func(ctx context.Context, free, _ []customer) (int64, error) {
			return int64(len(free)), s.deleteCustomers(ctx, party, free)
		})
	storeID, isStore := party.Store()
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

func (s *Service) lockCustomers(ctx context.Context, party Party, after customer) ([]customer, error) {
	q := s.q(ctx)
	if buyerID, ok := party.Buyer(); ok {
		stores, err := q.LockCustomersByBuyer(ctx, store.LockCustomersByBuyerParams{BuyerID: buyerID, AfterID: after.storeID.UUID(), MaxRows: batchSize})
		if err != nil {
			return nil, fmt.Errorf("crm：鎖定客戶列：%w", err)
		}
		out := make([]customer, len(stores))
		for i, storeID := range stores {
			out[i] = customer{buyerID: buyerID, storeID: storeID}
		}
		return out, nil
	}
	storeID, ok := party.Store()
	if !ok {
		return nil, errNoParty
	}
	buyers, err := q.LockCustomersByStore(ctx, store.LockCustomersByStoreParams{StoreID: storeID, AfterID: after.buyerID.UUID(), MaxRows: batchSize})
	if err != nil {
		return nil, fmt.Errorf("crm：鎖定客戶列：%w", err)
	}
	out := make([]customer, len(buyers))
	for i, buyerID := range buyers {
		out[i] = customer{buyerID: buyerID, storeID: storeID}
	}
	return out, nil
}

func (s *Service) deleteCustomers(ctx context.Context, party Party, rows []customer) error {
	if len(rows) == 0 {
		return nil
	}
	if buyerID, ok := party.Buyer(); ok {
		storeIDs := make([]ids.StoreID, len(rows))
		for i, c := range rows {
			storeIDs[i] = c.storeID
		}
		return s.q(ctx).DeleteBuyerCustomers(ctx, store.DeleteBuyerCustomersParams{BuyerID: buyerID, StoreIds: ids.UUIDs(storeIDs)})
	}
	storeID, ok := party.Store()
	if !ok {
		return errNoParty
	}
	buyerIDs := make([]ids.BuyerID, len(rows))
	for i, c := range rows {
		buyerIDs[i] = c.buyerID
	}
	return s.q(ctx).DeleteStoreCustomers(ctx, store.DeleteStoreCustomersParams{StoreID: storeID, BuyerIds: ids.UUIDs(buyerIDs)})
}

func (s *Service) eraseTagBatch(ctx context.Context, storeID ids.StoreID) (int, error) {
	n := 0
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		n = 0
		q := s.q(ctx)
		tagIDs, err := q.LockUnusedTagsByStore(ctx, store.LockUnusedTagsByStoreParams{StoreID: storeID, MaxRows: batchSize})
		if err != nil || len(tagIDs) == 0 {
			return err
		}
		releasable, err := eraseHolds.Releasable(ctx, s.gate, customer{storeID: storeID})
		if err != nil || !releasable {
			return err
		}
		n = len(tagIDs)
		return q.DeleteTags(ctx, ids.UUIDs(tagIDs))
	})
	return n, err
}

type worker struct {
	river.WorkerDefaults[ErasePartyArgs]
	svc *Service
}

func (w *worker) Work(ctx context.Context, job *river.Job[ErasePartyArgs]) error {
	party, err := ParseParty(Kind(job.Args.PartyKind), job.Args.PartyID)
	if err != nil {
		return err
	}
	return w.svc.Erase(ctx, party)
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
