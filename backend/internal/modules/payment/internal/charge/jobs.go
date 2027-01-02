package charge

import (
	"context"
	"errors"
	"time"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

type CreateArgs struct {
	PaymentID ids.PaymentID `json:"payment_id" river:"unique"`
}

func (CreateArgs) Kind() string { return "payment.charge_create" }

func (CreateArgs) InsertOpts() river.InsertOpts { return jobs.UniqueByArgs(maxAttempts) }

func enqueueCreate(ctx context.Context, jc jobs.Enqueuer, id ids.PaymentID) error {
	return enqueueCreateAt(ctx, jc, id, time.Time{})
}

func enqueueCreateAt(ctx context.Context, jc jobs.Enqueuer, id ids.PaymentID, at time.Time) error {
	args := CreateArgs{PaymentID: id}
	opts := args.InsertOpts()
	if !at.IsZero() {
		opts.ScheduledAt = at
	}
	return jc.Enqueue(ctx, args, &opts)
}

type SyncArgs struct {
	PaymentID ids.PaymentID `json:"payment_id" river:"unique"`
}

func (SyncArgs) Kind() string { return "payment.charge_sync" }

func (SyncArgs) InsertOpts() river.InsertOpts { return jobs.UniqueByArgs(maxAttempts) }

func enqueueSync(ctx context.Context, jc jobs.Enqueuer, id ids.PaymentID) error {
	args := SyncArgs{PaymentID: id}
	opts := args.InsertOpts()
	return jc.Enqueue(ctx, args, &opts)
}

type SettlementReadArgs struct {
	PaymentID ids.PaymentID `json:"payment_id" river:"unique"`
}

func (SettlementReadArgs) Kind() string { return "payment.charge_settlement_read" }

func (SettlementReadArgs) InsertOpts() river.InsertOpts { return jobs.UniqueByArgs(maxAttempts) }

func enqueueSettlementRead(ctx context.Context, jc jobs.Enqueuer, id ids.PaymentID, at time.Time) error {
	args := SettlementReadArgs{PaymentID: id}
	opts := args.InsertOpts()
	opts.ScheduledAt = at
	return jc.Enqueue(ctx, args, &opts)
}

type RefundSettlementReadArgs struct {
	RefundID ids.RefundID `json:"refund_id" river:"unique"`
}

func (RefundSettlementReadArgs) Kind() string { return "payment.refund_settlement_read" }

func (RefundSettlementReadArgs) InsertOpts() river.InsertOpts { return jobs.UniqueByArgs(maxAttempts) }

func enqueueRefundSettlementRead(ctx context.Context, jc jobs.Enqueuer, id ids.RefundID, at time.Time) error {
	args := RefundSettlementReadArgs{RefundID: id}
	opts := args.InsertOpts()
	opts.ScheduledAt = at
	return jc.Enqueue(ctx, args, &opts)
}

type CancelArgs struct {
	AttemptID ids.PaymentAttemptID `json:"attempt_id" river:"unique"`
}

func (CancelArgs) Kind() string { return "payment.charge_cancel" }

func (CancelArgs) InsertOpts() river.InsertOpts { return jobs.UniqueByArgs(maxAttempts) }

func enqueueCancel(ctx context.Context, jc jobs.Enqueuer, attemptID ids.PaymentAttemptID) error {
	args := CancelArgs{AttemptID: attemptID}
	opts := args.InsertOpts()
	return jc.Enqueue(ctx, args, &opts)
}

type MovementArgs struct {
	MovementID ids.MovementID `json:"movement_id" river:"unique"`
}

func (MovementArgs) Kind() string { return "payment.movement_send" }

func (MovementArgs) InsertOpts() river.InsertOpts { return jobs.UniqueByArgs(maxAttempts) }

func enqueueMovement(ctx context.Context, jc jobs.Enqueuer, id ids.MovementID) error {
	args := MovementArgs{MovementID: id}
	opts := args.InsertOpts()
	return jc.Enqueue(ctx, args, &opts)
}

type SettleRunArgs struct{}

func (SettleRunArgs) Kind() string { return "payment.settle_run" }

func (SettleRunArgs) InsertOpts() river.InsertOpts { return jobs.UniqueByArgs(1) }

type RefundArgs struct {
	RefundID ids.RefundID `json:"refund_id" river:"unique"`
}

func (RefundArgs) Kind() string { return "payment.refund_create" }

func (RefundArgs) InsertOpts() river.InsertOpts { return jobs.UniqueByArgs(maxAttempts) }

func enqueueRefund(ctx context.Context, jc jobs.Enqueuer, id ids.RefundID) error {
	args := RefundArgs{RefundID: id}
	opts := args.InsertOpts()
	return jc.Enqueue(ctx, args, &opts)
}

type RefundAdoptArgs struct {
	ExternalID string `json:"external_id" river:"unique"`
}

func (RefundAdoptArgs) Kind() string { return "payment.refund_adopt" }

func (RefundAdoptArgs) InsertOpts() river.InsertOpts { return jobs.UniqueByArgs(maxAttempts) }

func enqueueRefundAdopt(ctx context.Context, jc jobs.Enqueuer, externalID string) error {
	args := RefundAdoptArgs{ExternalID: externalID}
	opts := args.InsertOpts()
	return jc.Enqueue(ctx, args, &opts)
}

type refundAdoptWorker struct {
	river.WorkerDefaults[RefundAdoptArgs]
	service *Service
}

func (w *refundAdoptWorker) Work(ctx context.Context, job *river.Job[RefundAdoptArgs]) error {
	return jobError(w.service.AdoptRefund(ctx, job.Args.ExternalID))
}

func (w *refundAdoptWorker) Timeout(*river.Job[RefundAdoptArgs]) time.Duration { return jobTimeout }

type RefundSyncArgs struct {
	RefundID ids.RefundID `json:"refund_id" river:"unique"`
}

func (RefundSyncArgs) Kind() string { return "payment.refund_sync" }

func (RefundSyncArgs) InsertOpts() river.InsertOpts { return jobs.UniqueByArgs(maxAttempts) }

func enqueueRefundSync(ctx context.Context, jc jobs.Enqueuer, id ids.RefundID) error {
	args := RefundSyncArgs{RefundID: id}
	opts := args.InsertOpts()
	return jc.Enqueue(ctx, args, &opts)
}

type DisputeSyncArgs struct {
	DisputeID string `json:"dispute_id" river:"unique"`
}

func (DisputeSyncArgs) Kind() string { return "payment.dispute_sync" }

func (DisputeSyncArgs) InsertOpts() river.InsertOpts { return jobs.UniqueByArgs(maxAttempts) }

func enqueueDisputeSync(ctx context.Context, jc jobs.Enqueuer, externalID string) error {
	args := DisputeSyncArgs{DisputeID: externalID}
	opts := args.InsertOpts()
	return jc.Enqueue(ctx, args, &opts)
}

type DisputeSweepArgs struct{}

func (DisputeSweepArgs) Kind() string { return "payment.dispute_sweep" }

func (DisputeSweepArgs) InsertOpts() river.InsertOpts { return jobs.SweepOpts(10 * time.Minute) }

type SweepArgs struct{}

func (SweepArgs) Kind() string { return "payment.charge_sweep" }

func (SweepArgs) InsertOpts() river.InsertOpts { return jobs.SweepOpts(10 * time.Minute) }

type EarningsCheckArgs struct{}

func (EarningsCheckArgs) Kind() string { return "payment.earnings_check" }

func (EarningsCheckArgs) InsertOpts() river.InsertOpts { return jobs.SweepOpts(time.Hour) }

const resyncDelay = 2 * time.Second

const pollInterval = 15 * time.Minute

const closeWaitDelay = 5 * time.Minute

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
	snooze, err := w.service.SyncJob(ctx, job.Args.PaymentID)
	if err != nil {
		return jobError(err)
	}
	if snooze > 0 {
		return river.JobSnooze(snooze)
	}
	return nil
}

