package charge

import (
	"context"
	"fmt"
	"strings"

	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func (s *Service) OrderEarnings(ctx context.Context, storeID int64, orderNo string) (model.OrderEarnings, error) {
	orderNo = strings.TrimSpace(orderNo)
	if orderNo == "" {
		return model.OrderEarnings{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "the order number is required").On("OrderNo")
	}
	var out model.OrderEarnings
	err := s.d.DB.InReadSnapshot(ctx, func(ctx context.Context) error {
		var err error
		out, err = s.orderEarnings(ctx, storeID, orderNo)
		return err
	})
	if err != nil {
		return model.OrderEarnings{}, err
	}
	return out, nil
}

func (s *Service) orderEarnings(ctx context.Context, storeID int64, orderNo string) (model.OrderEarnings, error) {
	found, err := store.New(s.d.DB.Conn(ctx)).SellerHasOrderPayment(ctx, store.SellerHasOrderPaymentParams{StoreID: storeID, OrderNo: orderNo})
	if err != nil {
		return model.OrderEarnings{}, fmt.Errorf("charge：讀訂單應收：%w", err)
	}
	if !found {
		return model.OrderEarnings{}, apperr.ForUser(apperr.KindNotFound, text.PaymentEarningsNotFound(uitext.LocaleFrom(ctx)))
	}
	out, err := s.withOutstanding(ctx, storeID, orderNo)
	if err != nil {
		return model.OrderEarnings{}, err
	}
	out.Disputes, err = s.sellerDisputes(ctx, storeID, orderNo)
	return out, err
}

func (s *Service) withOutstanding(ctx context.Context, storeID int64, orderNo string) (model.OrderEarnings, error) {
	q := store.New(s.d.DB.Conn(ctx))
	row, err := q.SellerOrderSettlement(ctx, store.SellerOrderSettlementParams{StoreID: storeID, OrderNo: orderNo})
	if err != nil {
		return model.OrderEarnings{}, fmt.Errorf("charge：讀訂單應收的撥款狀態：%w", err)
	}
	moved, err := q.MovedTotals(ctx, row.ID)
	if err != nil {
		return model.OrderEarnings{}, err
	}
	var out model.OrderEarnings
	if row.SettlementCurrency != nil {
		net := moved.Transferred - moved.Reversed + moved.External
		out = model.OrderEarnings{NetAmount: &net, Currency: *row.SettlementCurrency}
	}
	missing, err := q.OrderPaymentHasUnsettledRefund(ctx, row.PaymentID)
	if err != nil {
		return model.OrderEarnings{}, err
	}
	if row.SettlementNet == nil || missing {
		out.HoldReason = model.HoldProcessing
		return out, nil
	}
	refunds, err := q.RefundTotals(ctx, row.ID)
	if err != nil {
		return model.OrderEarnings{}, err
	}
	disputes, err := q.DisputeTotals(ctx, row.ID)
	if err != nil {
		return model.OrderEarnings{}, err
	}
	if disputes.AwaitingRecord {
		out.HoldReason = model.HoldProcessing
		return out, nil
	}
	diff := entitlementOf(*row.SettlementNet, refunds, disputes, moved).difference()
	if diff == 0 {
		return out, nil
	}
	out.Outstanding = &diff
	switch {
	case row.ReleasedAt == nil:
		out.HoldReason = model.HoldOrderNotCompleted
	case row.SettleBlockedReason != nil && *row.SettleBlockedReason == string(model.SettleAccountInactive):
		out.HoldReason = model.HoldPayoutAccountInactive
	default:
		out.HoldReason = model.HoldProcessing
	}
	return out, nil
}
