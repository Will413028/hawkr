package checkout

import (
	"context"
	"errors"
	"fmt"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func (s *Service) CreateFromAcceptance(ctx context.Context, in model.AcceptanceOrderInput) (model.AcceptanceOrderResult, error) {
	var zero model.AcceptanceOrderResult
	if _, ok := db.TxFrom(ctx); !ok {
		return zero, errors.New("ordering：CreateFromAcceptance 必須在呼叫端的 transaction 內呼叫")
	}
	payable := in.GoodsAmount + in.ShippingAmount
	if payable != in.DealPrice {
		return zero, fmt.Errorf("ordering：接受單 %s 的成交價 %d 不等於貨款加運費 %d", in.AcceptanceID, in.DealPrice, payable)
	}
	now := in.AcceptedAt.UTC()
	paymentDueAt := now.Add(model.PaymentWindow)
	cal, err := s.d.Calendar.Load(ctx)
	if err != nil {
		return zero, err
	}
	if !calendarCovers(cal, paymentDueAt, int(in.HandlingDays), 0) {
		return zero, apperr.DeveloperOnly(apperr.KindFailedPrecondition, "calendar does not cover payment deadline plus handling days").WithReason(apperr.ReasonCheckoutCalendarNotCovered)
	}
	status, paidAt, handlingDueAt, err := initialState(cal, now, payable, in.HandlingDays)
	if err != nil {
		return zero, err
	}
	orderID := ids.New[ids.OrderID](s.d.NewID)
	acceptanceID := in.AcceptanceID
	dest := in.Recipient.Destination
	addressLine1, addressLine2 := in.Recipient.AddressLines()
	orderNos, err := s.repo.InsertOrdersWithNos(ctx, 1, func(ctx context.Context, candidateNos []string) error {
		return s.repo.InsertOrder(ctx, store.InsertOrderParams{
			ID:                 orderID,
			SourceKind:         string(model.SourceQuote),
			QuoteAcceptanceID:  &acceptanceID,
			OrderNo:            candidateNos[0],
			BuyerID:            in.BuyerID,
			StoreID:            in.StoreID,
			Status:             string(status),
			Currency:           in.Currency,
			ItemsSubtotal:      in.GoodsAmount,
			ShippingFee:        in.ShippingAmount,
			PayableAmount:      payable,
			ReceiverName:       in.Recipient.ReceiverName,
			ReceiverPhone:      in.Recipient.ReceiverPhone,
			RegionCode:         dest.RegionCode,
			PostalCode:         dest.PostalCode,
			AdministrativeArea: dest.AdministrativeArea,
			Locality:           dest.Locality,
			AddressLine1:       addressLine1,
			AddressLine2:       addressLine2,
			HandlingDays:       in.HandlingDays,
			PlacedAt:           now,
			PaymentDueAt:       paymentDueAt,
			PaidAt:             paidAt,
			HandlingDueAt:      handlingDueAt,
		})
	})
	if err != nil {
		return zero, err
	}
	orderNo := orderNos[0]
	var unit *string
	if in.Unit != "" {
		unit = &in.Unit
	}
	if err := s.repo.InsertOrderItem(ctx, store.InsertOrderItemParams{
		ID:           ids.New[ids.OrderItemID](s.d.NewID),
		OrderID:      orderID,
		ProductTitle: in.ProductTitle,
		Quantity:     in.Quantity,
		Unit:         unit,
		LineTotal:    in.GoodsAmount,
	}); err != nil {
		return zero, err
	}
	if err := s.repo.PublishOrderPlaced(ctx, model.OrderPlaced{
		OrderID:       orderID,
		OrderNo:       orderNo,
		BuyerID:       in.BuyerID,
		StoreID:       in.StoreID,
		Status:        status,
		Currency:      in.Currency,
		PayableAmount: payable,
		PlacedAt:      now,
	}); err != nil {
		return zero, err
	}
	if status == model.StatusPaid {
		if err := s.repo.PublishSellerOrdersChanged(ctx, in.StoreID); err != nil {
			return zero, err
		}
	}
	return model.AcceptanceOrderResult{OrderNo: orderNo, PayableAmount: payable, PaymentDueAt: paymentDueAt}, nil
}
