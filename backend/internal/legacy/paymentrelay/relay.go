package paymentrelay

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/legacy/legacyamount"
	"github.com/Will413028/hawkr/backend/internal/legacy/rabbitmq"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

const exchangePayment = "payment.events"

const (
	aggregatePayment = "payment"
	aggregateRefund  = "refund"
)

const localDateTime = "2006-01-02T15:04:05.999999999"

func at(t time.Time) string { return t.UTC().Format(localDateTime) }

type envelope struct {
	EventID       string `json:"event_id"`
	EventType     string `json:"event_type"`
	AggregateType string `json:"aggregate_type"`
	AggregateID   string `json:"aggregate_id"`
	OccurredAt    string `json:"occurred_at"`
}

type paymentSuccess struct {
	envelope
	TradeNo         string `json:"trade_no"`
	OrderID         string `json:"order_id"`
	BuyerID         string `json:"buyer_id"`
	Amount          int64  `json:"amount"`
	ProviderTradeNo string `json:"provider_trade_no"`
	PaymentType     string `json:"payment_type"`
	PayTime         string `json:"pay_time"`
}

type paymentFailed struct {
	envelope
	TradeNo         string `json:"trade_no"`
	OrderID         string `json:"order_id"`
	BuyerID         string `json:"buyer_id"`
	Amount          int64  `json:"amount"`
	ProviderMessage string `json:"provider_message"`
}

type paymentClosed struct {
	envelope
	TradeNo  string `json:"trade_no"`
	OrderID  string `json:"order_id"`
	BuyerID  string `json:"buyer_id"`
	Amount   int64  `json:"amount"`
	ClosedAt string `json:"closed_at"`
}

type refundSucceeded struct {
	envelope
	RefundNo         string `json:"refundNo"`
	TradeNo          string `json:"tradeNo"`
	OrderID          string `json:"orderId"`
	Amount           int64  `json:"amount"`
	ProviderRefundNo string `json:"providerRefundNo"`
	ProviderStatus   string `json:"payuniStatus"`
	ProviderMessage  string `json:"payuniMessage"`
	CompletedAt      string `json:"completedAt"`
	OccurredAtCamel  string `json:"occurredAt"`
}

type refundFailed struct {
	envelope
	RefundNo        string `json:"refundNo"`
	TradeNo         string `json:"tradeNo"`
	OrderID         string `json:"orderId"`
	Amount          int64  `json:"amount"`
	ProviderStatus  string `json:"payuniStatus"`
	ProviderMessage string `json:"payuniMessage"`
	OccurredAtCamel string `json:"occurredAt"`
}

func env(id, eventType, aggregateType, aggregateID string, occurred time.Time) envelope {
	return envelope{EventID: id, EventType: eventType, AggregateType: aggregateType, AggregateID: aggregateID, OccurredAt: at(occurred)}
}

type OrderOwner interface {
	OwnsOrder(ctx context.Context, orderNo string) (bool, error)
}

