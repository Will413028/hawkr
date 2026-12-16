package storeid

import (
	"context"
	"errors"
	"fmt"

	"github.com/Will413028/hawkr/gateway/internal/calleridentity"

	"github.com/Will413028/hawkr/go-pkg/identity"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var ErrNoCurrentStore = errors.New("storeid: account has no current store")

type SellerGetter interface {
	CurrentStoreID(ctx context.Context, accountID int64) (int64, error)
}

type GetterFunc func(ctx context.Context, accountID int64) (int64, error)

func (f GetterFunc) CurrentStoreID(ctx context.Context, accountID int64) (int64, error) {
	return f(ctx, accountID)
}

type Resolver struct{ seller SellerGetter }

func New(seller SellerGetter) *Resolver { return &Resolver{seller: seller} }

func (r *Resolver) CurrentStoreID(ctx context.Context, accountID identity.AccountID) (identity.StoreID, error) {
	rawAccountID := int64(accountID)

	if caller, ok := calleridentity.From(ctx); ok && !caller.IsAdmin && caller.AccountID == rawAccountID {
		if caller.StoreID == 0 {
			return 0, ErrNoCurrentStore
		}
		return identity.StoreID(caller.StoreID), nil
	}

	storeID, err := r.seller.CurrentStoreID(ctx, rawAccountID)
	if err != nil {
		if status.Code(err) == codes.NotFound {
			return 0, ErrNoCurrentStore
		}
		return 0, err
	}
	if storeID == 0 {
		return 0, fmt.Errorf("storeid: legacy seller listener returned empty identity for account %d", rawAccountID)
	}
	return identity.StoreID(storeID), nil
}
