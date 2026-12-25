package charge

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/workqueue"
)

const (
	SettleInterval = 30 * time.Second

	settleLease       = 5 * time.Minute
	settleMaxRun      = 4 * time.Minute
	settleItemTimeout = 30 * time.Second
	settleStopMargin  = 15 * time.Second
	settleFailTimeout = 10 * time.Second
	settleBatch       = 100
	settleMaxAttempts = 5
	settleBackoffBase = time.Minute
	settleBackoffMax  = time.Hour

	RetryBackoffBase = time.Minute
	RetryBackoffMax  = time.Hour
	WaitingListAfter = 24 * time.Hour
)

var settleQueueConfig = workqueue.Config{
	Name: "payment：對平", Interval: SettleInterval, Lease: settleLease, MaxRun: settleMaxRun, ItemTimeout: settleItemTimeout,
	BatchSize: settleBatch, MaxAttempts: settleMaxAttempts, BackoffBase: settleBackoffBase, BackoffMax: settleBackoffMax,
	StopMargin: settleStopMargin, FailTimeout: settleFailTimeout,
}

func SettleBackoff(attempts int32) time.Duration { return settleQueueConfig.Backoff(attempts) }

func (s *Service) queue() *workqueue.Queue[uuid.UUID] { return s.settleQueue }

type settleStore struct{ db *db.DB }

func (s settleStore) q(ctx context.Context) *store.Queries { return store.New(s.db.Conn(ctx)) }

func (s settleStore) Claim(ctx context.Context, c workqueue.Claim) ([]workqueue.Item[uuid.UUID], error) {
	rows, err := s.q(ctx).ClaimSettle(ctx, store.ClaimSettleParams{Now: c.Now, LeaseUntil: c.LeaseUntil, ClaimToken: c.Token, MaxRows: c.Max})
	if err != nil {
		return nil, err
	}
	out := make([]workqueue.Item[uuid.UUID], len(rows))
	for i, r := range rows {
		out[i] = workqueue.Item[uuid.UUID]{Key: r.PaymentOrderID, Seq: r.Seq, Attempts: r.Attempts}
	}
	return out, nil
}

func (s settleStore) Start(ctx context.Context, it workqueue.Item[uuid.UUID], token uuid.UUID) (int64, error) {
	return s.q(ctx).StartSettle(ctx, store.StartSettleParams{PaymentOrderID: it.Key, ClaimToken: token})
}

func (s settleStore) Finish(ctx context.Context, it workqueue.Item[uuid.UUID], token uuid.UUID) (int64, error) {
	return s.q(ctx).FinishSettle(ctx, store.FinishSettleParams{PaymentOrderID: it.Key, Seq: it.Seq, ClaimToken: token})
}

func (s settleStore) Rearm(ctx context.Context, it workqueue.Item[uuid.UUID], token uuid.UUID, dueAt time.Time) (int64, error) {
	return s.q(ctx).RearmSettle(ctx, store.RearmSettleParams{PaymentOrderID: it.Key, DueAt: dueAt, Attempts: it.Attempts, ClaimToken: token})
}

func (s settleStore) Fail(ctx context.Context, it workqueue.Item[uuid.UUID], f workqueue.Failure) (int64, error) {
	var n int64
	err := s.db.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		if f.FailedAt != nil {
			if _, _, err := lockOrder(ctx, q, it.Key); err != nil {
				return err
			}
		}
		var err error
		n, err = q.FailSettle(ctx, store.FailSettleParams{PaymentOrderID: it.Key, Seq: it.Seq, ClaimToken: f.Token, DueAt: f.DueAt, LastError: &f.Message, FailedAt: f.FailedAt})
		if err != nil || n == 0 || f.FailedAt == nil {
			return err
		}
		return q.MarkSettleErrored(ctx, store.MarkSettleErroredParams{ID: it.Key, Now: *f.FailedAt})
	})
	return n, err
}

func (s *Service) requestSettle(ctx context.Context, q *store.Queries, orderIDs ...uuid.UUID) error {
	return q.RequestSettle(ctx, store.RequestSettleParams{Now: s.d.Now().UTC(), OrderIds: orderIDs})
}

func (s *Service) RunSettle(ctx context.Context) error {
	if err := s.requestDueRetries(ctx); err != nil {
		return err
	}
	return s.queue().Drain(ctx, s.reconcileItem)
}

func (s *Service) requestDueRetries(ctx context.Context) error {
	after := uuid.Nil()
	for {
		var ids []uuid.UUID
		err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
			q := store.New(s.d.DB.Conn(ctx))
			var err error
			ids, err = q.RetryDueOrderIDs(ctx, store.RetryDueOrderIDsParams{Now: s.d.Now().UTC(), AfterID: after, Batch: sweepBatch})
			if err != nil || len(ids) == 0 {
				return err
			}
			return q.WakeSettle(ctx, store.WakeSettleParams{Now: s.d.Now().UTC(), OrderIds: ids})
		})
		if err != nil {
			return fmt.Errorf("charge：叫醒延後重送的訂單：%w", err)
		}
		if len(ids) < sweepBatch {
			return nil
		}
		after = ids[len(ids)-1]
	}
}

