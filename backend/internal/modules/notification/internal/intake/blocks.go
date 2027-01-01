package intake

import (
	"context"
	"fmt"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/registry"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func Blocked(ctx context.Context, r registry.Resolver, self registry.Principal, actors []registry.Actor) (bool, error) {
	if self.ID == uuid.Nil() {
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
	switch {
	case self.Side == model.AudienceBuyer && other.Side == model.AudienceBuyer:
		return r.BuyersBlockedBetween(ctx, ids.From[ids.BuyerID](self.ID), ids.From[ids.BuyerID](other.ID))
	case self.Side == model.AudienceBuyer && other.Side == model.AudienceStore:
		return eitherBlocks(ctx, r, ids.From[ids.BuyerID](self.ID), other.ID)
	case self.Side == model.AudienceStore && other.Side == model.AudienceBuyer:
		return eitherBlocks(ctx, r, ids.From[ids.BuyerID](other.ID), self.ID)
	case self.Side == model.AudienceStore && other.Side == model.AudienceStore:
		return false, nil
	}
	return false, fmt.Errorf("封鎖檢查的身分面 %q、%q 不合法", self.Side, other.Side)
}

func eitherBlocks(ctx context.Context, r registry.Resolver, buyerID ids.BuyerID, storeID uuid.UUID) (bool, error) {
	byBuyer, err := r.BuyerBlocksStore(ctx, buyerID, storeID)
	if err != nil || byBuyer {
		return byBuyer, err
	}
	return r.StoreBlocksBuyer(ctx, storeID, buyerID)
}
