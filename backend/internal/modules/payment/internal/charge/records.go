package charge

import (
	"context"
	"fmt"
	"slices"
	"time"

	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/pagination"
)

var maxCursor = uuid.MustParse("ffffffff-ffff-ffff-ffff-ffffffffffff")

func pageWindow[I interface {
	comparable
	UUID() uuid.UUID
}](size int32, after *model.RecordCursor[I], orderNo string) (int32, uuid.UUID, error) {
	size, err := pagination.PageSize(size, model.DefaultRecordPageSize, model.MaxRecordPageSize)
	if err != nil {
		return 0, uuid.UUID{}, err
	}
	if len(orderNo) > 64 {
		return 0, uuid.UUID{}, apperr.ForUser(apperr.KindInvalidInput, text.PaymentAdminOrderNoLength()).On("OrderNo")
	}
	start := maxCursor
	if after != nil {
		start = after.ID.UUID()
	}
	return size, start, nil
}

func next[I comparable](more bool, lastID I) *model.RecordCursor[I] {
	if !more {
		return nil
	}
	return &model.RecordCursor[I]{ID: lastID}
}

func (s *Service) ListPayments(ctx context.Context, f model.PaymentFilter, after *model.RecordCursor[ids.PaymentID], size int32) (model.PaymentRecordPage, error) {
	if f.Status != "" && !slices.Contains(model.PaymentStatusValues(), f.Status) {
		return model.PaymentRecordPage{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "invalid payment status").On("Status")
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
	paymentIDs := make([]ids.PaymentID, len(rows))
	for i, r := range rows {
		paymentIDs[i] = r.ID
	}
	orderRows, err := store.New(s.d.DB.Conn(ctx)).AdminPaymentOrders(ctx, ids.UUIDs(paymentIDs))
	if err != nil {
		return model.PaymentRecordPage{}, fmt.Errorf("charge：列出付款的訂單應收：%w", err)
	}
	ordersOf := make(map[ids.PaymentID][]store.PaymentPaymentOrder, len(rows))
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

func (s *Service) ListMovements(ctx context.Context, f model.MovementFilter, after *model.RecordCursor[ids.MovementID], size int32) (model.MovementRecordPage, error) {
	if f.Status != "" && !slices.Contains(model.MovementStatusValues(), f.Status) {
		return model.MovementRecordPage{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "invalid movement status").On("Status")
	}
	if f.Kind != "" && !slices.Contains(model.MovementKindValues(), f.Kind) {
		return model.MovementRecordPage{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "invalid movement kind").On("Kind")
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

func toMovement(m store.PaymentMovement, storeID ids.StoreID) model.Movement {
	return model.Movement{
		ID: m.ID, PaymentOrderID: m.PaymentOrderID, StoreID: storeID, Kind: model.MovementKind(m.Kind), TargetMovementID: m.TargetMovementID, Amount: m.Amount, Currency: m.Currency,
		Status: model.MovementStatus(m.Status), FailureReason: derefString(m.FailureReason), ProviderErrorCode: derefString(m.ProviderErrorCode), CreatedAt: m.CreatedAt,
	}
}

func (s *Service) ListBlockedSettlements(ctx context.Context, f model.BlockedSettlementFilter, after *model.BlockedCursor, size int32) (model.BlockedSettlementPage, error) {
	if f.Reason != "" && !slices.Contains(model.SettleBlockedReasonValues(), f.Reason) {
		return model.BlockedSettlementPage{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "invalid blocked reason").On("Reason")
	}
	if len(f.OrderNo) > 64 {
		return model.BlockedSettlementPage{}, apperr.ForUser(apperr.KindInvalidInput, text.PaymentAdminOrderNoLength()).On("OrderNo")
	}
	size, err := pagination.PageSize(size, model.DefaultRecordPageSize, model.MaxRecordPageSize)
	if err != nil {
		return model.BlockedSettlementPage{}, err
	}
	params := store.AdminListBlockedSettlementsParams{
		WaitingBefore: s.d.Now().UTC().Add(-WaitingListAfter), Reason: string(f.Reason), OrderNo: f.OrderNo, MaxRows: size + 1,
	}
	if after != nil {
		params.AfterBlockedAt, params.AfterID = after.BlockedAt, after.ID.UUID()
	}
	q := store.New(s.d.DB.Conn(ctx))
	rows, err := q.AdminListBlockedSettlements(ctx, params)
	if err != nil {
		return model.BlockedSettlementPage{}, fmt.Errorf("charge：列出待補或待收回的訂單：%w", err)
	}
	more := len(rows) > int(size)
	if more {
		rows = rows[:size]
	}
	orderIDs := make([]ids.PaymentOrderID, len(rows))
	for i, r := range rows {
		orderIDs[i] = r.ID
	}
	refused, err := q.LastRefusedMovements(ctx, ids.UUIDs(orderIDs))
	if err != nil {
		return model.BlockedSettlementPage{}, fmt.Errorf("charge：讀最近一次被拒的移動：%w", err)
	}
	refusedOf := make(map[ids.PaymentOrderID]store.PaymentMovement, len(refused))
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

func derefTime(t *time.Time) time.Time {
	if t == nil {
		return time.Time{}
	}
	return *t
}

func (s *Service) ListRefunds(ctx context.Context, f model.RefundFilter, after *model.RecordCursor[ids.RefundID], size int32) (model.RefundRecordPage, error) {
	if f.Status != "" && !slices.Contains(model.RefundStatusValues(), f.Status) {
		return model.RefundRecordPage{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "invalid refund status").On("Status")
	}
	size, start, err := pageWindow(size, after, f.OrderNo)
	if err != nil {
		return model.RefundRecordPage{}, err
	}
	var rows []store.AdminListRefundsRow
	var more bool
	attempts := make(map[ids.RefundID]ids.RefundAttemptID)
	err = s.d.DB.InReadSnapshot(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		var err error
		rows, err = q.AdminListRefunds(ctx, store.AdminListRefundsParams{Status: string(f.Status), OrderNo: f.OrderNo, AnomalyOnly: f.AnomalyOnly, AfterID: start, MaxRows: size + 1})
		if err != nil {
			return fmt.Errorf("charge：列出退款：%w", err)
		}
		if more = len(rows) > int(size); more {
			rows = rows[:size]
		}
		refundIDs := make([]ids.RefundID, len(rows))
		for i, r := range rows {
			refundIDs[i] = r.ID
		}
		current, err := q.AdminCurrentRefundAttempts(ctx, ids.UUIDs(refundIDs))
		if err != nil {
			return fmt.Errorf("charge：讀退款目前的嘗試：%w", err)
		}
		for _, c := range current {
			attempts[c.RefundID] = c.AttemptID
		}
		return nil
	})
	if err != nil {
		return model.RefundRecordPage{}, err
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
		rec.CurrentAttemptID = attempts[r.ID]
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

func (s *Service) ListRefundDuplicates(ctx context.Context, orderNo string, after *model.RecordCursor[ids.RefundDuplicateID], size int32) (model.RefundDuplicatePage, error) {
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
