package fulfillment

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/lifecycle"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type CancelResult struct {
	OrderNo           string
	Status            model.Status
	CancelledAt       time.Time
	CancelledOrderNos []string
}

type SellerCancelInput struct {
	StoreID int64
	OrderNo string
	Remark  string
	Actor   *delegatedactor.Actor
}

type paidCancel struct {
	role      model.CancellationRole
	reason    model.CancellationReason
	remark    string
	overdueAt *time.Time
	at        time.Time
	actor     *delegatedactor.Actor

	stillWanted func(context.Context) (bool, error)
}

var errCancellationWithdrawn = errors.New("ordering: cancellation is no longer wanted")

func (s *Service) CancelTerminatedStoreOrders(ctx context.Context, storeID int64, stillWanted func(context.Context) (bool, error)) error {
	now := s.d.Now().UTC()
	var errs []error
	var after uuid.UUID
	for {
		ids, err := s.q(ctx).ListPaidStoreOrderIDs(ctx, store.ListPaidStoreOrderIDsParams{StoreID: storeID, AfterID: after, BatchSize: sweepBatchSize})
		if err != nil {
			return errors.Join(append(errs, err)...)
		}
		for _, id := range ids {
			raw, err := s.q(ctx).GetOrderForFulfillmentByID(ctx, id)
			if err != nil {
				errs = append(errs, fmt.Errorf("order %s: %w", id, err))
				continue
			}
			err = s.cancelPaid(ctx, order(raw), paidCancel{role: model.RoleSystem, reason: model.CancelReasonStoreTerminated, at: now, stillWanted: stillWanted})
			switch {
			case errors.Is(err, errCancellationWithdrawn):
				return errors.Join(errs...)
			case err != nil && !errors.Is(err, errStateChanged):
				errs = append(errs, fmt.Errorf("order %s: %w", id, err))
			}
		}
		if len(ids) < sweepBatchSize {
			return errors.Join(errs...)
		}
		after = ids[len(ids)-1]
	}
}

func (s *Service) CancelOrder(ctx context.Context, buyerID int64, orderNo string) (CancelResult, error) {
	orderNo = trimtext.Trim(orderNo)
	if buyerID <= 0 || orderNo == "" {
		return CancelResult{}, orderNotFound(ctx)
	}
	owned := func(o order) bool { return o.BuyerID == buyerID }
	o, err := s.ownedOrder(ctx, orderNo, owned)
	if err != nil {
		return CancelResult{}, err
	}
	switch model.Status(o.Status) {
	case model.StatusPendingPayment:
		err = s.d.Pending.CancelPendingByBuyer(ctx, o.CheckoutID, o.ID)
	case model.StatusPaid:
		if model.SourceKind(o.SourceKind) == model.SourceQuote {
			return CancelResult{}, apperr.FailedPrecondition("a paid quote order can only be cancelled by the seller").
				WithReason(apperr.ReasonQuoteOrderCancelBySellerOnly)
		}
		err = s.cancelPaid(ctx, o, paidCancel{role: model.RoleBuyer, reason: model.CancelReasonBuyerRequested, at: s.d.Now().UTC()})
	case model.StatusShipped, model.StatusCompleted, model.StatusCancelled:
	}
	if err != nil && !errors.Is(err, errStateChanged) {
		return CancelResult{}, err
	}
	return s.cancelledBy(ctx, orderNo, model.RoleBuyer, owned)
}

func (s *Service) CancelSellerOrder(ctx context.Context, in SellerCancelInput) (CancelResult, error) {
	orderNo := trimtext.Trim(in.OrderNo)
	if in.StoreID <= 0 || orderNo == "" {
		return CancelResult{}, orderNotFound(ctx)
	}
	remark := trimtext.Trim(in.Remark)
	if remark == "" {
		return CancelResult{}, apperr.InvalidInputOn([]string{"remark"}, "a cancellation reason is required").
			WithReason(apperr.ReasonCancelReasonRequired)
	}
	if utf8.RuneCountInString(remark) > model.MaxCancelSellerOrderRequestRemarkRunes {
		return CancelResult{}, apperr.InvalidInputOn([]string{"remark"}, "%s", text.OrderingCancelReasonTooLong(uitext.LocaleFrom(ctx), text.OrderingCancelReasonTooLongArgs{Max: model.MaxCancelSellerOrderRequestRemarkRunes}))
	}
	owned := func(o order) bool { return o.StoreID == in.StoreID }
	o, err := s.ownedOrder(ctx, orderNo, owned)
	if err != nil {
		return CancelResult{}, err
	}
	if model.Status(o.Status) != model.StatusPaid {
		return CancelResult{}, statusInvalid()
	}
	at := s.d.Now().UTC()
	err = s.cancelPaid(ctx, o, paidCancel{role: model.RoleSeller, reason: model.CancelReasonSellerCancelled, remark: remark, at: at, actor: in.Actor})
	if errors.Is(err, errStateChanged) {
		return CancelResult{}, statusInvalid()
	}
	if err != nil {
		return CancelResult{}, err
	}
	return s.cancelledBy(ctx, orderNo, model.RoleSeller, owned)
}

