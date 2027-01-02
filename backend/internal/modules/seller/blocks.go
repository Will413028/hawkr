package seller

import (
	"context"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type BlockedBuyerCursor = model.BlockedBuyerCursor

type BlockedBuyerListInput = model.BlockedBuyerListInput

type BlockedBuyer = model.BlockedBuyer

type BlockedBuyerPage = model.BlockedBuyerPage

func (m *Module) BlockBuyer(ctx context.Context, storeID ids.StoreID, buyerID ids.BuyerID) (bool, error) {
	return m.block.Add(ctx, storeID, buyerID)
}

func (m *Module) UnblockBuyer(ctx context.Context, storeID ids.StoreID, buyerID ids.BuyerID) (bool, error) {
	return m.block.Remove(ctx, storeID, buyerID)
}

func (m *Module) ListBlockedBuyers(ctx context.Context, input BlockedBuyerListInput) (BlockedBuyerPage, error) {
	return m.block.List(ctx, input)
}

func (m *Module) StoreBlocksBuyer(ctx context.Context, storeID ids.StoreID, buyerID ids.BuyerID) (bool, error) {
	return m.block.Blocks(ctx, storeID, buyerID)
}

func (m *Module) StoresBlockingBuyer(ctx context.Context, buyerID ids.BuyerID, storeIDs []ids.StoreID) (map[ids.StoreID]bool, error) {
	return m.block.Blocking(ctx, buyerID, storeIDs)
}

func (m *Module) BuyersBlockedByStore(ctx context.Context, storeID ids.StoreID, buyerIDs []ids.BuyerID) (map[ids.BuyerID]bool, error) {
	return m.block.BlockedBuyers(ctx, storeID, buyerIDs)
}

func (m *Module) OnBuyerErasable(ctx context.Context, e buyer.BuyerErasable) error {
	return m.block.EnqueueClear(ctx, e.BuyerID)
}

func (m *Module) ClearErasableBuyerBlocks(ctx context.Context, buyerID ids.BuyerID) error {
	return m.block.Clear(ctx, buyerID)
}

func (m *Module) SweepBuyerBlocks(ctx context.Context) error {
	return m.block.Sweep(ctx)
}
