//go:build integration

package partyfixture

import (
	"context"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
)

func DB(d *db.DB) retention.PartyAccounts {
	return retention.PartyAccounts{
		Buyers: buyerKeyed(lookup(d, "SELECT buyer_id, account_id FROM buyer.buyers WHERE buyer_id = ANY($1::uuid[])")),
		Stores: lookup(d, "SELECT store_id, account_id FROM seller.stores WHERE store_id = ANY($1::uuid[])"),
	}
}

func Each(buyer func(context.Context, ids.BuyerID) (uuid.UUID, error), store func(context.Context, uuid.UUID) (uuid.UUID, error)) retention.PartyAccounts {
	return retention.PartyAccounts{Buyers: batched(buyer), Stores: batched(store)}
}

func buyerKeyed(accounts func(context.Context, []uuid.UUID) (map[uuid.UUID]uuid.UUID, error)) func(context.Context, []ids.BuyerID) (map[ids.BuyerID]uuid.UUID, error) {
	return func(ctx context.Context, buyerIDs []ids.BuyerID) (map[ids.BuyerID]uuid.UUID, error) {
		found, err := accounts(ctx, ids.UUIDs(buyerIDs))
		if err != nil {
			return nil, err
		}
		out := make(map[ids.BuyerID]uuid.UUID, len(found))
		for id, account := range found {
			out[ids.From[ids.BuyerID](id)] = account
		}
		return out, nil
	}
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

func batched[I comparable](one func(context.Context, I) (uuid.UUID, error)) func(context.Context, []I) (map[I]uuid.UUID, error) {
	return func(ctx context.Context, subjects []I) (map[I]uuid.UUID, error) {
		out := make(map[I]uuid.UUID, len(subjects))
		for _, id := range subjects {
			account, err := one(ctx, id)
			if err != nil {
				return nil, err
			}
			out[id] = account
		}
		return out, nil
	}
}
