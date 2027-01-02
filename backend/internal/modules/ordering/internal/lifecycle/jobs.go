package lifecycle

import (
	"context"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

const (
	KindSubmitRefund             = "ordering.submit_refund"
	KindClosePayment             = "ordering.close_payment"
	KindCancelStorePendingOrders = "ordering.cancel_store_pending_orders"
	KindCancelExpiredPayments    = "ordering.cancel_expired_payments"

	defaultJobMaxAttempts        = 7
	expiredPaymentsSweepInterval = time.Minute
)

type SubmitRefundArgs struct {
	OrderNo    string `json:"order_no"`
	Amount     int64  `json:"amount"`
	RequestKey string `json:"request_key"`
	Auto       bool   `json:"auto"`
}

func (SubmitRefundArgs) Kind() string { return KindSubmitRefund }

func (SubmitRefundArgs) InsertOpts() river.InsertOpts {
	return jobs.UniqueByArgs(defaultJobMaxAttempts)
}

type ClosePaymentArgs struct {
	OrderNo string `json:"order_no"`
}

func (ClosePaymentArgs) Kind() string { return KindClosePayment }

func (ClosePaymentArgs) InsertOpts() river.InsertOpts {
	return jobs.UniqueByArgs(defaultJobMaxAttempts)
}

type CancelStorePendingOrdersArgs struct {
	StoreID           ids.StoreID `json:"store_id"`
	SuspensionEventID uuid.UUID   `json:"suspension_event_id"`
}

func (CancelStorePendingOrdersArgs) Kind() string { return KindCancelStorePendingOrders }

func (CancelStorePendingOrdersArgs) InsertOpts() river.InsertOpts {
	return jobs.UniqueByArgs(defaultJobMaxAttempts)
}

type CancelExpiredPaymentsArgs struct{}

func (CancelExpiredPaymentsArgs) Kind() string { return KindCancelExpiredPayments }

func (CancelExpiredPaymentsArgs) InsertOpts() river.InsertOpts {
	return jobs.SweepOpts(expiredPaymentsSweepInterval)
}

type submitRefundWorker struct {
	river.WorkerDefaults[SubmitRefundArgs]
	svc *Service
}

func (w *submitRefundWorker) Work(ctx context.Context, job *river.Job[SubmitRefundArgs]) error {
	return w.svc.SubmitRefund(ctx, job.Args)
}

type closePaymentWorker struct {
	river.WorkerDefaults[ClosePaymentArgs]
	svc *Service
}

func (w *closePaymentWorker) Work(ctx context.Context, job *river.Job[ClosePaymentArgs]) error {
	return w.svc.ClosePayment(ctx, job.Args.OrderNo)
}

type cancelStorePendingOrdersWorker struct {
	river.WorkerDefaults[CancelStorePendingOrdersArgs]
	svc *Service
}

func (w *cancelStorePendingOrdersWorker) Work(ctx context.Context, job *river.Job[CancelStorePendingOrdersArgs]) error {
	return w.svc.CancelStorePendingOrders(ctx, job.Args.StoreID, job.Args.SuspensionEventID)
}

type cancelExpiredPaymentsWorker struct {
	river.WorkerDefaults[CancelExpiredPaymentsArgs]
	svc *Service
}

func (w *cancelExpiredPaymentsWorker) Work(ctx context.Context, job *river.Job[CancelExpiredPaymentsArgs]) error {
	return w.svc.CancelExpiredPayments(ctx)
}

func AddWorkers(workers *river.Workers, s *Service) {
	river.AddWorker(workers, &submitRefundWorker{svc: s})
	river.AddWorker(workers, &closePaymentWorker{svc: s})
	river.AddWorker(workers, &cancelStorePendingOrdersWorker{svc: s})
	river.AddWorker(workers, &cancelExpiredPaymentsWorker{svc: s})
}

func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(
			river.PeriodicInterval(expiredPaymentsSweepInterval),
			func() (river.JobArgs, *river.InsertOpts) { return CancelExpiredPaymentsArgs{}, nil },
			&river.PeriodicJobOpts{ID: KindCancelExpiredPayments, RunOnStart: false},
		),
	}
}
