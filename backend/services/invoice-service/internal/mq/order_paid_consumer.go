package mq

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	pkgmq "github.com/Will413028/hawkr/go-pkg/mq"
	"github.com/Will413028/hawkr/invoice-service/internal/domain"
	"github.com/Will413028/hawkr/invoice-service/internal/usecase"
	"go.uber.org/zap"
)

type OrderPaidConsumer struct {
	inbox     domain.InboxRepository
	issuance  IssuancePreparer
	orderFact OrderFactsClient
	payFact   PaymentFactsClient
	applier   AdjustmentApplier
	docs      domain.DocumentRepository
	now       func() time.Time
	log       *zap.Logger
}

func NewOrderPaidConsumer(
	inbox domain.InboxRepository,
	issuance IssuancePreparer,
	orderFact OrderFactsClient,
	payFact PaymentFactsClient,
	applier AdjustmentApplier,
	docs domain.DocumentRepository,
	log *zap.Logger,
) *OrderPaidConsumer {
	return &OrderPaidConsumer{
		inbox: inbox, issuance: issuance, orderFact: orderFact, payFact: payFact,
		applier: applier, docs: docs,
		now: func() time.Time { return time.Now().UTC() },
		log: orNopLogger(log),
	}
}

func (c *OrderPaidConsumer) WithClock(now func() time.Time) *OrderPaidConsumer {
	if now != nil {
		c.now = now
	}
	return c
}

func (c *OrderPaidConsumer) Handle(ctx context.Context, routingKey string, body []byte) error {
	var p orderPaidPayload
	if err := json.Unmarshal(body, &p); err != nil {
		observeEventDropped(string(pkgmq.EventTypeOrderPaid), "unmarshal_failed")
		c.log.Error("invoice.order_paid.unmarshal_failed",
			zap.String("routing_key", routingKey), zap.Error(err))
		return fmt.Errorf("invoice: order.paid unmarshal (routing_key=%s): %w", routingKey, err)
	}

	if p.OrderNo == "" {
		observeEventDropped(string(pkgmq.EventTypeOrderPaid), "empty_order_no")
		return fmt.Errorf("invoice: order.paid payload has empty order_no (event_id=%s)", p.EventID)
	}
	occurredAt, err := parseEventTime(p.OccurredAt)
	if err != nil {
		return fmt.Errorf("invoice: order.paid %s: %w", p.OrderNo, err)
	}
	dedupKey := orderPaidDedupKey(p.OrderNo)
	if err := checkDedupKey(dedupKey); err != nil {
		return err
	}

	now := c.now()
	aggregateRef := p.OrderNo
	inboxID, inserted, err := c.inbox.Insert(ctx, domain.NewInboxEvent{
		EventID:          p.EventID,
		EventType:        string(pkgmq.EventTypeOrderPaid),
		RoutingKey:       routingKey,
		Exchange:         pkgmq.ExchangeOrder,
		BusinessDedupKey: dedupKey,
		AggregateRef:     &aggregateRef,
		Payload:          json.RawMessage(body),
		Status:           inboxStatusReceived,
		NextAttemptAt:    now.Add(handlerLease),
		OccurredAt:       occurredAt,
		Now:              now,
	})
	if err != nil {
		return fmt.Errorf("invoice: order.paid %s: insert inbox: %w", p.OrderNo, err)
	}
	if !inserted {
		return nil
	}

	res, err := c.prepareFromPayload(ctx, p)
	if err != nil {
		c.handedOff(ctx, inboxID, p.OrderNo, now, err)
		return err
	}

	c.log.Info("invoice.order_paid.prepared",
		zap.String("order_no", p.OrderNo),
		zap.Int64("document_id", res.DocumentID),
		zap.Int64("operation_id", res.OperationID),
		zap.String("document_status", res.DocumentStatus),
		zap.String("operation_status", res.OperationStatus),
		zap.Bool("already_existed", res.AlreadyExisted))

	c.markInboxProcessed(ctx, inboxID, p.OrderNo)
	c.reclaimDeferred(ctx, p.OrderNo)
	return nil
}

func (c *OrderPaidConsumer) prepareFromPayload(ctx context.Context, p orderPaidPayload) (usecase.PrepareResult, error) {
	facts, err := c.orderFact.GetOrderInvoiceSnapshot(ctx, p.OrderNo, p.BuyerID)
	if err != nil {
		return usecase.PrepareResult{}, fmt.Errorf("invoice: order.paid %s: order snapshot: %w", p.OrderNo, err)
	}
	pay, err := c.payFact.GetPaymentFacts(ctx, p.OrderNo)
	if err != nil {
		return usecase.PrepareResult{}, fmt.Errorf("invoice: order.paid %s: payment facts: %w", p.OrderNo, err)
	}

	res, err := c.issuance.Prepare(ctx, usecase.OrderPaidInput{
		OrderNo:                     p.OrderNo,
		BuyerID:                     p.BuyerID,
		StoreID:                     p.StoreID,
		SnapshotVersion:             facts.SnapshotVersion,
		PaidAt:                      pay.PaidAt(),
		Snapshot:                    facts.Snapshot,
		BuyerTaxID:                  facts.BuyerTaxID,
		BuyerTitle:                  facts.BuyerTitle,
		CarrierType:                 facts.CarrierType,
		CarrierID1:                  facts.CarrierID1,
		CarrierID2:                  facts.CarrierID2,
		DonationCode:                facts.DonationCode,
		NotifyEmail:                 facts.NotifyEmail,
		HasPlatformFundedDiscount:   facts.HasPlatformFundedDiscount,
		IsConsolidatedOrder:         facts.IsConsolidatedOrder,
		PreferenceOwnershipMismatch: facts.PreferenceOwnershipMismatch,
		CorrelationID:               p.CorrelationIDMetadata,
	})
	if err != nil {
		return usecase.PrepareResult{}, fmt.Errorf("invoice: order.paid %s: prepare: %w", p.OrderNo, err)
	}
	return res, nil
}

