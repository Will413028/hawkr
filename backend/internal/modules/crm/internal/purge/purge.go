package purge

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/crm/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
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
	Logger *slog.Logger
}

type Service struct{ d Deps }

func New(d Deps) *Service { return &Service{d: d} }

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
		return fmt.Errorf("crm：停用的身分 %q/%d 不合法", kind, id)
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
		var parties []store.ListInactivePartiesWithDataRow
		err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
			var err error
			parties, err = s.q(ctx).ListInactivePartiesWithData(ctx, store.ListInactivePartiesWithDataParams{AfterKind: afterKind, AfterID: afterID, MaxRows: sweepBatch})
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
	steps := []func(context.Context, *store.Queries) (int64, error){
		func(ctx context.Context, q *store.Queries) (int64, error) {
			if kind == Buyer {
				return q.DeleteOrderNetsByBuyer(ctx, store.DeleteOrderNetsByBuyerParams{BuyerID: id, MaxRows: batchSize})
			}
			return q.DeleteOrderNetsByStore(ctx, store.DeleteOrderNetsByStoreParams{StoreID: id, MaxRows: batchSize})
		},
		func(ctx context.Context, q *store.Queries) (int64, error) {
			if kind == Buyer {
				return q.DeleteCustomersByBuyer(ctx, store.DeleteCustomersByBuyerParams{BuyerID: id, MaxRows: batchSize})
			}
			return q.DeleteCustomersByStore(ctx, store.DeleteCustomersByStoreParams{StoreID: id, MaxRows: batchSize})
		},
	}
	if kind == Store {
		steps = append(steps, func(ctx context.Context, q *store.Queries) (int64, error) {
			return q.DeleteTagsByStore(ctx, store.DeleteTagsByStoreParams{StoreID: id, MaxRows: batchSize})
		})
	}
	for _, step := range steps {
		for {
			var n int64
			err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
				var err error
				n, err = step(ctx, s.q(ctx))
				return err
			})
			if err != nil {
				return err
			}
			if n == 0 {
				break
			}
		}
	}
	return nil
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
