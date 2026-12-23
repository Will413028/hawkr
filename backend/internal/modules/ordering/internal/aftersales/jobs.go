package aftersales

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/lifecycle"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

const (
	KindRespondDueAfterSales = "ordering.respond_due_after_sales"
	KindLapseUnshippedReturn = "ordering.lapse_unshipped_returns"
	KindConfirmDueReturns    = "ordering.confirm_due_returns"
	sweepInterval            = time.Minute
	sweepBatchSize           = 100
)

type RespondDueAfterSalesArgs struct{}

func (RespondDueAfterSalesArgs) Kind() string { return KindRespondDueAfterSales }

func (RespondDueAfterSalesArgs) InsertOpts() river.InsertOpts { return jobs.SweepOpts(sweepInterval) }

type LapseUnshippedReturnsArgs struct{}

func (LapseUnshippedReturnsArgs) Kind() string { return KindLapseUnshippedReturn }

func (LapseUnshippedReturnsArgs) InsertOpts() river.InsertOpts { return jobs.SweepOpts(sweepInterval) }

type ConfirmDueReturnsArgs struct{}

func (ConfirmDueReturnsArgs) Kind() string { return KindConfirmDueReturns }

func (ConfirmDueReturnsArgs) InsertOpts() river.InsertOpts { return jobs.SweepOpts(sweepInterval) }

type respondDueWorker struct {
	river.WorkerDefaults[RespondDueAfterSalesArgs]
	svc *Service
}

func (w *respondDueWorker) Work(ctx context.Context, job *river.Job[RespondDueAfterSalesArgs]) error {
	return lifecycle.RunJob(ctx, w.svc.d.Logger, job, func() error {
		return w.svc.RespondOverdue(ctx)
	})
}

type lapseUnshippedWorker struct {
	river.WorkerDefaults[LapseUnshippedReturnsArgs]
	svc *Service
}

func (w *lapseUnshippedWorker) Work(ctx context.Context, job *river.Job[LapseUnshippedReturnsArgs]) error {
	return lifecycle.RunJob(ctx, w.svc.d.Logger, job, func() error {
		return w.svc.LapseUnshippedReturns(ctx)
	})
}

type confirmDueWorker struct {
	river.WorkerDefaults[ConfirmDueReturnsArgs]
	svc *Service
}

func (w *confirmDueWorker) Work(ctx context.Context, job *river.Job[ConfirmDueReturnsArgs]) error {
	return lifecycle.RunJob(ctx, w.svc.d.Logger, job, func() error {
		return w.svc.ConfirmOverdueReturns(ctx)
	})
}

func AddWorkers(workers *river.Workers, s *Service) {
	river.AddWorker(workers, &respondDueWorker{svc: s})
	river.AddWorker(workers, &lapseUnshippedWorker{svc: s})
	river.AddWorker(workers, &confirmDueWorker{svc: s})
}

func PeriodicJobs() []*river.PeriodicJob {
	periodic := func(id string, args river.JobArgs) *river.PeriodicJob {
		return river.NewPeriodicJob(
			river.PeriodicInterval(sweepInterval),
			func() (river.JobArgs, *river.InsertOpts) { return args, nil },
			&river.PeriodicJobOpts{ID: id, RunOnStart: false},
		)
	}
	return []*river.PeriodicJob{
		periodic(KindRespondDueAfterSales, RespondDueAfterSalesArgs{}),
		periodic(KindLapseUnshippedReturn, LapseUnshippedReturnsArgs{}),
		periodic(KindConfirmDueReturns, ConfirmDueReturnsArgs{}),
	}
}

func sweep(ctx context.Context, list func(context.Context, uuid.UUID) ([]uuid.UUID, error), one func(context.Context, uuid.UUID) error) error {
	var errs []error
	var after uuid.UUID
	for {
		ids, err := list(ctx, after)
		if err != nil {
			return errors.Join(append(errs, err)...)
		}
		for _, id := range ids {
			if err := one(ctx, id); err != nil && !errors.Is(err, errStateChanged) {
				errs = append(errs, fmt.Errorf("after-sale %s: %w", id, err))
			}
		}
		if len(ids) < sweepBatchSize {
			return errors.Join(errs...)
		}
		after = ids[len(ids)-1]
	}
}

func anyParty(int64, int64) bool { return true }

func ignoreMissing(err error) error {
	if errors.Is(err, pgx.ErrNoRows) || apperr.KindOf(err) == apperr.KindNotFound {
		return nil
	}
	return err
}

