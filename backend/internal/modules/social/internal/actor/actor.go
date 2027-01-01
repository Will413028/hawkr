package actor

import (
	"context"
	"fmt"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/visibility"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Buyers interface {
	LockActive(ctx context.Context, buyerID int64) error
	RequireUnrestricted(ctx context.Context, buyerID int64) error
	AccountIDByBuyerID(ctx context.Context, buyerID int64) (uuid.UUID, error)
}

type StoreBlocks interface {
	StoreBlocksBuyer(ctx context.Context, storeID, buyerID int64) (bool, error)
}

type Resolver struct {
	Buyers Buyers
	Blocks StoreBlocks
}

func ViewerFor(c model.Caller, ownerStoreID int64) visibility.Viewer {
	if c.OwnsStore(ownerStoreID) {
		return visibility.Anonymous
	}
	return visibility.Viewer{BuyerID: c.BuyerID}
}

func (r Resolver) requireBuyer(ctx context.Context, buyerID int64) error {
	if buyerID <= 0 {
		return apperr.ForUser(apperr.KindPermissionDenied, text.CallerBuyerRequired(uitext.LocaleFrom(ctx)))
	}
	if err := r.Buyers.LockActive(ctx, buyerID); err != nil {
		return err
	}
	return r.Buyers.RequireUnrestricted(ctx, buyerID)
}

func (r Resolver) buyerWrite(ctx context.Context, buyerID, storeID int64) error {
	if err := r.requireBuyer(ctx, buyerID); err != nil {
		return err
	}
	blocked, err := r.Blocks.StoreBlocksBuyer(ctx, storeID, buyerID)
	if err != nil {
		return fmt.Errorf("social：讀取店家 %d 的封鎖：%w", storeID, err)
	}
	if blocked {
		return apperr.ForUser(apperr.KindPermissionDenied, text.BlockStoreBlockedBuyer(uitext.LocaleFrom(ctx)))
	}
	return nil
}

func (r Resolver) ForWrite(ctx context.Context, c model.Caller, ownerStoreID int64, storeCap seller.Capability) (model.Actor, error) {
	if c.OwnsStore(ownerStoreID) {
		if err := seller.Authorize(uitext.LocaleFrom(ctx), *c.Store, storeCap); err != nil {
			return model.Actor{}, err
		}
		return model.Actor{Kind: model.ActorStore, ID: c.Store.StoreID}, nil
	}
	if err := r.buyerWrite(ctx, c.BuyerID, ownerStoreID); err != nil {
		return model.Actor{}, err
	}
	return model.Actor{Kind: model.ActorBuyer, ID: c.BuyerID}, nil
}

func (r Resolver) ForAuthor(ctx context.Context, c model.Caller, author model.Actor, ownerStoreID int64, storeCap seller.Capability) error {
	if author.Kind == model.ActorStore {
		return seller.Authorize(uitext.LocaleFrom(ctx), *c.Store, storeCap)
	}
	return r.buyerWrite(ctx, author.ID, ownerStoreID)
}

func (r Resolver) ForBuyerWrite(ctx context.Context, buyerID, storeID int64) error {
	return r.buyerWrite(ctx, buyerID, storeID)
}

func (r Resolver) ForSelfService(ctx context.Context, buyerID int64) error {
	return r.requireBuyer(ctx, buyerID)
}

func ForViewer(c model.Caller, ownerStoreID int64) (a model.Actor, ok bool) {
	switch {
	case c.OwnsStore(ownerStoreID):
		return model.Actor{Kind: model.ActorStore, ID: c.Store.StoreID}, true
	case c.BuyerID != 0:
		return model.Actor{Kind: model.ActorBuyer, ID: c.BuyerID}, true
	}
	return model.Actor{}, false
}
