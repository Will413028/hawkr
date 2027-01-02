package charge

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

const (
	SettlementOverdueAfter = 24 * time.Hour

	settlementWaitDelay = time.Minute

	settlementOverdueDelay = time.Hour
)

func numericOf(literal string) (pgtype.Numeric, error) {
	var n pgtype.Numeric
	if err := n.Scan(literal); err != nil {
		return pgtype.Numeric{}, fmt.Errorf("charge: 匯率 %q 不是十進位數字：%w", literal, err)
	}
	return n, nil
}

func rateOrIdentity(rate, from, to string) (string, error) {
	if rate != "" {
		return rate, nil
	}
	if from == to {
		return "1", nil
	}
	return "", fmt.Errorf("charge: %s 換 %s 的入帳事實沒有匯率", from, to)
}

func (s *Service) recordPaymentSettlement(ctx context.Context, q *store.Queries, pay store.PaymentPayment, snap Snapshot) error {
	st := snap.Settlement
	if st == nil && snap.SettlementErr != nil && pay.SettlementCurrency == nil {
		s.d.Logger.WarnContext(ctx, "payment.settlement_facts_unparseable", "payment_id", pay.ID.String(), "error", snap.SettlementErr)
	}
	if st == nil || pay.SettlementCurrency != nil || pay.Status != string(model.PaymentSucceeded) {
		return nil
	}
	if st.Currency == "" || st.Amount < 0 || st.Fee < 0 || st.Fee > st.Amount {
		return fmt.Errorf("%w：入帳事實不合 %+v", ErrAnomaly, *st)
	}
	literal, err := rateOrIdentity(st.ExchangeRate, pay.Currency, st.Currency)
	if err != nil {
		return fmt.Errorf("%w：%w", ErrAnomaly, err)
	}
	rate, err := numericOf(literal)
	if err != nil {
		return fmt.Errorf("%w：%w", ErrAnomaly, err)
	}
	orders, err := q.PaymentOrdersOfPayment(ctx, pay.ID)
	if err != nil {
		return err
	}
	amounts := make([]int64, len(orders))
	for i, o := range orders {
		amounts[i] = o.Amount
	}
	grossShares, err := allocateSettlement(st.Amount, amounts)
	if err != nil {
		return err
	}
	netShares := make([]int64, len(orders))
	if net := st.Amount - st.Fee; net > 0 {
		if netShares, err = allocateSettlement(net, grossShares); err != nil {
			return err
		}
	}
	if _, err := q.RecordPaymentSettlement(ctx, store.RecordPaymentSettlementParams{
		ID: pay.ID, SettlementCurrency: &st.Currency, SettlementAmount: &st.Amount, SettlementFee: &st.Fee, ExchangeRate: rate, Now: s.d.Now().UTC(),
	}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	}
	for i, o := range orders {
		if err := q.SetPaymentOrderSettlement(ctx, store.SetPaymentOrderSettlementParams{
			ID: o.ID, SettlementCurrency: &st.Currency, SettlementAmount: &grossShares[i], SettlementNet: &netShares[i],
		}); err != nil {
			return err
		}
	}
	return s.moneyChanged(ctx, q, pay.ID)
}

func (s *Service) requestSettleWithSiblings(ctx context.Context, q *store.Queries, paymentOrderID ids.PaymentOrderID) error {
	order, err := q.PaymentOrderByID(ctx, paymentOrderID)
	if err != nil {
		return err
	}
	ids, err := q.ReleasedOrderIDsOfPayment(ctx, order.PaymentID)
	if err != nil {
		return err
	}
	return s.requestSettle(ctx, q, append(ids, paymentOrderID)...)
}

