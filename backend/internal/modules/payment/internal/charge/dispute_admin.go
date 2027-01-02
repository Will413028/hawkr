package charge

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

const disputeAuditTarget = "payment_dispute"

func (s *Service) ListDisputes(ctx context.Context, f model.DisputeFilter, after *model.RecordCursor[ids.DisputeID], size int32) (model.DisputeRecordPage, error) {
	size, start, err := pageWindow(size, after, f.OrderNo)
	if err != nil {
		return model.DisputeRecordPage{}, err
	}
	var out model.DisputeRecordPage
	err = s.d.DB.InReadSnapshot(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		rows, err := q.AdminListDisputes(ctx, store.AdminListDisputesParams{OrderNo: f.OrderNo, NeedsAssignmentOnly: f.NeedsAssignmentOnly, DisputeID: ids.UUIDPtr(f.DisputeID), AfterID: start, MaxRows: size + 1})
		if err != nil {
			return fmt.Errorf("charge：列出爭議：%w", err)
		}
		more := len(rows) > int(size)
		if more {
			rows = rows[:size]
		}
		out = model.DisputeRecordPage{Records: make([]model.DisputeRecord, len(rows))}
		disputeIDs := make([]ids.DisputeID, len(rows))
		index := make(map[ids.DisputeID]int, len(rows))
		for i, r := range rows {
			disputeIDs[i], index[r.ID] = r.ID, i
			out.Records[i] = model.DisputeRecord{
				ID: r.ID, PaymentID: r.PaymentID, ExternalDisputeID: r.ExternalDisputeID, Status: r.Status, Outcome: model.DisputeOutcome(r.Outcome),
				OpenedAt: r.OpenedAt, ClosedAt: r.ClosedAt, Amount: r.Amount, Currency: derefString(r.Currency),
				Debited: r.SettlementDebited, SettlementCurrency: derefString(r.SettlementCurrency),
				PlatformAbsorbedAt: r.PlatformAbsorbedAt, Allocation: model.DisputeAllocation(derefString(r.Allocation)), DebitUnreadable: r.DebitUnreadableSince != nil, DebitBlocked: r.DebitBlocked, Superseded: !r.Effective, NeedsAssignment: r.NeedsAssignment,
			}
		}
		if len(rows) == 0 {
			return nil
		}
		out.Next = next(more, rows[len(rows)-1].ID)
		orders, err := q.AdminDisputeOrders(ctx, ids.UUIDs(disputeIDs))
		if err != nil {
			return fmt.Errorf("charge：列出爭議的訂單：%w", err)
		}
		for _, o := range orders {
			rec := &out.Records[index[o.DisputeID]]
			rec.Orders = append(rec.Orders, model.DisputeOrder{
				PaymentOrderID: o.PaymentOrderID, OrderNo: o.OrderNo, StoreID: o.StoreID, OrderAmount: o.OrderAmount, Currency: o.Currency,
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

func (s *Service) AssignDispute(ctx context.Context, actor adminActor, disputeID ids.DisputeID, paymentOrderID ids.PaymentOrderID, reason string) error {
	reason, err := closureText(reason, "Reason", text.PaymentReasonInvalid(text.PaymentReasonInvalidArgs{Max: closureTextMax}))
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
			return nil, apperr.ForUser(apperr.KindFailedPrecondition, text.PaymentOrderNotInDispute())
		}
		state, err := q.DisputeState(ctx, d.ID)
		if err != nil {
			return nil, err
		}
		if !state.Effective {
			return nil, apperr.ForUser(apperr.KindFailedPrecondition, text.PaymentDisputeSuperseded())
		}
		rows, err := q.DisputeOrderRows(ctx, d.ID)
		if err != nil {
			return nil, err
		}
		if len(orders) == 1 {
			return nil, apperr.ForUser(apperr.KindFailedPrecondition, text.PaymentSingleOrderDispute())
		}
		if d.Allocation == nil {
			return nil, apperr.ForUser(apperr.KindFailedPrecondition, text.PaymentDisputeNotDebited())
		}
		if *d.Allocation == string(model.DisputeAllocationAuto) {
			return nil, apperr.ForUser(apperr.KindFailedPrecondition, text.PaymentDisputeAlreadyAllocated())
		}
		if len(rows) == 1 && rows[0].PaymentOrderID == picked.ID {
			return nil, apperr.ForUser(apperr.KindFailedPrecondition, text.PaymentDisputeAlreadyAssigned())
		}
		previous := make([]string, len(rows))
		for i, r := range rows {
			previous[i] = r.PaymentOrderID.String()
		}
		detail := map[string]any{"order_no": picked.OrderNo, "reason": reason, "previous_payment_order_ids": previous}
		if err := q.DeleteDisputeOrders(ctx, d.ID); err != nil {
			return nil, err
		}
		return detail, putDisputeShares(ctx, q, d, []disputeShare{{paymentOrderID: picked.ID, weight: picked.Amount, assignedBy: &actor.AdminID}})
	})
}

func (s *Service) SetDisputeAbsorbed(ctx context.Context, actor adminActor, disputeID ids.DisputeID, absorbed bool, reason string) error {
	reason, err := closureText(reason, "Reason", text.PaymentReasonInvalid(text.PaymentReasonInvalidArgs{Max: closureTextMax}))
	if err != nil {
		return err
	}
	return s.changeDispute(ctx, actor, disputeID, func(ctx context.Context, q *store.Queries, _ store.PaymentPayment, d store.PaymentDispute) (map[string]any, error) {
		if (d.PlatformAbsorbedAt != nil) == absorbed {
			return nil, apperr.ForUser(apperr.KindFailedPrecondition, text.PaymentDisputeSameAbsorber())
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

func (s *Service) changeDispute(ctx context.Context, actor adminActor, disputeID ids.DisputeID, change disputeChange) error {
	if _, ok := db.TxFrom(ctx); ok {
		return errInTransaction
	}
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		found, err := q.DisputeByID(ctx, disputeID)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.ForUser(apperr.KindNotFound, text.PaymentDisputeNotFound())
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
		if err := s.moneyChanged(ctx, q, pay.ID); err != nil {
			return err
		}
		return s.recordAudit(ctx, actor, disputeAuditTarget, d.ID.String(), detail)
	})
}
