package intake

import (
	"context"

	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/registry"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
)

func sellerAfterSale(e ordering.AfterSaleFacts) registry.AfterSaleParams {
	return registry.AfterSaleParams{
		StoreID: e.StoreID, AfterSaleID: e.AfterSaleID, OrderID: e.OrderID, OrderNo: e.OrderNo,
		Currency: e.Currency, Amount: e.Amount, Reason: e.Reason, DueAt: e.DueAt, Auto: e.Auto, OccurredAt: e.At,
	}
}

func buyerAfterSale(e ordering.AfterSaleFacts) registry.AfterSaleParams {
	return registry.AfterSaleParams{
		BuyerID: e.BuyerID, AfterSaleID: e.AfterSaleID, OrderID: e.OrderID, OrderNo: e.OrderNo,
		Currency: e.Currency, Amount: e.Amount, Reason: e.Reason, DueAt: e.DueAt, Auto: e.Auto, OccurredAt: e.At,
	}
}

func (s *Service) OnReturnRequestOpened(ctx context.Context, e ordering.ReturnRequestOpened) error {
	return s.Accept(ctx, "return_requested_seller", sellerAfterSale(e.AfterSaleFacts))
}

func (s *Service) OnNotReceivedOpened(ctx context.Context, e ordering.NotReceivedOpened) error {
	return s.Accept(ctx, "not_received_reported_seller", sellerAfterSale(e.AfterSaleFacts))
}

func (s *Service) OnAfterSaleWithdrawn(ctx context.Context, e ordering.AfterSaleWithdrawn) error {
	p := sellerAfterSale(e.AfterSaleFacts)
	p.Kind = e.Type
	return s.Accept(ctx, "after_sale_withdrawn_seller", p)
}

func (s *Service) OnReturnShipped(ctx context.Context, e ordering.ReturnShipped) error {
	return s.Accept(ctx, "return_shipped_seller", sellerAfterSale(e.AfterSaleFacts))
}

func (s *Service) OnReturnApprovedBuyer(ctx context.Context, e ordering.ReturnRequestApproved) error {
	p := buyerAfterSale(e.AfterSaleFacts)
	p.HasLabel = e.HasReturnLabel
	return s.Accept(ctx, "return_approved_buyer", p)
}

func (s *Service) OnReturnApprovedSeller(ctx context.Context, e ordering.ReturnRequestApproved) error {
	if !e.Auto {
		return nil
	}
	return s.Accept(ctx, "return_auto_approved_seller", sellerAfterSale(e.AfterSaleFacts))
}

func (s *Service) OnReturnRejected(ctx context.Context, e ordering.ReturnRequestRejected) error {
	return s.Accept(ctx, "return_rejected_buyer", buyerAfterSale(e.AfterSaleFacts))
}

func (s *Service) OnReturnRefundedBuyer(ctx context.Context, e ordering.ReturnReceiptConfirmed) error {
	p := buyerAfterSale(e.AfterSaleFacts)
	p.ShippedBack = e.ShippedBack
	return s.Accept(ctx, "return_refunded_buyer", p)
}

func (s *Service) OnReturnRefundedSeller(ctx context.Context, e ordering.ReturnReceiptConfirmed) error {
	if !e.Auto {
		return nil
	}
	p := sellerAfterSale(e.AfterSaleFacts)
	p.ShippedBack = e.ShippedBack
	return s.Accept(ctx, "return_auto_refunded_seller", p)
}

func (s *Service) OnReturnLapsedBuyer(ctx context.Context, e ordering.ReturnRequestLapsed) error {
	return s.Accept(ctx, "return_lapsed_buyer", buyerAfterSale(e.AfterSaleFacts))
}

func (s *Service) OnReturnLapsedSeller(ctx context.Context, e ordering.ReturnRequestLapsed) error {
	return s.Accept(ctx, "return_lapsed_seller", sellerAfterSale(e.AfterSaleFacts))
}

func (s *Service) OnReturnConfirmationDelayed(ctx context.Context, e ordering.ReturnConfirmationDelayed) error {
	return s.Accept(ctx, "return_confirmation_delayed_buyer", buyerAfterSale(e.AfterSaleFacts))
}

func (s *Service) OnNotReceivedApprovedBuyer(ctx context.Context, e ordering.NotReceivedReportApproved) error {
	return s.Accept(ctx, "not_received_approved_buyer", buyerAfterSale(e.AfterSaleFacts))
}

func (s *Service) OnNotReceivedApprovedSeller(ctx context.Context, e ordering.NotReceivedReportApproved) error {
	if !e.Auto {
		return nil
	}
	return s.Accept(ctx, "not_received_auto_approved_seller", sellerAfterSale(e.AfterSaleFacts))
}

func (s *Service) OnNotReceivedRejected(ctx context.Context, e ordering.NotReceivedReportRejected) error {
	return s.Accept(ctx, "not_received_rejected_buyer", buyerAfterSale(e.AfterSaleFacts))
}

func (s *Service) OnSellerRefundIssued(ctx context.Context, e ordering.SellerRefundIssued) error {
	return s.Accept(ctx, "seller_refund_buyer", buyerAfterSale(e.AfterSaleFacts))
}

func (s *Service) OnSellerRefundIssuedByDelegate(ctx context.Context, e ordering.SellerRefundIssued) error {
	if e.Actor == nil {
		return nil
	}
	return s.Accept(ctx, "order_refunded_by_delegate_seller", sellerAfterSale(e.AfterSaleFacts))
}