func OnPaymentChanged(q jobs.Enqueuer, owner OrderOwner) func(context.Context, payment.PaymentChanged) error {
	if owner == nil {
		panic("paymentrelay: missing OrderOwner")
	}
	return func(ctx context.Context, e payment.PaymentChanged) error {
		buyer := fmt.Sprint(e.BuyerID)
		switch e.Status {
		case payment.PaymentSucceeded, payment.PaymentCreateFailed, payment.PaymentCanceled:
		case payment.PaymentCreating, payment.PaymentAwaitingPayment, payment.PaymentProcessing, payment.PaymentAnomaly:
			return nil
		default:
			return fmt.Errorf("paymentrelay：不認得的付款狀態 %q", e.Status)
		}
		if len(e.Orders) == 0 {
			return fmt.Errorf("paymentrelay：付款 %s 沒有訂單應收", e.PaymentID)
		}
		legacyOrders := make([]payment.PaymentOrderReceivable, 0, len(e.Orders))
		for _, o := range e.Orders {
			owned, err := owner.OwnsOrder(ctx, o.OrderNo)
			if err != nil {
				return err
			}
			if owned {
				continue
			}
			legacyOrders = append(legacyOrders, o)
		}
		if len(legacyOrders) == 0 {
			return nil
		}
		for _, o := range legacyOrders {
			if err := legacyamount.Check(ctx, slog.Default(), o.Currency); err != nil {
				return err
			}
		}
		for _, o := range legacyOrders {
			id := uuid.NewV7().String()
			var err error
			switch e.Status {
			case payment.PaymentSucceeded:
				payTime := ""
				if e.PaidAt != nil {
					payTime = at(*e.PaidAt)
				}
				err = enqueuePublish(ctx, q, id, exchangePayment, "payment.success", paymentSuccess{
					envelope: env(id, "payment.success", aggregatePayment, o.OrderNo, e.OccurredAt),
					TradeNo:  o.OrderNo, OrderID: o.OrderNo, BuyerID: buyer, Amount: o.Amount, PayTime: payTime,
				})
			case payment.PaymentCreateFailed:
				err = enqueuePublish(ctx, q, id, exchangePayment, "payment.failed", paymentFailed{
					envelope: env(id, "payment.failed", aggregatePayment, o.OrderNo, e.OccurredAt),
					TradeNo:  o.OrderNo, OrderID: o.OrderNo, BuyerID: buyer, Amount: o.Amount, ProviderMessage: e.LastError,
				})
			case payment.PaymentCanceled:
				err = enqueuePublish(ctx, q, id, exchangePayment, "payment.closed", paymentClosed{
					envelope: env(id, "payment.closed", aggregatePayment, o.OrderNo, e.OccurredAt),
					TradeNo:  o.OrderNo, OrderID: o.OrderNo, BuyerID: buyer, Amount: o.Amount, ClosedAt: at(e.OccurredAt),
				})
			case payment.PaymentCreating, payment.PaymentAwaitingPayment, payment.PaymentProcessing, payment.PaymentAnomaly:
			}
			if err != nil {
				return err
			}
		}
		return nil
	}
}

func OnRefundChanged(q jobs.Enqueuer, owner OrderOwner) func(context.Context, payment.RefundChanged) error {
	if owner == nil {
		panic("paymentrelay: missing OrderOwner")
	}
	return func(ctx context.Context, e payment.RefundChanged) error {
		switch e.Status {
		case payment.RefundSucceeded, payment.RefundFailed:
		case payment.RefundPending, payment.RefundRefunding, payment.RefundAnomaly:
			return nil
		default:
			return fmt.Errorf("paymentrelay：不認得的退款狀態 %q", e.Status)
		}
		owned, err := owner.OwnsOrder(ctx, e.OrderNo)
		if err != nil {
			return err
		}
		if owned {
			return nil
		}
		id := uuid.NewV7().String()
		switch e.Status {
		case payment.RefundSucceeded:
			if err := legacyamount.Check(ctx, slog.Default(), e.Currency); err != nil {
				return err
			}
			return enqueuePublish(ctx, q, id, exchangePayment, "refund.succeeded", refundSucceeded{
				envelope: env(id, "refund.succeeded", aggregateRefund, e.RequestKey, e.OccurredAt),
				RefundNo: e.RequestKey, TradeNo: e.OrderNo, OrderID: e.OrderNo, Amount: e.Amount,
				CompletedAt: at(e.OccurredAt), OccurredAtCamel: at(e.OccurredAt),
			})
		case payment.RefundFailed:
			if err := legacyamount.Check(ctx, slog.Default(), e.Currency); err != nil {
				return err
			}
			return enqueuePublish(ctx, q, id, exchangePayment, "refund.failed", refundFailed{
				envelope: env(id, "refund.failed", aggregateRefund, e.RequestKey, e.OccurredAt),
				RefundNo: e.RequestKey, TradeNo: e.OrderNo, OrderID: e.OrderNo, Amount: e.Amount,
				ProviderMessage: e.FailureReason, OccurredAtCamel: at(e.OccurredAt),
			})
		case payment.RefundPending, payment.RefundRefunding, payment.RefundAnomaly:
			return nil
		}
		return fmt.Errorf("paymentrelay：不認得的退款狀態 %q", e.Status)
	}
}

func enqueuePublish(ctx context.Context, q jobs.Enqueuer, eventID, exchange, key string, payload any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return q.Enqueue(ctx, rabbitmq.PublishArgs{EventID: eventID, Exchange: exchange, RoutingKey: key, Body: body}, rabbitmq.InsertOpts())
}
