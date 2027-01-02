package purge

import (
	"context"
	"errors"
	"time"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/coupon/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
)

const (
	logReason     = "BUYER_DELETED"
	sweepBatch    = 100
	SweepInterval = 15 * time.Minute
)

type Deps struct {
	DB           *db.DB
	Jobs         jobs.Enqueuer
	Parties      retention.PartyAccounts
	Now          func() time.Time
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

func (s *Service) VoidBuyerVouchers(ctx context.Context, buyerID ids.BuyerID) error {
	if buyerID.IsZero() {
		return model.Invalid(ctx, "BuyerID", model.InvalidBuyerIDInvalid)
	}
	q := s.q(ctx)
	now := s.d.Now()
	voided, err := q.VoidAvailableVouchersByBuyer(ctx, store.VoidAvailableVouchersByBuyerParams{BuyerID: buyerID, Now: &now})
	if err != nil {
		return err
	}
	reason := logReason
	for _, v := range voided {
		b := buyerID
		if err := q.InsertLog(ctx, store.InsertLogParams{CampaignID: v.CampaignID, VoucherID: new(v.ID), BuyerID: &b, Action: "VOID", Reason: &reason, Now: now}); err != nil {
			return err
		}
	}
	return nil
}

type PurgeBuyerArgs struct {
	BuyerID ids.BuyerID `json:"buyer_id" river:"unique"`
}

func (PurgeBuyerArgs) Kind() string { return "coupon.purge_buyer" }

func (PurgeBuyerArgs) InsertOpts() river.InsertOpts { return jobs.UniqueByArgs(10) }

func (s *Service) EnqueuePurge(ctx context.Context, buyerID ids.BuyerID) error {
	if buyerID.IsZero() {
		return model.Invalid(ctx, "BuyerID", model.InvalidBuyerIDInvalid)
	}
	if s.d.Jobs == nil {
		return errors.New("coupon：清除需要 Jobs")
	}
	opts := PurgeBuyerArgs{}.InsertOpts()
	return s.d.Jobs.Enqueue(ctx, PurgeBuyerArgs{BuyerID: buyerID}, &opts)
}

type target struct {
	campaignID ids.CampaignID
	buyerID    ids.BuyerID
	storeID    *ids.StoreID
}

var purgeHolds = retention.Policy[target]{
	Job:    "coupon.purge_buyer",
	Buyers: func(t target) []ids.BuyerID { return retention.Self(t.buyerID) },
	Stores: func(t target) []ids.StoreID { return retention.Optional(t.storeID) },
}

func (s *Service) Purge(ctx context.Context, buyerID ids.BuyerID) error {
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		locked, err := q.LockTargetAccountsByBuyer(ctx, buyerID)
		if err != nil || len(locked) == 0 {
			return err
		}
		rows := make([]target, len(locked))
		for i, t := range locked {
			rows[i] = target{campaignID: t.CampaignID, buyerID: buyerID, storeID: t.StoreID}
		}
		free, _, err := purgeHolds.Split(ctx, s.gate, rows)
		if err != nil || len(free) == 0 {
			return err
		}
		campaigns := make([]ids.CampaignID, len(free))
		for i, t := range free {
			campaigns[i] = t.campaignID
		}
		_, err = q.DeleteTargetAccounts(ctx, store.DeleteTargetAccountsParams{BuyerID: buyerID, CampaignIds: ids.UUIDs(campaigns)})
		return err
	})
}

func (s *Service) Sweep(ctx context.Context) (int, error) {
	return jobs.EnqueuePages(ctx, s.d.DB, sweepBatch, func(ctx context.Context, after ids.BuyerID) ([]ids.BuyerID, error) {
		return s.q(ctx).ListErasableBuyersWithTargetAccounts(ctx, store.ListErasableBuyersWithTargetAccountsParams{AfterBuyerID: after.UUID(), MaxRows: sweepBatch})
	}, s.EnqueuePurge)
}

type purgeBuyerWorker struct {
	river.WorkerDefaults[PurgeBuyerArgs]
	svc *Service
}

func (w *purgeBuyerWorker) Work(ctx context.Context, job *river.Job[PurgeBuyerArgs]) error {
	return w.svc.Purge(ctx, job.Args.BuyerID)
}

type SweepArgs struct{}

func (SweepArgs) Kind() string { return "coupon.purge_sweep" }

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

func AddWorkers(workers *river.Workers, s *Service) {
	river.AddWorker(workers, &purgeBuyerWorker{svc: s})
	river.AddWorker(workers, &sweepWorker{svc: s})
}

func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{river.NewPeriodicJob(
		river.PeriodicInterval(SweepInterval),
		func() (river.JobArgs, *river.InsertOpts) { return SweepArgs{}, nil },
		&river.PeriodicJobOpts{ID: "coupon.purge_sweep", RunOnStart: true},
	)}
}
