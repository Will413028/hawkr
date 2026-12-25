//go:build integration

package delegation

import (
	"context"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
)

var methodStorefrontRead = DelegatedMethod{Capability: CapabilityStorefrontRead, Action: AuditStorefrontRead, Resource: ResourceStorefront}

func (f *fixture) readStorefront(c DelegatedCaller) (seller.Store, error) {
	var out seller.Store
	err := runDelegatedRead(f.m, context.Background(), c, "", func(_ context.Context, st seller.Store) error {
		out = st
		return nil
	})
	return out, err
}

func TestStorefrontReadReturnsTheSessionStoreWithItsCurrency(t *testing.T) {
	f := build(t, true)
	o := f.newOperator(t, "sfreader", CapabilityStorefrontRead)
	st, err := f.readStorefront(f.caller(t, o, methodStorefrontRead))
	if err != nil {
		t.Fatal(err)
	}
	if st.StoreID != o.storeID || st.Currency != "TWD" {
		t.Fatalf("store=%d currency=%q, want store %d and TWD", st.StoreID, st.Currency, o.storeID)
	}
}

func TestStorefrontReadWithoutTheCapabilityIsDeniedAndLeavesAFailedRow(t *testing.T) {
	f := build(t, true)
	o := f.newOperator(t, "nosf", CapabilityPostsRead)
	_, err := f.readStorefront(f.caller(t, o, methodStorefrontRead))
	if d, ok := DelegationDenialOf(err); !ok || d.Denial != DenialCapabilityDenied {
		t.Fatalf("%v，預期 DenialCapabilityDenied", err)
	}
	row := f.failedRow(t, o.session.Session.ID, "STOREFRONT_READ")
	if row.n != 1 {
		t.Fatalf("被拒絕的讀取 FAILED %d 列，預期 1", row.n)
	}
	wantFailureReason(t, "被拒絕的店家讀取", row.failureReason, "CAPABILITY_DENIED")
}
