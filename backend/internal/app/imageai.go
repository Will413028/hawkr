package app

import (
	"github.com/Will413028/hawkr/backend/internal/modules/imageai"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
)

func subscribeImageAI(bus *events.Bus, m *imageai.Module) {
	events.Subscribe(bus, m.OnStoreRetired)
}
