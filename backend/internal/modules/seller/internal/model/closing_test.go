package model

import (
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
	"slices"
	"testing"
	"uuid"
)

func TestOnlyRevokingEveryTerminationUndoesAClosure(t *testing.T) {
	t.Parallel()
	first, second := ids.New[ids.MeasureID](uuid.NewV7), ids.New[ids.MeasureID](uuid.NewV7)
	both := []ids.MeasureID{first, second}
	for _, tc := range []struct {
		name    string
		closure Closure
		revoked []ids.MeasureID
		want    bool
	}{
		{"both terminations revoked", Closure{Reasons: []ClosedBy{ClosedByTermination}, TerminationMeasureIDs: both}, both, true},
		{"only the first termination revoked", Closure{Reasons: []ClosedBy{ClosedByTermination}, TerminationMeasureIDs: both}, []ids.MeasureID{first}, false},
		{"only the second termination revoked", Closure{Reasons: []ClosedBy{ClosedByTermination}, TerminationMeasureIDs: both}, []ids.MeasureID{second}, false},
		{"the owner also closed", Closure{Reasons: []ClosedBy{ClosedByTermination, ClosedByOwner}, TerminationMeasureIDs: both}, both, false},
		{"the account is also being deleted", Closure{Reasons: []ClosedBy{ClosedByDeletion, ClosedByTermination}, TerminationMeasureIDs: both}, both, false},
		{"the owner alone", Closure{Reasons: []ClosedBy{ClosedByOwner}}, both, false},
	} {
		if got := tc.closure.UndoneByRevoking(tc.revoked); got != tc.want {
			t.Errorf("%s: UndoneByRevoking = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestStoresAreLockedByAccountBeforeStore(t *testing.T) {
	t.Parallel()
	stores := []StoreAccount{{StoreID: idfixture.Store(1), AccountID: idfixture.Account(30)}, {StoreID: idfixture.Store(4), AccountID: idfixture.Account(10)}, {StoreID: idfixture.Store(2), AccountID: idfixture.Account(20)}, {StoreID: idfixture.Store(3), AccountID: idfixture.Account(10)}}
	SortForLocking(stores)
	want := []StoreAccount{{StoreID: idfixture.Store(3), AccountID: idfixture.Account(10)}, {StoreID: idfixture.Store(4), AccountID: idfixture.Account(10)}, {StoreID: idfixture.Store(2), AccountID: idfixture.Account(20)}, {StoreID: idfixture.Store(1), AccountID: idfixture.Account(30)}}
	if !slices.Equal(stores, want) {
		t.Fatalf("lock order = %v, want %v", stores, want)
	}
}

func TestAClosingStoreKeepsOnlyWhatAPendingDeletionStoreKept(t *testing.T) {
	t.Parallel()
	closing := Store{Status: Closing, Sanctions: NoSanctions(), Conditions: Conditions{Derived: true, Active: true, KYCApproved: true, TransfersActive: true, StoreName: true, Logo: true, Address: true}}
	active := map[Capability]bool{}
	for _, st := range CapabilitiesOf(closing) {
		active[st.Capability] = st.Active
	}
	for c, want := range map[Capability]bool{
		CapProductManage: false, CapStorefrontWrite: false, CapMarketing: false, CapAccountClose: false, CapPublicListing: false,
		CapOrderFulfill: true, CapOrderContract: true, CapNotification: true, CapAccountSelfRead: true,
	} {
		if active[c] != want {
			t.Errorf("%s active = %v, want %v", c, active[c], want)
		}
	}
}
