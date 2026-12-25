package model

import (
	"slices"
	"testing"
	"uuid"
)

func TestOnlyRevokingEveryTerminationUndoesAClosure(t *testing.T) {
	t.Parallel()
	first, second := uuid.NewV7(), uuid.NewV7()
	both := []uuid.UUID{first, second}
	for _, tc := range []struct {
		name    string
		closure Closure
		revoked []uuid.UUID
		want    bool
	}{
		{"both terminations revoked", Closure{Reasons: []ClosedBy{ClosedByTermination}, TerminationMeasureIDs: both}, both, true},
		{"only the first termination revoked", Closure{Reasons: []ClosedBy{ClosedByTermination}, TerminationMeasureIDs: both}, []uuid.UUID{first}, false},
		{"only the second termination revoked", Closure{Reasons: []ClosedBy{ClosedByTermination}, TerminationMeasureIDs: both}, []uuid.UUID{second}, false},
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
	stores := []StoreAccount{{StoreID: 1, AccountID: 30}, {StoreID: 4, AccountID: 10}, {StoreID: 2, AccountID: 20}, {StoreID: 3, AccountID: 10}}
	SortForLocking(stores)
	want := []StoreAccount{{StoreID: 3, AccountID: 10}, {StoreID: 4, AccountID: 10}, {StoreID: 2, AccountID: 20}, {StoreID: 1, AccountID: 30}}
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
