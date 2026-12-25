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
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
)

const batchSize = 200

const sweepBatch = 100

const SweepInterval = 15 * time.Minute

type Deps struct {
	DB       *db.DB
	Jobs     jobs.Enqueuer
	Media    model.Media
	Evidence EvidencePurger
	Buyers   Buyers
	Stores   Stores
	NewID    func() uuid.UUID
	Now      func() time.Time
	Logger   *slog.Logger
}

type Buyers interface {
	AccountIDByBuyerID(ctx context.Context, buyerID int64) (int64, error)
}

type Stores interface {
	Store(ctx context.Context, storeID int64) (seller.Store, error)
}

type EvidencePurger interface {
	PurgeUnheldOfAuthor(ctx context.Context, kind model.PartyKind, authorID int64) (int64, error)
}

type Service struct {
	d    Deps
	pres *preservation.Registry
}

func New(d Deps) *Service { return &Service{d: d, pres: preservation.New(d.DB, d.Now)} }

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
		return fmt.Errorf("im：可清除的身分 %q/%d 不合法", kind, id)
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
		var parties []store.ListErasablePartiesWithMessagesRow
		err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
			var err error
			parties, err = s.q(ctx).ListErasablePartiesWithMessages(ctx, store.ListErasablePartiesWithMessagesParams{AfterKind: afterKind, AfterID: afterID, MaxRows: sweepBatch})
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
	var after uuid.UUID
	kept := false
	for {
		next, n, skipped, err := s.eraseBatch(ctx, kind, id, after)
		if err != nil {
			return err
		}
		kept = kept || skipped
		if n < batchSize {
			break
		}
		after = next
	}
	if kept {
		return nil
	}
	held, err := s.partyHeld(ctx, kind, id)
	if err != nil || held {
		return err
	}
	if _, err := s.d.Evidence.PurgeUnheldOfAuthor(ctx, kind, id); err != nil {
		return fmt.Errorf("im：清除寄件人未保全的證據快照：%w", err)
	}
	return nil
}

func (s *Service) heldParties(ctx context.Context, buyerIDs, storeIDs []int64) (preservation.Parties, error) {
	held, err := s.pres.HeldParties(ctx, preservation.PartyAccounts{Buyer: s.d.Buyers.AccountIDByBuyerID, Store: s.storeAccount}, buyerIDs, storeIDs, s.d.Now().UTC())
	if err != nil {
		return preservation.Parties{}, fmt.Errorf("im：讀取依法保留：%w", err)
	}
	return held, nil
}

func (s *Service) partyHeld(ctx context.Context, kind model.PartyKind, id int64) (bool, error) {
	held := false
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		var buyerIDs, storeIDs []int64
		if kind == model.PartyBuyer {
			buyerIDs = []int64{id}
		} else {
			storeIDs = []int64{id}
		}
		parties, err := s.heldParties(ctx, buyerIDs, storeIDs)
		if err != nil {
			return err
		}
		held = parties.Buyers[id] || parties.Stores[id]
		return nil
	})
	return held, err
}

func (s *Service) storeAccount(ctx context.Context, storeID int64) (int64, error) {
	st, err := s.d.Stores.Store(ctx, storeID)
	return st.AccountID, err
}

func (s *Service) partyAccount(ctx context.Context, kind model.PartyKind, id int64) (int64, error) {
	if kind == model.PartyBuyer {
		return s.d.Buyers.AccountIDByBuyerID(ctx, id)
	}
	return s.storeAccount(ctx, id)
}

type locked struct {
	id      uuid.UUID
	asset   *uuid.UUID
	buyerID int64
	storeID int64
}

func (s *Service) lockBatch(ctx context.Context, q *store.Queries, kind model.PartyKind, id int64, after uuid.UUID) ([]locked, error) {
	var batch []locked
	if kind == model.PartyBuyer {
		rs, err := q.LockBuyerMessageBatch(ctx, store.LockBuyerMessageBatchParams{BuyerID: id, AfterID: after, MaxRows: batchSize})
		if err != nil {
			return nil, fmt.Errorf("im：鎖定買家的訊息：%w", err)
		}
		for _, r := range rs {
			batch = append(batch, locked{r.ID, r.ImageAssetID, r.BuyerID, r.StoreID})
		}
		return batch, nil
	}
	rs, err := q.LockStoreMessageBatch(ctx, store.LockStoreMessageBatchParams{StoreID: id, AfterID: after, MaxRows: batchSize})
	if err != nil {
		return nil, fmt.Errorf("im：鎖定店家的訊息：%w", err)
	}
	for _, r := range rs {
		batch = append(batch, locked{r.ID, r.ImageAssetID, r.BuyerID, r.StoreID})
	}
	return batch, nil
}

func (s *Service) eraseBatch(ctx context.Context, kind model.PartyKind, id int64, after uuid.UUID) (uuid.UUID, int, bool, error) {
	var next uuid.UUID
	n, skipped := 0, false
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		next, n, skipped = uuid.UUID{}, 0, false
		q := s.q(ctx)
		batch, err := s.lockBatch(ctx, q, kind, id, after)
		if err != nil || len(batch) == 0 {
			return err
		}
		next, n = batch[len(batch)-1].id, len(batch)
		buyerIDs, storeIDs := make([]int64, len(batch)), make([]int64, len(batch))
		for i, m := range batch {
			buyerIDs[i], storeIDs[i] = m.buyerID, m.storeID
		}
		held, err := s.heldParties(ctx, buyerIDs, storeIDs)
		if err != nil {
			return err
		}
		var ids []uuid.UUID
		var assets []uuid.UUID
		var keptImages []image
		for _, m := range batch {
			if held.Buyers[m.buyerID] || held.Stores[m.storeID] {
				skipped = true
				if m.asset != nil {
					keptImages = append(keptImages, image{m.id, *m.asset})
				}
				continue
			}
			ids = append(ids, m.id)
			if m.asset != nil {
				assets = append(assets, *m.asset)
			}
		}
		if len(keptImages) > 0 {
			account, err := s.partyAccount(ctx, kind, id)
			if err != nil {
				return fmt.Errorf("im：讀取寄件人的帳號：%w", err)
			}
			if err := s.withdraw(ctx, q, account, keptImages); err != nil {
				return err
			}
		}
		if len(ids) == 0 {
			return nil
		}
		now := s.d.Now().UTC()
		if _, err := q.EraseMessages(ctx, store.EraseMessagesParams{Ids: ids, Now: &now}); err != nil {
			return fmt.Errorf("im：抹除訊息：%w", err)
		}
		return s.d.Media.MarkDeleted(ctx, assets)
	})
	return next, n, skipped, err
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
	river.AddWorker(workers, &hideWorker{svc: s})
	river.AddWorker(workers, &hideSweepWorker{svc: s})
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
		river.NewPeriodicJob(
			river.PeriodicInterval(SweepInterval),
			func() (river.JobArgs, *river.InsertOpts) { return HideSweepArgs{}, nil },
			&river.PeriodicJobOpts{ID: "im.hide_sweep", RunOnStart: true},
		),
	}
}
