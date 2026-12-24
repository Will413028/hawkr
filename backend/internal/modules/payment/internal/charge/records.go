package charge

import (
	"context"
	"fmt"
	"slices"
	"time"

	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/pagination"
)

var maxCursor = uuid.MustParse("ffffffff-ffff-ffff-ffff-ffffffffffff")

func pageWindow(size int32, after *model.RecordCursor, orderNo string) (int32, uuid.UUID, error) {
	size, err := pagination.PageSize(size, model.DefaultRecordPageSize, model.MaxRecordPageSize)
	if err != nil {
		return 0, uuid.UUID{}, err
	}
	if len(orderNo) > 64 {
		return 0, uuid.UUID{}, apperr.InvalidInputOn([]string{"OrderNo"}, "訂單編號長度不合")
	}
	start := maxCursor
	if after != nil {
		start = after.ID
	}
	return size, start, nil
}

func next(more bool, lastID uuid.UUID) *model.RecordCursor {
	if !more {
		return nil
	}
	return &model.RecordCursor{ID: lastID}
}

func (s *Service) ListPayments(ctx context.Context, f model.PaymentFilter, after *model.RecordCursor, size int32) (model.PaymentRecordPage, error) {
	if f.Status != "" && !slices.Contains(model.PaymentStatusValues(), f.Status) {
		return model.PaymentRecordPage{}, apperr.InvalidInputOn([]string{"Status"}, "付款狀態不合")
	}
	size, start, err := pageWindow(size, after, f.OrderNo)
	if err != nil {
		return model.PaymentRecordPage{}, err
	}
	rows, err := store.New(s.d.DB.Conn(ctx)).AdminListPayments(ctx, store.AdminListPaymentsParams{Status: string(f.Status), OrderNo: f.OrderNo, AfterID: start, MaxRows: size + 1})
	if err != nil {
		return model.PaymentRecordPage{}, fmt.Errorf("charge：列出付款：%w", err)
	}
	more := len(rows) > int(size)
	if more {
		rows = rows[:size]
	}
	ids := make([]uuid.UUID, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}
	orderRows, err := store.New(s.d.DB.Conn(ctx)).AdminPaymentOrders(ctx, ids)
	if err != nil {
		return model.PaymentRecordPage{}, fmt.Errorf("charge：列出付款的訂單應收：%w", err)
	}
	ordersOf := make(map[uuid.UUID][]store.PaymentPaymentOrder, len(rows))
	for _, o := range orderRows {
		ordersOf[o.PaymentID] = append(ordersOf[o.PaymentID], store.PaymentPaymentOrder{ID: o.ID, PaymentID: o.PaymentID, OrderNo: o.OrderNo, StoreID: o.StoreID, Amount: o.Amount, Currency: o.Currency})
	}
	out := model.PaymentRecordPage{Records: make([]model.PaymentRecord, len(rows))}
	for i, r := range rows {
		rec := model.PaymentRecord{Payment: toModel(r, ordersOf[r.ID], ""), UpdatedAt: r.UpdatedAt}
		if r.ExternalPaymentID != nil {
			rec.ExternalPaymentID = *r.ExternalPaymentID
		}
		if r.FailureReason != nil {
			rec.FailureReason = *r.FailureReason
		}
		out.Records[i] = rec
	}
	if len(rows) > 0 {
		out.Next = next(more, rows[len(rows)-1].ID)
	}
	return out, nil
}

func (s *Service) ListMovements(ctx context.Context, f model.MovementFilter, after *model.RecordCursor, size int32) (model.MovementRecordPage, error) {
	if f.Status != "" && !slices.Contains(model.MovementStatusValues(), f.Status) {
		return model.MovementRecordPage{}, apperr.InvalidInputOn([]string{"Status"}, "移動狀態不合")
	}
	if f.Kind != "" && !slices.Contains(model.MovementKindValues(), f.Kind) {
		return model.MovementRecordPage{}, apperr.InvalidInputOn([]string{"Kind"}, "移動種類不合")
	}
	size, start, err := pageWindow(size, after, f.OrderNo)
	if err != nil {
		return model.MovementRecordPage{}, err
	}
	rows, err := store.New(s.d.DB.Conn(ctx)).AdminListMovements(ctx, store.AdminListMovementsParams{Status: string(f.Status), Kind: string(f.Kind), OrderNo: f.OrderNo, AfterID: start, MaxRows: size + 1})
	if err != nil {
		return model.MovementRecordPage{}, fmt.Errorf("charge：列出移動：%w", err)
	}
	more := len(rows) > int(size)
	if more {
		rows = rows[:size]
	}
	out := model.MovementRecordPage{Records: make([]model.MovementRecord, len(rows))}
	for i, r := range rows {
		out.Records[i] = model.MovementRecord{
			Movement: model.Movement{
				ID: r.ID, PaymentOrderID: r.PaymentOrderID, StoreID: r.StoreID, Kind: model.MovementKind(r.Kind), TargetMovementID: r.TargetMovementID, Amount: r.Amount, Currency: r.Currency,
				Status: model.MovementStatus(r.Status), FailureReason: derefString(r.FailureReason), ProviderErrorCode: derefString(r.ProviderErrorCode), CreatedAt: r.CreatedAt,
			},
			PaymentID: r.PaymentID, OrderNo: r.OrderNo, ExternalID: derefString(r.ExternalID),
		}
	}
	if len(rows) > 0 {
		out.Next = next(more, rows[len(rows)-1].ID)
	}
	return out, nil
}

