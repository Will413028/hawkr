package retention

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type Policy[T any] struct {
	Job      string
	Buyers   func(T) []ids.BuyerID
	Accounts func(T) []ids.AccountID
	Stores   func(T) []uuid.UUID
}

func Self[T any](id T) []T { return []T{id} }

func Optional[T any](id *T) []T {
	if id == nil {
		return nil
	}
	return []T{*id}
}

func (p Policy[T]) Split(ctx context.Context, g Gate, rows []T) ([]T, []T, error) {
	if p.Buyers == nil && p.Accounts == nil && p.Stores == nil {
		return nil, nil, fmt.Errorf("retention: %q declares no hold subject", p.Job)
	}
	if g.holds == nil {
		return nil, nil, errors.New("retention: gate has no hold registry")
	}
	if p.Buyers != nil && g.accounts.Buyers == nil {
		return nil, nil, fmt.Errorf("retention: %q declares buyers, which this gate cannot check", p.Job)
	}
	if p.Stores != nil && g.accounts.Stores == nil {
		return nil, nil, fmt.Errorf("retention: %q declares stores, which this gate cannot check", p.Job)
	}
	if len(rows) == 0 {
		return nil, nil, nil
	}
	buyers, buyerAccounts, err := resolve(ctx, g.accounts.Buyers, collect(rows, p.Buyers), ids.BuyerID.Compare)
	if err != nil {
		return nil, nil, fmt.Errorf("retention: %s: buyer accounts: %w", p.Job, err)
	}
	stores, storeAccounts, err := resolve(ctx, g.accounts.Stores, collect(rows, p.Stores), uuid.UUID.Compare)
	if err != nil {
		return nil, nil, fmt.Errorf("retention: %s: store accounts: %w", p.Job, err)
	}
	accounts := collect(rows, p.Accounts)
	for _, id := range buyers {
		accounts = append(accounts, buyerAccounts[id])
	}
	for _, id := range stores {
		accounts = append(accounts, storeAccounts[id])
	}
	heldStores, heldAccounts, err := g.holds.HeldPartiesForClearing(ctx, stores, unique(accounts, ids.AccountID.Compare))
	if err != nil {
		return nil, nil, err
	}
	var free, held []T
	for _, row := range rows {
		if anyOf(row, p.Accounts, func(id ids.AccountID) bool { return heldAccounts[id] }) ||
			anyOf(row, p.Buyers, func(id ids.BuyerID) bool { return heldAccounts[buyerAccounts[id]] }) ||
			anyOf(row, p.Stores, func(id uuid.UUID) bool { return heldStores[id] || heldAccounts[storeAccounts[id]] }) {
			held = append(held, row)
			continue
		}
		free = append(free, row)
	}
	return free, held, nil
}

func (p Policy[T]) Releasable(ctx context.Context, g Gate, row T) (bool, error) {
	free, _, err := p.Split(ctx, g, []T{row})
	return len(free) == 1, err
}

type Drained struct {
	Cleared int64
	Kept    bool
}

func Drain[T, C any](ctx context.Context, database *db.DB, g Gate, p Policy[T], size int,
	lock func(context.Context, C) ([]T, error), cursor func(T) C, apply func(ctx context.Context, free, held []T) (int64, error),
) (Drained, error) {
	var after C
	var done Drained
	for {
		var listed int
		var next C
		var page Drained
		err := database.InTx(ctx, func(ctx context.Context) error {
			listed, next, page = 0, after, Drained{}
			rows, err := lock(ctx, after)
			if err != nil || len(rows) == 0 {
				return err
			}
			listed, next = len(rows), cursor(rows[len(rows)-1])
			free, held, err := p.Split(ctx, g, rows)
			if err != nil {
				return err
			}
			page.Kept = len(held) > 0
			page.Cleared, err = apply(ctx, free, held)
			return err
		})
		if err != nil {
			return done, err
		}
		done.Cleared += page.Cleared
		done.Kept = done.Kept || page.Kept
		if listed < size {
			return done, nil
		}
		after = next
	}
}

func collect[T, I any](rows []T, of func(T) []I) []I {
	if of == nil {
		return nil
	}
	var out []I
	for _, row := range rows {
		out = append(out, of(row)...)
	}
	return out
}

func anyOf[T, I any](row T, of func(T) []I, held func(I) bool) bool {
	return of != nil && slices.ContainsFunc(of(row), held)
}

func unique[I comparable](ids []I, compare func(I, I) int) []I {
	out := slices.Clone(ids)
	slices.SortFunc(out, compare)
	return slices.Compact(out)
}

func resolve[I comparable](ctx context.Context, lookup func(context.Context, []I) (map[I]ids.AccountID, error), in []I, compare func(I, I) int) ([]I, map[I]ids.AccountID, error) {
	in = unique(in, compare)
	if len(in) == 0 {
		return nil, nil, nil
	}
	accounts, err := lookup(ctx, in)
	if err != nil {
		return nil, nil, err
	}
	for _, id := range in {
		if _, ok := accounts[id]; !ok {
			return nil, nil, fmt.Errorf("no account for %v", id)
		}
	}
	return in, accounts, nil
}
