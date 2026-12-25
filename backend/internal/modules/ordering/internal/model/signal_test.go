package model

import (
	"context"
	"errors"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/events"
)

func TestPublishSellerOrdersChangedRequiresTheNamedSubscriber(t *testing.T) {
	bus := events.NewBus()
	events.Subscribe(bus, func(context.Context, SellerOrdersChanged) error { return nil })
	if err := PublishSellerOrdersChanged(context.Background(), bus, 7); !errors.Is(err, events.ErrNoSubscriber) {
		t.Fatalf("err = %v，預期 ErrNoSubscriber", err)
	}
}
