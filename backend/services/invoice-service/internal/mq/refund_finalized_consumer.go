package mq

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	pkgerrors "github.com/Will413028/hawkr/go-pkg/errors"
	"github.com/Will413028/hawkr/go-pkg/errors/bizcode"
	pkgmq "github.com/Will413028/hawkr/go-pkg/mq"
	"github.com/Will413028/hawkr/invoice-service/internal/domain"
	"go.uber.org/zap"
)

const (
	inboxStatusReceived = "RECEIVED"
	inboxStatusDeferred = "DEFERRED"
)

const deferWindow = 15 * time.Minute

const handlerLease = 180 * time.Second

type RefundFinalizedConsumer struct {
	inbox   domain.InboxRepository
	docs    domain.DocumentRepository
	applier AdjustmentApplier
	now     func() time.Time
	log     *zap.Logger
}

func NewRefundFinalizedConsumer(
	inbox domain.InboxRepository,
	docs domain.DocumentRepository,
	applier AdjustmentApplier,
	log *zap.Logger,
) *RefundFinalizedConsumer {
	return &RefundFinalizedConsumer{
		inbox: inbox, docs: docs, applier: applier,
		now: func() time.Time { return time.Now().UTC() },
		log: orNopLogger(log),
	}
}

func (c *RefundFinalizedConsumer) WithClock(now func() time.Time) *RefundFinalizedConsumer {
	if now != nil {
		c.now = now
	}
	return c
}

func (c *RefundFinalizedConsumer) Handle(ctx context.Context, routingKey string, body []byte) error {
	var p orderRefundFinalizedPayload
	if err := json.Unmarshal(body, &p); err != nil {
		observeEventDropped(string(pkgmq.EventTypeOrderRefundFinalized), "unmarshal_failed")
		c.log.Error("invoice.order_refund.unmarshal_failed",
			zap.String("routing_key", routingKey), zap.Error(err))
		return fmt.Errorf("invoice: order.refund.finalized unmarshal (routing_key=%s): %w", routingKey, err)
	}

	if p.RefundRef == "" {
		observeEventDropped(string(pkgmq.EventTypeOrderRefundFinalized), "empty_refund_ref")
		return fmt.Errorf("invoice: order.refund.finalized has empty refund_ref (order_no=%s, event_id=%s)",
			p.OrderNo, p.EventID)
	}
	if p.OrderNo == "" {
		return fmt.Errorf("invoice: order.refund.finalized has empty order_no (refund_ref=%s)", p.RefundRef)
	}
	occurredAt, err := parseEventTime(p.OccurredAt)
	if err != nil {
		return fmt.Errorf("invoice: order.refund.finalized %s: %w", p.RefundRef, err)
	}
	in, err := p.toRefundFinalized(occurredAt)
	if err != nil {
		return fmt.Errorf("invoice: order.refund.finalized %s: %w", p.RefundRef, err)
	}
	dedupKey := refundDedupKey(p.RefundRef)
	if err := checkDedupKey(dedupKey); err != nil {
		return err
	}

	now := c.now()

	doc, docErr := c.docs.GetBySourceRef(ctx, p.OrderNo)
	found := docErr == nil
	if docErr != nil && !isNotFound(docErr) {
		return fmt.Errorf("invoice: order.refund.finalized %s: lookup document: %w", p.RefundRef, docErr)
	}

	status := inboxStatusReceived
	var deferredUntil *time.Time
	if !found {
		status = inboxStatusDeferred
		t := now.Add(deferWindow)
		deferredUntil = &t
	}

	aggregateRef := p.OrderNo
	nextAttemptAt := now.Add(handlerLease)
	if deferredUntil != nil {
		nextAttemptAt = *deferredUntil
	}
	inboxID, inserted, err := c.inbox.Insert(ctx, domain.NewInboxEvent{
		EventID:          p.EventID,
		EventType:        string(pkgmq.EventTypeOrderRefundFinalized),
		RoutingKey:       routingKey,
		Exchange:         pkgmq.ExchangeOrder,
		BusinessDedupKey: dedupKey,
		AggregateRef:     &aggregateRef,
		Payload:          json.RawMessage(body),
		Status:           status,
		DeferredUntil:    deferredUntil,
		NextAttemptAt:    nextAttemptAt,
		OccurredAt:       occurredAt,
		Now:              now,
	})
	if err != nil {
		return fmt.Errorf("invoice: order.refund.finalized %s: insert inbox: %w", p.RefundRef, err)
	}
	if !inserted {
		return nil
	}

	if !found {
		c.log.Info("invoice.order_refund.deferred",
			zap.String("order_no", p.OrderNo),
			zap.String("refund_ref", p.RefundRef),
			zap.Time("deferred_until", *deferredUntil))
		return nil
	}

	skip, err := c.applier.ApplyRefund(ctx, in, doc)
	if err != nil {
		if _, merr := c.inbox.MarkFailed(ctx, inboxID, err.Error(), c.now()); merr != nil {
			c.log.Error("invoice.order_refund.mark_inbox_failed_failed",
				zap.Int64("inbox_id", inboxID), zap.Error(merr))
		}
		c.log.Error("invoice.order_refund.apply_failed",
			zap.String("order_no", p.OrderNo),
			zap.String("refund_ref", p.RefundRef),
			zap.Int64("document_id", doc.ID),
			zap.Error(err))
		return fmt.Errorf("invoice: order.refund.finalized %s: apply: %w", p.RefundRef, err)
	}

	if skip != nil {
		if ok, merr := c.inbox.MarkSkipped(ctx, inboxID, skip.Disposition, skip.Reason, c.now()); merr != nil {
			c.log.Error("invoice.order_refund.mark_inbox_skipped_failed",
				zap.Int64("inbox_id", inboxID), zap.Error(merr))
		} else if !ok {
			c.log.Error("invoice.order_refund.mark_inbox_skipped_no_rows",
				zap.Int64("inbox_id", inboxID))
		}
		c.log.Info("invoice.order_refund.skipped",
			zap.String("order_no", p.OrderNo), zap.String("refund_ref", p.RefundRef),
			zap.Int64("document_id", doc.ID),
			zap.String("disposition", skip.Disposition), zap.String("reason", skip.Reason))
		return nil
	}

	if ok, merr := c.inbox.MarkProcessed(ctx, inboxID, c.now()); merr != nil {
		c.log.Error("invoice.order_refund.mark_inbox_processed_failed",
			zap.Int64("inbox_id", inboxID), zap.Error(merr))
	} else if !ok {
		c.log.Error("invoice.order_refund.mark_inbox_processed_no_rows",
			zap.Int64("inbox_id", inboxID))
	}

	c.log.Info("invoice.order_refund.applied",
		zap.String("order_no", p.OrderNo),
		zap.String("refund_ref", p.RefundRef),
		zap.Int64("document_id", doc.ID))
	return nil
}