func (s *Service) SettlementWait(ctx context.Context, paymentID ids.PaymentID) (time.Duration, error) {
	if s.d.Provider == nil {
		return 0, nil
	}
	row, err := store.New(s.d.DB.Conn(ctx)).PaymentByID(ctx, paymentID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if row.Status != string(model.PaymentSucceeded) || row.SettlementCurrency != nil || row.PaidAt == nil {
		return 0, nil
	}
	now := s.d.Now().UTC()
	if now.Sub(*row.PaidAt) < SettlementOverdueAfter {
		return settlementWaitDelay, nil
	}
	var marked bool
	err = s.inShortTx(ctx, func(ctx context.Context) error {
		marked = false
		_, err := store.New(s.d.DB.Conn(ctx)).MarkSettlementOverdue(ctx, store.MarkSettlementOverdueParams{ID: paymentID, Now: &now})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		marked = err == nil
		return err
	})
	if err != nil {
		return 0, err
	}
	if marked {
		s.d.Logger.ErrorContext(ctx, "payment.settlement_facts_overdue", "payment_id", paymentID.String())
	}
	return settlementOverdueDelay, nil
}

func (s *Service) recordRefundSettlement(ctx context.Context, q *store.Queries, refundCurrency string, attempt store.PaymentRefundAttempt, order store.PaymentPaymentOrder, snap RefundSnapshot) (bool, error) {
	st := snap.Settlement
	if st == nil && snap.SettlementErr != nil && attempt.SettlementAmount == nil {
		s.d.Logger.WarnContext(ctx, "payment.refund_amount_unparseable", "refund_id", attempt.RefundID.String(), "attempt_id", attempt.ID.String(), "error", snap.SettlementErr)
	}
	if st == nil || attempt.SettlementAmount != nil || order.SettlementCurrency == nil {
		return false, nil
	}
	if st.Currency == "" || st.Currency != *order.SettlementCurrency || st.Amount < 0 {
		s.d.Logger.WarnContext(ctx, "payment.refund_currency_mismatch", "refund_id", attempt.RefundID.String(), "payment_order_id", order.ID.String(), "refund_currency", st.Currency)
		return false, nil
	}
	literal, err := rateOrIdentity(st.ExchangeRate, refundCurrency, st.Currency)
	if err != nil {
		s.d.Logger.WarnContext(ctx, "payment.refund_rate_missing", "refund_id", attempt.RefundID.String(), "error", err)
		return false, nil
	}
	rate, err := numericOf(literal)
	if err != nil {
		s.d.Logger.WarnContext(ctx, "payment.refund_rate_invalid", "refund_id", attempt.RefundID.String(), "error", err)
		return false, nil
	}
	_, err = q.RecordRefundSettlement(ctx, store.RecordRefundSettlementParams{
		ID: attempt.ID, SettlementAmount: &st.Amount, ExchangeRate: rate,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

func (s *Service) RefundSettlementWait(ctx context.Context, refundID ids.RefundID) (time.Duration, error) {
	if s.d.Provider == nil {
		return 0, nil
	}
	attempts, err := store.New(s.d.DB.Conn(ctx)).RefundAttempts(ctx, refundID)
	if err != nil {
		return 0, err
	}
	now := s.d.Now().UTC()
	var wait time.Duration
	for _, a := range attempts {
		state := derefString(a.State)
		if a.SettlementAmount != nil || (state != stateRefunding && state != stateSucceeded) {
			continue
		}
		since := a.CreatedAt
		if a.CalledAt != nil {
			since = *a.CalledAt
		}
		if now.Sub(since) < SettlementOverdueAfter {
			wait = settlementWaitDelay
			continue
		}
		if err := s.markRefundSettlementOverdue(ctx, refundID, a.ID, now); err != nil {
			return 0, err
		}
		if wait == 0 {
			wait = settlementOverdueDelay
		}
	}
	return wait, nil
}

func (s *Service) markRefundSettlementOverdue(ctx context.Context, refundID ids.RefundID, attemptID ids.RefundAttemptID, now time.Time) error {
	var marked bool
	err := s.inShortTx(ctx, func(ctx context.Context) error {
		marked = false
		_, err := store.New(s.d.DB.Conn(ctx)).MarkRefundSettlementOverdue(ctx, store.MarkRefundSettlementOverdueParams{ID: attemptID, Now: &now})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		marked = err == nil
		return err
	})
	if err != nil {
		return err
	}
	if marked {
		s.d.Logger.ErrorContext(ctx, "payment.refund_amount_overdue", "refund_id", refundID.String(), "attempt_id", attemptID.String())
	}
	return nil
}

func (s *Service) SyncJob(ctx context.Context, paymentID ids.PaymentID) (time.Duration, error) {
	again, err := s.Sync(ctx, paymentID)
	if err != nil {
		return 0, err
	}
	if again {
		return resyncDelay, nil
	}
	wait, err := s.SettlementWait(ctx, paymentID)
	if err != nil || wait <= 0 {
		return 0, err
	}
	return 0, enqueueSettlementRead(ctx, s.d.Jobs, paymentID, s.d.Now().UTC().Add(wait))
}

func (s *Service) SettlementReadJob(ctx context.Context, paymentID ids.PaymentID) (time.Duration, error) {
	again, err := s.Sync(ctx, paymentID)
	if err != nil {
		return 0, err
	}
	if again {
		return resyncDelay, nil
	}
	return s.SettlementWait(ctx, paymentID)
}

func (s *Service) SyncRefundJob(ctx context.Context, refundID ids.RefundID) (time.Duration, error) {
	again, err := s.SyncRefund(ctx, refundID)
	if err != nil {
		return 0, err
	}
	if again {
		return resyncDelay, nil
	}
	wait, err := s.RefundSettlementWait(ctx, refundID)
	if err != nil || wait <= 0 {
		return 0, err
	}
	return 0, enqueueRefundSettlementRead(ctx, s.d.Jobs, refundID, s.d.Now().UTC().Add(wait))
}

func (s *Service) RefundSettlementReadJob(ctx context.Context, refundID ids.RefundID) (time.Duration, error) {
	again, err := s.SyncRefund(ctx, refundID)
	if err != nil {
		return 0, err
	}
	if again {
		return resyncDelay, nil
	}
	return s.RefundSettlementWait(ctx, refundID)
}