func (s *Service) reconcileItem(ctx context.Context, it workqueue.Item[uuid.UUID]) error {
	return s.Reconcile(ctx, it.Key)
}

func (s *Service) RequeueStoreOrders(ctx context.Context, storeID int64) error {
	return store.New(s.d.DB.Conn(ctx)).RequestSettleForStoreAccount(ctx, store.RequestSettleForStoreAccountParams{StoreID: storeID, Now: s.d.Now().UTC()})
}

func (s *Service) OrdersWaitingForAccount(ctx context.Context, storeID int64) (int64, error) {
	return store.New(s.d.DB.Conn(ctx)).CountOrdersWaitingForAccount(ctx, storeID)
}

var retryBackoff = workqueue.Config{BackoffBase: RetryBackoffBase, BackoffMax: RetryBackoffMax}

func retryDelay(n int32) time.Duration {
	return retryBackoff.Backoff(n)
}

type entitlement struct {
	conservative     int64
	confirmed        int64
	moved            int64
	external         int64
	refundsUnsettled bool
}

func entitlementOf(net int64, refunds store.RefundTotalsRow, disputes store.DisputeTotalsRow, moved store.MovedTotalsRow) entitlement {
	return entitlement{
		conservative:     max(net-refunds.SettleWithheld-disputes.Withheld, 0),
		confirmed:        max(net-refunds.SettleAccepted-disputes.Accepted, 0),
		moved:            moved.Transferred - moved.Reversed + moved.External,
		external:         moved.External,
		refundsUnsettled: refunds.SettleWithheld > refunds.SettleAccepted,
	}
}

func outstandingOf(ctx context.Context, q *store.Queries, order store.PaymentPaymentOrder) (*int64, error) {
	disputes, known, err := factsKnown(ctx, q, order)
	if err != nil || !known {
		return nil, err
	}
	refunds, err := q.RefundTotals(ctx, order.ID)
	if err != nil {
		return nil, err
	}
	moved, err := q.MovedTotals(ctx, order.ID)
	if err != nil {
		return nil, err
	}
	diff := entitlementOf(*order.SettlementNet, refunds, disputes, moved).difference()
	if diff == 0 {
		return nil, nil
	}
	return &diff, nil
}

func factsKnown(ctx context.Context, q *store.Queries, order store.PaymentPaymentOrder) (store.DisputeTotalsRow, bool, error) {
	if order.SettlementNet == nil {
		return store.DisputeTotalsRow{}, false, nil
	}
	missing, err := q.OrderPaymentHasUnsettledRefund(ctx, order.PaymentID)
	if err != nil || missing {
		return store.DisputeTotalsRow{}, false, err
	}
	disputes, err := q.DisputeTotals(ctx, order.ID)
	if err != nil {
		return store.DisputeTotalsRow{}, false, err
	}
	return disputes, !disputes.AwaitingRecord, nil
}

func (e entitlement) difference() int64 {
	switch {
	case e.moved < e.conservative:
		return e.conservative - e.moved
	case e.moved > e.confirmed:
		return -min(e.moved-e.confirmed, e.moved-e.external)
	}
	return 0
}

func (e entitlement) waitingForRefunds() bool {
	return e.difference() == 0 && e.conservative < e.confirmed && e.refundsUnsettled
}

type settleStep int

const (
	stepNotReleased settleStep = iota
	stepUnsettled
	stepFactsPending
	stepBalanced
	stepAccountInactive
	stepSourceCapacity
	stepStopped
	stepDelayed
	stepSend
)

type decision struct {
	step        settleStep
	kind        model.MovementKind
	amount      int64
	target      *uuid.UUID
	destination string
	stoppedBy   *store.PaymentMovement
	delayedBy   *uuid.UUID
	retryAt     time.Time
	reason      model.SettleBlockedReason
	resend      bool
	difference  int64
}

func refusalReason(reason string) model.SettleBlockedReason {
	if reason == "PLATFORM_BALANCE" {
		return model.SettlePlatformBalance
	}
	return model.SettleProviderThrottled
}

