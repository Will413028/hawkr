package app

import (
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
)

func subscribeBuyerLifecycle(bus *events.Bus, module *buyer.Module) {
	events.Subscribe(bus, module.OnAccountCreated)
	events.SubscribeNamed(bus, "buyer.account_erasable", module.OnAccountErasable)
}
