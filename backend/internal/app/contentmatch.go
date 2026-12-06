package app

import (
	"context"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
)

func subscribeContentMatchMeasures(bus *events.Bus, database *db.DB, module *contentmatch.Module) {
	events.SubscribeNamed(bus, "contentmatch.measure_revised", func(ctx context.Context, event seller.MeasureRevised) error {
		_, err := module.UpdateMeasureEndsAt(ctx, database.Conn(ctx), event.MeasureID, event.Revision, event.EndsAt)
		return err
	})
	events.SubscribeNamed(bus, "contentmatch.measure_ended", func(ctx context.Context, event seller.MeasureEnded) error {
		_, err := module.EndMeasure(ctx, database.Conn(ctx), event.MeasureID, event.OccurredAt)
		return err
	})
	events.SubscribeNamed(bus, "contentmatch.measure_revoked", func(ctx context.Context, event seller.MeasureRevoked) error {
		_, err := module.RevokeMeasure(ctx, database.Conn(ctx), event.MeasureID, event.OccurredAt)
		return err
	})
}
