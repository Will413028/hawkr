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
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Buyers interface {
	LockActive(ctx context.Context, buyerID ids.BuyerID) error
	RequireUnrestricted(ctx context.Context, buyerID ids.BuyerID) error
	AccountIDByBuyerID(ctx context.Context, buyerID ids.BuyerID) (ids.AccountID, error)
}

type StoreBlocks interface {
	StoreBlocksBuyer(ctx context.Context, storeID uuid.UUID, buyerID ids.BuyerID) (bool, error)
}

type Resolver struct {
	Buyers Buyers
	Blocks StoreBlocks
}

func ViewerFor(c model.Caller, ownerStoreID uuid.UUID) visibility.Viewer {
	if c.OwnsStore(ownerStoreID) {
		return visibility.Anonymous
	}
	return visibility.Viewer{BuyerID: c.BuyerID}
}

func (r Resolver) requireBuyer(ctx context.Context, buyerID ids.BuyerID) error {
	if buyerID.IsZero() {
		return apperr.ForUser(apperr.KindPermissionDenied, text.CallerBuyerRequired(uitext.LocaleFrom(ctx)))
	}
	if err := r.Buyers.LockActive(ctx, buyerID); err != nil {
		return err
	}
	return r.Buyers.RequireUnrestricted(ctx, buyerID)
}

func (r Resolver) buyerWrite(ctx context.Context, buyerID ids.BuyerID, storeID uuid.UUID) error {
	if err := r.requireBuyer(ctx, buyerID); err != nil {
		return err
	}
	blocked, err := r.Blocks.StoreBlocksBuyer(ctx, storeID, buyerID)
	if err != nil {
		return fmt.Errorf("social：讀取店家 %s 的封鎖：%w", storeID, err)
	}
	if blocked {
		return apperr.ForUser(apperr.KindPermissionDenied, text.BlockStoreBlockedBuyer(uitext.LocaleFrom(ctx)))
	}
	return nil
}

func (r Resolver) ForWrite(ctx context.Context, c model.Caller, ownerStoreID uuid.UUID, storeCap seller.Capability) (model.Actor, error) {
	if c.OwnsStore(ownerStoreID) {
		if err := seller.Authorize(uitext.LocaleFrom(ctx), *c.Store, storeCap); err != nil {
			return model.Actor{}, err
		}
		return model.Actor{Kind: model.ActorStore, ID: c.Store.StoreID}, nil
	}
	if err := r.buyerWrite(ctx, c.BuyerID, ownerStoreID); err != nil {
		return model.Actor{}, err
	}
	return model.BuyerActor(c.BuyerID), nil
}

func (r Resolver) ForAuthor(ctx context.Context, c model.Caller, author model.Actor, ownerStoreID uuid.UUID, storeCap seller.Capability) error {
	if buyerID, ok := author.Buyer(); ok {
		return r.buyerWrite(ctx, buyerID, ownerStoreID)
	}
	if author.Kind != model.ActorStore {
		return fmt.Errorf("social：作者種類 %q 不認得", author.Kind)
	}
	return seller.Authorize(uitext.LocaleFrom(ctx), *c.Store, storeCap)
}

func (r Resolver) ForBuyerWrite(ctx context.Context, buyerID ids.BuyerID, storeID uuid.UUID) error {
	return r.buyerWrite(ctx, buyerID, storeID)
}

func (r Resolver) ForSelfService(ctx context.Context, buyerID ids.BuyerID) error {
	return r.requireBuyer(ctx, buyerID)
}

func ForViewer(c model.Caller, ownerStoreID uuid.UUID) (a model.Actor, ok bool) {
	switch {
	case c.OwnsStore(ownerStoreID):
		return model.Actor{Kind: model.ActorStore, ID: c.Store.StoreID}, true
	case !c.BuyerID.IsZero():
		return model.BuyerActor(c.BuyerID), true
	}
	return model.Actor{}, false
}
