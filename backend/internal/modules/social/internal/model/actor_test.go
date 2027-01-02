package model

import (
	"testing"

	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestActorBuyerRefusesEveryOtherKind(t *testing.T) {
	t.Parallel()
	buyerID := idfixture.Buyer(3)
	if got, ok := BuyerActor(buyerID).Buyer(); !ok || got != buyerID {
		t.Errorf("BuyerActor(%s).Buyer() = %s、%v", buyerID, got, ok)
	}
	for _, a := range []Actor{{Kind: ActorStore, ID: idfixture.Store(3).UUID()}, ActorFrom("", idfixture.Store(3).UUID()), {}} {
		if got, ok := a.Buyer(); ok || !got.IsZero() {
			t.Errorf("%+v 的 Buyer() = %s、%v，預期不是買家", a, got, ok)
		}
	}
}

func TestActorStoreRefusesEveryOtherKind(t *testing.T) {
	t.Parallel()
	storeID := idfixture.Store(3)
	if got, ok := StoreActor(storeID).Store(); !ok || got != storeID {
		t.Errorf("StoreActor(%s).Store() = %s、%v", storeID, got, ok)
	}
	for _, a := range []Actor{{Kind: ActorBuyer, ID: idfixture.Buyer(3).UUID()}, ActorFrom("", idfixture.Buyer(3).UUID()), {}} {
		if got, ok := a.Store(); ok || !got.IsZero() {
			t.Errorf("%+v 的 Store() = %s、%v，預期不是店家", a, got, ok)
		}
	}
}
