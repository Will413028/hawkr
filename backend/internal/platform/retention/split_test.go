package retention_test

import (
	"context"
	"slices"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type fakeHolds struct {
	stores   []ids.StoreID
	accounts []ids.AccountID
}

func (f fakeHolds) HeldPartiesForClearing(_ context.Context, stores []ids.StoreID, accounts []ids.AccountID) (map[ids.StoreID]bool, map[ids.AccountID]bool, error) {
	return held(stores, f.stores), held(accounts, f.accounts), nil
}

func held[T comparable](asked, holding []T) map[T]bool {
	out := map[T]bool{}
	for _, id := range asked {
		if slices.Contains(holding, id) {
			out[id] = true
		}
	}
	return out
}

type policyRow struct {
	buyer   ids.BuyerID
	store   ids.StoreID
	account ids.AccountID
}

func nonZeroSubject[T comparable](id T) []T {
	var zero T
	if id == zero {
		return nil
	}
	return []T{id}
}

var threeSubjects = retention.Policy[policyRow]{
	Job:      "test.purge",
	Buyers:   func(r policyRow) []ids.BuyerID { return nonZeroSubject(r.buyer) },
	Stores:   func(r policyRow) []ids.StoreID { return nonZeroSubject(r.store) },
	Accounts: func(r policyRow) []ids.AccountID { return nonZeroSubject(r.account) },
}

func offsetAccounts(offset int64, unknown ...ids.StoreID) func(context.Context, []ids.StoreID) (map[ids.StoreID]ids.AccountID, error) {
	return func(_ context.Context, idList []ids.StoreID) (map[ids.StoreID]ids.AccountID, error) {
		out := map[ids.StoreID]ids.AccountID{}
		for _, id := range idList {
			if !slices.Contains(unknown, id) {
				out[id] = idfixture.Account(idfixture.Number(idfixture.OffsetStore(id, int64(offset)).UUID()))
			}
		}
		return out, nil
	}
}

func policyGate(holds retention.Holds) retention.Gate {
	return retention.NewGate(holds, retention.PartyAccounts{Buyers: offsetBuyerAccounts(1000, idfixture.Buyer(404)), Stores: offsetAccounts(2000)})
}

func TestSplitHoldsARowWhenAnyOfItsPartiesIsHeld(t *testing.T) {
	t.Parallel()
	gate := policyGate(fakeHolds{stores: []ids.StoreID{idfixture.Store(2)}, accounts: []ids.AccountID{idfixture.Account(1001), idfixture.Account(2003), idfixture.Account(77)}})
	rows := []policyRow{{buyer: idfixture.Buyer(1)}, {store: idfixture.Store(2)}, {store: idfixture.Store(3)}, {account: idfixture.Account(77)}, {buyer: idfixture.Buyer(5), store: idfixture.Store(2)}, {buyer: idfixture.Buyer(1), store: idfixture.Store(9)}, {buyer: idfixture.Buyer(5), store: idfixture.Store(9)}, {account: idfixture.Account(78)}}

	free, held, err := threeSubjects.Split(t.Context(), gate, rows)

	if err != nil {
		t.Fatal(err)
	}
	if want := []policyRow{{buyer: idfixture.Buyer(5), store: idfixture.Store(9)}, {account: idfixture.Account(78)}}; !slices.Equal(free, want) {
		t.Fatalf("放行的列 %v，預期 %v（保留中 %v）", free, want, held)
	}
	if len(held) != len(rows)-2 {
		t.Fatalf("保留中 %d 列：%v", len(held), held)
	}
}

func TestSplitRefusesToGuessAMissingAccount(t *testing.T) {
	t.Parallel()

	_, err := threeSubjects.Releasable(t.Context(), policyGate(fakeHolds{}), policyRow{buyer: idfixture.Buyer(404)})

	if err == nil {
		t.Fatal("查不到買家的帳號時不能當成沒有保留")
	}
}

func offsetBuyerAccounts(offset int64, unknown ...ids.BuyerID) func(context.Context, []ids.BuyerID) (map[ids.BuyerID]ids.AccountID, error) {
	return func(_ context.Context, buyerIDs []ids.BuyerID) (map[ids.BuyerID]ids.AccountID, error) {
		out := map[ids.BuyerID]ids.AccountID{}
		for _, id := range buyerIDs {
			if !slices.Contains(unknown, id) {
				out[id] = idfixture.Account(idfixture.Number(idfixture.Offset(id.UUID(), offset)))
			}
		}
		return out, nil
	}
}

func noAccounts(context.Context, []ids.StoreID) (map[ids.StoreID]ids.AccountID, error) {
	return nil, nil
}

func noBuyerAccounts(context.Context, []ids.BuyerID) (map[ids.BuyerID]ids.AccountID, error) {
	return nil, nil
}

func TestGateConstructorsRefuseMissingDependencies(t *testing.T) {
	t.Parallel()
	holds := fakeHolds{}
	for name, build := range map[string]func(){
		"full without buyer lookup":  func() { retention.NewGate(holds, retention.PartyAccounts{Stores: noAccounts}) },
		"full without store lookup":  func() { retention.NewGate(holds, retention.PartyAccounts{Buyers: noBuyerAccounts}) },
		"full without registry":      func() { retention.NewGate(nil, retention.PartyAccounts{Buyers: noBuyerAccounts, Stores: noAccounts}) },
		"buyer without lookup":       func() { retention.NewBuyerGate(holds, nil) },
		"buyer without registry":     func() { retention.NewBuyerGate(nil, noBuyerAccounts) },
		"store without lookup":       func() { retention.NewStoreGate(holds, nil) },
		"store without registry":     func() { retention.NewStoreGate(nil, noAccounts) },
		"account without a registry": func() { retention.NewAccountGate(nil) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			defer func() {
				if recover() == nil {
					t.Fatal("expected a panic at construction")
				}
			}()
			build()
		})
	}
}