func (s *Service) RespondOverdue(ctx context.Context) error {
	now := s.now()
	returns := sweep(ctx, func(ctx context.Context, after uuid.UUID) ([]uuid.UUID, error) {
		return s.q(ctx).ListDueReturnResponses(ctx, store.ListDueReturnResponsesParams{Now: now, AfterID: after, BatchSize: sweepBatchSize})
	}, s.ApproveOverdueReturn)
	reports := sweep(ctx, func(ctx context.Context, after uuid.UUID) ([]uuid.UUID, error) {
		return s.q(ctx).ListDueNotReceivedResponses(ctx, store.ListDueNotReceivedResponsesParams{Now: now, AfterID: after, BatchSize: sweepBatchSize})
	}, s.ApproveOverdueReport)
	return errors.Join(returns, reports)
}

func (s *Service) ApproveOverdueReturn(ctx context.Context, id uuid.UUID) error {
	return ignoreMissing(s.onReturn(ctx, id, anyParty, func(ctx context.Context, o order, r store.LockReturnRequestRow) error {
		if model.ReturnStatus(r.Status) != model.ReturnRequested || s.now().Before(r.RespondDueAt) {
			return nil
		}
		if model.ReturnReasonCode(r.ReasonCode).SellerPaysShipping() {
			return s.refundWithoutReturnByDeadline(ctx, o, r)
		}
		shop, err := s.d.Stores.Store(ctx, o.StoreID)
		if err != nil {
			return err
		}
		address, ok := storeReturnAddress(shop.Profile)
		if !ok {
			return s.refundWithoutReturnByDeadline(ctx, o, r)
		}
		return s.approve(ctx, o, r, returnSnapshot(o, address, model.ShippingPaidByBuyer), false)
	}))
}

func (s *Service) refundWithoutReturnByDeadline(ctx context.Context, o order, r store.LockReturnRequestRow) error {
	amount, err := s.refundable(ctx, o)
	if err != nil {
		return err
	}
	return s.receive(ctx, o, r, receipt{amount: amount, by: model.ReceivedByDeadline})
}

func (s *Service) ApproveOverdueReport(ctx context.Context, id uuid.UUID) error {
	return ignoreMissing(s.onReport(ctx, id, anyParty, func(ctx context.Context, o order, r store.LockNotReceivedReportRow) error {
		if !model.NotReceivedStatus(r.Status).Open() || s.now().Before(r.RespondDueAt) {
			return nil
		}
		return s.approveReport(ctx, o, id, false)
	}))
}

func (s *Service) LapseUnshippedReturns(ctx context.Context) error {
	now := s.now()
	return sweep(ctx, func(ctx context.Context, after uuid.UUID) ([]uuid.UUID, error) {
		return s.q(ctx).ListUnshippedReturns(ctx, store.ListUnshippedReturnsParams{Now: now, AfterID: after, BatchSize: sweepBatchSize})
	}, s.LapseReturn)
}

func (s *Service) LapseReturn(ctx context.Context, id uuid.UUID) error {
	return ignoreMissing(s.onReturn(ctx, id, anyParty, func(ctx context.Context, o order, r store.LockReturnRequestRow) error {
		now := s.now()
		if model.ReturnStatus(r.Status) != model.ReturnApproved || r.ShipBackDueAt == nil || now.Before(*r.ShipBackDueAt) {
			return nil
		}
		if err := changed(s.q(ctx).LapseReturnRequest(ctx, store.LapseReturnRequestParams{ID: id, At: &now})); err != nil {
			return err
		}
		if err := s.extendCompletion(ctx, o, model.CompletionAfterSaleClosed, now); err != nil {
			return err
		}
		facts, err := s.openFacts(ctx, o, id, now)
		if err != nil {
			return err
		}
		facts.Reason, facts.Auto = r.ReasonCode, true
		return publish(ctx, s, o, model.ReturnRequestLapsed{AfterSaleFacts: facts})
	}))
}

func (s *Service) ConfirmOverdueReturns(ctx context.Context) error {
	now := s.now()
	return sweep(ctx, func(ctx context.Context, after uuid.UUID) ([]uuid.UUID, error) {
		return s.q(ctx).ListDueReturnConfirmations(ctx, store.ListDueReturnConfirmationsParams{Now: now, AfterID: after, BatchSize: sweepBatchSize})
	}, s.ConfirmOverdueReturn)
}

func (s *Service) ConfirmOverdueReturn(ctx context.Context, id uuid.UUID) error {
	return ignoreMissing(s.onReturn(ctx, id, anyParty, func(ctx context.Context, o order, r store.LockReturnRequestRow) error {
		if model.ReturnStatus(r.Status) != model.ReturnShippedBack || r.ConfirmDueAt == nil || s.now().Before(*r.ConfirmDueAt) {
			return nil
		}
		amount, err := s.refundable(ctx, o)
		if err != nil {
			return err
		}
		return s.receive(ctx, o, r, receipt{amount: amount, by: model.ReceivedByDeadline})
	}))
}
