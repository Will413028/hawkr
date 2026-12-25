package app

import (
	"log/slog"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

func newIM(d *db.DB, bus *events.Bus, jc *jobs.Client, buyers *buyer.Module, sellers *seller.Module, med *media.Module, orders *ordering.Reader, log *slog.Logger) *im.Module {
	m := im.New(im.Deps{
		DB: d, Events: bus, Jobs: jc, Media: med, Buyers: buyers, Stores: sellers, Orders: orders,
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
