package intake

import (
	"context"

	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/registry"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
)

func suspensionCancel(e ordering.OrderCancelled) bool {
	return e.SuspensionEventID != nil &&
		(e.ReasonCode == ordering.CancelReasonStoreSuspended || e.ReasonCode == ordering.CancelReasonCheckoutGroupCancelled)
}

func paymentTimeoutCancel(e ordering.OrderCancelled) bool {
	return e.ReasonCode == ordering.CancelReasonPaymentTimeout ||
		(e.ReasonCode == ordering.CancelReasonCheckoutGroupCancelled && e.SuspensionEventID == nil && !e.StoreTerminated)
}

func (s *Service) OnCheckoutPaid(ctx context.Context, e ordering.CheckoutPaid) error {
	return s.Accept(ctx, "order_paid_buyer", registry.OrderGroupParams{
		BuyerID: e.BuyerID, CheckoutID: &e.CheckoutID, OrderNos: e.OrderNos, OccurredAt: e.PaidAt,
	})
}

func (s *Service) OnOrderPaidBuyer(ctx context.Context, e ordering.OrderPaid) error {
	if e.CheckoutID != nil {
		return nil
	}
	return s.Accept(ctx, "order_paid_buyer", registry.OrderGroupParams{
		BuyerID: e.BuyerID, OrderID: e.OrderID, OrderNos: []string{e.OrderNo}, OccurredAt: e.PaidAt,
	})
}

func (s *Service) OnOrderPaidSeller(ctx context.Context, e ordering.OrderPaid) error {
	return s.Accept(ctx, "order_new_seller", registry.OrderParams{
		StoreID: e.StoreID, OrderID: e.OrderID, OrderNo: e.OrderNo, OccurredAt: e.PaidAt,
	})
}

func (s *Service) OnOrderPlacedBuyer(ctx context.Context, e ordering.OrderPlaced) error {
	if e.Status != ordering.StatusPaid || e.CheckoutID != nil {
		return nil
	}
	return s.Accept(ctx, "order_paid_buyer", registry.OrderGroupParams{
		BuyerID: e.BuyerID, OrderID: e.OrderID, OrderNos: []string{e.OrderNo}, OccurredAt: e.PlacedAt,
	})
}

func (s *Service) OnOrderPlacedSeller(ctx context.Context, e ordering.OrderPlaced) error {
	if e.Status != ordering.StatusPaid {
		return nil
	}
	return s.Accept(ctx, "order_new_seller", registry.OrderParams{
		StoreID: e.StoreID, OrderID: e.OrderID, OrderNo: e.OrderNo, OccurredAt: e.PlacedAt,
	})
}

func (s *Service) OnOrderCancelledPaymentTimeout(ctx context.Context, e ordering.OrderCancelled) error {
	if !paymentTimeoutCancel(e) {
		return nil
	}
	return s.Accept(ctx, "order_payment_timeout_buyer", registry.OrderGroupParams{
		BuyerID: e.BuyerID, CheckoutID: e.CheckoutID, OrderID: e.OrderID, OrderNos: e.GroupOrderNos, OccurredAt: e.CancelledAt,
	})
}

func (s *Service) OnOrderCancelledStoreSuspended(ctx context.Context, e ordering.OrderCancelled) error {
	if !suspensionCancel(e) {
		return nil
	}
	return s.Accept(ctx, "order_store_suspended_buyer", registry.OrderStoreSuspendedParams{
		BuyerID: e.BuyerID, SuspensionEventID: *e.SuspensionEventID, OccurredAt: e.CancelledAt,
	})
}

func (s *Service) OnOrderCancelledStoreTerminated(ctx context.Context, e ordering.OrderCancelled) error {
	if e.ReasonCode != ordering.CancelReasonStoreTerminated {
		return nil
	}
	return s.Accept(ctx, "order_store_closed_buyer", registry.OrderStoreClosedParams{
		BuyerID: e.BuyerID, OrderID: e.OrderID, OrderNo: e.OrderNo, Refunded: e.RefundAmount > 0, OccurredAt: e.CancelledAt,
	})
}

func (s *Service) OnOrderCancelledHandlingOverdueBuyer(ctx context.Context, e ordering.OrderCancelled) error {
	if e.ReasonCode != ordering.CancelReasonHandlingOverdue {
		return nil
	}
	return s.Accept(ctx, "order_handling_overdue_buyer", registry.OrderParams{
		BuyerID: e.BuyerID, OrderID: e.OrderID, OrderNo: e.OrderNo, OccurredAt: e.CancelledAt,
	})
}

func (s *Service) OnOrderCancelledHandlingOverdueSeller(ctx context.Context, e ordering.OrderCancelled) error {
	if e.ReasonCode != ordering.CancelReasonHandlingOverdue {
		return nil
	}
	return s.Accept(ctx, "order_handling_overdue_seller", registry.OrderParams{
		StoreID: e.StoreID, OrderID: e.OrderID, OrderNo: e.OrderNo, OccurredAt: e.CancelledAt,
	})
}

func (s *Service) OnOrderCancelledByBuyer(ctx context.Context, e ordering.OrderCancelled) error {
	if e.Role != ordering.RoleBuyer || !e.Paid {
		return nil
	}
	return s.Accept(ctx, "order_cancelled_by_buyer_seller", registry.OrderParams{
		StoreID: e.StoreID, OrderID: e.OrderID, OrderNo: e.OrderNo, OccurredAt: e.CancelledAt,
	})
}

func (s *Service) OnOrderCancelledBySeller(ctx context.Context, e ordering.OrderCancelled) error {
	if e.Role != ordering.RoleSeller {
		return nil
	}
	return s.Accept(ctx, "order_cancelled_by_seller_buyer", registry.OrderSellerCancelledParams{
		BuyerID: e.BuyerID, OrderID: e.OrderID, OrderNo: e.OrderNo, Reason: e.Remark, RefundAmount: e.RefundAmount, OccurredAt: e.CancelledAt,
	})
}

func (s *Service) OnOrderCancelledByDelegate(ctx context.Context, e ordering.OrderCancelled) error {
	if e.Actor == nil {
		return nil
	}
	return s.Accept(ctx, "order_cancelled_by_delegate_seller", registry.OrderDelegateCancelledParams{
		StoreID: e.StoreID, OrderID: e.OrderID, OrderNo: e.OrderNo, Reason: e.Remark, Currency: e.Currency, RefundAmount: e.RefundAmount, OccurredAt: e.CancelledAt,
	})
}

func (s *Service) OnOrderShipped(ctx context.Context, e ordering.OrderShipped) error {
	return s.Accept(ctx, "order_shipped_buyer", registry.OrderShippedParams{
		BuyerID: e.BuyerID, OrderID: e.OrderID, OrderNo: e.OrderNo, Carrier: e.Carrier, TrackingNo: e.TrackingNo, OccurredAt: e.ShippedAt,
	})
}

func (s *Service) OnOrderHandlingDueSoon(ctx context.Context, e ordering.OrderHandlingDueSoon) error {
	return s.Accept(ctx, "order_handling_due_soon_seller", registry.OrderHandlingDueSoonParams{
		StoreID: e.StoreID, OrderID: e.OrderID, OrderNo: e.OrderNo, HandlingDueAt: e.HandlingDueAt, OccurredAt: e.WarnAt,
	})
}

func (s *Service) OnTransferSucceeded(ctx context.Context, e payment.TransferSucceeded) error {
	return s.Accept(ctx, "transfer_succeeded_seller", registry.TransferSucceededParams{
		StoreID: e.StoreID, TransferID: e.TransferID, OccurredAt: e.OccurredAt,
	})
}
