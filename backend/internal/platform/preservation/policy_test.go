package preservation_test

import (
	"context"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
)

func noAccounts(context.Context, []int64) (map[int64]int64, error) { return nil, nil }

func TestGateConstructorsRefuseMissingDependencies(t *testing.T) {
	t.Parallel()
	registry := preservation.New(nil, time.Now)
	for name, build := range map[string]func(){
		"full without buyer lookup":  func() { preservation.NewGate(registry, preservation.PartyAccounts{Stores: noAccounts}) },
		"full without store lookup":  func() { preservation.NewGate(registry, preservation.PartyAccounts{Buyers: noAccounts}) },
		"full without registry":      func() { preservation.NewGate(nil, preservation.PartyAccounts{Buyers: noAccounts, Stores: noAccounts}) },
		"buyer without lookup":       func() { preservation.NewBuyerGate(registry, nil) },
		"buyer without registry":     func() { preservation.NewBuyerGate(nil, noAccounts) },
		"store without lookup":       func() { preservation.NewStoreGate(registry, nil) },
		"store without registry":     func() { preservation.NewStoreGate(nil, noAccounts) },
		"account without a registry": func() { preservation.NewAccountGate(nil) },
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
	registry := preservation.New(nil, time.Now)
	account, buyer := preservation.NewAccountGate(registry), preservation.NewBuyerGate(registry, noAccounts)
	buyers := preservation.Policy[int64]{Job: "j", Buyers: preservation.Self}
	stores := preservation.Policy[int64]{Job: "j", Stores: preservation.Self}
	for name, c := range map[string]struct {
		gate   preservation.Gate
		policy preservation.Policy[int64]
	}{
		"account gate, buyers": {account, buyers},
		"account gate, stores": {account, stores},
		"buyer gate, stores":   {buyer, stores},
		"store gate, buyers":   {preservation.NewStoreGate(registry, noAccounts), buyers},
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
	accounts := preservation.Policy[int64]{Job: "j", Accounts: preservation.Self}
	for _, gate := range []preservation.Gate{account, buyer} {
		if _, _, err := accounts.Split(t.Context(), gate, nil); err != nil {
			t.Errorf("accounts need no lookup: %v", err)
		}
	}
}
