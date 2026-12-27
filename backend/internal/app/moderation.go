package app

import (
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
)

func subscribeModeration(bus *events.Bus, r *moderation.Retention) {
	events.SubscribeNamed(bus, "moderation.buyer_erasable", r.OnBuyerErasable)
}

func subscribeAppealHolds(bus *events.Bus, h *moderation.AppealHolds) {
	events.SubscribeNamed(bus, moderation.StoreOpenedMeasureSubscriber, h.OnStoreOpened)
}

func subscribeSanctions(bus *events.Bus, s *moderation.Sanctions) {
	events.SubscribeNamed(bus, moderation.StoreOpenedMeasureSubscriber, s.OnStoreOpened)
	events.SubscribeNamed(bus, moderation.StoreClosedMeasureSubscriber, s.OnStoreClosed)
	events.SubscribeNamed(bus, moderation.StoreRetiredMeasureSubscriber, s.OnStoreRetired)
	events.SubscribeNamed(bus, moderation.AccountDeletedSubscriber, s.OnAccountDeleted)
}

func subscribeRepostQueue(bus *events.Bus, q *moderation.RepostQueue) {
	events.SubscribeNamed(bus, catalog.ContentSubscriber, q.OnProductContentChanged)
	events.SubscribeNamed(bus, social.ContentSubscriber, q.OnPostContentChanged)
}
