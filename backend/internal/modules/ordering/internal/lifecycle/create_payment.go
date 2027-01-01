package lifecycle

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func (s *Service) CreatePayment(ctx context.Context, buyerID ids.BuyerID, orderNos []string) (payment.Payment, error) {
	nos, err := normalizeOrderNos(uitext.LocaleFrom(ctx), orderNos)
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
			return payment.Payment{}, apperr.ForUser(apperr.KindNotFound, text.OrderingOrderNotFound(uitext.LocaleFrom(ctx)))
		}
		orders[i] = order
	}
	return s.d.Payments.CreatePayment(ctx, buyerID, orders)
}

func normalizeOrderNos(l uitext.Locale, in []string) ([]string, error) {
	if len(in) == 0 {
		return nil, apperr.ForUser(apperr.KindInvalidInput, text.OrderingPaymentOrdersRequired(l))
	}
	if len(in) > payment.MaxPaymentOrders {
		return nil, apperr.ForUser(apperr.KindInvalidInput, text.OrderingPaymentOrdersTooMany(l))
	}
	seen := make(map[string]struct{}, len(in))
	out := make([]string, len(in))
	for i, orderNo := range in {
		orderNo = strings.TrimSpace(orderNo)
		if n := utf8.RuneCountInString(orderNo); n < 1 || n > 64 {
			return nil, apperr.ForUser(apperr.KindInvalidInput, text.OrderingOrderNoLengthInvalid(l))
		}
		if _, dup := seen[orderNo]; dup {
			return nil, apperr.ForUser(apperr.KindInvalidInput, text.OrderingOrderNoDuplicate(l))
		}
		seen[orderNo] = struct{}{}
		out[i] = orderNo
	}
	return out, nil
}
