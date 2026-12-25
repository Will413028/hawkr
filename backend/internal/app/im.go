package app

import (
	"context"
	"log/slog"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

type imOrderReads interface {
	HasOrderBetween(ctx context.Context, buyerID, storeID int64) (bool, error)
}

type imOrders struct{ reads imOrderReads }

func (a imOrders) OpenOrderBetween(ctx context.Context, buyerID, storeID int64) (bool, error) {
	return a.reads.HasOrderBetween(ctx, buyerID, storeID)
}

func newIM(d *db.DB, bus *events.Bus, jc jobs.Enqueuer, buyers im.Buyers, sellers im.Stores, med mediaPort, orders im.Orders, log *slog.Logger) *im.Module {
	m := im.New(im.Deps{
		Parties: accountParties(d),
		DB:      d, Events: bus, Jobs: jc, Media: med, Buyers: buyers, Stores: sellers, Orders: orders,
		NewID: uuid.NewV7, Now: time.Now, Logger: log,
	})
	return m
}

func subscribeIM(bus *events.Bus, m *im.Module) {
	events.Subscribe(bus, m.OnBuyerDeleted)
	events.SubscribeNamed(bus, "im.buyer_erasable", m.OnBuyerErasable)
	events.Subscribe(bus, m.OnStoreRetired)
	events.Subscribe(bus, m.OnMeasureCreated)
	events.Subscribe(bus, m.OnMeasureRevoked)
}
