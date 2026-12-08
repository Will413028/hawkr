package mq

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/Will413028/hawkr/go-pkg/database"
	pkgmq "github.com/Will413028/hawkr/go-pkg/mq"
	"github.com/Will413028/hawkr/invoice-service/internal/domain"
	"go.uber.org/zap"
)

type OrderCancelledConsumer struct {
	tx        database.TxManager
	inbox     domain.InboxRepository
	cancelled domain.CancelledOrderRepository
	now       func() time.Time
	log       *zap.Logger
}

func NewOrderCancelledConsumer(
	tx database.TxManager,
	inbox domain.InboxRepository,
	cancelled domain.CancelledOrderRepository,
	log *zap.Logger,
) *OrderCancelledConsumer {
	return &OrderCancelledConsumer{
		tx: tx, inbox: inbox, cancelled: cancelled,
		now: func() time.Time { return time.Now().UTC() },
		log: orNopLogger(log),
	}
}

func (c *OrderCancelledConsumer) WithClock(now func() time.Time) *OrderCancelledConsumer {
	if now != nil {
		c.now = now
	}
	return c
}

func (c *OrderCancelledConsumer) Handle(ctx context.Context, routingKey string, body []byte) error {
	var p orderCancelledPayload
	if err := json.Unmarshal(body, &p); err != nil {
		observeEventDropped(string(pkgmq.EventTypeOrderCancelled), "unmarshal_failed")
		c.log.Error("invoice.order_cancelled.unmarshal_failed",
			zap.String("routing_key", routingKey), zap.Error(err))
		return fmt.Errorf("invoice: order.cancelled unmarshal (routing_key=%s): %w", routingKey, err)
	}

	if p.OrderNo == "" {
		observeEventDropped(string(pkgmq.EventTypeOrderCancelled), "empty_order_no")
		return fmt.Errorf("invoice: order.cancelled payload has empty order_no (event_id=%s)", p.EventID)
	}
	if p.BuyerID <= 0 {
		observeEventDropped(string(pkgmq.EventTypeOrderCancelled), "empty_buyer_id")
		return fmt.Errorf("invoice: order.cancelled %s has non-positive buyer_id %d", p.OrderNo, p.BuyerID)
	}
	occurredAt, err := parseEventTime(p.OccurredAt)
	if err != nil {
		return fmt.Errorf("invoice: order.cancelled %s: %w", p.OrderNo, err)
	}
	dedupKey := orderCancelledDedupKey(p.OrderNo)
	if err := checkDedupKey(dedupKey); err != nil {
		return err
	}

	now := c.now()
	aggregateRef := p.OrderNo
	deduped := false

	err = c.tx.WithTx(ctx, func(ctx context.Context) error {
		inboxID, inserted, err := c.inbox.Insert(ctx, domain.NewInboxEvent{
			EventID:          p.EventID,
			EventType:        string(pkgmq.EventTypeOrderCancelled),
			RoutingKey:       routingKey,
			Exchange:         pkgmq.ExchangeOrder,
			BusinessDedupKey: dedupKey,
			AggregateRef:     &aggregateRef,
			Payload:          json.RawMessage(body),
			Status:           inboxStatusReceived,
			NextAttemptAt:    now,
			OccurredAt:       occurredAt,
			Now:              now,
		})
		if err != nil {
			return fmt.Errorf("insert inbox: %w", err)
		}
		if !inserted {
			deduped = true
			return nil
		}

		if _, err := c.cancelled.Insert(ctx, domain.CancelledOrder{
			OrderNo:      p.OrderNo,
			BuyerID:      p.BuyerID,
			CancelReason: p.CancelReason,
			OccurredAt:   occurredAt,
			Now:          now,
		}); err != nil {
			return fmt.Errorf("insert cancelled order: %w", err)
		}

		ok, err := c.inbox.MarkProcessed(ctx, inboxID, now)
		if err != nil {
			return fmt.Errorf("mark inbox processed: %w", err)
		}
		if !ok {
			return fmt.Errorf("mark inbox %d processed affected 0 rows (allowed-from 述詞被改過？)", inboxID)
		}
		return nil
	})
	if err != nil {
		c.log.Error("invoice.order_cancelled.failed",
			zap.String("order_no", p.OrderNo),
			zap.String("impact", "整個交易已 rollback（含去重列）；本則訊息會重投，打滿 MaxRetries 後進 invoice.order.cancelled.dlq"),
			zap.Error(err))
		return fmt.Errorf("invoice: order.cancelled %s: %w", p.OrderNo, err)
	}

	if deduped {
		return nil
	}
	c.log.Info("invoice.order_cancelled.recorded",
		zap.String("order_no", p.OrderNo),
		zap.Int64("buyer_id", p.BuyerID),
		zap.String("cancel_reason", p.CancelReason),
		zap.Time("occurred_at", occurredAt))
	return nil
}
