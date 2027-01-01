package app

import (
	"context"
	"errors"
	"log/slog"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
)

func subscribeProcurement(bus *events.Bus, m *procurement.Module) {
	events.Subscribe(bus, m.OnBuyerDeleted)
	events.SubscribeNamed(bus, "procurement.buyer_erasable", m.OnBuyerErasable)
	events.SubscribeNamed(bus, "procurement.order_personal_data_cleared", m.OnOrderPersonalDataCleared)
	events.Subscribe(bus, m.OnOrderCancelled)
}

func startProcurementHub(ctx context.Context, m procurementHubRunner, log *slog.Logger) (stop func()) {
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		if err := m.RunHub(ctx); err != nil && !errors.Is(err, context.Canceled) {
			log.ErrorContext(ctx, "procurement.listener_stopped", "error", err)
		}
	}()
	return func() {
		cancel()
		<-done
	}
}
