package preservation

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

type PartyAccounts struct {
	Buyers func(context.Context, []int64) (map[int64]int64, error)
	Stores func(context.Context, []int64) (map[int64]int64, error)
}

type Gate struct {
	registry *Registry
	accounts PartyAccounts
}

func NewGate(registry *Registry, accounts PartyAccounts) Gate {
	return Gate{registry: registry, accounts: accounts}
}

type Policy[T any] struct {
	Job      string
	Buyers   func(T) []int64
	Accounts func(T) []int64
	Stores   func(T) []int64
}

func Self(id int64) []int64 { return []int64{id} }

func Optional(id *int64) []int64 {
	if id == nil {
		return nil
	}
	return []int64{*id}
}

func (p Policy[T]) Split(ctx context.Context, g Gate, rows []T) ([]T, []T, error) {
	if p.Buyers == nil && p.Accounts == nil && p.Stores == nil {
		return nil, nil, fmt.Errorf("preservation: %q declares no hold subject", p.Job)
	}
	if g.registry == nil {
		return nil, nil, errors.New("preservation: gate has no registry")
	}
	if len(rows) == 0 {
		return nil, nil, nil
	}
	buyers, buyerAccounts, err := resolve(ctx, g.accounts.Buyers, collect(rows, p.Buyers))
	if err != nil {
		return nil, nil, fmt.Errorf("preservation: %s: buyer accounts: %w", p.Job, err)
	}
	stores, storeAccounts, err := resolve(ctx, g.accounts.Stores, collect(rows, p.Stores))
	if err != nil {
		return nil, nil, fmt.Errorf("preservation: %s: store accounts: %w", p.Job, err)
	}
	now := g.registry.now().UTC()
	heldStores, err := g.registry.HeldSubjects(ctx, SubjectStore, stores, now)
	if err != nil {
		return nil, nil, err
	}
	accounts := collect(rows, p.Accounts)
	for _, id := range buyers {
		accounts = append(accounts, buyerAccounts[id])
	}
	for _, id := range stores {
		accounts = append(accounts, storeAccounts[id])
	}
	heldAccounts, err := g.registry.HeldSubjects(ctx, SubjectAccount, unique(accounts), now)
	if err != nil {
		return nil, nil, err
	}
	var free, held []T
	for _, row := range rows {
		if anyOf(row, p.Accounts, func(id int64) bool { return heldAccounts[id] }) ||
			anyOf(row, p.Buyers, func(id int64) bool { return heldAccounts[buyerAccounts[id]] }) ||
			anyOf(row, p.Stores, func(id int64) bool { return heldStores[id] || heldAccounts[storeAccounts[id]] }) {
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

func Drain[T, C any](ctx context.Context, database *db.DB, g Gate, p Policy[T], size int,
	lock func(context.Context, C) ([]T, error), cursor func(T) C, apply func(ctx context.Context, free, held []T) error,
) (bool, error) {
	var after C
	kept := false
	for {
		var listed int
		var next C
		var skipped bool
		err := database.InTx(ctx, func(ctx context.Context) error {
			listed, next, skipped = 0, after, false
			rows, err := lock(ctx, after)
			if err != nil || len(rows) == 0 {
				return err
			}
			listed, next = len(rows), cursor(rows[len(rows)-1])
			free, held, err := p.Split(ctx, g, rows)
			if err != nil {
				return err
			}
			skipped = len(held) > 0
			return apply(ctx, free, held)
		})
		if err != nil {
			return kept, err
		}
		kept = kept || skipped
		if listed < size {
			return kept, nil
		}
		after = next
	}
}

func collect[T any](rows []T, of func(T) []int64) []int64 {
	if of == nil {
		return nil
	}
	var out []int64
	for _, row := range rows {
		out = append(out, of(row)...)
	}
	return out
}

func anyOf[T any](row T, of func(T) []int64, held func(int64) bool) bool {
	return of != nil && slices.ContainsFunc(of(row), held)
}

func unique(ids []int64) []int64 {
	out := slices.Clone(ids)
	slices.Sort(out)
	return slices.Compact(out)
}

func resolve(ctx context.Context, lookup func(context.Context, []int64) (map[int64]int64, error), ids []int64) ([]int64, map[int64]int64, error) {
	ids = unique(ids)
	if len(ids) == 0 {
		return nil, nil, nil
	}
	if lookup == nil {
		return nil, nil, errors.New("account lookup is required")
	}
	accounts, err := lookup(ctx, ids)
	if err != nil {
		return nil, nil, err
	}
	for _, id := range ids {
		if _, ok := accounts[id]; !ok {
			return nil, nil, fmt.Errorf("no account for %d", id)
		}
	}
	return ids, accounts, nil
}