func toMovement(m store.PaymentMovement, storeID int64) model.Movement {
	return model.Movement{
		ID: m.ID, PaymentOrderID: m.PaymentOrderID, StoreID: storeID, Kind: model.MovementKind(m.Kind), TargetMovementID: m.TargetMovementID, Amount: m.Amount, Currency: m.Currency,
		Status: model.MovementStatus(m.Status), FailureReason: derefString(m.FailureReason), ProviderErrorCode: derefString(m.ProviderErrorCode), CreatedAt: m.CreatedAt,
	}
}

func (s *Service) ListBlockedSettlements(ctx context.Context, f model.BlockedSettlementFilter, after *model.BlockedCursor, size int32) (model.BlockedSettlementPage, error) {
	if f.Reason != "" && !slices.Contains(model.SettleBlockedReasonValues(), f.Reason) {
		return model.BlockedSettlementPage{}, apperr.InvalidInputOn([]string{"Reason"}, "原因不合")
	}
	if len(f.OrderNo) > 64 {
		return model.BlockedSettlementPage{}, apperr.InvalidInputOn([]string{"OrderNo"}, "訂單編號長度不合")
	}
	size, err := pagination.PageSize(size, model.DefaultRecordPageSize, model.MaxRecordPageSize)
	if err != nil {
		return model.BlockedSettlementPage{}, err
	}
	params := store.AdminListBlockedSettlementsParams{
		WaitingBefore: s.d.Now().UTC().Add(-WaitingListAfter), Reason: string(f.Reason), OrderNo: f.OrderNo, MaxRows: size + 1,
	}
	if after != nil {
		params.AfterBlockedAt, params.AfterID = after.BlockedAt, after.ID
	}
	q := store.New(s.d.DB.Conn(ctx))
	rows, err := s.listedSettlements(ctx, q, params, int(size)+1)
	if err != nil {
		return model.BlockedSettlementPage{}, fmt.Errorf("charge：列出待補或待收回的訂單：%w", err)
	}
	more := len(rows) > int(size)
	if more {
		rows = rows[:size]
	}
	ids := make([]uuid.UUID, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}
	refused, err := q.LastRefusedMovements(ctx, ids)
	if err != nil {
		return model.BlockedSettlementPage{}, fmt.Errorf("charge：讀最近一次被拒的移動：%w", err)
	}
	refusedOf := make(map[uuid.UUID]store.PaymentMovement, len(refused))
	for _, m := range refused {
		refusedOf[m.PaymentOrderID] = m
	}
	out := model.BlockedSettlementPage{Settlements: make([]model.BlockedSettlement, len(rows))}
	for i, r := range rows {
		item := model.BlockedSettlement{
			PaymentOrderID: r.ID, PaymentID: r.PaymentID, OrderNo: r.OrderNo, StoreID: r.StoreID,
			Reason: model.SettleBlockedReason(derefString(r.SettleBlockedReason)), BlockedAt: r.StreakStart,
		}
		if m, ok := refusedOf[r.ID]; ok {
			mv := toMovement(m, r.StoreID)
			item.LastRefused = &mv
		}
		order, err := q.PaymentOrderByID(ctx, r.ID)
		if err != nil {
			return model.BlockedSettlementPage{}, err
		}
		outstanding, err := outstandingOf(ctx, q, order)
		if err != nil {
			return model.BlockedSettlementPage{}, err
		}
		item.Outstanding = outstanding
		payable, err := s.externalPayable(ctx, q, order)
		if err != nil {
			return model.BlockedSettlementPage{}, err
		}
		item.CanRecordExternalPayout = payable > 0
		if outstanding != nil {
			item.SettlementCurrency = derefString(order.SettlementCurrency)
		}
		out.Settlements[i] = item
	}
	if more && len(rows) > 0 {
		last := rows[len(rows)-1]
		out.Next = &model.BlockedCursor{BlockedAt: derefTime(last.SettleBlockedAt), ID: last.ID}
	}
	return out, nil
}

