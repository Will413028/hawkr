package block

import (
	"cmp"
	"context"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/stint"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/pagination"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Deps struct {
	DB  *db.DB
	Now func() time.Time
}

type Service struct {
	deps Deps
}

func New(deps Deps) *Service { return &Service{deps: deps} }

func (service *Service) AddBuyer(ctx context.Context, buyerID, targetBuyerID ids.BuyerID) (bool, error) {
	if err := model.Positive(buyerID, targetBuyerID); err != nil {
		return false, err
	}
	if buyerID == targetBuyerID {
		return false, apperr.ForUser(apperr.KindInvalidInput, text.BuyerCannotBlockSelf(uitext.LocaleFrom(ctx)))
	}
	changed := false
	err := service.deps.DB.InTx(ctx, func(ctx context.Context) error {
		queries := store.New(service.deps.DB.Conn(ctx))
		if err := lockPair(ctx, queries, buyerID, targetBuyerID); err != nil {
			return err
		}
		count, err := queries.AddBlockedBuyer(ctx, store.AddBlockedBuyerParams{
			BlockerBuyerID: buyerID,
			BlockedBuyerID: targetBuyerID,
			CreatedAt:      service.deps.Now().UTC(),
		})
		changed = count > 0
		return err
	})
	return changed && err == nil, err
}

func lockPair(ctx context.Context, queries *store.Queries, initiatorID, targetID ids.BuyerID) error {
	lockTarget := func() error {
		target, err := queries.LockBuyerShared(ctx, targetID)
		if err != nil {
			return model.Error(ctx, err)
		}
		if target.Status == string(model.Closed) {
			return apperr.ForUser(apperr.KindNotFound, text.BuyerClosed(uitext.LocaleFrom(ctx)))
		}
		return nil
	}
	lockInitiator := func() error {
		_, err := stint.Require(ctx, queries, initiatorID, true)
		return err
	}
	if initiatorID.Compare(targetID) < 0 {
		if err := lockInitiator(); err != nil {
			return err
		}
		return lockTarget()
	}
	if err := lockTarget(); err != nil {
		return err
	}
	return lockInitiator()
}

func (service *Service) RemoveBuyer(ctx context.Context, buyerID, targetBuyerID ids.BuyerID) (bool, error) {
	if err := model.Positive(buyerID, targetBuyerID); err != nil {
		return false, err
	}
	changed := false
	err := service.deps.DB.InTx(ctx, func(ctx context.Context) error {
		queries := store.New(service.deps.DB.Conn(ctx))
		if _, err := stint.Require(ctx, queries, buyerID, false); err != nil {
			return err
		}
		count, err := queries.RemoveBlockedBuyer(ctx, store.RemoveBlockedBuyerParams{BlockerBuyerID: buyerID, BlockedBuyerID: targetBuyerID})
		changed = count > 0
		return err
	})
	return changed && err == nil, err
}

func (service *Service) AddStore(ctx context.Context, buyerID ids.BuyerID, storeID ids.StoreID) (bool, error) {
	if err := cmp.Or(model.Positive(buyerID), model.Positive(storeID)); err != nil {
		return false, err
	}
	changed := false
	err := service.deps.DB.InTx(ctx, func(ctx context.Context) error {
		queries := store.New(service.deps.DB.Conn(ctx))
		if _, err := stint.Require(ctx, queries, buyerID, true); err != nil {
			return err
		}
		count, err := queries.AddBlockedStore(ctx, store.AddBlockedStoreParams{
			BlockerBuyerID: buyerID,
			StoreID:        storeID,
			CreatedAt:      service.deps.Now().UTC(),
		})
		changed = count > 0
		return err
	})
	return changed && err == nil, err
}

func (service *Service) RemoveStore(ctx context.Context, buyerID ids.BuyerID, storeID ids.StoreID) (bool, error) {
	if err := cmp.Or(model.Positive(buyerID), model.Positive(storeID)); err != nil {
		return false, err
	}
	changed := false
	err := service.deps.DB.InTx(ctx, func(ctx context.Context) error {
		queries := store.New(service.deps.DB.Conn(ctx))
		if _, err := stint.Require(ctx, queries, buyerID, false); err != nil {
			return err
		}
		count, err := queries.RemoveBlockedStore(ctx, store.RemoveBlockedStoreParams{BlockerBuyerID: buyerID, StoreID: storeID})
		changed = count > 0
		return err
	})
	return changed && err == nil, err
}

func (service *Service) ListBuyers(ctx context.Context, input model.BlockedBuyerListInput) (model.BlockedBuyerPage, error) {
	if err := model.Positive(input.BuyerID); err != nil {
		return model.BlockedBuyerPage{}, err
	}
	if input.After != nil && !input.After.Valid() {
		return model.BlockedBuyerPage{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "invalid page cursor")
	}
	size, err := pagination.PageSize(input.PageSize, 20, 100)
	if err != nil {
		return model.BlockedBuyerPage{}, err
	}
	cursor := model.BlockedBuyerCursor{}
	if input.After != nil {
		cursor = *input.After
	}
	rows, err := store.New(service.deps.DB.Conn(ctx)).ListBlockedBuyers(ctx, store.ListBlockedBuyersParams{
		BlockerBuyerID: input.BuyerID,
		HasAfter:       input.After != nil,
		AfterTime:      cursor.Time,
		AfterID:        cursor.BuyerID.UUID(),
		PageLimit:      size + 1,
	})
	if err != nil {
		return model.BlockedBuyerPage{}, err
	}
	items := make([]model.BlockedBuyerItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, model.BlockedBuyerItem{BuyerID: row.BlockedBuyerID, Time: row.CreatedAt})
	}
	page := model.BlockedBuyerPage{Items: items}
	if len(items) > int(size) {
		page.Items = items[:size]
		last := page.Items[len(page.Items)-1]
		page.Next = &model.BlockedBuyerCursor{Time: last.Time, BuyerID: last.BuyerID}
	}
	return page, nil
}