func (w *syncWorker) Timeout(*river.Job[SyncArgs]) time.Duration { return jobTimeout }

type settlementReadWorker struct {
	river.WorkerDefaults[SettlementReadArgs]
	service *Service
}

func (w *settlementReadWorker) Work(ctx context.Context, job *river.Job[SettlementReadArgs]) error {
	snooze, err := w.service.SettlementReadJob(ctx, job.Args.PaymentID)
	if err != nil {
		return jobError(err)
	}
	if snooze > 0 {
		return river.JobSnooze(snooze)
	}
	return nil
}

func (w *settlementReadWorker) Timeout(*river.Job[SettlementReadArgs]) time.Duration {
	return jobTimeout
}

type cancelWorker struct {
	river.WorkerDefaults[CancelArgs]
	service *Service
}

func (w *cancelWorker) Work(ctx context.Context, job *river.Job[CancelArgs]) error {
	return jobError(w.service.CancelAttempt(ctx, job.Args.AttemptID))
}

func (w *cancelWorker) Timeout(*river.Job[CancelArgs]) time.Duration { return jobTimeout }

type movementWorker struct {
	river.WorkerDefaults[MovementArgs]
	service *Service
}

func (w *movementWorker) Work(ctx context.Context, job *river.Job[MovementArgs]) error {
	return jobError(w.service.SendMovement(ctx, job.Args.MovementID, job.Attempt >= job.MaxAttempts))
}

