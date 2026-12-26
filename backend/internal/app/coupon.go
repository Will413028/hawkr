package app

import (
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
)

func subscribeCouponEvents(bus *events.Bus, m *coupon.Module) {
	events.SubscribeNamed(bus, "coupon.buyer_deleted", m.OnBuyerDeleted)
	events.SubscribeNamed(bus, "coupon.buyer_erasable", m.OnBuyerErasable)
}