func (service *Service) ListStores(ctx context.Context, input model.BlockedStoreListInput) (model.BlockedStorePage, error) {
	if err := model.Positive(input.BuyerID); err != nil {
		return model.BlockedStorePage{}, err
	}
	if input.After != nil && !input.After.Valid() {
		return model.BlockedStorePage{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "invalid page cursor")
	}
	size, err := pagination.PageSize(input.PageSize, 20, 100)
	if err != nil {
		return model.BlockedStorePage{}, err
	}
	cursor := model.BlockedStoreCursor{}
	if input.After != nil {
		cursor = *input.After
	}
	rows, err := store.New(service.deps.DB.Conn(ctx)).ListBlockedStores(ctx, store.ListBlockedStoresParams{
		BlockerBuyerID: input.BuyerID,
		HasAfter:       input.After != nil,
		AfterTime:      cursor.Time,
		AfterID:        cursor.StoreID.UUID(),
		PageLimit:      size + 1,
	})
	if err != nil {
		return model.BlockedStorePage{}, err
	}
	items := make([]model.BlockedStoreItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, model.BlockedStoreItem{StoreID: row.StoreID, Time: row.CreatedAt})
	}
	page := model.BlockedStorePage{Items: items}
	if len(items) > int(size) {
		page.Items = items[:size]
		last := page.Items[len(page.Items)-1]
		page.Next = &model.BlockedStoreCursor{Time: last.Time, StoreID: last.StoreID}
	}
	return page, nil
}

func (service *Service) IsBlockingStore(ctx context.Context, buyerID ids.BuyerID, storeID ids.StoreID) (bool, error) {
	if err := cmp.Or(model.Positive(buyerID), model.Positive(storeID)); err != nil {
		return false, err
	}
	return store.New(service.deps.DB.Conn(ctx)).IsBlockingStore(ctx, store.IsBlockingStoreParams{BlockerBuyerID: buyerID, StoreID: storeID})
}

func (service *Service) IsBlockedBetween(ctx context.Context, buyerA, buyerB ids.BuyerID) (bool, error) {
	if err := model.Positive(buyerA, buyerB); err != nil {
		return false, err
	}
	return store.New(service.deps.DB.Conn(ctx)).IsBlockedBetweenBuyers(ctx, store.IsBlockedBetweenBuyersParams{BuyerA: buyerA, BuyerB: buyerB})
}
