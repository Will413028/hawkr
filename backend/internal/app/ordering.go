package app

import (
	"log/slog"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/cart"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

func newOrdering(
	d *db.DB,
	bus *events.Bus,
	jc *jobs.Client,
	calendar *bizcalendar.Store,
	buyers *buyer.Module,
	stores *seller.Module,
	cat *catalog.Module,
	crt *cart.Module,
	coup *coupon.Module,
	pay *payment.Module,
	med *media.Module,
	log *slog.Logger,
) *ordering.Module {
	return ordering.New(ordering.Deps{
		DB:       d,
		Events:   bus,
		Jobs:     jc,
		Calendar: calendar,
		Buyers:   buyers,
		Stores:   stores,
		Catalog:  cat,
		Cart:     crt,
		Coupon:   coup,
		Payments: pay,
		Media:    med,
		NewID:    uuid.NewV7,
		Now:      time.Now,
		Logger:   log,
	})
}

func subscribeOrderingBuyerLifecycle(bus *events.Bus, m *ordering.Module) {
	events.SubscribeNamed(bus, "ordering.buyer_deleted", m.OnBuyerDeleted)
	events.SubscribeNamed(bus, "ordering.buyer_erasable", m.OnBuyerErasable)
}
