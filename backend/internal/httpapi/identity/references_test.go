package identity

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/identity/v1"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type referenceAccounts struct {
	AdminAccounts
	admins   map[ids.AdminID]identity.Admin
	accounts []identity.Account
	calls    int
}

func (f *referenceAccounts) Admins(context.Context, []ids.AdminID) (map[ids.AdminID]identity.Admin, error) {
	f.calls++
	out := map[ids.AdminID]identity.Admin{}
	for id, a := range f.admins {
		out[id] = a
	}
	return out, nil
}

func (f *referenceAccounts) Accounts(_ context.Context, ids []ids.AccountID) ([]identity.Account, error) {
	f.calls++
	var out []identity.Account
	for _, a := range f.accounts {
		if slices.Contains(ids, a.ID) {
			out = append(out, a)
		}
	}
	return out, nil
}

type referenceBuyers struct {
	AccountBuyers
	refs  []buyer.Reference
	calls int
}

func (f *referenceBuyers) References(_ context.Context, accountIDs []ids.AccountID, buyerIDs []ids.BuyerID) ([]buyer.Reference, error) {
	f.calls++
	var out []buyer.Reference
	for _, r := range f.refs {
		if slices.Contains(accountIDs, r.AccountID) || slices.Contains(buyerIDs, r.BuyerID) {
			out = append(out, r)
		}
	}
	return out, nil
}

func referenceStrings(values ...fmt.Stringer) []string {
	out := make([]string, len(values))
	for i, id := range values {
		out[i] = id.String()
	}
	return out
}

func invalidBatches() map[string][]string {
	tooMany := make([]string, maxBatchReferences+1)
	for i := range tooMany {
		tooMany[i] = idfixture.Account(int64(i) + 1).String()
	}
	return map[string][]string{
		"empty":     nil,
		"too many":  tooMany,
		"malformed": {"not-an-id"},
		"zero":      {uuid.Nil().String()},
	}
}

func TestBatchGetAdminsRejectsBadIDLists(t *testing.T) {
	for name, ids := range invalidBatches() {
		fake := &referenceAccounts{}
		h := NewAdmin(fake, nil, nil, &referenceBuyers{}, fakeBuyerKinds{})
		_, err := h.BatchGetAdmins(adminContext(), connect.NewRequest(&adminpb.BatchGetAdminsRequest{Ids: ids}))
		if apperr.KindOf(err) != apperr.KindInvalidInput || fake.calls != 0 {
			t.Errorf("%s: err = %v, calls = %d", name, err, fake.calls)
		}
	}
}

func TestBatchGetAdminsKeepsRequestOrderOnceAndSkipsUnknown(t *testing.T) {
	first, second := idfixture.Admin(1), idfixture.Admin(2)
	fake := &referenceAccounts{admins: map[ids.AdminID]identity.Admin{
		first:  {ID: first, Email: "first@example.test"},
		second: {ID: second, Email: "second@example.test"},
	}}
	h := NewAdmin(fake, nil, nil, &referenceBuyers{}, fakeBuyerKinds{})
	res, err := h.BatchGetAdmins(adminContext(), connect.NewRequest(&adminpb.BatchGetAdminsRequest{
		Ids: referenceStrings(second, idfixture.Admin(3), first, second),
	}))
	if err != nil {
		t.Fatal(err)
	}
	want := &adminpb.BatchGetAdminsResponse{Admins: []*adminpb.Admin{
		{Id: second.String(), Email: "second@example.test"},
		{Id: first.String(), Email: "first@example.test"},
	}}
	if !proto.Equal(res.Msg, want) || fake.calls != 1 {
		t.Fatalf("response = %v, calls = %d", res.Msg, fake.calls)
	}
}

func TestBatchGetAccountReferencesRejectsBadIDLists(t *testing.T) {
	requests := map[string]*adminpb.BatchGetAccountReferencesRequest{}
	for name, ids := range invalidBatches() {
		requests["accounts "+name] = &adminpb.BatchGetAccountReferencesRequest{AccountIds: ids}
		requests["buyers "+name] = &adminpb.BatchGetAccountReferencesRequest{BuyerIds: ids}
	}
	half := invalidBatches()["too many"][:maxBatchReferences/2+1]
	requests["too many between them"] = &adminpb.BatchGetAccountReferencesRequest{AccountIds: half, BuyerIds: half}
	for name, req := range requests {
		accounts, buyers := &referenceAccounts{}, &referenceBuyers{}
		h := NewAdmin(accounts, nil, nil, buyers, fakeBuyerKinds{})
		_, err := h.BatchGetAccountReferences(adminContext(), connect.NewRequest(req))
		if apperr.KindOf(err) != apperr.KindInvalidInput || accounts.calls+buyers.calls != 0 {
			t.Errorf("%s: err = %v, calls = %d", name, err, accounts.calls+buyers.calls)
		}
	}
}

