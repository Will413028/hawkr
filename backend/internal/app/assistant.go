package app

import (
	"log/slog"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/assistant"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

func newAssistantRetention(d *db.DB, jc *jobs.Client, log *slog.Logger) *assistant.Retention {
	return assistant.NewRetention(assistant.RetentionDeps{DB: d, Jobs: jc, Now: time.Now, Logger: log})
}

func subscribeAssistant(bus *events.Bus, r *assistant.Retention) {
	events.SubscribeNamed(bus, "assistant.buyer_erasable", r.OnBuyerErasable)
}