func (s *Service) ownedOrder(ctx context.Context, orderNo string, owned func(order) bool) (order, error) {
	raw, err := s.q(ctx).GetOrderForFulfillmentByOrderNo(ctx, orderNo)
	if errors.Is(err, pgx.ErrNoRows) {
		return order{}, orderNotFound(ctx)
	}
	if err != nil {
		return order{}, err
	}
	o := order(raw)
	if !owned(o) {
		return order{}, orderNotFound(ctx)
	}
	return o, nil
}

func (s *Service) cancelledBy(ctx context.Context, orderNo string, role model.CancellationRole, owned func(order) bool) (CancelResult, error) {
	o, err := s.ownedOrder(ctx, orderNo, owned)
	if err != nil {
		return CancelResult{}, err
	}
	if model.Status(o.Status) != model.StatusCancelled {
		return CancelResult{}, statusInvalid()
	}
	c, err := s.q(ctx).GetOrderCancellation(ctx, o.ID)
	if err != nil {
		return CancelResult{}, err
	}
	if model.CancellationRole(c.Role) != role {
		return CancelResult{}, statusInvalid()
	}
	out := CancelResult{OrderNo: o.OrderNo, Status: model.StatusCancelled, CancelledAt: c.CreatedAt.UTC(), CancelledOrderNos: []string{o.OrderNo}}
	if role != model.RoleBuyer || o.CheckoutID == nil {
		return out, nil
	}
	pending, err := s.q(ctx).ListBuyerCancelledPendingOrderNos(ctx, o.CheckoutID)
	if err != nil {
		return CancelResult{}, err
	}
	if slices.Contains(pending, o.OrderNo) {
		out.CancelledOrderNos = pending
	}
	return out, nil
}

func (s *Service) cancelPaid(ctx context.Context, o order, c paidCancel) error {
	var stock []catalog.StockItem
	if model.SourceKind(o.SourceKind) == model.SourceCatalog && o.CheckoutID != nil {
		rows, err := s.q(ctx).ListCatalogItemsByOrderIDs(ctx, []uuid.UUID{o.ID})
		if err != nil {
			return err
		}
		for _, r := range rows {
			if r.SkuID == nil {
				continue
			}
			stock = append(stock, catalog.StockItem{SkuID: *r.SkuID, Quantity: r.Quantity})
		}
	}
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		if c.stillWanted != nil {
			wanted, err := c.stillWanted(ctx)
			if err != nil {
				return err
			}
			if !wanted {
				return errCancellationWithdrawn
			}
		}
		if len(stock) > 0 {
			deductKey := fmt.Sprintf("checkout:%s:store:%d", *o.CheckoutID, o.StoreID)
			if err := s.d.Catalog.RestoreStock(ctx, "cancel:"+o.ID.String(), deductKey, stock); err != nil {
				return err
			}
		}
		if o.VoucherID != nil {
			if _, err := s.d.Coupon.Release(ctx, o.OrderNo); err != nil {
				return err
			}
		}
		q := s.q(ctx)
		n, err := q.CancelPaidOrder(ctx, store.CancelPaidOrderParams{ID: o.ID, CancelledAt: &c.at, OverdueAt: c.overdueAt})
		if err != nil {
			return err
		}
		if n != 1 {
			return errStateChanged
		}
		cancellationID := s.d.NewID()
		reasonCode := string(c.reason)
		if err := q.InsertCancellation(ctx, store.InsertCancellationParams{
			ID:         cancellationID,
			OrderID:    o.ID,
			Role:       string(c.role),
			ReasonCode: &reasonCode,
			Remark:     optional(c.remark),
			CreatedAt:  c.at,
		}); err != nil {
			return err
		}
		if err := delegatedactor.Publish(ctx, s.d.Events, model.OrderCancelled{
			OrderID:      o.ID,
			OrderNo:      o.OrderNo,
			CheckoutID:   o.CheckoutID,
			BuyerID:      o.BuyerID,
			StoreID:      o.StoreID,
			Role:         c.role,
			ReasonCode:   c.reason,
			CancelledAt:  c.at,
			Paid:         true,
			Remark:       c.remark,
			Currency:     o.Currency,
			RefundAmount: max(o.PayableAmount, 0),

			GroupOrderNos: []string{o.OrderNo},
			Actor:         c.actor,
		}, c.actor); err != nil {
			return err
		}
		if err := s.d.Workspace.SellerOrdersChanged(ctx, o.StoreID); err != nil {
			return err
		}
		if o.PayableAmount <= 0 {
			return nil
		}
		args := lifecycle.SubmitRefundArgs{
			OrderNo:    o.OrderNo,
			Amount:     o.PayableAmount,
			RequestKey: cancelRefundKey(cancellationID),
		}
		opts := args.InsertOpts()
		return s.d.Jobs.Enqueue(ctx, args, &opts)
	})
}

func optional(v string) *string {
	if v == "" {
		return nil
	}
	return &v
}
