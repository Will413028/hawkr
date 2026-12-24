package lifecycle

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

func (s *Service) CreatePayment(ctx context.Context, buyerID int64, orderNos []string) (payment.Payment, error) {
	nos, err := normalizeOrderNos(orderNos)
	if err != nil {
		return payment.Payment{}, err
	}
	rows, err := s.repo.ListOrdersForPayment(ctx, nos)
	if err != nil {
		return payment.Payment{}, err
	}
	now := s.d.Now().UTC()
	found := make(map[string]payment.PaymentOrder, len(rows))
	for _, row := range rows {
		if row.BuyerID != buyerID {
			continue
		}
		found[row.OrderNo] = payment.PaymentOrder{
			OrderNo:     row.OrderNo,
			BuyerID:     row.BuyerID,
			StoreID:     row.StoreID,
			Amount:      row.PayableAmount,
			Currency:    row.Currency,
			Payable:     row.Status == string(model.StatusPendingPayment) && now.Before(row.PaymentDueAt) && row.PayableAmount > 0,
			Description: row.FirstProductTitle,
		}
	}
	orders := make([]payment.PaymentOrder, len(nos))
	for i, orderNo := range nos {
		order, ok := found[orderNo]
		if !ok {
			return payment.Payment{}, apperr.NotFound("找不到這張訂單")
		}
		orders[i] = order
	}
	return s.d.Payments.CreatePayment(ctx, buyerID, orders)
}

func normalizeOrderNos(in []string) ([]string, error) {
	if len(in) == 0 {
		return nil, apperr.InvalidInput("至少要有一張訂單")
	}
	if len(in) > payment.MaxPaymentOrders {
		return nil, apperr.InvalidInput("單筆付款的訂單數超過上限")
	}
	seen := make(map[string]struct{}, len(in))
	out := make([]string, len(in))
	for i, orderNo := range in {
		orderNo = strings.TrimSpace(orderNo)
		if n := utf8.RuneCountInString(orderNo); n < 1 || n > 64 {
			return nil, apperr.InvalidInput("訂單編號長度不合")
		}
		if _, dup := seen[orderNo]; dup {
			return nil, apperr.InvalidInput("訂單編號重複")
		}
		seen[orderNo] = struct{}{}
		out[i] = orderNo
	}
	return out, nil
}
