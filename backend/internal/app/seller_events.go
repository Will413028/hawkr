package app

import (
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
)

func subscribeSellerBuyerErasure(bus *events.Bus, module *seller.Module) {
	events.SubscribeNamed(bus, "seller.buyer_erasable", module.OnBuyerErasable)
}

func subscribeSellerViews(bus *events.Bus, module *seller.Module) {
	events.Subscribe(bus, module.OnProductViewed)
}