func (w *movementWorker) Timeout(*river.Job[MovementArgs]) time.Duration { return jobTimeout }

type settleRunWorker struct {
	river.WorkerDefaults[SettleRunArgs]
	service *Service
}

func (w *settleRunWorker) Work(ctx context.Context, _ *river.Job[SettleRunArgs]) error {
	return w.service.RunSettle(ctx)
}

func (w *settleRunWorker) Timeout(*river.Job[SettleRunArgs]) time.Duration { return settleMaxRun }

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
	snooze, err := w.service.SyncRefundJob(ctx, job.Args.RefundID)
	if err != nil {
		return jobError(err)
	}
	if snooze > 0 {
		return river.JobSnooze(snooze)
	}
	return nil
}

func (w *refundSyncWorker) Timeout(*river.Job[RefundSyncArgs]) time.Duration { return jobTimeout }

type refundSettlementReadWorker struct {
	river.WorkerDefaults[RefundSettlementReadArgs]
	service *Service
}

func (w *refundSettlementReadWorker) Work(ctx context.Context, job *river.Job[RefundSettlementReadArgs]) error {
	snooze, err := w.service.RefundSettlementReadJob(ctx, job.Args.RefundID)
	if err != nil {
		return jobError(err)
	}
	if snooze > 0 {
		return river.JobSnooze(snooze)
	}
	return nil
}

func (w *refundSettlementReadWorker) Timeout(*river.Job[RefundSettlementReadArgs]) time.Duration {
	return jobTimeout
}

type disputeSyncWorker struct {
	river.WorkerDefaults[DisputeSyncArgs]
	service *Service
}

func (w *disputeSyncWorker) Work(ctx context.Context, job *river.Job[DisputeSyncArgs]) error {
	again, err := w.service.SyncDispute(ctx, job.Args.DisputeID)
	if err != nil {
		return jobError(err)
	}
	if again {
		return river.JobSnooze(resyncDelay)
	}
	return nil
}

func (w *disputeSyncWorker) Timeout(*river.Job[DisputeSyncArgs]) time.Duration { return jobTimeout }

type disputeSweepWorker struct {
	river.WorkerDefaults[DisputeSweepArgs]
	service *Service
}

func (w *disputeSweepWorker) Work(ctx context.Context, _ *river.Job[DisputeSweepArgs]) error {
	_, err := w.service.SweepDisputes(ctx)
	return err
}

func (w *disputeSweepWorker) Timeout(*river.Job[DisputeSweepArgs]) time.Duration {
	return 5 * time.Minute
}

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
	river.AddWorker(workers, &settlementReadWorker{service: s})
	river.AddWorker(workers, &refundSettlementReadWorker{service: s})
	river.AddWorker(workers, &cancelWorker{service: s})
	river.AddWorker(workers, &closeWorker{service: s})
	river.AddWorker(workers, &movementWorker{service: s})
	river.AddWorker(workers, &settleRunWorker{service: s})
	river.AddWorker(workers, &refundWorker{service: s})
	river.AddWorker(workers, &refundSyncWorker{service: s})
	river.AddWorker(workers, &refundAdoptWorker{service: s})
	river.AddWorker(workers, &sweepWorker{service: s})
	river.AddWorker(workers, &disputeSyncWorker{service: s})
	river.AddWorker(workers, &disputeSweepWorker{service: s})
	river.AddWorker(workers, &earningsCheckWorker{service: s})
}

