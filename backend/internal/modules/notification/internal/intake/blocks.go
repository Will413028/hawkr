package intake

import (
	"context"
	"fmt"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/registry"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func Blocked(ctx context.Context, r registry.Resolver, self registry.Principal, actors []registry.Actor) (bool, error) {
	if self.ID() == uuid.Nil() {
		return false, nil
	}
	for _, a := range actors {
		blocked, err := blockedBetween(ctx, r, self, a.Principal)
		if err != nil || blocked {
			return blocked, err
		}
	}
	return false, nil
}

func blockedBetween(ctx context.Context, r registry.Resolver, self, other registry.Principal) (bool, error) {
	selfBuyer, selfIsBuyer := self.Buyer()
	otherBuyer, otherIsBuyer := other.Buyer()
	selfStore, selfIsStore := self.Store()
	otherStore, otherIsStore := other.Store()
	switch {
	case selfIsBuyer && otherIsBuyer:
		return r.BuyersBlockedBetween(ctx, selfBuyer, otherBuyer)
	case selfIsBuyer && otherIsStore:
		return eitherBlocks(ctx, r, selfBuyer, otherStore)
	case selfIsStore && otherIsBuyer:
		return eitherBlocks(ctx, r, otherBuyer, selfStore)
	case selfIsStore && otherIsStore:
		return false, nil
	}
	return false, fmt.Errorf("封鎖檢查的身分面 %q、%q 不合法", self.Side(), other.Side())
}

func eitherBlocks(ctx context.Context, r registry.Resolver, buyerID ids.BuyerID, storeID ids.StoreID) (bool, error) {
	byBuyer, err := r.BuyerBlocksStore(ctx, buyerID, storeID)
	if err != nil || byBuyer {
		return byBuyer, err
	}
	return r.StoreBlocksBuyer(ctx, storeID, buyerID)
}
