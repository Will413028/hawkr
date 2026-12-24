package charge

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

const disputeAuditTarget = "payment_dispute"

func (s *Service) ListDisputes(ctx context.Context, f model.DisputeFilter, after *model.RecordCursor, size int32) (model.DisputeRecordPage, error) {
	size, start, err := pageWindow(size, after, f.OrderNo)
	if err != nil {
		return model.DisputeRecordPage{}, err
	}
	var out model.DisputeRecordPage
	err = s.d.DB.InReadSnapshot(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		rows, err := q.AdminListDisputes(ctx, store.AdminListDisputesParams{OrderNo: f.OrderNo, NeedsAssignmentOnly: f.NeedsAssignmentOnly, AfterID: start, MaxRows: size + 1})
		if err != nil {
			return fmt.Errorf("charge：列出爭議：%w", err)
		}
		more := len(rows) > int(size)
		if more {
			rows = rows[:size]
		}
		out = model.DisputeRecordPage{Records: make([]model.DisputeRecord, len(rows))}
		ids := make([]uuid.UUID, len(rows))
		index := make(map[uuid.UUID]int, len(rows))
		for i, r := range rows {
			ids[i], index[r.ID] = r.ID, i
			out.Records[i] = model.DisputeRecord{
				ID: r.ID, PaymentID: r.PaymentID, ExternalDisputeID: r.ExternalDisputeID, Status: r.Status,
				OpenedAt: r.OpenedAt, ClosedAt: r.ClosedAt, Amount: r.Amount, Currency: derefString(r.Currency),
				Debited: r.SettlementDebited, SettlementCurrency: derefString(r.SettlementCurrency),
				PlatformAbsorbedAt: r.PlatformAbsorbedAt, Allocation: model.DisputeAllocation(derefString(r.Allocation)), DebitUnreadable: r.DebitUnreadable, Superseded: !r.Effective, NeedsAssignment: r.NeedsAssignment,
			}
		}
		if len(rows) == 0 {
			return nil
		}
		out.Next = next(more, rows[len(rows)-1].ID)
		orders, err := q.AdminDisputeOrders(ctx, ids)
		if err != nil {
			return fmt.Errorf("charge：列出爭議的訂單：%w", err)
		}
		for _, o := range orders {
			rec := &out.Records[index[o.DisputeID]]
			rec.Orders = append(rec.Orders, model.DisputeOrder{
				PaymentOrderID: o.PaymentOrderID, OrderNo: o.OrderNo, StoreID: o.StoreID, OrderAmount: o.OrderAmount,
				Allocated: o.Allocated, Weight: o.Weight, Debited: o.SettlementAmount, AssignedBy: o.AssignedBy, Deduction: o.Deduction,
			})
		}
		return nil
	})
	if err != nil {
		return model.DisputeRecordPage{}, err
	}
	return out, nil
}

func (s *Service) AssignDispute(ctx context.Context, actor adminActor, disputeID, paymentOrderID uuid.UUID, reason string) error {
	reason, err := closureText(reason, "Reason", "理由必填，且不得超過 255 個字元")
	if err != nil {
		return err
	}
	return s.changeDispute(ctx, actor, disputeID, func(ctx context.Context, q *store.Queries, pay store.PaymentPayment, d store.PaymentDispute) (map[string]any, error) {
		orders, err := q.PaymentOrdersOfPayment(ctx, pay.ID)
		if err != nil {
			return nil, err
		}
		var picked *store.PaymentPaymentOrder
		for i := range orders {
			if orders[i].ID == paymentOrderID {
				picked = &orders[i]
			}
		}
		if picked == nil {
			return nil, apperr.FailedPrecondition("這張訂單不屬於這筆爭議的付款")
		}
		effective, err := q.DisputeIntentIsEffective(ctx, store.DisputeIntentIsEffectiveParams{PaymentID: pay.ID, ExternalPaymentID: d.ExternalPaymentID})
		if err != nil {
			return nil, err
		}
		if !effective {
			return nil, apperr.FailedPrecondition("這個爭議屬於已被取代的付款，不向賣家扣款")
		}
		rows, err := q.DisputeOrderRows(ctx, d.ID)
		if err != nil {
			return nil, err
		}
		if len(orders) == 1 {
			return nil, apperr.FailedPrecondition("單一訂單的付款不需要指定訂單")
		}
		if d.Allocation == nil {
			return nil, apperr.FailedPrecondition("這個爭議還沒有扣款，不能指定訂單")
		}
		if len(rows) == 1 && rows[0].PaymentOrderID == picked.ID && rows[0].AssignedBy != nil {
			return nil, apperr.FailedPrecondition("這個爭議已經指定給這張訂單")
		}
		previous := make([]string, len(rows))
		for i, r := range rows {
			previous[i] = r.PaymentOrderID.String()
		}
		detail := map[string]any{"order_no": picked.OrderNo, "reason": reason, "previous_allocation": *d.Allocation, "previous_payment_order_ids": previous}
		if err := q.DeleteDisputeOrders(ctx, d.ID); err != nil {
			return nil, err
		}
		if err := q.SetDisputeAllocation(ctx, store.SetDisputeAllocationParams{ID: d.ID, Allocation: string(model.DisputeAllocationManual)}); err != nil {
			return nil, err
		}
		return detail, putDisputeShares(ctx, q, d, []disputeShare{{orderID: picked.ID, weight: picked.Amount, assignedBy: &actor.AdminID}})
	})
}

func (s *Service) SetDisputeAbsorbed(ctx context.Context, actor adminActor, disputeID uuid.UUID, absorbed bool, reason string) error {
	reason, err := closureText(reason, "Reason", "理由必填，且不得超過 255 個字元")
	if err != nil {
		return err
	}
	return s.changeDispute(ctx, actor, disputeID, func(ctx context.Context, q *store.Queries, _ store.PaymentPayment, d store.PaymentDispute) (map[string]any, error) {
		if (d.PlatformAbsorbedAt != nil) == absorbed {
			return nil, apperr.FailedPrecondition("爭議已經是這個承擔方式")
		}
		params := store.SetDisputeAbsorbedParams{ID: d.ID}
		if absorbed {
			now := s.d.Now().UTC()
			params.AbsorbedAt = &now
		}
		return map[string]any{"platform_absorbed": absorbed, "reason": reason}, q.SetDisputeAbsorbed(ctx, params)
	})
}

type disputeChange func(ctx context.Context, q *store.Queries, pay store.PaymentPayment, d store.PaymentDispute) (map[string]any, error)

func (s *Service) changeDispute(ctx context.Context, actor adminActor, disputeID uuid.UUID, change disputeChange) error {
	if _, ok := db.TxFrom(ctx); ok {
		return errInTransaction
	}
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		found, err := q.DisputeByID(ctx, disputeID)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound("找不到這筆爭議")
		}
		if err != nil {
			return err
		}
		pay, err := q.LockPayment(ctx, found.PaymentID)
		if err != nil {
			return err
		}
		d, err := q.DisputeByID(ctx, disputeID)
		if err != nil {
			return err
		}
		detail, err := change(ctx, q, pay, d)
		if err != nil {
			return err
		}
		if err := s.requestSettleOfPayment(ctx, q, pay.ID); err != nil {
			return err
		}
		return s.recordAudit(ctx, actor, disputeAuditTarget, d.ID.String(), detail)
	})
}
