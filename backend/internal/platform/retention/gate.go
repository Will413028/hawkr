package retention

import (
	"context"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type Holds interface {
	HeldPartiesForClearing(ctx context.Context, stores []ids.StoreID, accounts []ids.AccountID) (map[ids.StoreID]bool, map[ids.AccountID]bool, error)
}

type PartyAccounts struct {
	Buyers func(context.Context, []ids.BuyerID) (map[ids.BuyerID]ids.AccountID, error)
	Stores func(context.Context, []ids.StoreID) (map[ids.StoreID]ids.AccountID, error)
}

type Gate struct {
	holds    Holds
	accounts PartyAccounts
}

func NewGate(holds Holds, accounts PartyAccounts) Gate {
	if accounts.Buyers == nil || accounts.Stores == nil {
		panic("retention: buyer and store account lookups are required")
	}
	return newGate(holds, accounts)
}

func NewBuyerGate(holds Holds, buyers func(context.Context, []ids.BuyerID) (map[ids.BuyerID]ids.AccountID, error)) Gate {
	if buyers == nil {
		panic("retention: buyer account lookup is required")
	}
	return newGate(holds, PartyAccounts{Buyers: buyers})
}

func NewStoreGate(holds Holds, stores func(context.Context, []ids.StoreID) (map[ids.StoreID]ids.AccountID, error)) Gate {
	if stores == nil {
		panic("retention: store account lookup is required")
	}
	return newGate(holds, PartyAccounts{Stores: stores})
}

func NewAccountGate(holds Holds) Gate {
	return newGate(holds, PartyAccounts{})
}

func newGate(holds Holds, accounts PartyAccounts) Gate {
	if holds == nil {
		panic("retention: hold registry is required")
	}
	return Gate{holds: holds, accounts: accounts}
}
