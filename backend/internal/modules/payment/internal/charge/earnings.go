package charge

import (
	"context"
	"fmt"
	"strings"

	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

func earningsStatus(kind model.EarningsType, raw string) (model.EarningsStatus, error) {
	switch kind {
	case model.EarningsOrder, model.EarningsRefund:
		return model.EarningsCompleted, nil
	case model.EarningsTransfer, model.EarningsReversal:
		switch model.MovementStatus(raw) {
		case model.MovementSucceeded:
			return model.EarningsCompleted, nil
		case model.MovementFailed:
			return model.EarningsFailed, nil
		case model.MovementCalling, model.MovementAnomaly:
			return model.EarningsPending, nil
		}
	}
	return "", fmt.Errorf("charge：入帳帳本不認得的來源狀態 %s/%s", kind, raw)
}

func (s *Service) ListEarnings(ctx context.Context, storeID int64, f model.EarningsFilter, after *model.RecordCursor, size int32) (model.EarningsPage, error) {
	if storeID <= 0 {
		return model.EarningsPage{}, apperr.InvalidInputOn([]string{"StoreID"}, "店家不合")
	}
	if f.From != nil && f.To != nil && !f.From.Before(*f.To) {
		return model.EarningsPage{}, apperr.InvalidInputOn([]string{"FromTime"}, "起始時間必須早於結束時間")
	}
	size, start, err := pageWindow(size, after, f.OrderNo)
	if err != nil {
		return model.EarningsPage{}, err
	}
	rows, err := store.New(s.d.DB.Conn(ctx)).SellerListEarnings(ctx, store.SellerListEarningsParams{
		StoreID: storeID, OrderNo: f.OrderNo, FromTime: f.From, ToTime: f.To, AfterID: start, MaxRows: size + 1,
	})
	if err != nil {
		return model.EarningsPage{}, fmt.Errorf("charge：列出入帳帳本：%w", err)
	}
	more := len(rows) > int(size)
	if more {
		rows = rows[:size]
	}
	out := model.EarningsPage{Entries: make([]model.EarningsEntry, len(rows))}
	for i, r := range rows {
		kind := model.EarningsType(r.Kind)
		status, err := earningsStatus(kind, r.Status)
		if err != nil {
			return model.EarningsPage{}, err
		}
		out.Entries[i] = model.EarningsEntry{ID: r.ID, Type: kind, OrderNo: r.OrderNo, Amount: r.Amount, Status: status, CreatedAt: derefTime(r.CreatedAt)}
	}
	if len(rows) > 0 {
		out.Next = next(more, rows[len(rows)-1].ID)
	}
	return out, nil
}

const orderEarningsPage = model.MaxRecordPageSize

func (s *Service) OrderEarnings(ctx context.Context, storeID int64, orderNo string) (model.OrderEarnings, error) {
	orderNo = strings.TrimSpace(orderNo)
	if orderNo == "" {
		return model.OrderEarnings{}, apperr.InvalidInputOn([]string{"OrderNo"}, "訂單編號必填")
	}
	found, err := store.New(s.d.DB.Conn(ctx)).SellerHasOrderPayment(ctx, store.SellerHasOrderPaymentParams{StoreID: storeID, OrderNo: orderNo})
	if err != nil {
		return model.OrderEarnings{}, fmt.Errorf("charge：讀訂單應收：%w", err)
	}
	if !found {
		return model.OrderEarnings{}, apperr.NotFound("找不到這張訂單的入帳")
	}
	out := model.OrderEarnings{Entries: []model.EarningsEntry{}}
	var after *model.RecordCursor
	for {
		page, err := s.ListEarnings(ctx, storeID, model.EarningsFilter{OrderNo: orderNo}, after, orderEarningsPage)
		if err != nil {
			return model.OrderEarnings{}, err
		}
		for _, e := range page.Entries {
			if e.Status == model.EarningsCompleted && (e.Type == model.EarningsTransfer || e.Type == model.EarningsReversal) {
				out.NetAmount += e.Amount
			}
		}
		out.Entries = append(out.Entries, page.Entries...)
		if page.Next == nil {
			return s.withOutstanding(ctx, storeID, orderNo, out)
		}
		after = page.Next
	}
}

func (s *Service) withOutstanding(ctx context.Context, storeID int64, orderNo string, out model.OrderEarnings) (model.OrderEarnings, error) {
	q := store.New(s.d.DB.Conn(ctx))
	row, err := q.SellerOrderSettlement(ctx, store.SellerOrderSettlementParams{StoreID: storeID, OrderNo: orderNo})
	if err != nil {
		return model.OrderEarnings{}, fmt.Errorf("charge：讀訂單應收的撥款狀態：%w", err)
	}
	if row.ReleasedAt == nil {
		return out, nil
	}
	refunds, err := q.RefundTotals(ctx, row.ID)
	if err != nil {
		return model.OrderEarnings{}, err
	}
	moved, err := q.MovedTotals(ctx, row.ID)
	if err != nil {
		return model.OrderEarnings{}, err
	}
	diff := entitlementOf(row.Amount, refunds, moved).difference()
	if diff == 0 {
		return out, nil
	}
	out.Outstanding = &diff
	out.HoldReason = model.HoldProcessing
	if row.SettleBlockedReason != nil && *row.SettleBlockedReason == string(model.SettleAccountInactive) {
		out.HoldReason = model.HoldPayoutAccountInactive
	}
	return out, nil
}
