package model

import (
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestPartyRefAnswersOnlyItsOwnKind(t *testing.T) {
	t.Parallel()
	buyerID, storeID := idfixture.Buyer(3), idfixture.Store(3)

	buyer := BuyerRef(buyerID)
	if got, ok := buyer.Buyer(); !ok || got != buyerID || buyer.Kind() != PartyBuyer || buyer.ID() != buyerID.UUID() {
		t.Errorf("%s 的 Buyer() = %s、%v", buyer, got, ok)
	}
	if got, ok := buyer.Store(); ok || !got.IsZero() {
		t.Errorf("%s 的 Store() = %s、%v，預期不是店家", buyer, got, ok)
	}

	store := StoreRef(storeID)
	if got, ok := store.Store(); !ok || got != storeID || store.Kind() != PartyStore || store.ID() != storeID.UUID() {
		t.Errorf("%s 的 Store() = %s、%v", store, got, ok)
	}
	if got, ok := store.Buyer(); ok || !got.IsZero() {
		t.Errorf("%s 的 Buyer() = %s、%v，預期不是買家", store, got, ok)
	}

	var none PartyRef
	_, isBuyer := none.Buyer()
	_, isStore := none.Store()
	if isBuyer || isStore || !none.IsZero() || none.Kind() != "" || none.ID() != uuid.Nil() {
		t.Errorf("零值對象 %s 不得是任何一種", none)
	}
}