func selfStore(id uuid.UUID) []ids.StoreID { return []ids.StoreID{ids.From[ids.StoreID](id)} }

func selfBuyer(id uuid.UUID) []ids.BuyerID { return []ids.BuyerID{ids.From[ids.BuyerID](id)} }

func TestPartialGatesRefuseSubjectsTheyCannotCheck(t *testing.T) {
	t.Parallel()
	account, buyer := retention.NewAccountGate(fakeHolds{}), retention.NewBuyerGate(fakeHolds{}, noBuyerAccounts)
	buyers := retention.Policy[uuid.UUID]{Job: "j", Buyers: selfBuyer}
	stores := retention.Policy[uuid.UUID]{Job: "j", Stores: selfStore}
	for name, c := range map[string]struct {
		gate   retention.Gate
		policy retention.Policy[uuid.UUID]
	}{
		"account gate, buyers": {account, buyers},
		"account gate, stores": {account, stores},
		"buyer gate, stores":   {buyer, stores},
		"store gate, buyers":   {retention.NewStoreGate(fakeHolds{}, noAccounts), buyers},
	} {
		for _, rows := range [][]uuid.UUID{nil, {idfixture.Store(1).UUID()}} {
			free, held, err := c.policy.Split(t.Context(), c.gate, rows)
			if err == nil || len(free) != 0 || len(held) != 0 {
				t.Errorf("%s rows=%v: free=%v held=%v err=%v", name, rows, free, held, err)
			}
		}
	}
	if _, _, err := buyers.Split(t.Context(), buyer, nil); err != nil {
		t.Errorf("buyer gate must accept buyers: %v", err)
	}
	accounts := retention.Policy[ids.AccountID]{Job: "j", Accounts: retention.Self[ids.AccountID]}
	for _, gate := range []retention.Gate{account, buyer} {
		if _, _, err := accounts.Split(t.Context(), gate, nil); err != nil {
			t.Errorf("accounts need no lookup: %v", err)
		}
	}
}
