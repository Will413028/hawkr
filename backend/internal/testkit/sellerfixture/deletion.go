//go:build integration

package sellerfixture

import (
	"context"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func RequestDeletion(ctx context.Context, d *db.DB, accounts *Identity, buyers *buyer.Module, sellers *seller.Module, accountID ids.AccountID, ordersOpen bool) error {
	return d.InTx(ctx, func(ctx context.Context) error {
		if _, err := accounts.LockAccount(ctx, accountID); err != nil {
			return err
		}
		buyerID, err := buyers.CurrentBuyerID(ctx, accountID)
		if err != nil {
			return err
		}
		store, err := sellers.CurrentStore(ctx, accountID)
		hasStore := err == nil
		if err != nil && apperr.KindOf(err) != apperr.KindNotFound {
			return err
		}
		lock := func() error {
			if err := buyers.LockForDeletion(ctx, buyerID); err != nil {
				return err
			}
			if !hasStore {
				return nil
			}
			return sellers.LockForDeletion(ctx, store.StoreID)
		}
		if err := lock(); err != nil {
			return err
		}
		if ordersOpen {
			if err := accounts.BeginDeletion(ctx, accountID); err != nil {
				return err
			}
			if err := buyers.BeginDeletion(ctx, buyerID); err != nil {
				return err
			}
			if !hasStore {
				return nil
			}
			return sellers.BeginDeletion(ctx, store.StoreID)
		}
		if err := lock(); err != nil {
			return err
		}
		if err := buyers.CloseForDeletion(ctx, buyerID); err != nil {
			return err
		}
		if hasStore {
			if err := sellers.CloseForDeletion(ctx, store.StoreID); err != nil {
				return err
			}
		}
		return accounts.DeleteAccount(ctx, accountID)
	})
}