func (s *Service) listedSettlements(ctx context.Context, q *store.Queries, params store.AdminListBlockedSettlementsParams, limit int) ([]store.AdminListBlockedSettlementsRow, error) {
	var out []store.AdminListBlockedSettlementsRow
	active := map[int64]bool{}
	for {
		rows, err := q.AdminListBlockedSettlements(ctx, params)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			if derefString(r.SettleBlockedReason) == string(model.SettleAccountInactive) {
				operating, known := active[r.StoreID]
				if !known {
					if operating, err = s.d.OwnerActive(ctx, r.StoreID); err != nil {
						return nil, err
					}
					active[r.StoreID] = operating
				}
				if operating {
					continue
				}
			}
			if out = append(out, r); len(out) == limit {
				return out, nil
			}
		}
		if len(rows) < int(params.MaxRows) {
			return out, nil
		}
		last := rows[len(rows)-1]
		params.AfterBlockedAt, params.AfterID = derefTime(last.SettleBlockedAt), last.ID
	}
}

func derefTime(t *time.Time) time.Time {
	if t == nil {
		return time.Time{}
	}
	return *t
}

func (s *Service) ListRefunds(ctx context.Context, f model.RefundFilter, after *model.RecordCursor, size int32) (model.RefundRecordPage, error) {
	if f.Status != "" && !slices.Contains(model.RefundStatusValues(), f.Status) {
		return model.RefundRecordPage{}, apperr.InvalidInputOn([]string{"Status"}, "退款狀態不合")
	}
	size, start, err := pageWindow(size, after, f.OrderNo)
	if err != nil {
		return model.RefundRecordPage{}, err
	}
	q := store.New(s.d.DB.Conn(ctx))
	rows, err := q.AdminListRefunds(ctx, store.AdminListRefundsParams{Status: string(f.Status), OrderNo: f.OrderNo, AnomalyOnly: f.AnomalyOnly, AfterID: start, MaxRows: size + 1})
	if err != nil {
		return model.RefundRecordPage{}, fmt.Errorf("charge：列出退款：%w", err)
	}
	more := len(rows) > int(size)
	if more {
		rows = rows[:size]
	}
	out := model.RefundRecordPage{Records: make([]model.RefundRecord, len(rows))}
	for i, r := range rows {
		rec := model.RefundRecord{
			Refund: model.Refund{
				ID: r.ID, PaymentOrderID: r.PaymentOrderID, OrderNo: r.OrderNo, RequestKey: r.RequestKey, Amount: r.Amount, Currency: r.Currency, Auto: r.Auto, Status: model.RefundStatus(r.Status),
				CreatedAt: r.CreatedAt,
			},
			PaymentID: r.PaymentID,
			OrderNo:   r.OrderNo,
		}
		if r.FailureReason != nil {
			rec.FailureReason = *r.FailureReason
		}
		if r.ExternalRefundID != nil {
			rec.ExternalRefundID = *r.ExternalRefundID
		}
		if r.CurrentAttemptID != nil {
			rec.CurrentAttemptID = *r.CurrentAttemptID
		}
		if rec.Status == model.RefundNeedsAction {
			since := r.StatusChangedAt.UTC()
			failed := stateFailed
			rec.NeedsActionSince = &since
			rec.RetryRequiresConfirmation = revivable(store.PaymentRefundAttempt{State: &failed, FailureReason: r.LastFailureReason})
		}
		rec.HasOpenDispute = r.HasOpenDispute
		out.Records[i] = rec
	}
	if len(rows) > 0 {
		out.Next = next(more, rows[len(rows)-1].ID)
	}
	return out, nil
}

func (s *Service) ListRefundDuplicates(ctx context.Context, orderNo string, after *model.RecordCursor, size int32) (model.RefundDuplicatePage, error) {
	size, start, err := pageWindow(size, after, orderNo)
	if err != nil {
		return model.RefundDuplicatePage{}, err
	}
	rows, err := store.New(s.d.DB.Conn(ctx)).AdminListRefundDuplicates(ctx, store.AdminListRefundDuplicatesParams{OrderNo: orderNo, AfterID: start, MaxRows: size + 1})
	if err != nil {
		return model.RefundDuplicatePage{}, fmt.Errorf("charge：列出重複退款：%w", err)
	}
	more := len(rows) > int(size)
	if more {
		rows = rows[:size]
	}
	out := model.RefundDuplicatePage{Records: make([]model.RefundDuplicateRecord, len(rows))}
	for i, r := range rows {
		out.Records[i] = model.RefundDuplicateRecord{
			ID: r.ID, RefundID: r.RefundID, OrderNo: r.OrderNo, Amount: r.Amount, Currency: r.Currency, ExternalRefundID: derefString(r.ExternalRefundID), FoundAt: r.FoundAt.UTC(),
		}
	}
	if len(rows) > 0 {
		out.Next = next(more, rows[len(rows)-1].ID)
	}
	return out, nil
}
