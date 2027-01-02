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
	for _, a := range []Actor{{Kind: ActorStore, ID: idfixture.Store(3)}, ActorFrom("", idfixture.Store(3)), {}} {
		if got, ok := a.Buyer(); ok || !got.IsZero() {
			t.Errorf("%+v 的 Buyer() = %s、%v，預期不是買家", a, got, ok)
		}
	}
}
