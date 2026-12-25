package preservation

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"
)

type PartyAccounts struct {
	Buyer func(context.Context, int64) (int64, error)
	Store func(context.Context, int64) (int64, error)
}

type Parties struct {
	Buyers map[int64]bool
	Stores map[int64]bool
}

func (r *Registry) HeldParties(ctx context.Context, accounts PartyAccounts, buyerIDs, storeIDs []int64, now time.Time) (Parties, error) {
	held := Parties{Buyers: map[int64]bool{}, Stores: map[int64]bool{}}
	buyers, buyerAccounts, err := accountsOf(ctx, accounts.Buyer, buyerIDs)
	if err != nil {
		return Parties{}, fmt.Errorf("preservation: buyer accounts: %w", err)
	}
	stores, storeAccounts, err := accountsOf(ctx, accounts.Store, storeIDs)
	if err != nil {
		return Parties{}, fmt.Errorf("preservation: store accounts: %w", err)
	}
	byStore, err := r.HeldSubjects(ctx, SubjectStore, stores, now)
	if err != nil {
		return Parties{}, err
	}
	all := slices.Concat(buyerAccounts, storeAccounts)
	slices.Sort(all)
	byAccount, err := r.HeldSubjects(ctx, SubjectAccount, slices.Compact(all), now)
	if err != nil {
		return Parties{}, err
	}
	for i, id := range buyers {
		if byAccount[buyerAccounts[i]] {
			held.Buyers[id] = true
		}
	}
	for i, id := range stores {
		if byStore[id] || byAccount[storeAccounts[i]] {
			held.Stores[id] = true
		}
	}
	return held, nil
}

func accountsOf(ctx context.Context, lookup func(context.Context, int64) (int64, error), ids []int64) ([]int64, []int64, error) {
	unique := slices.Clone(ids)
	slices.Sort(unique)
	unique = slices.Compact(unique)
	if len(unique) == 0 {
		return unique, nil, nil
	}
	if lookup == nil {
		return nil, nil, errors.New("account lookup is required")
	}
	accounts := make([]int64, len(unique))
	for i, id := range unique {
		account, err := lookup(ctx, id)
		if err != nil {
			return nil, nil, err
		}
		accounts[i] = account
	}
	return unique, accounts, nil
}
