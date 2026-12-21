package app

import (
	"log/slog"
	"time"
	"uuid"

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
		NewID:    uuid.NewV7,
		Now:      time.Now,
		Logger:   log,
	})
}
