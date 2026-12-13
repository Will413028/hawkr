package app

import (
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

func TestConstructedBusRegistersOnlyStoreRelayEvents(t *testing.T) {
	bus := events.NewBus()
	subscribeSellerRelay(bus, new(jobs.Client))
	checks := []struct {
		name           string
		registered     bool
		wantRegistered bool
	}{
		{"seller.relay_store_retired", events.HasNamed[seller.StoreRetired](bus, "seller.relay_store_retired"), false},
		{"seller.relay_store_suspended", events.HasNamed[seller.StoreSuspended](bus, "seller.relay_store_suspended"), true},
		{"seller.relay_store_unsuspended", events.HasNamed[seller.StoreUnsuspended](bus, "seller.relay_store_unsuspended"), false},
	}
	for _, check := range checks {
		if check.registered != check.wantRegistered {
			t.Errorf("seller relay handler %q registered = %t, want %t", check.name, check.registered, check.wantRegistered)
		}
	}
}
