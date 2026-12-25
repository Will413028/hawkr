package app

import (
	"log/slog"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

func newReview(d *db.DB, bus *events.Bus, jc *jobs.Client, buyers *buyer.Module, sellers *seller.Module, cat *catalog.Module, med *media.Module, orders *ordering.Reader, log *slog.Logger) *review.Module {
	m := review.New(review.Deps{
		DB: d, Events: bus, Media: med, Jobs: jc, Buyers: buyers, Stores: sellers, Orders: orders, Catalog: cat,
		NewID: uuid.NewV7, Now: time.Now, Logger: log,
	})
	return m
}

func subscribeReview(bus *events.Bus, m *review.Module) {
	events.SubscribeNamed(bus, "review.buyer_deletion_requested", m.OnBuyerDeletionRequested)
	events.SubscribeNamed(bus, "review.buyer_deleted", m.OnBuyerDeleted)
	events.SubscribeNamed(bus, "review.buyer_erasable", m.OnBuyerErasable)
	events.SubscribeNamed(bus, "review.measure_created", m.OnMeasureCreated)
	events.SubscribeNamed(bus, "review.measure_revoked", m.OnMeasureRevoked)
}
