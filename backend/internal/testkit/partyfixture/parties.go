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
		Stores: storeKeyed(lookup(d, "SELECT store_id, account_id FROM seller.stores WHERE store_id = ANY($1::uuid[])")),
	}
}

func Each(buyer func(context.Context, ids.BuyerID) (ids.AccountID, error), store func(context.Context, ids.StoreID) (ids.AccountID, error)) retention.PartyAccounts {
	return retention.PartyAccounts{Buyers: batched(buyer), Stores: batched(store)}
}

func buyerKeyed(accounts func(context.Context, []uuid.UUID) (map[uuid.UUID]ids.AccountID, error)) func(context.Context, []ids.BuyerID) (map[ids.BuyerID]ids.AccountID, error) {
	return func(ctx context.Context, buyerIDs []ids.BuyerID) (map[ids.BuyerID]ids.AccountID, error) {
		found, err := accounts(ctx, ids.UUIDs(buyerIDs))
		if err != nil {
			return nil, err
		}
		out := make(map[ids.BuyerID]ids.AccountID, len(found))
		for id, account := range found {
			out[ids.From[ids.BuyerID](id)] = account
		}
		return out, nil
	}
}

func storeKeyed(accounts func(context.Context, []uuid.UUID) (map[uuid.UUID]ids.AccountID, error)) func(context.Context, []ids.StoreID) (map[ids.StoreID]ids.AccountID, error) {
	return func(ctx context.Context, storeIDs []ids.StoreID) (map[ids.StoreID]ids.AccountID, error) {
		found, err := accounts(ctx, ids.UUIDs(storeIDs))
		if err != nil {
			return nil, err
		}
		out := make(map[ids.StoreID]ids.AccountID, len(found))
		for id, account := range found {
			out[ids.From[ids.StoreID](id)] = account
		}
		return out, nil
	}
}

func lookup(d *db.DB, query string) func(context.Context, []uuid.UUID) (map[uuid.UUID]ids.AccountID, error) {
	return func(ctx context.Context, parties []uuid.UUID) (map[uuid.UUID]ids.AccountID, error) {
		rows, err := d.Conn(ctx).Query(ctx, query, parties)
		if err != nil {
			return nil, err
		}
		out := make(map[uuid.UUID]ids.AccountID, len(parties))
		var id uuid.UUID
		var account ids.AccountID
		_, err = pgx.ForEachRow(rows, []any{&id, &account}, func() error {
			out[id] = account
			return nil
		})
		return out, err
	}
}

func batched[I comparable](one func(context.Context, I) (ids.AccountID, error)) func(context.Context, []I) (map[I]ids.AccountID, error) {
	return func(ctx context.Context, subjects []I) (map[I]ids.AccountID, error) {
		out := make(map[I]ids.AccountID, len(subjects))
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
