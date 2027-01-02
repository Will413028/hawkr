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
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
)

const batchSize = 200

const sweepBatch = 100

const SweepInterval = 15 * time.Minute

type Deps struct {
	DB           *db.DB
	Jobs         jobs.Enqueuer
	Media        model.Media
	Evidence     EvidencePurger
	Buyers       Buyers
	Stores       Stores
	Parties      retention.PartyAccounts
	NewID        func() uuid.UUID
	Now          func() time.Time
	Logger       *slog.Logger
	Preservation *preservation.Module
}

type Buyers interface {
	AccountIDByBuyerID(ctx context.Context, buyerID ids.BuyerID) (ids.AccountID, error)
}

type Stores interface {
	Store(ctx context.Context, storeID ids.StoreID) (seller.Store, error)
}

type EvidencePurger interface {
	PurgeUnheldOfAuthor(ctx context.Context, kind model.PartyKind, authorID uuid.UUID) (int64, error)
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

func (ErasePartyArgs) Kind() string { return "im.erase_party" }

func (ErasePartyArgs) InsertOpts() river.InsertOpts {
	return jobs.UniqueByArgs(10)
}

func (s *Service) EnqueueErase(ctx context.Context, kind model.PartyKind, id uuid.UUID) error {
	if !kind.Valid() || id == uuid.Nil() {
		return fmt.Errorf("im：可清除的身分 %q/%s 不合法", kind, id)
	}
	return s.enqueue(ctx, kind, id)
}

func (s *Service) enqueue(ctx context.Context, kind model.PartyKind, id uuid.UUID) error {
	opts := ErasePartyArgs{}.InsertOpts()
	return s.d.Jobs.Enqueue(ctx, ErasePartyArgs{PartyKind: string(kind), PartyID: id}, &opts)
}

func (s *Service) Sweep(ctx context.Context) (int, error) {
	return jobs.EnqueuePages(ctx, s.d.DB, sweepBatch, func(ctx context.Context, after store.ListErasablePartiesWithMessagesRow) ([]store.ListErasablePartiesWithMessagesRow, error) {
		return s.q(ctx).ListErasablePartiesWithMessages(ctx, store.ListErasablePartiesWithMessagesParams{AfterKind: after.Kind, AfterID: after.PartyID, MaxRows: sweepBatch})
	}, func(ctx context.Context, p store.ListErasablePartiesWithMessagesRow) error {
		return s.enqueue(ctx, model.PartyKind(p.Kind), p.PartyID)
	})
}

type locked struct {
	id      uuid.UUID
	asset   *uuid.UUID
	buyerID ids.BuyerID
	storeID ids.StoreID
}

var eraseHolds = retention.Policy[locked]{
	Job: "im.erase_party",
	Buyers: func(m locked) []ids.BuyerID {
		if m.buyerID.IsZero() {
			return nil
		}
		return []ids.BuyerID{m.buyerID}
	},
	Stores: func(m locked) []ids.StoreID {
		if m.storeID.IsZero() {
			return nil
		}
		return []ids.StoreID{m.storeID}
	},
}

func (s *Service) Erase(ctx context.Context, kind model.PartyKind, id uuid.UUID) error {
	if !kind.Valid() || id == uuid.Nil() {
		return fmt.Errorf("im：抹除的身分 %q/%s 不合法", kind, id)
	}
	done, err := retention.Drain(ctx, s.d.DB, s.gate, eraseHolds, batchSize,
		func(ctx context.Context, after uuid.UUID) ([]locked, error) {
			return s.lockBatch(ctx, s.q(ctx), kind, id, after)
		},
		func(m locked) uuid.UUID { return m.id },
		func(ctx context.Context, free, held []locked) (int64, error) {
			return int64(len(free)), s.eraseMessages(ctx, kind, id, free, held)
		})
	if err != nil || done.Kept {
		return err
	}
	releasable, err := s.partyReleasable(ctx, kind, id)
	if err != nil || !releasable {
		return err
	}
	if _, err := s.d.Evidence.PurgeUnheldOfAuthor(ctx, kind, id); err != nil {
		return fmt.Errorf("im：清除寄件人未保全的證據快照：%w", err)
	}
	return nil
}

func (s *Service) partyReleasable(ctx context.Context, kind model.PartyKind, id uuid.UUID) (bool, error) {
	releasable := false
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		party := locked{storeID: ids.From[ids.StoreID](id)}
		if kind == model.PartyBuyer {
			party = locked{buyerID: ids.From[ids.BuyerID](id)}
		}
		var err error
		releasable, err = eraseHolds.Releasable(ctx, s.gate, party)
		return err
	})
	return releasable, err
}

func (s *Service) partyAccount(ctx context.Context, kind model.PartyKind, id uuid.UUID) (ids.AccountID, error) {
	if kind == model.PartyBuyer {
		return s.d.Buyers.AccountIDByBuyerID(ctx, ids.From[ids.BuyerID](id))
	}
	st, err := s.d.Stores.Store(ctx, ids.From[ids.StoreID](id))
	return st.AccountID, err
}

func (s *Service) lockBatch(ctx context.Context, q *store.Queries, kind model.PartyKind, id uuid.UUID, after uuid.UUID) ([]locked, error) {
	var batch []locked
	if kind == model.PartyBuyer {
		rs, err := q.LockBuyerMessageBatch(ctx, store.LockBuyerMessageBatchParams{BuyerID: ids.From[ids.BuyerID](id), AfterID: after, MaxRows: batchSize})
		if err != nil {
			return nil, fmt.Errorf("im：鎖定買家的訊息：%w", err)
		}
		for _, r := range rs {
			batch = append(batch, locked{r.ID, r.ImageAssetID, r.BuyerID, r.StoreID})
		}
		return batch, nil
	}
	rs, err := q.LockStoreMessageBatch(ctx, store.LockStoreMessageBatchParams{StoreID: ids.From[ids.StoreID](id), AfterID: after, MaxRows: batchSize})
	if err != nil {
		return nil, fmt.Errorf("im：鎖定店家的訊息：%w", err)
	}
	for _, r := range rs {
		batch = append(batch, locked{r.ID, r.ImageAssetID, r.BuyerID, r.StoreID})
	}
	return batch, nil
}

func (s *Service) eraseMessages(ctx context.Context, kind model.PartyKind, id uuid.UUID, free, held []locked) error {
	q := s.q(ctx)
	var keptImages []image
	for _, m := range held {
		if m.asset != nil {
			keptImages = append(keptImages, image{m.id, *m.asset})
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
	if len(free) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, len(free))
	var assets []uuid.UUID
	for i, m := range free {
		ids[i] = m.id
		if m.asset != nil {
			assets = append(assets, *m.asset)
		}
	}
	now := s.d.Now().UTC()
	if _, err := q.EraseMessages(ctx, store.EraseMessagesParams{Ids: ids, Now: &now}); err != nil {
		return fmt.Errorf("im：抹除訊息：%w", err)
	}
	return s.d.Media.MarkDeleted(ctx, assets)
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
