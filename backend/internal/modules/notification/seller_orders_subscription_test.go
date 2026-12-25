package notification

import (
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
)

func TestSubscribeRegistersTheSellerWorkspaceSignal(t *testing.T) {
	bus := events.NewBus()
	(&Module{}).Subscribe(bus)
	if !events.HasNamed[ordering.SellerOrdersChanged](bus, ordering.SellerOrdersChangedSubscriber) {
		t.Fatal("notification 沒有以約定的名稱訂閱 SellerOrdersChanged")
	}
}