func (s *Service) evaluate(ctx context.Context, q *store.Queries, order store.PaymentPaymentOrder, now time.Time) (decision, error) {
	if order.ReleasedAt == nil {
		return decision{step: stepNotReleased}, nil
	}
	if _, err := q.UnsettledMovementByOrder(ctx, order.ID); err == nil {
		return decision{step: stepUnsettled}, nil
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return decision{}, err
	}
	disputes, known, err := factsKnown(ctx, q, order)
	if err != nil {
		return decision{}, err
	}
	if !known {
		return decision{step: stepFactsPending}, nil
	}
	refunds, err := q.RefundTotals(ctx, order.ID)
	if err != nil {
		return decision{}, err
	}
	moved, err := q.MovedTotals(ctx, order.ID)
	if err != nil {
		return decision{}, err
	}
	ent := entitlementOf(*order.SettlementNet, refunds, disputes, moved)
	diff := ent.difference()
	if diff == 0 {
		if ent.waitingForRefunds() {
			return decision{step: stepFactsPending}, nil
		}
		return decision{step: stepBalanced}, nil
	}
	d := decision{amount: diff, difference: diff}
	if diff > 0 {
		d.kind = model.MovementTransfer
		acct, err := q.PaymentAccountByStore(ctx, order.StoreID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return decision{}, err
		}
		if errors.Is(err, pgx.ErrNoRows) || !acct.TransfersActive || acct.ExternalAccountID == nil || acct.PurgePendingAt != nil {
			return decision{step: stepAccountInactive}, nil
		}
		d.destination = *acct.ExternalAccountID
		capacity, err := q.SourceCapacity(ctx, order.PaymentID)
		if err != nil {
			return decision{}, err
		}
		if capacity <= 0 {
			return decision{step: stepSourceCapacity}, nil
		}
		d.amount = min(diff, capacity)
	} else {
		d.kind = model.MovementReversal
		d.amount = -diff
		targets, err := q.ReversibleTransfers(ctx, order.ID)
		if err != nil {
			return decision{}, err
		}
		if len(targets) == 0 {
			return decision{}, fmt.Errorf("charge: 訂單應收 %s 已移動大於應得，卻沒有可撤回的轉帳", order.ID)
		}
		d.amount = min(d.amount, targets[0].Remaining)
		id := targets[0].ID
		d.target = &id
	}
	wanted := d.amount
	if d.kind == model.MovementTransfer {
		wanted = d.difference
	}
	latest, err := q.LatestDefiniteMovement(ctx, order.ID)
	if err == nil {
		if latest.Status == string(model.MovementFailed) && latest.RetryApprovedAt == nil && latest.Kind == string(d.kind) && wanted >= latest.Amount {
			d.step = stepStopped
			d.stoppedBy = &latest
			return d, nil
		}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return decision{}, err
	}
	streak, err := q.RefusalStreak(ctx, store.RefusalStreakParams{PaymentOrderID: order.ID, Kind: string(d.kind)})
	if err != nil {
		return decision{}, err
	}
	if streak.N > 0 {
		d.resend = true
		d.reason = refusalReason(streak.LastReason)
		d.retryAt = streak.LastAt.Add(retryDelay(streak.N))
		if now.Before(d.retryAt) && !streak.LastApproved {
			d.step = stepDelayed
			d.delayedBy = &streak.LastID
			return d, nil
		}
	}
	d.step = stepSend
	return d, nil
}

func (s *Service) writeSettleState(ctx context.Context, q *store.Queries, orderID uuid.UUID, reason model.SettleBlockedReason, retryAt *time.Time, now time.Time) error {
	var r *string
	if reason != "" {
		v := string(reason)
		r = &v
	}
	return q.SetSettleState(ctx, store.SetSettleStateParams{ID: orderID, Reason: r, RetryAt: retryAt, Now: now})
}

