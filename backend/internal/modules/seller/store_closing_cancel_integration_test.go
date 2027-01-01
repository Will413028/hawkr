//go:build integration

package seller_test

import (
	"context"
	"slices"
	"testing"

	. "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestTheTerminationsCancelChoiceTravelsWithItsClosingReason(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		ground TerminationGround
		want   bool
	}{"fraud": {GroundFraud, true}, "ceased business": {GroundCeasedBusiness, false}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := setup(t)
			ctx := context.Background()
			_, s := f.open(t)
			m := f.terminate(t, s.StoreID, tc.ground)
			m.CancelUnshippedOrders = tc.want
			f.enterClosing(t, m)
			got, err := f.module.CancelsUnshippedOrders(ctx, s.StoreID)
			must(t, err)
			if got != tc.want {
				t.Fatalf("關閉原因要求取消 = %v，預期 %v", got, tc.want)
			}
			listed, err := f.module.ListClosingStores(ctx, idfixture.Store(0), 100)
			must(t, err)
			if !slices.ContainsFunc(listed, func(a StoreAccount) bool { return a.StoreID == s.StoreID }) {
				t.Fatalf("關閉中的店家沒列出：%+v", listed)
			}
			f.revoke(t, m)
			got, err = f.module.CancelsUnshippedOrders(ctx, s.StoreID)
			must(t, err)
			if got {
				t.Fatal("撤銷後不再要求取消")
			}
		})
	}
}
