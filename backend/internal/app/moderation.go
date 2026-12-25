package app

import (
	"log/slog"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/accountsuspension"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

func newModerationRetention(d *db.DB, jc jobs.Enqueuer, buyers *buyer.Module, sel *seller.Module, log *slog.Logger) *moderation.Retention {
	return moderation.NewRetention(moderation.RetentionDeps{DB: d, Parties: accountParties(d), Jobs: jc, Buyer: buyers, Seller: sel, Now: time.Now, Logger: log})
}

func newModeration(d *db.DB, bus *events.Bus, jc jobs.Enqueuer, soc *social.Module, rev *review.Module, chat *im.Module, sel *seller.Module, buyers *buyer.Module, suspension *accountsuspension.Module, log *slog.Logger) *moderation.Module {
	return moderation.New(moderation.Deps{
		Parties: accountParties(d),
		DB:      d, Jobs: jc, Events: bus, Social: soc, Review: rev, IM: chat, Seller: sel, Buyer: buyers, Suspension: suspension,
		NewID: uuid.NewV7, Now: time.Now, Logger: log,
	})
}

func subscribeModeration(bus *events.Bus, r *moderation.Retention) {
	events.SubscribeNamed(bus, "moderation.buyer_erasable", r.OnBuyerErasable)
	events.SubscribeNamed(bus, "moderation.store_retired", r.OnStoreRetired)
}
