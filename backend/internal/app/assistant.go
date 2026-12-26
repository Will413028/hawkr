package app

import (
	"github.com/Will413028/hawkr/backend/internal/modules/assistant"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
)

func subscribeAssistant(bus *events.Bus, r *assistant.Retention) {
	events.SubscribeNamed(bus, "assistant.buyer_erasable", r.OnBuyerErasable)
}
