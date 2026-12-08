package charge

import (
	"context"
	"errors"
	"time"

	"github.com/riverqueue/river"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

type CreateArgs struct {
	PaymentID uuid.UUID `json:"payment_id" river:"unique"`
}

func (CreateArgs) Kind() string { return "payment.charge_create" }

func (CreateArgs) InsertOpts() river.InsertOpts { return jobs.UniqueByArgs(maxAttempts) }

func enqueueCreate(ctx context.Context, jc jobs.Enqueuer, id uuid.UUID) error {
	return enqueueCreateAt(ctx, jc, id, time.Time{})
}

func enqueueCreateAt(ctx context.Context, jc jobs.Enqueuer, id uuid.UUID, at time.Time) error {
	args := CreateArgs{PaymentID: id}
	opts := args.InsertOpts()
	if !at.IsZero() {
		opts.ScheduledAt = at
	}
	return jc.Enqueue(ctx, args, &opts)
}

type SyncArgs struct {
	PaymentID uuid.UUID `json:"payment_id" river:"unique"`
}

func (SyncArgs) Kind() string { return "payment.charge_sync" }

func (SyncArgs) InsertOpts() river.InsertOpts { return jobs.UniqueByArgs(maxAttempts) }

func enqueueSync(ctx context.Context, jc jobs.Enqueuer, id uuid.UUID) error {
	args := SyncArgs{PaymentID: id}
	opts := args.InsertOpts()
	return jc.Enqueue(ctx, args, &opts)
}

type CancelArgs struct {
	AttemptID uuid.UUID `json:"attempt_id" river:"unique"`
}

func (CancelArgs) Kind() string { return "payment.charge_cancel" }

func (CancelArgs) InsertOpts() river.InsertOpts { return jobs.UniqueByArgs(maxAttempts) }

func enqueueCancel(ctx context.Context, jc jobs.Enqueuer, attemptID uuid.UUID) error {
	args := CancelArgs{AttemptID: attemptID}
	opts := args.InsertOpts()
	return jc.Enqueue(ctx, args, &opts)
}

type TransferArgs struct {
	TransferID   uuid.UUID `json:"transfer_id" river:"unique"`
	WakeRefundID uuid.UUID `json:"wake_refund_id" river:"unique"`
}

func (TransferArgs) Kind() string { return "payment.transfer_create" }

func (TransferArgs) InsertOpts() river.InsertOpts { return jobs.UniqueByArgs(maxAttempts) }

func enqueueTransfer(ctx context.Context, jc jobs.Enqueuer, id uuid.UUID) error {
	args := TransferArgs{TransferID: id}
	opts := args.InsertOpts()
	return jc.Enqueue(ctx, args, &opts)
}

func enqueueTransferWake(ctx context.Context, jc jobs.Enqueuer, id, refundID uuid.UUID) error {
	args := TransferArgs{TransferID: id, WakeRefundID: refundID}
	opts := args.InsertOpts()
	return jc.Enqueue(ctx, args, &opts)
}

type ReversalArgs struct {
	RefundID uuid.UUID `json:"refund_id" river:"unique"`
}

func (ReversalArgs) Kind() string { return "payment.transfer_reversal" }

func (ReversalArgs) InsertOpts() river.InsertOpts { return jobs.UniqueByArgs(maxAttempts) }

func enqueueReversal(ctx context.Context, jc jobs.Enqueuer, id uuid.UUID) error {
	args := ReversalArgs{RefundID: id}
	opts := args.InsertOpts()
	return jc.Enqueue(ctx, args, &opts)
}

type TopupArgs struct {
	RefundID uuid.UUID `json:"refund_id" river:"unique"`
}

func (TopupArgs) Kind() string { return "payment.transfer_topup" }

func (TopupArgs) InsertOpts() river.InsertOpts { return jobs.UniqueByArgs(maxAttempts) }

func enqueueTopup(ctx context.Context, jc jobs.Enqueuer, id uuid.UUID) error {
	args := TopupArgs{RefundID: id}
	opts := args.InsertOpts()
	return jc.Enqueue(ctx, args, &opts)
}

type RefundArgs struct {
	RefundID uuid.UUID `json:"refund_id" river:"unique"`
}

func (RefundArgs) Kind() string { return "payment.refund_create" }

func (RefundArgs) InsertOpts() river.InsertOpts { return jobs.UniqueByArgs(maxAttempts) }

func enqueueRefund(ctx context.Context, jc jobs.Enqueuer, id uuid.UUID) error {
	args := RefundArgs{RefundID: id}
	opts := args.InsertOpts()
	return jc.Enqueue(ctx, args, &opts)
}

type RefundSyncArgs struct {
	RefundID uuid.UUID `json:"refund_id" river:"unique"`
}

func (RefundSyncArgs) Kind() string { return "payment.refund_sync" }

func (RefundSyncArgs) InsertOpts() river.InsertOpts { return jobs.UniqueByArgs(maxAttempts) }

func enqueueRefundSync(ctx context.Context, jc jobs.Enqueuer, id uuid.UUID) error {
	args := RefundSyncArgs{RefundID: id}
	opts := args.InsertOpts()
	return jc.Enqueue(ctx, args, &opts)
}

type SweepArgs struct{}

func (SweepArgs) Kind() string { return "payment.charge_sweep" }

func (SweepArgs) InsertOpts() river.InsertOpts { return jobs.SweepOpts(10 * time.Minute) }

const resyncDelay = 2 * time.Second

const pollInterval = 15 * time.Minute

const closeWaitDelay = 5 * time.Minute

const transferWaitDelay = pollInterval

func transferJobResult(err error) error {
	if errors.Is(err, errRefundsInFlight) {
		return river.JobSnooze(transferWaitDelay)
	}
	return jobError(err)
}

func jobError(err error) error {
	if errors.Is(err, ErrPermanent) {
		return river.JobCancel(err)
	}
	return err
}

type createWorker struct {
	river.WorkerDefaults[CreateArgs]
	service *Service
}

func (w *createWorker) Work(ctx context.Context, job *river.Job[CreateArgs]) error {
	return jobError(w.service.Create(ctx, job.Args.PaymentID, job.Attempt >= job.MaxAttempts))
}

func (w *createWorker) Timeout(*river.Job[CreateArgs]) time.Duration { return jobTimeout }

type syncWorker struct {
	river.WorkerDefaults[SyncArgs]
	service *Service
}

func (w *syncWorker) Work(ctx context.Context, job *river.Job[SyncArgs]) error {
	again, err := w.service.Sync(ctx, job.Args.PaymentID)
	if err != nil {
		return jobError(err)
	}
	if again {
		return river.JobSnooze(resyncDelay)
	}
	return nil
}

func (w *syncWorker) Timeout(*river.Job[SyncArgs]) time.Duration { return jobTimeout }

type cancelWorker struct {
	river.WorkerDefaults[CancelArgs]
	service *Service
}

func (w *cancelWorker) Work(ctx context.Context, job *river.Job[CancelArgs]) error {
	return jobError(w.service.CancelAttempt(ctx, job.Args.AttemptID))
}

func (w *cancelWorker) Timeout(*river.Job[CancelArgs]) time.Duration { return jobTimeout }

type transferWorker struct {
	river.WorkerDefaults[TransferArgs]
	service *Service
}

func (w *transferWorker) Work(ctx context.Context, job *river.Job[TransferArgs]) error {
	return transferJobResult(w.service.Transfer(ctx, job.Args.TransferID, job.Attempt >= job.MaxAttempts))
}

func (w *transferWorker) Timeout(*river.Job[TransferArgs]) time.Duration { return jobTimeout }

type reversalWorker struct {
	river.WorkerDefaults[ReversalArgs]
	service *Service
}

func (w *reversalWorker) Work(ctx context.Context, job *river.Job[ReversalArgs]) error {
	return jobError(w.service.Reverse(ctx, job.Args.RefundID, job.Attempt >= job.MaxAttempts))
}

func (w *reversalWorker) Timeout(*river.Job[ReversalArgs]) time.Duration { return jobTimeout }

type topupWorker struct {
	river.WorkerDefaults[TopupArgs]
	service *Service
}

func (w *topupWorker) Work(ctx context.Context, job *river.Job[TopupArgs]) error {
	return jobError(w.service.TopUp(ctx, job.Args.RefundID, job.Attempt >= job.MaxAttempts))
}

func (w *topupWorker) Timeout(*river.Job[TopupArgs]) time.Duration { return jobTimeout }

type refundWorker struct {
	river.WorkerDefaults[RefundArgs]
	service *Service
}

func (w *refundWorker) Work(ctx context.Context, job *river.Job[RefundArgs]) error {
	return jobError(w.service.Refund(ctx, job.Args.RefundID, job.Attempt >= job.MaxAttempts))
}

func (w *refundWorker) Timeout(*river.Job[RefundArgs]) time.Duration { return jobTimeout }

type refundSyncWorker struct {
	river.WorkerDefaults[RefundSyncArgs]
	service *Service
}

func (w *refundSyncWorker) Work(ctx context.Context, job *river.Job[RefundSyncArgs]) error {
	again, err := w.service.SyncRefund(ctx, job.Args.RefundID)
	if err != nil {
		return jobError(err)
	}
	if again {
		return river.JobSnooze(resyncDelay)
	}
	return nil
}

func (w *refundSyncWorker) Timeout(*river.Job[RefundSyncArgs]) time.Duration { return jobTimeout }

type sweepWorker struct {
	river.WorkerDefaults[SweepArgs]
	service *Service
}

func (w *sweepWorker) Work(ctx context.Context, _ *river.Job[SweepArgs]) error {
	_, _, err := w.service.Sweep(ctx)
	return err
}

func (w *sweepWorker) Timeout(*river.Job[SweepArgs]) time.Duration { return 5 * time.Minute }

func (s *Service) AddWorkers(workers *river.Workers) {
	river.AddWorker(workers, &createWorker{service: s})
	river.AddWorker(workers, &syncWorker{service: s})
	river.AddWorker(workers, &cancelWorker{service: s})
	river.AddWorker(workers, &closeWorker{service: s})
	river.AddWorker(workers, &transferWorker{service: s})
	river.AddWorker(workers, &reversalWorker{service: s})
	river.AddWorker(workers, &topupWorker{service: s})
	river.AddWorker(workers, &refundWorker{service: s})
	river.AddWorker(workers, &refundSyncWorker{service: s})
	river.AddWorker(workers, &sweepWorker{service: s})
}

func (s *Service) PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{river.NewPeriodicJob(
		river.PeriodicInterval(pollInterval),
		func() (river.JobArgs, *river.InsertOpts) { return SweepArgs{}, nil },
		&river.PeriodicJobOpts{ID: "payment.charge_sweep", RunOnStart: true},
	)}
}

