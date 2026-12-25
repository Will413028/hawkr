package restock

import (
	"context"
	"errors"
	"slices"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/stint"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/pagination"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

var purgeSKUHolds = preservation.Policy[int64]{Job: "catalog.restock_purge_sku", Buyers: preservation.Self}

type Deps struct {
	DB     *db.DB
	Events *events.Bus
	SKUs   model.SKUs
	Buyers func(context.Context, []int64) (map[int64]int64, error)
	Now    func() time.Time
}

type Service struct {
	deps Deps
	gate preservation.Gate
}

func New(deps Deps) *Service {
	return &Service{deps: deps, gate: preservation.NewBuyerGate(preservation.New(deps.DB, deps.Now), deps.Buyers)}
}

func (service *Service) Subscribe(ctx context.Context, buyerID int64, productID, skuID uuid.UUID) error {
	if err := model.Positive(buyerID); err != nil {
		return err
	}
	if err := model.NonNil(productID, skuID); err != nil {
		return err
	}
	return service.deps.DB.InTx(ctx, func(ctx context.Context) error {
		queries := store.New(service.deps.DB.Conn(ctx))
		if _, err := stint.Require(ctx, queries, buyerID, false); err != nil {
			return err
		}
		if service.deps.SKUs == nil {
			return errors.New("buyer：補貨訂閱需要 SKUs 守衛")
		}
		found, err := service.deps.SKUs.LockForSubscription(ctx, productID, skuID)
		if err != nil {
			return err
		}
		if !found {
			return apperr.ForUser(apperr.KindNotFound, text.BuyerSkuNotFound(uitext.LocaleFrom(ctx)))
		}
		return queries.SubscribeRestock(ctx, store.SubscribeRestockParams{
			BuyerID:   buyerID,
			SkuID:     skuID,
			ProductID: productID,
			CreatedAt: service.deps.Now().UTC(),
		})
	})
}

func (service *Service) Unsubscribe(ctx context.Context, buyerID int64, skuID uuid.UUID) error {
	if err := model.Positive(buyerID); err != nil {
		return err
	}
	if err := model.NonNil(skuID); err != nil {
		return err
	}
	return service.deps.DB.InTx(ctx, func(ctx context.Context) error {
		queries := store.New(service.deps.DB.Conn(ctx))
		if _, err := stint.Require(ctx, queries, buyerID, false); err != nil {
			return err
		}
		return queries.UnsubscribeRestock(ctx, store.UnsubscribeRestockParams{BuyerID: buyerID, SkuID: skuID})
	})
}

func (service *Service) PurgeSKUs(ctx context.Context, skuIDs []uuid.UUID) error {
	if len(skuIDs) == 0 {
		return nil
	}
	if err := model.NonNil(skuIDs...); err != nil {
		return err
	}
	return service.deps.DB.InTx(ctx, func(ctx context.Context) error {
		queries := store.New(service.deps.DB.Conn(ctx))
		subscribers, err := queries.LockRestockSubscribersOfSKUs(ctx, skuIDs)
		if err != nil || len(subscribers) == 0 {
			return err
		}
		free, _, err := purgeSKUHolds.Split(ctx, service.gate, slices.Compact(subscribers))
		if err != nil || len(free) == 0 {
			return err
		}
		return queries.PurgeRestockSKUs(ctx, store.PurgeRestockSKUsParams{SkuIds: skuIDs, BuyerIds: free})
	})
}

func (service *Service) SubscribedSKUs(ctx context.Context, after uuid.UUID, limit int) ([]uuid.UUID, error) {
	if limit < 1 || limit > model.MaxBatchSize {
		return nil, apperr.DeveloperOnly(apperr.KindInvalidInput, "restock batch size must be 1 to 100")
	}
	return store.New(service.deps.DB.Conn(ctx)).ListRestockSubscribedSKUs(ctx, store.ListRestockSubscribedSKUsParams{AfterSkuID: after, MaxRows: int32(limit)}) //nolint:gosec // 上面已限制在 1 到 100
}

func (service *Service) FanOut(ctx context.Context, input model.FanOutInput) (int, bool, error) {
	if err := model.NonNil(input.ProductID, input.SKUID); err != nil {
		return 0, false, err
	}
	if input.Limit < 1 || input.Limit > model.MaxBatchSize {
		return 0, false, apperr.DeveloperOnly(apperr.KindInvalidInput, "restock batch size must be 1 to 100")
	}
	if input.OccurredAt.IsZero() {
		return 0, false, apperr.DeveloperOnly(apperr.KindInvalidInput, "restock event time is required")
	}
	if _, ok := db.TxFrom(ctx); ok {
		return 0, false, apperr.DeveloperOnly(apperr.KindFailedPrecondition, "restock batching must start outside a transaction")
	}
	skuID, limit := input.SKUID, input.Limit
	var (
		notified int
		more     bool
	)
	err := service.deps.DB.InTx(ctx, func(ctx context.Context) error {
		queries := store.New(service.deps.DB.Conn(ctx))
		buyerIDs, err := queries.FanOut(ctx, store.FanOutParams{SkuID: skuID, BatchLimit: limit})
		if err != nil {
			return err
		}
		notified = len(buyerIDs)
		for _, buyerID := range buyerIDs {
			if err := events.Publish(ctx, service.deps.Events, model.RestockTargeted{
				OccurredAt:  input.OccurredAt.UTC(),
				EventID:     uuid.NewV7(),
				BuyerID:     buyerID,
				ProductID:   input.ProductID,
				SKUID:       skuID,
				ProductName: input.ProductName,
				ImageKey:    input.ImageKey,
			}); err != nil {
				return err
			}
		}
		more, err = queries.HasRestock(ctx, skuID)
		return err
	})
	if err != nil {
		return 0, false, err
	}
	return notified, more, nil
}

func (service *Service) BatchCheck(ctx context.Context, buyerID int64, ids []uuid.UUID) (map[uuid.UUID]bool, error) {
	if err := model.Positive(buyerID); err != nil {
		return nil, err
	}
	if err := model.BatchUUIDs(ids); err != nil {
		return nil, err
	}
	rows, err := store.New(service.deps.DB.Conn(ctx)).BatchRestock(ctx, store.BatchRestockParams{BuyerID: buyerID, Column2: ids})
	if err != nil {
		return nil, err
	}
	result := map[uuid.UUID]bool{}
	for _, id := range ids {
		result[id] = false
	}
	for _, id := range rows {
		result[id] = true
	}
	return result, err
}

func (service *Service) List(ctx context.Context, input model.RestockListInput) (model.RestockPage, error) {
	if err := model.Positive(input.BuyerID); err != nil {
		return model.RestockPage{}, err
	}
	count, err := pagination.PageSize(input.PageSize, 20, 100)
	if err != nil {
		return model.RestockPage{}, err
	}
	cursor := model.RestockCursor{}
	if input.After != nil {
		if err := model.NonNil(input.After.ID); err != nil {
			return model.RestockPage{}, err
		}
		cursor = *input.After
	}
	rows, err := store.New(service.deps.DB.Conn(ctx)).ListRestock(ctx, store.ListRestockParams{
		BuyerID:   input.BuyerID,
		HasAfter:  input.After != nil,
		AfterTime: cursor.Time,
		AfterID:   cursor.ID,
		PageLimit: count + 1,
	})
	if err != nil {
		return model.RestockPage{}, err
	}
	result := model.RestockPage{Items: make([]model.Restock, 0, len(rows))}
	for _, row := range rows {
		result.Items = append(result.Items, model.Restock{
			BuyerID:   row.BuyerID,
			ProductID: row.ProductID,
			SKUID:     row.SkuID,
			CreatedAt: row.CreatedAt,
		})
	}
	if len(result.Items) > int(count) {
		result.Items = result.Items[:count]
		last := result.Items[len(result.Items)-1]
		result.Next = &model.RestockCursor{Time: last.CreatedAt, ID: last.SKUID}
	}
	return result, nil
}