func isNotFound(err error) bool {
	var de *pkgerrors.DomainError
	return errors.As(err, &de) && int32(de.Code) == bizcode.InvoiceDocumentNotFound
}

func (c *RefundFinalizedConsumer) ReprocessFromInbox(ctx context.Context, ev domain.InboxEvent) error {
	in, err := refundFromInbox(ev)
	if err != nil {
		return fmt.Errorf("invoice: inbox %d: %w", ev.ID, err)
	}
	doc, err := c.docs.GetBySourceRef(ctx, in.OrderNo)
	if err != nil {
		return fmt.Errorf("invoice: inbox %d: lookup document for %s: %w", ev.ID, in.OrderNo, err)
	}
	skip, err := c.applier.ApplyRefund(ctx, in, doc)
	if err != nil {
		return fmt.Errorf("invoice: inbox %d: apply refund %s: %w", ev.ID, in.RefundRef, err)
	}
	if skip != nil {
		if ok, merr := c.inbox.MarkSkipped(ctx, ev.ID, skip.Disposition, skip.Reason, c.now()); merr != nil {
			return fmt.Errorf("invoice: inbox %d: mark skipped: %w", ev.ID, merr)
		} else if !ok {
			c.log.Error("invoice.order_refund.reprocess_mark_skipped_no_rows",
				zap.Int64("inbox_id", ev.ID))
		}
		c.log.Info("invoice.order_refund.reprocess_skipped",
			zap.Int64("inbox_id", ev.ID), zap.String("refund_ref", in.RefundRef),
			zap.String("disposition", skip.Disposition), zap.String("reason", skip.Reason))
		return nil
	}
	c.log.Info("invoice.order_refund.reprocessed",
		zap.Int64("inbox_id", ev.ID), zap.String("order_no", in.OrderNo),
		zap.String("refund_ref", in.RefundRef), zap.Int32("prior_attempts", ev.AttemptCount),
		zap.Int64("document_id", doc.ID))
	return nil
}
