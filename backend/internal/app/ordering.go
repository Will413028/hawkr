package app

import (
	"log/slog"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
)

func newOrdering(
	d *db.DB,
	bus *events.Bus,
	calendar *bizcalendar.Store,
	buyers ordering.Buyers,
	stores ordering.Stores,
	cat ordering.Catalog,
	crt ordering.Cart,
	coup ordering.Coupon,
	log *slog.Logger,
) *ordering.Module {
	return ordering.New(ordering.Deps{
		DB:       d,
		Events:   bus,
		Calendar: calendar,
		Buyers:   buyers,
		Stores:   stores,
		Catalog:  cat,
		Cart:     crt,
		Coupon:   coup,
		NewID:    uuid.NewV7,
		Now:      time.Now,
		Logger:   log,
	})
}
