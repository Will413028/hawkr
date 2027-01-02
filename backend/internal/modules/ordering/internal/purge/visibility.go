package purge

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func (s *Service) SyncVisibilityPage(ctx context.Context, buyerID ids.BuyerID, after uuid.UUID) (*uuid.UUID, error) {
	rows, err := s.q(ctx).ListDeactivatedBuyerOrders(ctx, store.ListDeactivatedBuyerOrdersParams{AfterID: ids.From[ids.OrderID](after), BuyerID: db.NullID(buyerID.UUID()), BatchSize: s.d.BatchSize})
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	orders := make([]store.OrderingOrder, len(rows))
	for i, r := range rows {
		orders[i] = r.OrderingOrder
	}
	all, err := s.facts(ctx, orders)
	if err != nil {
		return nil, err
	}
	var errs []error
	for _, o := range orders {
		if _, settled := settledAt(o, all[o.ID]); settled == (o.RecipientHiddenAt != nil) {
			continue
		}
		if err := s.setRecipientHidden(ctx, o.ID); err != nil {
			s.d.Logger.WarnContext(ctx, "ordering.recipient_visibility_failed", "order_no", o.OrderNo, "error", err)
			errs = append(errs, fmt.Errorf("purge: recipient visibility of order %s: %w", o.OrderNo, err))
		}
	}
	if len(rows) < int(s.d.BatchSize) {
		return nil, errors.Join(errs...)
	}
	next := orders[len(orders)-1].ID.UUID()
	return &next, errors.Join(errs...)
}

func (s *Service) setRecipientHidden(ctx context.Context, orderID ids.OrderID) error {
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		locked, err := q.LockOrderForPurge(ctx, orderID)
		if err != nil {
			return err
		}
		o := locked.OrderingOrder
		if o.PersonalDataClearedAt != nil {
			return nil
		}
		all, err := s.facts(ctx, []store.OrderingOrder{o})
		if err != nil {
			return err
		}
		var hiddenAt *time.Time
		if _, settled := settledAt(o, all[o.ID]); settled {
			hiddenAt = o.BuyerDeletedAt
		}
		return q.SetOrderRecipientHidden(ctx, store.SetOrderRecipientHiddenParams{ID: o.ID, HiddenAt: hiddenAt})
	})
}
