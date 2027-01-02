package block

import (
	"cmp"
	"context"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/pagination"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Deps struct {
	DB   *db.DB
	Jobs jobs.Enqueuer
	Now  func() time.Time

	Parties      retention.PartyAccounts
	Preservation *preservation.Module
}

type Service struct {
	d    Deps
	gate retention.Gate
}

func New(d Deps) *Service {
	return &Service{d: d, gate: retention.NewGate(d.Preservation, d.Parties)}
}

func (s *Service) Add(ctx context.Context, storeID ids.StoreID, buyerID ids.BuyerID) (bool, error) {
	if err := cmp.Or(model.Positive(storeID), model.Positive(buyerID)); err != nil {
		return false, err
	}
	changed := false
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		queries := store.New(s.d.DB.Conn(ctx))
		exists, err := queries.StoreExists(ctx, storeID)
		if err != nil {
			return err
		}
		if !exists {
			return apperr.ForUser(apperr.KindNotFound, text.StoreNotFound(uitext.LocaleFrom(ctx)))
		}
		count, err := queries.AddStoreBlock(ctx, store.AddStoreBlockParams{StoreID: storeID, BuyerID: buyerID, CreatedAt: s.d.Now().UTC()})
		changed = count > 0
		return err
	})
	return changed && err == nil, err
}

func (s *Service) Remove(ctx context.Context, storeID ids.StoreID, buyerID ids.BuyerID) (bool, error) {
	if err := cmp.Or(model.Positive(storeID), model.Positive(buyerID)); err != nil {
		return false, err
	}
	count, err := store.New(s.d.DB.Conn(ctx)).RemoveStoreBlock(ctx, store.RemoveStoreBlockParams{StoreID: storeID, BuyerID: buyerID})
	return count > 0, err
}

func (s *Service) List(ctx context.Context, input model.BlockedBuyerListInput) (model.BlockedBuyerPage, error) {
	if err := model.Positive(input.StoreID); err != nil {
		return model.BlockedBuyerPage{}, err
	}
	if input.After != nil && !input.After.Valid() {
		return model.BlockedBuyerPage{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "page cursor is invalid")
	}
	size, err := pagination.PageSize(input.PageSize, 20, 100)
	if err != nil {
		return model.BlockedBuyerPage{}, err
	}
	cursor := model.BlockedBuyerCursor{}
	if input.After != nil {
		cursor = *input.After
	}
	rows, err := store.New(s.d.DB.Conn(ctx)).ListStoreBlocks(ctx, store.ListStoreBlocksParams{
		StoreID:   input.StoreID,
		HasAfter:  input.After != nil,
		AfterTime: cursor.Time,
		AfterID:   cursor.BuyerID.UUID(),
		PageLimit: size + 1,
	})
	if err != nil {
		return model.BlockedBuyerPage{}, err
	}
	items := make([]model.BlockedBuyer, 0, len(rows))
	for _, row := range rows {
		items = append(items, model.BlockedBuyer{BuyerID: row.BuyerID, BlockedAt: row.CreatedAt})
	}
	page := model.BlockedBuyerPage{Items: items}
	if len(items) > int(size) {
		page.Items = items[:size]
		last := page.Items[len(page.Items)-1]
		page.Next = &model.BlockedBuyerCursor{Time: last.BlockedAt, BuyerID: last.BuyerID}
	}
	return page, nil
}

func (s *Service) Blocks(ctx context.Context, storeID ids.StoreID, buyerID ids.BuyerID) (bool, error) {
	if err := cmp.Or(model.Positive(storeID), model.Positive(buyerID)); err != nil {
		return false, err
	}
	return store.New(s.d.DB.Conn(ctx)).StoreBlocksBuyer(ctx, store.StoreBlocksBuyerParams{StoreID: storeID, BuyerID: buyerID})
}

func (s *Service) Blocking(ctx context.Context, buyerID ids.BuyerID, storeIDs []ids.StoreID) (map[ids.StoreID]bool, error) {
	if err := model.Positive(buyerID); err != nil {
		return nil, err
	}
	if err := model.BatchIDs(storeIDs); err != nil {
		return nil, err
	}
	matched, err := store.New(s.d.DB.Conn(ctx)).StoresBlockingBuyer(ctx, store.StoresBlockingBuyerParams{BuyerID: buyerID, Column2: ids.UUIDs(storeIDs)})
	if err != nil {
		return nil, err
	}
	result := make(map[ids.StoreID]bool, len(matched))
	for _, id := range matched {
		result[id] = true
	}
	return result, nil
}

func (s *Service) BlockedBuyers(ctx context.Context, storeID ids.StoreID, buyerIDs []ids.BuyerID) (map[ids.BuyerID]bool, error) {
	if err := model.Positive(storeID); err != nil {
		return nil, err
	}
	if err := model.BatchIDs(buyerIDs); err != nil {
		return nil, err
	}
	blocked, err := store.New(s.d.DB.Conn(ctx)).BuyersBlockedByStore(ctx, store.BuyersBlockedByStoreParams{StoreID: storeID, Column2: ids.UUIDs(buyerIDs)})
	if err != nil {
		return nil, err
	}
	result := make(map[ids.BuyerID]bool, len(blocked))
	for _, id := range blocked {
		result[id] = true
	}
	return result, nil
}
