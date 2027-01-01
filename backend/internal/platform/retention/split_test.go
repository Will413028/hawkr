package retention_test

import (
	"context"
	"slices"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/retention"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type fakeHolds struct {
	stores   []int64
	accounts []uuid.UUID
}

func (f fakeHolds) HeldPartiesForClearing(_ context.Context, stores []int64, accounts []uuid.UUID) (map[int64]bool, map[uuid.UUID]bool, error) {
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
	buyer, store int64
	account      uuid.UUID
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
	Buyers:   func(r policyRow) []int64 { return nonZeroSubject(r.buyer) },
	Stores:   func(r policyRow) []int64 { return nonZeroSubject(r.store) },
	Accounts: func(r policyRow) []uuid.UUID { return nonZeroSubject(r.account) },
}

func offsetAccounts(offset int64, unknown ...int64) func(context.Context, []int64) (map[int64]uuid.UUID, error) {
	return func(_ context.Context, ids []int64) (map[int64]uuid.UUID, error) {
		out := map[int64]uuid.UUID{}
		for _, id := range ids {
			if !slices.Contains(unknown, id) {
				out[id] = idfixture.Account(id + offset)
			}
		}
		return out, nil
	}
}

func policyGate(holds retention.Holds) retention.Gate {
	return retention.NewGate(holds, retention.PartyAccounts{Buyers: offsetAccounts(1000, 404), Stores: offsetAccounts(2000)})
}

func TestSplitHoldsARowWhenAnyOfItsPartiesIsHeld(t *testing.T) {
	t.Parallel()
	gate := policyGate(fakeHolds{stores: []int64{idfixture.Store(2)}, accounts: []uuid.UUID{idfixture.Account(1001), idfixture.Account(2003), idfixture.Account(77)}})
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

func noAccounts(context.Context, []int64) (map[int64]uuid.UUID, error) { return nil, nil }

func TestGateConstructorsRefuseMissingDependencies(t *testing.T) {
	t.Parallel()
	holds := fakeHolds{}
	for name, build := range map[string]func(){
		"full without buyer lookup":  func() { retention.NewGate(holds, retention.PartyAccounts{Stores: noAccounts}) },
		"full without store lookup":  func() { retention.NewGate(holds, retention.PartyAccounts{Buyers: noAccounts}) },
		"full without registry":      func() { retention.NewGate(nil, retention.PartyAccounts{Buyers: noAccounts, Stores: noAccounts}) },
		"buyer without lookup":       func() { retention.NewBuyerGate(holds, nil) },
		"buyer without registry":     func() { retention.NewBuyerGate(nil, noAccounts) },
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

func TestPartialGatesRefuseSubjectsTheyCannotCheck(t *testing.T) {
	t.Parallel()
	account, buyer := retention.NewAccountGate(fakeHolds{}), retention.NewBuyerGate(fakeHolds{}, noAccounts)
	buyers := retention.Policy[int64]{Job: "j", Buyers: retention.Self[int64]}
	stores := retention.Policy[int64]{Job: "j", Stores: retention.Self[int64]}
	for name, c := range map[string]struct {
		gate   retention.Gate
		policy retention.Policy[int64]
	}{
		"account gate, buyers": {account, buyers},
		"account gate, stores": {account, stores},
		"buyer gate, stores":   {buyer, stores},
		"store gate, buyers":   {retention.NewStoreGate(fakeHolds{}, noAccounts), buyers},
	} {
		for _, rows := range [][]int64{nil, {1}} {
			free, held, err := c.policy.Split(t.Context(), c.gate, rows)
			if err == nil || len(free) != 0 || len(held) != 0 {
				t.Errorf("%s rows=%v: free=%v held=%v err=%v", name, rows, free, held, err)
			}
		}
	}
	if _, _, err := buyers.Split(t.Context(), buyer, nil); err != nil {
		t.Errorf("buyer gate must accept buyers: %v", err)
	}
	accounts := retention.Policy[uuid.UUID]{Job: "j", Accounts: retention.Self[uuid.UUID]}
	for _, gate := range []retention.Gate{account, buyer} {
		if _, _, err := accounts.Split(t.Context(), gate, nil); err != nil {
			t.Errorf("accounts need no lookup: %v", err)
		}
	}
}
