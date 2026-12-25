package app

import (
	"context"
	"errors"
	"log/slog"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/notification"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

func newOrdering(
	d *db.DB,
	bus *events.Bus,
	jc jobs.Enqueuer,
	calendar *bizcalendar.Store,
	buyers ordering.Buyers,
	stores ordering.Stores,
	cat ordering.Catalog,
	crt ordering.Cart,
	coup ordering.Coupon,
	pay ordering.Payments,
	med ordering.Media,
	ws ordering.SellerWorkspace,
	log *slog.Logger,
) *ordering.Module {
	return ordering.New(ordering.Deps{
		Parties:   accountParties(d),
		DB:        d,
		Events:    bus,
		Jobs:      jc,
		Calendar:  calendar,
		Buyers:    buyers,
		Stores:    stores,
		Catalog:   cat,
		Cart:      crt,
		Coupon:    coup,
		Payments:  pay,
		Media:     med,
		Workspace: ws,
		NewID:     uuid.NewV7,
		Now:       time.Now,
		Logger:    log,
	})
}

var errSellerWorkspaceUnbound = errors.New("app: 賣家工作區訊號還沒接上 notification")

type sellerWorkspace struct{ notifier *notification.Module }

func (w *sellerWorkspace) bind(m *notification.Module) { w.notifier = m }

func (w *sellerWorkspace) SellerOrdersChanged(ctx context.Context, storeID int64) error {
	if w.notifier == nil {
		return errSellerWorkspaceUnbound
	}
	return w.notifier.PublishSellerWorkspace(ctx, storeID, notification.SellerOrderChanged)
}

func subscribeOrderingBuyerLifecycle(bus *events.Bus, m *ordering.Module) {
	events.SubscribeNamed(bus, "ordering.buyer_deleted", m.OnBuyerDeleted)
	events.SubscribeNamed(bus, "ordering.buyer_erasable", m.OnBuyerErasable)
}
