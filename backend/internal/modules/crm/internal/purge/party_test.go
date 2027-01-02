package purge

import (
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestPartyAnswersOnlyItsOwnKind(t *testing.T) {
	t.Parallel()
	buyerID, storeID := idfixture.Buyer(3), idfixture.Store(3)

	buyer := BuyerParty(buyerID)
	if got, ok := buyer.Buyer(); !ok || got != buyerID {
		t.Errorf("BuyerParty(%s).Buyer() = %s、%v", buyerID, got, ok)
	}
	if got, ok := buyer.Store(); ok || !got.IsZero() {
		t.Errorf("BuyerParty(%s).Store() = %s、%v，預期不是店家", buyerID, got, ok)
	}

	store := StoreParty(storeID)
	if got, ok := store.Store(); !ok || got != storeID {
		t.Errorf("StoreParty(%s).Store() = %s、%v", storeID, got, ok)
	}
	if got, ok := store.Buyer(); ok || !got.IsZero() {
		t.Errorf("StoreParty(%s).Buyer() = %s、%v，預期不是買家", storeID, got, ok)
	}
}

func TestParsePartyRejectsInvalidParties(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		kind Kind
		id   uuid.UUID
	}{{Buyer, uuid.Nil()}, {Store, uuid.Nil()}, {Kind("OTHER"), idfixture.Store(5).UUID()}, {Kind(""), idfixture.Store(5).UUID()}} {
		if party, err := ParseParty(c.kind, c.id); err == nil || party != (Party{}) {
			t.Errorf("%q/%s 應該被拒絕，得到 %v、%v", c.kind, c.id, party, err)
		}
	}
	for kind, want := range map[Kind]Party{Buyer: BuyerParty(idfixture.Buyer(5)), Store: StoreParty(idfixture.Store(5))} {
		id := idfixture.Buyer(5).UUID()
		if kind == Store {
			id = idfixture.Store(5).UUID()
		}
		if got, err := ParseParty(kind, id); err != nil || got != want {
			t.Errorf("%s = %v、%v，預期 %v", kind, got, err, want)
		}
	}
}
