package purge

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/coupon/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
)

const (
	logReason     = "BUYER_DELETED"
	sweepBatch    = 100
	SweepInterval = 15 * time.Minute
)

type Deps struct {
	DB      *db.DB
	Jobs    jobs.Enqueuer
	Parties preservation.PartyAccounts
	Now     func() time.Time
}

type Service struct {
	d    Deps
	pres *preservation.Registry
}

func New(d Deps) *Service { return &Service{d: d, pres: preservation.New(d.DB, d.Now)} }

func (s *Service) q(ctx context.Context) *store.Queries { return store.New(s.d.DB.Conn(ctx)) }

func (s *Service) VoidBuyerVouchers(ctx context.Context, buyerID int64) error {
	if buyerID <= 0 {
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
		if err := q.InsertLog(ctx, store.InsertLogParams{CampaignID: v.CampaignID, VoucherID: pgtype.UUID{Bytes: v.ID, Valid: true}, BuyerID: &b, Action: "VOID", Reason: &reason, Now: now}); err != nil {
			return err
		}
	}
	return nil
}

type PurgeBuyerArgs struct {
	BuyerID int64 `json:"buyer_id" river:"unique"`
}

func (PurgeBuyerArgs) Kind() string { return "coupon.purge_buyer" }

func (PurgeBuyerArgs) InsertOpts() river.InsertOpts { return jobs.UniqueByArgs(10) }

func (s *Service) EnqueuePurge(ctx context.Context, buyerID int64) error {
	if buyerID <= 0 {
		return model.Invalid(ctx, "BuyerID", model.InvalidBuyerIDInvalid)
	}
	if s.d.Jobs == nil {
		return errors.New("coupon：清除需要 Jobs")
	}
	opts := PurgeBuyerArgs{}.InsertOpts()
	return s.d.Jobs.Enqueue(ctx, PurgeBuyerArgs{BuyerID: buyerID}, &opts)
}

func (s *Service) Purge(ctx context.Context, buyerID int64) error {
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		targets, err := q.LockTargetAccountsByBuyer(ctx, buyerID)
		if err != nil || len(targets) == 0 {
			return err
		}
		var storeIDs []int64
		for _, t := range targets {
			if t.StoreID != nil {
				storeIDs = append(storeIDs, *t.StoreID)
			}
		}
		held, err := s.pres.HeldParties(ctx, s.d.Parties, []int64{buyerID}, storeIDs, s.d.Now().UTC())
		if err != nil {
			return fmt.Errorf("coupon：讀取依法保留：%w", err)
		}
		if held.Buyers[buyerID] {
			return nil
		}
		var free []uuid.UUID
		for _, t := range targets {
			if t.StoreID == nil || !held.Stores[*t.StoreID] {
				free = append(free, t.CampaignID)
			}
		}
		if len(free) == 0 {
			return nil
		}
		_, err = q.DeleteTargetAccounts(ctx, store.DeleteTargetAccountsParams{BuyerID: buyerID, CampaignIds: free})
		return err
	})
}

func (s *Service) Sweep(ctx context.Context) (int, error) {
	total := 0
	var after int64
	for {
		var ids []int64
		err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
			var err error
			ids, err = s.q(ctx).ListErasableBuyersWithTargetAccounts(ctx, store.ListErasableBuyersWithTargetAccountsParams{AfterBuyerID: after, MaxRows: sweepBatch})
			if err != nil {
				return err
			}
			for _, id := range ids {
				if err := s.EnqueuePurge(ctx, id); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return total, err
		}
		total += len(ids)
		if len(ids) < sweepBatch {
			return total, nil
		}
		after = ids[len(ids)-1]
	}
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