func (s *Service) PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(
			river.PeriodicInterval(pollInterval),
			func() (river.JobArgs, *river.InsertOpts) { return SweepArgs{}, nil },
			&river.PeriodicJobOpts{ID: "payment.charge_sweep", RunOnStart: true},
		),
		river.NewPeriodicJob(
			river.PeriodicInterval(SettleInterval),
			func() (river.JobArgs, *river.InsertOpts) { return SettleRunArgs{}, nil },
			&river.PeriodicJobOpts{ID: "payment.settle_run", RunOnStart: true},
		),
		river.NewPeriodicJob(
			river.PeriodicInterval(disputeSweepInterval),
			func() (river.JobArgs, *river.InsertOpts) { return DisputeSweepArgs{}, nil },
			&river.PeriodicJobOpts{ID: "payment.dispute_sweep", RunOnStart: true},
		),
		river.NewPeriodicJob(
			river.PeriodicInterval(earningsCheckInterval),
			func() (river.JobArgs, *river.InsertOpts) { return EarningsCheckArgs{}, nil },
			&river.PeriodicJobOpts{ID: "payment.earnings_check", RunOnStart: true},
		),
	}
}

func (s *Service) Sweep(ctx context.Context) (created, synced int, err error) {
	p := s.d.Provider
	if p == nil {
		return 0, 0, nil
	}
	if _, ok := db.TxFrom(ctx); ok {
		return 0, 0, errInTransaction
	}
	now := s.d.Now().UTC()
	createBefore, readBefore := now.Add(-createIdle), now.Add(-readIdle)
	var afterPayment ids.PaymentID
	for {
		ids, err := store.New(s.d.DB.Conn(ctx)).CreatingPaymentIDs(ctx, store.CreatingPaymentIDsParams{IdleBefore: &createBefore, AfterID: afterPayment, Batch: sweepBatch})
		if err != nil {
			return created, synced, err
		}
		for _, id := range ids {
			if err := enqueueInTx(ctx, s, enqueueCreate, id); err != nil {
				return created, synced, err
			}
			created++
			afterPayment = id
		}
		if len(ids) < sweepBatch {
			break
		}
	}
	var afterMovement ids.MovementID
	for {
		ids, err := store.New(s.d.DB.Conn(ctx)).CallingMovementIDs(ctx, store.CallingMovementIDsParams{IdleBefore: createBefore, AfterID: afterMovement, Batch: sweepBatch})
		if err != nil {
			return created, synced, err
		}
		for _, id := range ids {
			if err := enqueueInTx(ctx, s, enqueueMovement, id); err != nil {
				return created, synced, err
			}
			created++
			afterMovement = id
		}
		if len(ids) < sweepBatch {
			break
		}
	}
	var afterRefund ids.RefundID
	for {
		ids, err := store.New(s.d.DB.Conn(ctx)).CallableRefundIDs(ctx, store.CallableRefundIDsParams{IdleBefore: createBefore, AfterID: afterRefund, Batch: sweepBatch})
		if err != nil {
			return created, synced, err
		}
		for _, id := range ids {
			if err := enqueueInTx(ctx, s, enqueueRefund, id); err != nil {
				return created, synced, err
			}
			created++
			afterRefund = id
		}
		if len(ids) < sweepBatch {
			break
		}
	}
	var afterRefund2 ids.RefundID
	for {
		ids, err := store.New(s.d.DB.Conn(ctx)).RefundingRefundIDs(ctx, store.RefundingRefundIDsParams{IdleBefore: readBefore, AfterID: afterRefund2, Batch: sweepBatch})
		if err != nil {
			return created, synced, err
		}
		for _, id := range ids {
			if err := enqueueInTx(ctx, s, enqueueRefundSync, id); err != nil {
				return created, synced, err
			}
			synced++
			afterRefund2 = id
		}
		if len(ids) < sweepBatch {
			break
		}
	}
	var afterPayment2 ids.PaymentID
	for {
		ids, err := store.New(s.d.DB.Conn(ctx)).PollablePaymentIDs(ctx, store.PollablePaymentIDsParams{ReadBefore: &readBefore, AfterID: afterPayment2, Batch: sweepBatch})
		if err != nil {
			return created, synced, err
		}
		for _, id := range ids {
			if err := enqueueInTx(ctx, s, enqueueSync, id); err != nil {
				return created, synced, err
			}
			synced++
			afterPayment2 = id
		}
		if len(ids) < sweepBatch {
			break
		}
	}
	var afterPayment3 ids.PaymentID
	for {
		ids, err := store.New(s.d.DB.Conn(ctx)).StaleAttemptPaymentIDs(ctx, store.StaleAttemptPaymentIDsParams{ReadBefore: readBefore, AfterID: afterPayment3, Batch: sweepBatch})
		if err != nil {
			return created, synced, err
		}
		for _, id := range ids {
			if err := enqueueInTx(ctx, s, enqueueSync, id); err != nil {
				return created, synced, err
			}
			synced++
			afterPayment3 = id
		}
		if len(ids) < sweepBatch {
			break
		}
	}
	overdueBefore := now.Add(-SettlementOverdueAfter)
	youngIdle, oldIdle := now.Add(-settlementWaitDelay), now.Add(-settlementOverdueDelay)
	var afterPayment4 ids.PaymentID
	for {
		ids, err := store.New(s.d.DB.Conn(ctx)).SettlementMissingPaymentIDs(ctx, store.SettlementMissingPaymentIDsParams{
			AfterID: afterPayment4, OverdueBefore: overdueBefore, YoungIdleBefore: youngIdle, OldIdleBefore: oldIdle, Batch: sweepBatch,
		})
		if err != nil {
			return created, synced, err
		}
		for _, id := range ids {
			if err := enqueueInTx(ctx, s, enqueueSync, id); err != nil {
				return created, synced, err
			}
			synced++
			afterPayment4 = id
		}
		if len(ids) < sweepBatch {
			break
		}
	}
	var afterRefund3 ids.RefundID
	for {
		ids, err := store.New(s.d.DB.Conn(ctx)).SettlementMissingRefundIDs(ctx, store.SettlementMissingRefundIDsParams{IdleBefore: youngIdle, AfterID: afterRefund3, Batch: sweepBatch})
		if err != nil {
			return created, synced, err
		}
		for _, id := range ids {
			if err := enqueueInTx(ctx, s, enqueueRefundSync, id); err != nil {
				return created, synced, err
			}
			synced++
			afterRefund3 = id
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
		for _, r := range routes {
			if _, dispute := disputeOfRoute(r); dispute {
				continue
			}
			var outcome routeOutcome
			err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
				var err error
				outcome, err = s.queueRoute(ctx, p.Name(), r)
				if err != nil || outcome != routeUnknown {
					return err
				}
				_, err = s.d.Inbox.MarkRouteProcessed(ctx, p.Name(), r, now, eventProcessor)
				return err
			})
			if err != nil {
				return created, synced, err
			}
			if outcome == routeSynced {
				synced++
			}
		}
		if len(routes) < sweepBatch {
			return created, synced, nil
		}
		route = routes[len(routes)-1]
	}
}

type earningsCheckWorker struct {
	river.WorkerDefaults[EarningsCheckArgs]
	service *Service
}

func (w *earningsCheckWorker) Work(ctx context.Context, _ *river.Job[EarningsCheckArgs]) error {
	_, err := w.service.CheckEarnings(ctx)
	return err
}

func (w *earningsCheckWorker) Timeout(*river.Job[EarningsCheckArgs]) time.Duration {
	return 5 * time.Minute
}

func enqueueInTx[I any](ctx context.Context, s *Service, enqueue func(context.Context, jobs.Enqueuer, I) error, id I) error {
	return s.d.DB.InTx(ctx, func(ctx context.Context) error { return enqueue(ctx, s.d.Jobs, id) })
}
