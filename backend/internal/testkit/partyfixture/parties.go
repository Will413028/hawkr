//go:build integration

package partyfixture

import (
	"context"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
)

func DB(d *db.DB) retention.PartyAccounts {
	return retention.PartyAccounts{
		Buyers: lookup(d, "SELECT buyer_id, account_id FROM buyer.buyers WHERE buyer_id = ANY($1::uuid[])"),
		Stores: lookup(d, "SELECT store_id, account_id FROM seller.stores WHERE store_id = ANY($1::uuid[])"),
	}
}

func Each(buyer, store func(context.Context, uuid.UUID) (uuid.UUID, error)) retention.PartyAccounts {
	return retention.PartyAccounts{Buyers: batched(buyer), Stores: batched(store)}
}

func lookup(d *db.DB, query string) func(context.Context, []uuid.UUID) (map[uuid.UUID]uuid.UUID, error) {
	return func(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]uuid.UUID, error) {
		rows, err := d.Conn(ctx).Query(ctx, query, ids)
		if err != nil {
			return nil, err
		}
		out := make(map[uuid.UUID]uuid.UUID, len(ids))
		var id uuid.UUID
		var account uuid.UUID
		_, err = pgx.ForEachRow(rows, []any{&id, &account}, func() error {
			out[id] = account
			return nil
		})
		return out, err
	}
}

func batched(one func(context.Context, uuid.UUID) (uuid.UUID, error)) func(context.Context, []uuid.UUID) (map[uuid.UUID]uuid.UUID, error) {
	return func(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]uuid.UUID, error) {
		out := make(map[uuid.UUID]uuid.UUID, len(ids))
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
