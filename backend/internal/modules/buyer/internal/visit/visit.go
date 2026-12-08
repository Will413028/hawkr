package visit

import (
	"context"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/stint"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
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

func (service *Service) Add(ctx context.Context, buyerID int64, id uuid.UUID) error {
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
		_, err := queries.AddVisit(ctx, store.AddVisitParams{
			BuyerID:   buyerID,
			ProductID: id,
			VisitedAt: service.deps.Now().UTC(),
		})
		if err != nil {
			return err
		}
		return events.Publish(ctx, service.deps.Events, model.ProductViewed{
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
	rows, err := store.New(service.deps.DB.Conn(ctx)).ListVisit(ctx, store.ListVisitParams{
		BuyerID:   input.BuyerID,
		HasAfter:  input.After != nil,
		AfterTime: cursor.Time,
		AfterID:   cursor.ID,
		PageLimit: count + 1,
	})
	if err != nil {
		return model.ProductPage{}, err
	}
	items := make([]model.ProductItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, model.ProductItem{ID: row.ProductID, Time: row.VisitedAt})
	}
	return model.ProductPageOf(items, count), nil
}

func (service *Service) Clear(ctx context.Context, buyerID int64) error {
	if err := model.Positive(buyerID); err != nil {
		return err
	}
	return service.deps.DB.InTx(ctx, func(ctx context.Context) error {
		queries := store.New(service.deps.DB.Conn(ctx))
		if _, err := stint.Require(ctx, queries, buyerID, false); err != nil {
			return err
		}
		_, err := queries.ClearVisit(ctx, buyerID)
		return err
	})
}
