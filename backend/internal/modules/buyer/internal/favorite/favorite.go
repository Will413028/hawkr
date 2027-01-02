package favorite

import (
	"context"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/stint"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/pagination"
)

type Deps struct {
	DB     *db.DB
	Events *events.Bus
	Now    func() time.Time
}

type Service struct {
	deps Deps
}

func New(deps Deps) *Service { return &Service{deps: deps} }

func (service *Service) Add(ctx context.Context, buyerID ids.BuyerID, id ids.ProductID) error {
	if err := model.Positive(buyerID); err != nil {
		return err
	}
	if err := model.NonNil(id); err != nil {
		return err
	}
	return service.deps.DB.InTx(ctx, func(ctx context.Context) error {
		queries := store.New(service.deps.DB.Conn(ctx))
		if _, err := stint.Require(ctx, queries, buyerID, true); err != nil {
			return err
		}
		count, err := queries.AddFavorite(ctx, store.AddFavoriteParams{
			BuyerID:   buyerID,
			ProductID: id,
			CreatedAt: service.deps.Now().UTC(),
		})
		if err != nil {
			return err
		}
		if count == 0 {
			return nil
		}
		return events.Publish(ctx, service.deps.Events, model.FavoriteAdded{
			OccurredAt: service.deps.Now().UTC(),
			EventID:    uuid.NewV7(),
			BuyerID:    buyerID,
			ProductID:  id,
		})
	})
}

func (service *Service) List(ctx context.Context, input model.ProductListInput) (model.ProductPage, error) {
	if input.After != nil {
		if err := model.NonNil(input.After.ID); err != nil {
			return model.ProductPage{}, err
		}
	}
	if err := model.Positive(input.BuyerID); err != nil {
		return model.ProductPage{}, err
	}
	count, err := pagination.PageSize(input.PageSize, 20, 100)
	if err != nil {
		return model.ProductPage{}, err
	}
	cursor := model.ProductCursor{}
	if input.After != nil {
		cursor = *input.After
	}
	rows, err := store.New(service.deps.DB.Conn(ctx)).ListFavorite(ctx, store.ListFavoriteParams{
		BuyerID:   input.BuyerID,
		HasAfter:  input.After != nil,
		AfterTime: cursor.Time,
		AfterID:   cursor.ID.UUID(),
		PageLimit: count + 1,
	})
	if err != nil {
		return model.ProductPage{}, err
	}
	items := make([]model.ProductItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, model.ProductItem{ID: row.ProductID, Time: row.CreatedAt})
	}
	return model.ProductPageOf(items, count), nil
}

func (service *Service) Remove(ctx context.Context, buyerID ids.BuyerID, id ids.ProductID) error {
	if err := model.Positive(buyerID); err != nil {
		return err
	}
	if err := model.NonNil(id); err != nil {
		return err
	}
	return service.deps.DB.InTx(ctx, func(ctx context.Context) error {
		queries := store.New(service.deps.DB.Conn(ctx))
		if _, err := stint.Require(ctx, queries, buyerID, false); err != nil {
			return err
		}
		count, err := queries.RemoveFavorite(ctx, store.RemoveFavoriteParams{BuyerID: buyerID, ProductID: id})
		if err != nil {
			return err
		}
		if count > 0 {
			return events.Publish(ctx, service.deps.Events, model.FavoriteRemoved{
				OccurredAt: service.deps.Now().UTC(),
				EventID:    uuid.NewV7(),
				BuyerID:    buyerID,
				ProductID:  id,
			})
		}
		return nil
	})
}

func (service *Service) Check(ctx context.Context, buyerID ids.BuyerID, id ids.ProductID) (bool, error) {
	if err := model.Positive(buyerID); err != nil {
		return false, err
	}
	if err := model.NonNil(id); err != nil {
		return false, err
	}
	return store.New(service.deps.DB.Conn(ctx)).CheckFavorite(ctx, store.CheckFavoriteParams{BuyerID: buyerID, ProductID: id})
}

func (service *Service) IDs(ctx context.Context, buyerID ids.BuyerID) ([]ids.ProductID, error) {
	if err := model.Positive(buyerID); err != nil {
		return nil, err
	}
	result, err := store.New(service.deps.DB.Conn(ctx)).FavoriteIDs(ctx, buyerID)
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (service *Service) Count(ctx context.Context, buyerID ids.BuyerID) (int64, error) {
	if err := model.Positive(buyerID); err != nil {
		return 0, err
	}
	return store.New(service.deps.DB.Conn(ctx)).CountFavorite(ctx, buyerID)
}

func (service *Service) BatchCheck(ctx context.Context, buyerID ids.BuyerID, idList []ids.ProductID) (map[ids.ProductID]bool, error) {
	if err := model.Positive(buyerID); err != nil {
		return nil, err
	}
	if err := model.BatchUUIDs(idList); err != nil {
		return nil, err
	}
	rows, err := store.New(service.deps.DB.Conn(ctx)).BatchFavorite(ctx, store.BatchFavoriteParams{BuyerID: buyerID, Column2: ids.UUIDs(idList)})
	if err != nil {
		return nil, err
	}
	result := map[ids.ProductID]bool{}
	for _, id := range idList {
		result[id] = false
	}
	for _, id := range rows {
		result[id] = true
	}
	return result, err
}
