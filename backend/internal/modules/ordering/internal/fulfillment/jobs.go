package fulfillment

import (
	"context"
	"time"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

const (
	KindSubmitTransfer          = "ordering.submit_transfer"
	KindCancelOverdueShipments  = "ordering.cancel_overdue_shipments"
	KindCompleteDueOrders       = "ordering.complete_due_orders"
	KindResubmitTransfers       = "ordering.resubmit_transfers"
	KindWarnHandlingDue         = "ordering.warn_handling_due"
	KindResubmitPaymentCommands = "ordering.resubmit_payment_commands"
	submitTransferMaxAttempts   = 7
	resubmitMaxAttempts         = 3
	fulfillmentSweepInterval    = time.Minute
	resubmitTransfersInterval   = 10 * time.Minute
)

type SubmitTransferArgs struct {
	OrderNo string `json:"order_no"`
}

func (SubmitTransferArgs) Kind() string { return KindSubmitTransfer }

func (SubmitTransferArgs) InsertOpts() river.InsertOpts {
	return jobs.UniqueByArgs(submitTransferMaxAttempts)
}

type CancelOverdueShipmentsArgs struct{}

func (CancelOverdueShipmentsArgs) Kind() string { return KindCancelOverdueShipments }

func (CancelOverdueShipmentsArgs) InsertOpts() river.InsertOpts {
	return jobs.SweepOpts(fulfillmentSweepInterval)
}

type CompleteDueOrdersArgs struct{}

func (CompleteDueOrdersArgs) Kind() string { return KindCompleteDueOrders }

func (CompleteDueOrdersArgs) InsertOpts() river.InsertOpts {
	return jobs.SweepOpts(fulfillmentSweepInterval)
}

type WarnHandlingDueArgs struct{}

func (WarnHandlingDueArgs) Kind() string { return KindWarnHandlingDue }

func (WarnHandlingDueArgs) InsertOpts() river.InsertOpts {
	return jobs.SweepOpts(fulfillmentSweepInterval)
}

type warnHandlingDueWorker struct {
	river.WorkerDefaults[WarnHandlingDueArgs]
	svc *Service
}

func (w *warnHandlingDueWorker) Work(ctx context.Context, job *river.Job[WarnHandlingDueArgs]) error {
	return w.svc.WarnHandlingDue(ctx)
}

type ResubmitTransfersArgs struct{}

func (ResubmitTransfersArgs) Kind() string { return KindResubmitTransfers }

func (ResubmitTransfersArgs) InsertOpts() river.InsertOpts {
	return jobs.OneAtATime(resubmitMaxAttempts)
}

type resubmitTransfersWorker struct {
	river.WorkerDefaults[ResubmitTransfersArgs]
	svc *Service
}

func (w *resubmitTransfersWorker) Work(ctx context.Context, job *river.Job[ResubmitTransfersArgs]) error {
	return jobs.WorkPages(ctx, w.svc.d.Logger, job.JobRow, w.svc.ResubmitUnreleasedTransfers)
}

type ResubmitPaymentCommandsArgs struct{}

func (ResubmitPaymentCommandsArgs) Kind() string { return KindResubmitPaymentCommands }

func (ResubmitPaymentCommandsArgs) InsertOpts() river.InsertOpts {
	return jobs.OneAtATime(resubmitMaxAttempts)
}

type resubmitPaymentCommandsWorker struct {
	river.WorkerDefaults[ResubmitPaymentCommandsArgs]
	svc *Service
}

func (w *resubmitPaymentCommandsWorker) Work(ctx context.Context, job *river.Job[ResubmitPaymentCommandsArgs]) error {
	return jobs.WorkPages(ctx, w.svc.d.Logger, job.JobRow, w.svc.ResubmitPaymentCommands)
}

type submitTransferWorker struct {
	river.WorkerDefaults[SubmitTransferArgs]
	svc *Service
}

func (w *submitTransferWorker) Work(ctx context.Context, job *river.Job[SubmitTransferArgs]) error {
	return w.svc.SubmitTransfer(ctx, job.Args.OrderNo)
}

type cancelOverdueShipmentsWorker struct {
	river.WorkerDefaults[CancelOverdueShipmentsArgs]
	svc *Service
}

func (w *cancelOverdueShipmentsWorker) Work(ctx context.Context, job *river.Job[CancelOverdueShipmentsArgs]) error {
	return w.svc.CancelOverdueUnshipped(ctx)
}

type completeDueOrdersWorker struct {
	river.WorkerDefaults[CompleteDueOrdersArgs]
	svc *Service
}

func (w *completeDueOrdersWorker) Work(ctx context.Context, job *river.Job[CompleteDueOrdersArgs]) error {
	return w.svc.CompleteDueOrders(ctx)
}

func AddWorkers(workers *river.Workers, s *Service) {
	river.AddWorker(workers, &submitTransferWorker{svc: s})
	river.AddWorker(workers, &cancelOverdueShipmentsWorker{svc: s})
	river.AddWorker(workers, &completeDueOrdersWorker{svc: s})
	river.AddWorker(workers, &resubmitTransfersWorker{svc: s})
	river.AddWorker(workers, &warnHandlingDueWorker{svc: s})
	river.AddWorker(workers, &resubmitPaymentCommandsWorker{svc: s})
}

func (s *Service) PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(
			river.PeriodicInterval(fulfillmentSweepInterval),
			func() (river.JobArgs, *river.InsertOpts) { return CancelOverdueShipmentsArgs{}, nil },
			&river.PeriodicJobOpts{ID: KindCancelOverdueShipments, RunOnStart: false},
		),
		river.NewPeriodicJob(
			river.PeriodicInterval(fulfillmentSweepInterval),
			func() (river.JobArgs, *river.InsertOpts) { return CompleteDueOrdersArgs{}, nil },
			&river.PeriodicJobOpts{ID: KindCompleteDueOrders, RunOnStart: false},
		),
		river.NewPeriodicJob(
			river.PeriodicInterval(fulfillmentSweepInterval),
			func() (river.JobArgs, *river.InsertOpts) { return WarnHandlingDueArgs{}, nil },
			&river.PeriodicJobOpts{ID: KindWarnHandlingDue, RunOnStart: false},
		),
		river.NewPeriodicJob(
			river.PeriodicInterval(resubmitTransfersInterval),
			func() (river.JobArgs, *river.InsertOpts) { return ResubmitTransfersArgs{}, nil },
			&river.PeriodicJobOpts{ID: KindResubmitTransfers, RunOnStart: false},
		),
		river.NewPeriodicJob(
			river.PeriodicInterval(resubmitTransfersInterval),
			func() (river.JobArgs, *river.InsertOpts) { return ResubmitPaymentCommandsArgs{}, nil },
			&river.PeriodicJobOpts{ID: KindResubmitPaymentCommands, RunOnStart: false},
		),
	}
}
