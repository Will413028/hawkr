package purge

import (
	"context"
	"errors"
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

func ParseParty(kind model.PartyKind, id uuid.UUID) (model.PartyRef, error) {
	if id != uuid.Nil() {
		switch kind {
		case model.PartyBuyer:
			return model.BuyerRef(ids.From[ids.BuyerID](id)), nil
		case model.PartyStore:
			return model.StoreRef(ids.From[ids.StoreID](id)), nil
		}
	}
	return model.PartyRef{}, fmt.Errorf("im：可清除的身分 %q/%s 不合法", kind, id)
}

var errNoParty = errors.New("im：沒有指定可清除的身分")

func (s *Service) EnqueueErase(ctx context.Context, party model.PartyRef) error {
	if party.IsZero() {
		return errNoParty
	}
	opts := ErasePartyArgs{}.InsertOpts()
	return s.d.Jobs.Enqueue(ctx, ErasePartyArgs{PartyKind: string(party.Kind()), PartyID: party.ID()}, &opts)
}

func (s *Service) Sweep(ctx context.Context) (int, error) {
	return jobs.EnqueuePages(ctx, s.d.DB, sweepBatch, func(ctx context.Context, after store.ListErasablePartiesWithMessagesRow) ([]store.ListErasablePartiesWithMessagesRow, error) {
		return s.q(ctx).ListErasablePartiesWithMessages(ctx, store.ListErasablePartiesWithMessagesParams{AfterKind: after.Kind, AfterID: after.PartyID, MaxRows: sweepBatch})
	}, func(ctx context.Context, p store.ListErasablePartiesWithMessagesRow) error {
		party, err := ParseParty(model.PartyKind(p.Kind), p.PartyID)
		if err != nil {
			return err
		}
		return s.EnqueueErase(ctx, party)
	})
}

type locked struct {
	id      uuid.UUID
	asset   *ids.AssetID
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

func (s *Service) Erase(ctx context.Context, party model.PartyRef) error {
	if party.IsZero() {
		return errNoParty
	}
	done, err := retention.Drain(ctx, s.d.DB, s.gate, eraseHolds, batchSize,
		func(ctx context.Context, after uuid.UUID) ([]locked, error) {
			return s.lockBatch(ctx, s.q(ctx), party, after)
		},
		func(m locked) uuid.UUID { return m.id },
		func(ctx context.Context, free, held []locked) (int64, error) {
			return int64(len(free)), s.eraseMessages(ctx, party, free, held)
		})
	if err != nil || done.Kept {
		return err
	}
	releasable, err := s.partyReleasable(ctx, party)
	if err != nil || !releasable {
		return err
	}
	if _, err := s.d.Evidence.PurgeUnheldOfAuthor(ctx, party.Kind(), party.ID()); err != nil {
		return fmt.Errorf("im：清除寄件人未保全的證據快照：%w", err)
	}
	return nil
}

func (s *Service) partyReleasable(ctx context.Context, party model.PartyRef) (bool, error) {
	var subject locked
	if buyerID, ok := party.Buyer(); ok {
		subject.buyerID = buyerID
	} else if storeID, ok := party.Store(); ok {
		subject.storeID = storeID
	} else {
		return false, errNoParty
	}
	releasable := false
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		var err error
		releasable, err = eraseHolds.Releasable(ctx, s.gate, subject)
		return err
	})
	return releasable, err
}

func (s *Service) partyAccount(ctx context.Context, party model.PartyRef) (ids.AccountID, error) {
	if buyerID, ok := party.Buyer(); ok {
		return s.d.Buyers.AccountIDByBuyerID(ctx, buyerID)
	}
	storeID, ok := party.Store()
	if !ok {
		return ids.AccountID{}, errNoParty
	}
	st, err := s.d.Stores.Store(ctx, storeID)
	return st.AccountID, err
}

func (s *Service) lockBatch(ctx context.Context, q *store.Queries, party model.PartyRef, after uuid.UUID) ([]locked, error) {
	var batch []locked
	if buyerID, ok := party.Buyer(); ok {
		rs, err := q.LockBuyerMessageBatch(ctx, store.LockBuyerMessageBatchParams{BuyerID: buyerID, AfterID: after, MaxRows: batchSize})
		if err != nil {
			return nil, fmt.Errorf("im：鎖定買家的訊息：%w", err)
		}
		for _, r := range rs {
			batch = append(batch, locked{r.ID, r.ImageAssetID, r.BuyerID, r.StoreID})
		}
		return batch, nil
	}
	storeID, ok := party.Store()
	if !ok {
		return nil, errNoParty
	}
	rs, err := q.LockStoreMessageBatch(ctx, store.LockStoreMessageBatchParams{StoreID: storeID, AfterID: after, MaxRows: batchSize})
	if err != nil {
		return nil, fmt.Errorf("im：鎖定店家的訊息：%w", err)
	}
	for _, r := range rs {
		batch = append(batch, locked{r.ID, r.ImageAssetID, r.BuyerID, r.StoreID})
	}
	return batch, nil
}

func (s *Service) eraseMessages(ctx context.Context, party model.PartyRef, free, held []locked) error {
	q := s.q(ctx)
	var keptImages []image
	for _, m := range held {
		if m.asset != nil {
			keptImages = append(keptImages, image{m.id, *m.asset})
		}
	}
	if len(keptImages) > 0 {
		account, err := s.partyAccount(ctx, party)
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
	idList := make([]uuid.UUID, len(free))
	var assets []ids.AssetID
	for i, m := range free {
		idList[i] = m.id
		if m.asset != nil {
			assets = append(assets, *m.asset)
		}
	}
	now := s.d.Now().UTC()
	if _, err := q.EraseMessages(ctx, store.EraseMessagesParams{Ids: idList, Now: &now}); err != nil {
		return fmt.Errorf("im：抹除訊息：%w", err)
	}
	return s.d.Media.MarkDeleted(ctx, assets)
}

type worker struct {
	river.WorkerDefaults[ErasePartyArgs]
	svc *Service
}

func (w *worker) Work(ctx context.Context, job *river.Job[ErasePartyArgs]) error {
	party, err := ParseParty(model.PartyKind(job.Args.PartyKind), job.Args.PartyID)
	if err != nil {
		return err
	}
	return w.svc.Erase(ctx, party)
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