func (c *OrderPaidConsumer) ReprocessFromInbox(ctx context.Context, ev domain.InboxEvent) error {
	var p orderPaidPayload
	if err := json.Unmarshal(ev.Payload, &p); err != nil {
		return fmt.Errorf("invoice: inbox %d: unmarshal payload: %w", ev.ID, err)
	}
	if p.OrderNo == "" {
		return fmt.Errorf("invoice: inbox %d has no order_no (payload purged?)", ev.ID)
	}

	res, err := c.prepareFromPayload(ctx, p)
	if err != nil {
		return err
	}

	c.log.Info("invoice.order_paid.reprocessed",
		zap.Int64("inbox_id", ev.ID),
		zap.String("order_no", p.OrderNo),
		zap.Int32("prior_attempts", ev.AttemptCount),
		zap.Int64("document_id", res.DocumentID),
		zap.Int64("operation_id", res.OperationID),
		zap.String("document_status", res.DocumentStatus),
		zap.String("operation_status", res.OperationStatus),
		zap.Bool("already_existed", res.AlreadyExisted))

	c.reclaimDeferred(ctx, p.OrderNo)
	return nil
}

func (c *OrderPaidConsumer) handedOff(_ context.Context, inboxID int64, orderNo string, now time.Time, cause error) {
	c.log.Error("invoice.order_paid.handed_off_to_deadline_scan",
		zap.Int64("inbox_id", inboxID),
		zap.String("order_no", orderNo),
		zap.Time("retry_not_before", now.Add(handlerLease)),
		zap.String("impact", "本則訊息不會再進入 handler（去重）；改由 INV.dl 的 inbox 兜底掃描重跑"),
		zap.Error(cause))
}

func (c *OrderPaidConsumer) markInboxProcessed(ctx context.Context, inboxID int64, orderNo string) {
	ok, err := c.inbox.MarkProcessed(ctx, inboxID, c.now())
	if err != nil {
		c.log.Error("invoice.order_paid.mark_inbox_processed_failed",
			zap.String("order_no", orderNo), zap.Int64("inbox_id", inboxID), zap.Error(err))
		return
	}
	if !ok {
		c.log.Error("invoice.order_paid.mark_inbox_processed_no_rows",
			zap.String("order_no", orderNo), zap.Int64("inbox_id", inboxID))
	}
}

func (c *OrderPaidConsumer) reclaimDeferred(ctx context.Context, orderNo string) {
	pending, err := c.inbox.ListDeferredByAggregateRef(ctx, orderNo)
	if err != nil {
		c.log.Error("invoice.order_paid.list_deferred_failed",
			zap.String("order_no", orderNo), zap.Error(err))
		return
	}
	if len(pending) == 0 {
		return
	}

	doc, err := c.docs.GetBySourceRef(ctx, orderNo)
	if err != nil {
		c.log.Error("invoice.order_paid.reclaim_document_missing",
			zap.String("order_no", orderNo), zap.Int("deferred_rows", len(pending)), zap.Error(err))
		return
	}

	for _, ev := range pending {
		in, perr := refundFromInbox(ev)
		if perr != nil {
			c.log.Error("invoice.order_paid.reclaim_payload_unusable",
				zap.String("order_no", orderNo), zap.Int64("inbox_id", ev.ID), zap.Error(perr))
			continue
		}
		skip, aerr := c.applier.ApplyRefund(ctx, in, doc)
		if aerr != nil {
			c.log.Error("invoice.order_paid.reclaim_apply_failed",
				zap.String("order_no", orderNo), zap.Int64("inbox_id", ev.ID),
				zap.String("refund_ref", in.RefundRef), zap.Error(aerr))
			continue
		}
		if skip != nil {
			if _, merr := c.inbox.MarkSkipped(ctx, ev.ID, skip.Disposition, skip.Reason, c.now()); merr != nil {
				c.log.Error("invoice.order_paid.reclaim_mark_skipped_failed",
					zap.String("order_no", orderNo), zap.Int64("inbox_id", ev.ID), zap.Error(merr))
				continue
			}
			c.log.Info("invoice.order_paid.reclaim_skipped",
				zap.String("order_no", orderNo), zap.Int64("inbox_id", ev.ID),
				zap.String("refund_ref", in.RefundRef),
				zap.String("disposition", skip.Disposition), zap.String("reason", skip.Reason))
			continue
		}
		if _, merr := c.inbox.MarkProcessed(ctx, ev.ID, c.now()); merr != nil {
			c.log.Error("invoice.order_paid.reclaim_mark_processed_failed",
				zap.String("order_no", orderNo), zap.Int64("inbox_id", ev.ID), zap.Error(merr))
			continue
		}
		c.log.Info("invoice.order_paid.reclaimed_refund",
			zap.String("order_no", orderNo), zap.Int64("inbox_id", ev.ID),
			zap.String("refund_ref", in.RefundRef))
	}
}

func refundFromInbox(ev domain.InboxEvent) (RefundFinalized, error) {
	var p orderRefundFinalizedPayload
	if err := json.Unmarshal(ev.Payload, &p); err != nil {
		return RefundFinalized{}, err
	}
	if p.RefundRef == "" {
		return RefundFinalized{}, fmt.Errorf("invoice: inbox %d has no refund_ref (payload purged?)", ev.ID)
	}
	return p.toRefundFinalized(ev.OccurredAt)
}

func orNopLogger(l *zap.Logger) *zap.Logger {
	if l == nil {
		return zap.NewNop()
	}
	return l
}