func (s *Service) Reconcile(ctx context.Context, orderID uuid.UUID) error {
	q := store.New(s.d.DB.Conn(ctx))
	_, order, err := lockOrder(ctx, q, orderID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	now := s.d.Now().UTC()
	d, err := s.evaluate(ctx, q, order, now)
	if err != nil {
		return err
	}
	switch d.step {
	case stepNotReleased, stepUnsettled:
		return nil
	case stepFactsPending:
		return s.writeSettleState(ctx, q, order.ID, model.SettleFactsPending, nil, now)
	case stepBalanced:
		return s.writeSettleState(ctx, q, order.ID, "", nil, now)
	case stepAccountInactive:
		return s.writeSettleState(ctx, q, order.ID, model.SettleAccountInactive, nil, now)
	case stepSourceCapacity:
		s.logSourceCapacity(ctx, order)
		return s.writeSettleState(ctx, q, order.ID, model.SettleSourceCapacity, nil, now)
	case stepStopped:
		s.d.Logger.ErrorContext(ctx, "payment：金流商永久拒絕過這種移動，對平停手，等後台重新嘗試", "payment_order_id", order.ID.String(), "movement_id", d.stoppedBy.ID.String())
		return s.writeSettleState(ctx, q, order.ID, model.SettleProviderRefused, nil, now)
	case stepDelayed:
		return s.writeSettleState(ctx, q, order.ID, d.reason, &d.retryAt, now)
	case stepSend:
		var destination *string
		if d.kind == model.MovementTransfer {
			destination = &d.destination
		}
		row, err := q.InsertMovement(ctx, store.InsertMovementParams{
			ID: s.d.NewID(), PaymentOrderID: order.ID, Kind: string(d.kind), TargetMovementID: d.target, Amount: d.amount, Currency: *order.SettlementCurrency, DestinationAccountID: destination, Now: now,
		})
		if err != nil {
			return err
		}
		if err := enqueueMovement(ctx, s.d.Jobs, row.ID); err != nil {
			return err
		}
		var reason model.SettleBlockedReason
		switch {
		case d.resend:
			reason = d.reason
		case d.kind == model.MovementTransfer && d.amount < d.difference:
			s.logSourceCapacity(ctx, order)
			reason = model.SettleSourceCapacity
		}
		return s.writeSettleState(ctx, q, order.ID, reason, nil, now)
	}
	return fmt.Errorf("charge: 對平的結果不認得：%d", d.step)
}

func (s *Service) logSourceCapacity(ctx context.Context, order store.PaymentPaymentOrder) {
	if order.SettleBlockedReason != nil && *order.SettleBlockedReason == string(model.SettleSourceCapacity) {
		return
	}
	s.d.Logger.ErrorContext(ctx, "payment：同一筆付款的來源額度不夠，這張訂單轉不滿，額度回來時自動補轉", "payment_order_id", order.ID.String(), "payment_id", order.PaymentID.String())
}

func (s *Service) ReleaseOrderSettlement(ctx context.Context, orderNo string) (model.SettlementRelease, error) {
	if err := s.requireProvider(ctx); err != nil {
		return model.SettlementRelease{}, err
	}
	if _, ok := db.TxFrom(ctx); ok {
		return model.SettlementRelease{}, errInTransaction
	}
	var out model.SettlementRelease
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		pay, err := q.LockPaymentByOrderNo(ctx, trimOrderNo(orderNo))
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.DeveloperOnly(apperr.KindNotFound, "payment not found")
		}
		if err != nil {
			return err
		}
		order, err := q.LockPaymentOrderByOrderNo(ctx, trimOrderNo(orderNo))
		if err != nil {
			return err
		}
		if pay.Status != string(model.PaymentSucceeded) {
			return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "the payment has not been captured and the settlement cannot be released")
		}
		now := s.d.Now().UTC()
		fresh := order.ReleasedAt == nil
		order, err = q.ReleasePaymentOrder(ctx, store.ReleasePaymentOrderParams{ID: order.ID, Now: now})
		if err != nil {
			return err
		}
		refunds, err := q.RefundTotals(ctx, order.ID)
		if err != nil {
			return err
		}
		out = model.SettlementRelease{Amount: max(order.Amount-refunds.Withheld, 0), Currency: order.Currency, ReleasedAt: *order.ReleasedAt}
		if fresh {
			return s.requestSettle(ctx, q, order.ID)
		}
		return nil
	})
	return out, err
}

func (s *Service) RetryOrderSettlement(ctx context.Context, actor adminActor, orderID uuid.UUID, note string) error {
	if _, ok := db.TxFrom(ctx); ok {
		return errInTransaction
	}
	note, err := validateNote(note)
	if err != nil {
		return err
	}
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		_, order, err := lockOrder(ctx, q, orderID)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.ForUser(apperr.KindNotFound, text.PaymentOrderReceivableMissing())
		}
		if err != nil {
			return err
		}
		if order.SettleBlockedReason == nil {
			return apperr.ForUser(apperr.KindFailedPrecondition, text.PaymentSettlementNotStuck())
		}
		now := s.d.Now().UTC()
		detail := map[string]any{"reason": *order.SettleBlockedReason, "note": note}
		if *order.SettleBlockedReason != string(model.SettleReconcileError) {
			d, err := s.evaluate(ctx, q, order, now)
			if err != nil {
				return err
			}
			var approve *uuid.UUID
			switch d.step { //nolint:exhaustive
			case stepStopped:
				approve = &d.stoppedBy.ID
			case stepDelayed:
				approve = d.delayedBy
			}
			if approve != nil {
				if _, err := q.ApproveMovementRetry(ctx, store.ApproveMovementRetryParams{ID: *approve, Now: now}); err != nil {
					return err
				}
				detail["approved_movement_id"] = approve.String()
			}
		}
		if err := q.ClearSettleRetry(ctx, order.ID); err != nil {
			return err
		}
		if err := s.requestSettle(ctx, q, order.ID); err != nil {
			return err
		}
		return s.recordAudit(ctx, actor, "payment_order", order.ID.String(), detail)
	})
}
