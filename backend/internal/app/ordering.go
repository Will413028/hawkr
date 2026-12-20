package app

import (
	"log/slog"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

func newOrdering(d *db.DB, calendar *bizcalendar.Store, log *slog.Logger) *ordering.Module {
	return ordering.New(ordering.Deps{
		DB:       d,
		Calendar: calendar,
		Now:      time.Now,
		Logger:   log,
	})
}
