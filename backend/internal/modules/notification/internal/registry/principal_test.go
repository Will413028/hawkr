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
	for _, p := range []Principal{StorePrincipal(idfixture.Store(3)), NewPrincipal("", idfixture.Store(3)), {}} {
		if got, ok := p.Buyer(); ok || !got.IsZero() {
			t.Errorf("%+v 的 Buyer() = %s、%v，預期不是買家", p, got, ok)
		}
	}
}
