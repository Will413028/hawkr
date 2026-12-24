package purge

import (
	"context"
	"fmt"
	"log/slog"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

const batchSize = 200

const sweepBatch = 100

const SweepInterval = 15 * time.Minute

type Deps struct {
	DB       *db.DB
	Jobs     jobs.Enqueuer
	Media    model.Media
	Evidence EvidencePurger
	NewID    func() uuid.UUID
	Now      func() time.Time
	Logger   *slog.Logger
}

type EvidencePurger interface {
	PurgeUnheldOfAuthor(ctx context.Context, kind model.PartyKind, authorID int64) (int64, error)
}

type Service struct{ d Deps }

func New(d Deps) *Service { return &Service{d: d} }

func (s *Service) q(ctx context.Context) *store.Queries { return store.New(s.d.DB.Conn(ctx)) }

type ErasePartyArgs struct {
	PartyKind string `json:"party_kind" river:"unique"`
	PartyID   int64  `json:"party_id" river:"unique"`
}

func (ErasePartyArgs) Kind() string { return "im.erase_party" }

func (ErasePartyArgs) InsertOpts() river.InsertOpts {
	return jobs.UniqueByArgs(10)
}

func (s *Service) EnqueueErase(ctx context.Context, kind model.PartyKind, id int64) error {
	if !kind.Valid() || id <= 0 {
		return fmt.Errorf("im：停用的身分 %q/%d 不合法", kind, id)
	}
	return s.enqueue(ctx, kind, id)
}

func (s *Service) enqueue(ctx context.Context, kind model.PartyKind, id int64) error {
	opts := ErasePartyArgs{}.InsertOpts()
	return s.d.Jobs.Enqueue(ctx, ErasePartyArgs{PartyKind: string(kind), PartyID: id}, &opts)
}

func (s *Service) Sweep(ctx context.Context) (int, error) {
	total := 0
	afterKind, afterID := "", int64(0)
	for {
		var parties []store.ListInactivePartiesWithMessagesRow
		err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
			var err error
			parties, err = s.q(ctx).ListInactivePartiesWithMessages(ctx, store.ListInactivePartiesWithMessagesParams{AfterKind: afterKind, AfterID: afterID, MaxRows: sweepBatch})
			if err != nil {
				return err
			}
			for _, p := range parties {
				if err := s.enqueue(ctx, model.PartyKind(p.Kind), p.PartyID); err != nil {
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

func (s *Service) Erase(ctx context.Context, kind model.PartyKind, id int64) error {
	if !kind.Valid() || id <= 0 {
		return fmt.Errorf("im：抹除的身分 %q/%d 不合法", kind, id)
	}
	for {
		n, err := s.eraseBatch(ctx, kind, id)
		if err != nil {
			return err
		}
		if n == 0 {
			if _, err := s.d.Evidence.PurgeUnheldOfAuthor(ctx, kind, id); err != nil {
				return fmt.Errorf("im：清除寄件人未保全的證據快照：%w", err)
			}
			return nil
		}
	}
}

type locked struct {
	id    uuid.UUID
	asset *uuid.UUID
}

func (s *Service) eraseBatch(ctx context.Context, kind model.PartyKind, id int64) (int, error) {
	n := 0
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		n = 0
		q := s.q(ctx)
		var batch []locked
		if kind == model.PartyBuyer {
			rs, err := q.LockBuyerMessageBatch(ctx, store.LockBuyerMessageBatchParams{BuyerID: id, MaxRows: batchSize})
			if err != nil {
				return fmt.Errorf("im：鎖定買家的訊息：%w", err)
			}
			for _, r := range rs {
				batch = append(batch, locked{r.ID, r.ImageAssetID})
			}
		} else {
			rs, err := q.LockStoreMessageBatch(ctx, store.LockStoreMessageBatchParams{StoreID: id, MaxRows: batchSize})
			if err != nil {
				return fmt.Errorf("im：鎖定店家的訊息：%w", err)
			}
			for _, r := range rs {
				batch = append(batch, locked{r.ID, r.ImageAssetID})
			}
		}
		if len(batch) == 0 {
			return nil
		}
		now := s.d.Now().UTC()
		ids := make([]uuid.UUID, len(batch))
		for i, m := range batch {
			ids[i] = m.id
		}
		if _, err := q.EraseMessages(ctx, store.EraseMessagesParams{Ids: ids, Now: &now}); err != nil {
			return fmt.Errorf("im：抹除訊息：%w", err)
		}
		var assets []uuid.UUID
		for _, m := range batch {
			if m.asset != nil {
				assets = append(assets, *m.asset)
			}
		}
		if err := s.d.Media.MarkDeleted(ctx, assets); err != nil {
			return err
		}
		n = len(batch)
		return nil
	})
	return n, err
}

type worker struct {
	river.WorkerDefaults[ErasePartyArgs]
	svc *Service
}

func (w *worker) Work(ctx context.Context, job *river.Job[ErasePartyArgs]) error {
	return w.svc.Erase(ctx, model.PartyKind(job.Args.PartyKind), job.Args.PartyID)
}

func (w *worker) Timeout(*river.Job[ErasePartyArgs]) time.Duration { return 5 * time.Minute }

func AddWorkers(workers *river.Workers, s *Service) {
	river.AddWorker(workers, &worker{svc: s})
	river.AddWorker(workers, &sweepWorker{svc: s})
}

type SweepArgs struct{}

func (SweepArgs) Kind() string { return "im.erase_sweep" }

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
			&river.PeriodicJobOpts{ID: "im.erase_sweep", RunOnStart: true},
		),
	}
}