func (s *Service) Sweep(ctx context.Context) (created, synced int, err error) {
	p := s.d.Provider
	if p == nil {
		return 0, 0, nil
	}
	if _, ok := db.TxFrom(ctx); ok {
		return 0, 0, errInTransaction
	}
	queue := func(enqueue func(context.Context, jobs.Enqueuer, uuid.UUID) error, id uuid.UUID) error {
		return s.d.DB.InTx(ctx, func(ctx context.Context) error { return enqueue(ctx, s.d.Jobs, id) })
	}
	now := s.d.Now().UTC()
	createBefore, readBefore := now.Add(-createIdle), now.Add(-readIdle)
	var after uuid.UUID
	for {
		ids, err := store.New(s.d.DB.Conn(ctx)).CreatingPaymentIDs(ctx, store.CreatingPaymentIDsParams{IdleBefore: &createBefore, AfterID: after, Batch: sweepBatch})
		if err != nil {
			return created, synced, err
		}
		for _, id := range ids {
			if err := queue(enqueueCreate, id); err != nil {
				return created, synced, err
			}
			created++
			after = id
		}
		if len(ids) < sweepBatch {
			break
		}
	}
	after = uuid.Nil()
	for {
		ids, err := store.New(s.d.DB.Conn(ctx)).PendingTransferIDs(ctx, store.PendingTransferIDsParams{IdleBefore: createBefore, AfterID: after, Batch: sweepBatch})
		if err != nil {
			return created, synced, err
		}
		for _, id := range ids {
			if err := queue(enqueueTransfer, id); err != nil {
				return created, synced, err
			}
			created++
			after = id
		}
		if len(ids) < sweepBatch {
			break
		}
	}
	after = uuid.Nil()
	for {
		ids, err := store.New(s.d.DB.Conn(ctx)).ReversingRefundIDs(ctx, store.ReversingRefundIDsParams{IdleBefore: createBefore, AfterID: after, Batch: sweepBatch})
		if err != nil {
			return created, synced, err
		}
		for _, id := range ids {
			if err := queue(enqueueReversal, id); err != nil {
				return created, synced, err
			}
			created++
			after = id
		}
		if len(ids) < sweepBatch {
			break
		}
	}
	after = uuid.Nil()
	for {
		ids, err := store.New(s.d.DB.Conn(ctx)).SendingTopupRefundIDs(ctx, store.SendingTopupRefundIDsParams{IdleBefore: createBefore, AfterID: after, Batch: sweepBatch})
		if err != nil {
			return created, synced, err
		}
		for _, id := range ids {
			if err := queue(enqueueTopup, id); err != nil {
				return created, synced, err
			}
			created++
			after = id
		}
		if len(ids) < sweepBatch {
			break
		}
	}
	after = uuid.Nil()
	for {
		ids, err := store.New(s.d.DB.Conn(ctx)).CallableRefundIDs(ctx, store.CallableRefundIDsParams{IdleBefore: createBefore, AfterID: after, Batch: sweepBatch})
		if err != nil {
			return created, synced, err
		}
		for _, id := range ids {
			if err := queue(enqueueRefund, id); err != nil {
				return created, synced, err
			}
			created++
			after = id
		}
		if len(ids) < sweepBatch {
			break
		}
	}
	after = uuid.Nil()
	for {
		ids, err := store.New(s.d.DB.Conn(ctx)).RefundingRefundIDs(ctx, store.RefundingRefundIDsParams{IdleBefore: readBefore, AfterID: after, Batch: sweepBatch})
		if err != nil {
			return created, synced, err
		}
		for _, id := range ids {
			if err := queue(enqueueRefundSync, id); err != nil {
				return created, synced, err
			}
			synced++
			after = id
		}
		if len(ids) < sweepBatch {
			break
		}
	}
	after = uuid.Nil()
	for {
		ids, err := store.New(s.d.DB.Conn(ctx)).PollablePaymentIDs(ctx, store.PollablePaymentIDsParams{ReadBefore: &readBefore, AfterID: after, Batch: sweepBatch})
		if err != nil {
			return created, synced, err
		}
		for _, id := range ids {
			if err := queue(enqueueSync, id); err != nil {
				return created, synced, err
			}
			synced++
			after = id
		}
		if len(ids) < sweepBatch {
			break
		}
	}
	after = uuid.Nil()
	for {
		ids, err := store.New(s.d.DB.Conn(ctx)).StaleAttemptPaymentIDs(ctx, store.StaleAttemptPaymentIDsParams{ReadBefore: readBefore, AfterID: after, Batch: sweepBatch})
		if err != nil {
			return created, synced, err
		}
		for _, id := range ids {
			if err := queue(enqueueSync, id); err != nil {
				return created, synced, err
			}
			synced++
			after = id
		}
		if len(ids) < sweepBatch {
			break
		}
	}
	route := ""
	for {
		routes, err := s.d.Inbox.StaleRoutes(ctx, p.Name(), now.Add(-eventGrace), route, sweepBatch)
		if err != nil || len(routes) == 0 {
			return created, synced, err
		}
		ids, err := store.New(s.d.DB.Conn(ctx)).PaymentIDsByExternal(ctx, store.PaymentIDsByExternalParams{Provider: p.Name(), ExternalPaymentIds: routes})
		if err != nil {
			return created, synced, err
		}
		for _, id := range ids {
			if err := queue(enqueueSync, id); err != nil {
				return created, synced, err
			}
			synced++
		}
		refunds, err := store.New(s.d.DB.Conn(ctx)).RefundIDsByExternal(ctx, store.RefundIDsByExternalParams{Provider: p.Name(), ExternalRefundIds: routes})
		if err != nil {
			return created, synced, err
		}
		for _, id := range refunds {
			if err := queue(enqueueRefundSync, id); err != nil {
				return created, synced, err
			}
			synced++
		}
		if len(routes) < sweepBatch {
			return created, synced, nil
		}
		route = routes[len(routes)-1]
	}
}