func TestBatchGetAccountReferencesAcceptsTheLimit(t *testing.T) {
	ids := invalidBatches()["too many"][:maxBatchReferences]
	h := NewAdmin(&referenceAccounts{}, nil, nil, &referenceBuyers{}, fakeBuyerKinds{})
	_, err := h.BatchGetAccountReferences(adminContext(), connect.NewRequest(&adminpb.BatchGetAccountReferencesRequest{
		AccountIds: ids[:maxBatchReferences/2], BuyerIds: ids[maxBatchReferences/2:],
	}))
	if err != nil {
		t.Fatal(err)
	}
}

func TestBatchGetAccountReferencesOrdersDeduplicatesAndMasks(t *testing.T) {
	a1, a2, a3 := idfixture.Account(1), idfixture.Account(2), idfixture.Account(3)
	b1, b2, b3 := idfixture.Buyer(1), idfixture.Buyer(2), idfixture.Buyer(3)
	accounts := &referenceAccounts{accounts: []identity.Account{
		{ID: a1, Email: "amy@example.test"},
		{ID: a2, Email: "bob@example.test"},
		{ID: a3, Email: "cat@example.test"},
	}}
	buyers := &referenceBuyers{refs: []buyer.Reference{
		{AccountID: a1, BuyerID: b1, DisplayName: "Amy"},
		{AccountID: a2, BuyerID: b2, DisplayName: "Bob"},
		{AccountID: a3, BuyerID: b3, DisplayName: "Cat"},
	}}
	h := NewAdmin(accounts, nil, nil, buyers, fakeBuyerKinds{})
	res, err := h.BatchGetAccountReferences(adminContext(), connect.NewRequest(&adminpb.BatchGetAccountReferencesRequest{
		AccountIds: referenceStrings(a3, idfixture.Account(9), a1, a3),
		BuyerIds:   referenceStrings(b1.UUID(), idfixture.Buyer(9).UUID(), b2.UUID(), b2.UUID()),
	}))
	if err != nil {
		t.Fatal(err)
	}
	want := &adminpb.BatchGetAccountReferencesResponse{References: []*adminpb.AccountReference{
		{AccountId: a3.String(), BuyerId: b3.String(), DisplayName: "Cat", MaskedEmail: "c***@example.test"},
		{AccountId: a1.String(), BuyerId: b1.String(), DisplayName: "Amy", MaskedEmail: "a***@example.test"},
		{AccountId: a2.String(), BuyerId: b2.String(), DisplayName: "Bob", MaskedEmail: "b***@example.test"},
	}}
	if !proto.Equal(res.Msg, want) {
		t.Fatalf("response = %v", res.Msg)
	}
	if accounts.calls != 1 || buyers.calls != 1 {
		t.Fatalf("account reads = %d, buyer reads = %d", accounts.calls, buyers.calls)
	}
}

func TestBatchGetAccountReferencesHidesADeletedAccount(t *testing.T) {
	accountID, buyerID := idfixture.Account(1), idfixture.Buyer(1)
	accounts := &referenceAccounts{accounts: []identity.Account{{ID: accountID, Email: "gone@example.test", Deleted: true}}}
	buyers := &referenceBuyers{refs: []buyer.Reference{{AccountID: accountID, BuyerID: buyerID, DisplayName: "Gone"}}}
	h := NewAdmin(accounts, nil, nil, buyers, fakeBuyerKinds{})
	res, err := h.BatchGetAccountReferences(adminContext(), connect.NewRequest(&adminpb.BatchGetAccountReferencesRequest{
		BuyerIds: referenceStrings(buyerID.UUID()),
	}))
	if err != nil {
		t.Fatal(err)
	}
	want := &adminpb.BatchGetAccountReferencesResponse{References: []*adminpb.AccountReference{
		{AccountId: accountID.String(), BuyerId: buyerID.String(), Deleted: true},
	}}
	if !proto.Equal(res.Msg, want) {
		t.Fatalf("response = %v", res.Msg)
	}
}
