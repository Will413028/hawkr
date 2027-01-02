package grouppaid

import (
	"context"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func Publish(ctx context.Context, d *db.DB, bus *events.Bus, checkoutID ids.CheckoutID, paidAt time.Time) error {
	q := store.New(d.Conn(ctx))
	checkout, err := q.LockCheckout(ctx, checkoutID)
	if err != nil {
		return err
	}
	rows, err := q.ListLiveCheckoutOrders(ctx, &checkoutID)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return nil
	}
	evt := model.CheckoutPaid{
		CheckoutID: checkoutID,
		BuyerID:    checkout.BuyerID,
		Currency:   rows[0].Currency,
		PaidAt:     paidAt,
	}
	for _, r := range rows {
		if model.Status(r.Status) == model.StatusPendingPayment {
			return nil
		}
		evt.OrderIDs = append(evt.OrderIDs, r.ID)
		evt.OrderNos = append(evt.OrderNos, r.OrderNo)
		evt.PayableTotal += r.PayableAmount
	}
	if bus == nil {
		return nil
	}
	return events.Publish(ctx, bus, evt)
}
