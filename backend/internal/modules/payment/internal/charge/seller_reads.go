package charge

import (
	"context"
	"fmt"
	"time"

	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/pagination"
	"github.com/Will413028/hawkr/backend/internal/platform/twtime"
)

func monthBounds(m model.EarningsMonth) (from, until time.Time, err error) {
	if m.Year < 1 || m.Year > 9999 {
		return time.Time{}, time.Time{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "year must be between 1 and 9999").On("Year")
	}
	if m.Month < time.January || m.Month > time.December {
		return time.Time{}, time.Time{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "month must be between 1 and 12").On("Month")
	}
	from = time.Date(m.Year, m.Month, 1, 0, 0, 0, 0, twtime.Taipei)
	return from, from.AddDate(0, 1, 0), nil
}

func (s *Service) EarningsSummary(ctx context.Context, storeID int64, month model.EarningsMonth) ([]model.CurrencySummary, error) {
	from, until, err := monthBounds(month)
	if err != nil {
		return nil, err
	}
	rows, err := store.New(s.d.DB.Conn(ctx)).StoreEarningsSummary(ctx, store.StoreEarningsSummaryParams{
		StoreID: storeID, FromTime: from, UntilTime: until, FromDay: calendarDay(from), UntilDay: calendarDay(until),
	})
	if err != nil {
		return nil, fmt.Errorf("charge：讀店家月收入摘要：%w", err)
	}
	out := make([]model.CurrencySummary, len(rows))
	for i, r := range rows {
		out[i] = model.CurrencySummary{
			Currency: r.Currency, OrderPayments: r.OrderPayments, Fees: r.Fees, Refunds: r.Refunds, Disputes: r.Disputes,
			PlatformCovered: r.PlatformCovered, Net: r.Net, Transferred: r.Transferred,
		}
	}
	return out, nil
}

func calendarDay(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func keysetStart(size int32, after *model.TimeCursor) (int32, *time.Time, *uuid.UUID, error) {
	size, err := pagination.PageSize(size, model.DefaultRecordPageSize, model.MaxRecordPageSize)
	if err != nil {
		return 0, nil, nil, err
	}
	if after == nil {
		return size, nil, nil, nil
	}
	at, id := after.At, after.ID
	return size, &at, &id, nil
}

func (s *Service) EarningsEntries(ctx context.Context, storeID int64, pageSize int32, after *model.TimeCursor) (model.EarningsEntryPage, error) {
	size, beforeTime, beforeID, err := keysetStart(pageSize, after)
	if err != nil {
		return model.EarningsEntryPage{}, err
	}
	rows, err := store.New(s.d.DB.Conn(ctx)).StoreEarningsEntries(ctx, store.StoreEarningsEntriesParams{
		StoreID: storeID, BeforeTime: beforeTime, BeforeID: beforeID, MaxRows: size + 1,
	})
	if err != nil {
		return model.EarningsEntryPage{}, fmt.Errorf("charge：讀店家收入明細：%w", err)
	}
	var out model.EarningsEntryPage
	if len(rows) > int(size) {
		rows = rows[:size]
		last := rows[len(rows)-1]
		out.Next = &model.TimeCursor{At: last.CreatedAt, ID: last.ID}
	}
	out.Entries = make([]model.EarningsEntry, len(rows))
	for i, r := range rows {
		out.Entries[i] = model.EarningsEntry{
			ID: r.ID, Source: model.EarningsSource(r.SourceKind), Kind: model.EarningsEntryKind(r.EntryKind), OrderNo: r.OrderNo,
			Currency: r.Currency, Gross: r.Gross, Fee: r.Fee, Net: r.Net, OrderAmount: r.OrderAmount, OrderCurrency: r.OrderCurrency,
			RecordedAt: r.CreatedAt, OccurredAt: r.OccurredAt,
		}
	}
	return out, nil
}

func (s *Service) PayoutTransfers(ctx context.Context, storeID int64, pageSize int32, after *model.TimeCursor) (model.PayoutTransferPage, error) {
	size, beforeTime, beforeID, err := keysetStart(pageSize, after)
	if err != nil {
		return model.PayoutTransferPage{}, err
	}
	rows, err := store.New(s.d.DB.Conn(ctx)).StorePayoutTransfers(ctx, store.StorePayoutTransfersParams{
		StoreID: storeID, BeforeTime: beforeTime, BeforeID: beforeID, MaxRows: size + 1,
	})
	if err != nil {
		return model.PayoutTransferPage{}, fmt.Errorf("charge：讀店家轉入紀錄：%w", err)
	}
	var out model.PayoutTransferPage
	if len(rows) > int(size) {
		rows = rows[:size]
		last := rows[len(rows)-1]
		out.Next = &model.TimeCursor{At: last.HappenedAt, ID: last.ID}
	}
	out.Transfers = make([]model.PayoutTransfer, len(rows))
	for i, r := range rows {
		out.Transfers[i] = model.PayoutTransfer{
			ID: r.ID, Kind: model.PayoutTransferKind(r.Kind), OrderNo: r.OrderNo, Amount: r.Amount, Currency: r.Currency, At: r.HappenedAt,
		}
	}
	return out, nil
}
