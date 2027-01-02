package charge

import (
	"context"
	"fmt"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

const (
	earningsCapture  = "CAPTURE"
	earningsPlatform = "PLATFORM"

	entryOriginal   = "ORIGINAL"
	entryAdjustment = "ADJUSTMENT"
	entryReversal   = "REVERSAL"

	earningsCheckInterval = 24 * time.Hour
	earningsCheckReport   = 100
)

func (s *Service) moneyChanged(ctx context.Context, q *store.Queries, paymentID ids.PaymentID) error {
	if err := s.postEarnings(ctx, q, paymentID); err != nil {
		return fmt.Errorf("charge：記賣家收入明細：%w", err)
	}
	ids, err := q.ReleasedOrderIDsOfPayment(ctx, paymentID)
	if err != nil || len(ids) == 0 {
		return err
	}
	return s.requestSettle(ctx, q, ids...)
}

func entryKindOf(seq int32, cleared bool) string {
	switch {
	case seq == 1:
		return entryOriginal
	case cleared:
		return entryReversal
	}
	return entryAdjustment
}

func (s *Service) postEarnings(ctx context.Context, q *store.Queries, paymentID ids.PaymentID) error {
	now := s.d.Now().UTC()
	facts, err := q.EarningsFactTargets(ctx, paymentID)
	if err != nil {
		return err
	}
	for _, f := range facts {
		if err := q.InsertEarningsEntry(ctx, store.InsertEarningsEntryParams{
			ID: ids.New[ids.EarningsEntryID](s.d.NewID), PaymentOrderID: ids.From[ids.PaymentOrderID](f.PaymentOrderID), StoreID: ids.From[ids.StoreID](f.StoreID), SourceKind: f.SourceKind, SourceID: f.SourceID,
			Seq: f.Seq, EntryKind: entryKindOf(f.Seq, f.Cleared && f.SourceKind != earningsCapture), Currency: f.Currency,
			Gross: f.Gross, Fee: f.Fee, Net: f.Net, OccurredAt: f.OccurredAt, CreatedAt: now,
		}); err != nil {
			return err
		}
	}
	burdens, err := q.EarningsPlatformTargets(ctx, paymentID)
	if err != nil {
		return err
	}
	for _, b := range burdens {
		if err := q.InsertEarningsEntry(ctx, store.InsertEarningsEntryParams{
			ID: ids.New[ids.EarningsEntryID](s.d.NewID), PaymentOrderID: b.PaymentOrderID, StoreID: b.StoreID, SourceKind: earningsPlatform, SourceID: b.PaymentOrderID.UUID(),
			Seq: b.Seq, EntryKind: entryKindOf(b.Seq, b.Cleared), Currency: b.Currency,
			Gross: b.Net, Net: b.Net, OccurredAt: now, CreatedAt: now,
		}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) CheckEarnings(ctx context.Context) (mismatched int, err error) {
	rows, err := store.New(s.d.DB.Conn(ctx)).RecordEarningsMismatches(ctx, store.RecordEarningsMismatchesParams{Now: s.d.Now().UTC(), MaxRows: earningsCheckReport})
	if err != nil {
		return 0, fmt.Errorf("charge：核對賣家收入明細：%w", err)
	}
	for _, r := range rows {
		s.d.Logger.ErrorContext(ctx, "payment.seller_ledger_mismatch",
			"payment_order_id", r.PaymentOrderID.String(), "order_no", r.OrderNo, "store_id", r.StoreID, "recorded", r.Recorded, "expected", r.Expected)
		mismatched = int(r.Total)
	}
	return mismatched, nil
}

func (s *Service) EarningsMismatchAmounts(ctx context.Context, paymentOrderIDs []ids.PaymentOrderID) (map[ids.PaymentOrderID]model.EarningsMismatch, error) {
	rows, err := store.New(s.d.DB.Conn(ctx)).EarningsMismatchAmounts(ctx, ids.UUIDs(paymentOrderIDs))
	if err != nil {
		return nil, fmt.Errorf("charge：讀收入明細不一致：%w", err)
	}
	out := make(map[ids.PaymentOrderID]model.EarningsMismatch, len(rows))
	for _, r := range rows {
		out[r.PaymentOrderID] = model.EarningsMismatch{Recorded: r.Recorded, Expected: r.Expected, Currency: r.Currency}
	}
	return out, nil
}

func (s *Service) StoreBalances(ctx context.Context, storeID ids.StoreID) (model.StoreBalances, error) {
	rows, err := store.New(s.d.DB.Conn(ctx)).StoreEarningsBalances(ctx, storeID.UUID())
	if err != nil {
		return model.StoreBalances{}, fmt.Errorf("charge：讀店家收入餘額：%w", err)
	}
	var out model.StoreBalances
	for _, r := range rows {
		if r.Currency == "" {
			out.UnknownOrders = r.Orders
			continue
		}
		out.Currencies = append(out.Currencies, model.CurrencyBalance{
			Currency: r.Currency, Processing: r.Processing, Pending: r.Pending, Held: r.Held, OwedBack: r.OwedBack,
			PendingBy: pendingByReason(r.PendingAccountInactive, r.Pending-r.PendingAccountInactive),
		})
	}
	return out, nil
}

func pendingByReason(accountInactive, processing int64) []model.HoldAmount {
	var out []model.HoldAmount
	if accountInactive != 0 {
		out = append(out, model.HoldAmount{Reason: model.HoldPayoutAccountInactive, Amount: accountInactive})
	}
	if processing != 0 {
		out = append(out, model.HoldAmount{Reason: model.HoldProcessing, Amount: processing})
	}
	return out
}
