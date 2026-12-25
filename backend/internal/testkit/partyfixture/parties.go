//go:build integration

package partyfixture

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
)

func DB(d *db.DB) preservation.PartyAccounts {
	return preservation.PartyAccounts{
		Buyers: lookup(d, "SELECT buyer_id, account_id FROM buyer.buyers WHERE buyer_id = ANY($1::bigint[])"),
		Stores: lookup(d, "SELECT store_id, account_id FROM seller.stores WHERE store_id = ANY($1::bigint[])"),
	}
}

func Each(buyer, store func(context.Context, int64) (int64, error)) preservation.PartyAccounts {
	return preservation.PartyAccounts{Buyers: batched(buyer), Stores: batched(store)}
}

func lookup(d *db.DB, query string) func(context.Context, []int64) (map[int64]int64, error) {
	return func(ctx context.Context, ids []int64) (map[int64]int64, error) {
		rows, err := d.Conn(ctx).Query(ctx, query, ids)
		if err != nil {
			return nil, err
		}
		out := make(map[int64]int64, len(ids))
		var id, account int64
		_, err = pgx.ForEachRow(rows, []any{&id, &account}, func() error {
			out[id] = account
			return nil
		})
		return out, err
	}
}

func batched(one func(context.Context, int64) (int64, error)) func(context.Context, []int64) (map[int64]int64, error) {
	return func(ctx context.Context, ids []int64) (map[int64]int64, error) {
		out := make(map[int64]int64, len(ids))
		for _, id := range ids {
			account, err := one(ctx, id)
			if err != nil {
				return nil, err
			}
			out[id] = account
		}
		return out, nil
	}
}
