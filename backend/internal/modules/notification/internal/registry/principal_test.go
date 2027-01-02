package registry

import (
	"testing"

	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestPrincipalBuyerRefusesEveryOtherSide(t *testing.T) {
	t.Parallel()
	buyerID := idfixture.Buyer(3)
	if got, ok := BuyerPrincipal(buyerID).Buyer(); !ok || got != buyerID {
		t.Errorf("BuyerPrincipal(%s).Buyer() = %s、%v", buyerID, got, ok)
	}
	for _, p := range []Principal{StorePrincipal(idfixture.Store(3)), NewPrincipal("", idfixture.Store(3).UUID()), {}} {
		if got, ok := p.Buyer(); ok || !got.IsZero() {
			t.Errorf("%+v 的 Buyer() = %s、%v，預期不是買家", p, got, ok)
		}
	}
}

func TestPrincipalStoreRefusesEveryOtherSide(t *testing.T) {
	t.Parallel()
	storeID := idfixture.Store(3)
	if got, ok := StorePrincipal(storeID).Store(); !ok || got != storeID {
		t.Errorf("StorePrincipal(%s).Store() = %s、%v", storeID, got, ok)
	}
	for _, p := range []Principal{BuyerPrincipal(idfixture.Buyer(3)), NewPrincipal("", idfixture.Buyer(3).UUID()), {}} {
		if got, ok := p.Store(); ok || !got.IsZero() {
			t.Errorf("%+v 的 Store() = %s、%v，預期不是店家", p, got, ok)
		}
	}
}
