package app

import (
	"github.com/Will413028/hawkr/backend/internal/legacy/bizcalendarrelay"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

func subscribeBizCalendarRelay(bus *events.Bus, queue jobs.Enqueuer) {
	events.SubscribeNamed(bus, "bizcalendar.relay_imported", bizcalendarrelay.OnCalendarImported(queue))
}
