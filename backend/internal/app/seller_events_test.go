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
		name string
		ok   bool
	}{
		{"seller.relay_store_retired", events.HasNamed[seller.StoreRetired](bus, "seller.relay_store_retired")},
		{"seller.relay_store_suspended", events.HasNamed[seller.StoreSuspended](bus, "seller.relay_store_suspended")},
		{"seller.relay_store_unsuspended", events.HasNamed[seller.StoreUnsuspended](bus, "seller.relay_store_unsuspended")},
		{"seller.relay_store_profile_changed", events.HasNamed[seller.StoreProfileChanged](bus, "seller.relay_store_profile_changed")},
		{"seller.relay_store_exposure_changed", events.HasNamed[seller.StoreExposureChanged](bus, "seller.relay_store_exposure_changed")},
	}
	for _, check := range checks {
		if !check.ok {
			t.Errorf("seller relay handler %q is missing", check.name)
		}
	}
}
