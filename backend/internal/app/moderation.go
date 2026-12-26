package app

import (
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
)

func subscribeModeration(bus *events.Bus, r *moderation.Retention) {
	events.SubscribeNamed(bus, "moderation.buyer_erasable", r.OnBuyerErasable)
	events.SubscribeNamed(bus, "moderation.store_retired", r.OnStoreRetired)
}

func subscribeRepostQueue(bus *events.Bus, q *moderation.RepostQueue) {
	events.SubscribeNamed(bus, catalog.ContentSubscriber, q.OnProductContentChanged)
	events.SubscribeNamed(bus, social.ContentSubscriber, q.OnPostContentChanged)
}
