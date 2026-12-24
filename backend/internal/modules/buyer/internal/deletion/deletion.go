package deletion

import (
	"context"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/evidence"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
)

type Deps struct {
	DB       *db.DB
	Events   *events.Bus
	Media    model.Media
	Evidence *evidence.Service
	Now      func() time.Time
}

type Service struct {
	deps Deps
}

func New(deps Deps) *Service {
	return &Service{deps: deps}
}

func (service *Service) Lock(ctx context.Context, buyerID int64) error {
	if err := model.Positive(buyerID); err != nil {
		return err
	}
	_, err := store.New(service.deps.DB.Conn(ctx)).LockBuyerForTransition(ctx, buyerID)
	return model.Error(ctx, err)
}

func (service *Service) BeginDeletion(ctx context.Context, buyerID int64) error {
	if err := model.Positive(buyerID); err != nil {
		return err
	}
	return service.deps.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(service.deps.DB.Conn(ctx))
		current, err := q.LockBuyerForTransition(ctx, buyerID)
		if err != nil {
			return model.Error(ctx, err)
		}
		if current.Status != string(model.Active) {
			return nil
		}
		now := service.deps.Now().UTC()
		if err := q.Pending(ctx, store.PendingParams{BuyerID: buyerID, UpdatedAt: now}); err != nil {
			return err
		}
		return events.Publish(ctx, service.deps.Events, model.BuyerDeletionRequested{
			EventID:    uuid.NewV7(),
			OccurredAt: now,
			BuyerID:    current.BuyerID,
			AccountID:  current.AccountID,
		})
	})
}

func (service *Service) CloseForDeletion(ctx context.Context, buyerID int64) error {
	if err := model.Positive(buyerID); err != nil {
		return err
	}
	return service.deps.DB.InTx(ctx, func(ctx context.Context) error {
		queries := store.New(service.deps.DB.Conn(ctx))
		current, err := queries.LockBuyerForTransition(ctx, buyerID)
		if err != nil {
			return model.Error(ctx, err)
		}
		return service.close(ctx, queries, current)
	})
}

func (service *Service) close(ctx context.Context, queries *store.Queries, current store.BuyerBuyer) error {
	if current.Status == string(model.Closed) {
		return nil
	}
	now := service.deps.Now().UTC()
	if err := queries.Close(ctx, store.CloseParams{BuyerID: current.BuyerID, DeletedAt: &now}); err != nil {
		return err
	}
	if err := queries.DeleteAddresses(ctx, current.BuyerID); err != nil {
		return err
	}
	productIDs, err := queries.ClearFavorite(ctx, current.BuyerID)
	if err != nil {
		return err
	}
	for _, productID := range productIDs {
		if err := events.Publish(ctx, service.deps.Events, model.FavoriteRemoved{
			EventID:    uuid.NewV7(),
			OccurredAt: now,
			BuyerID:    current.BuyerID,
			ProductID:  productID,
		}); err != nil {
			return err
		}
	}
	if _, err := queries.ClearFollow(ctx, current.BuyerID); err != nil {
		return err
	}
	if err := queries.ClearBlockedStores(ctx, current.BuyerID); err != nil {
		return err
	}
	if err := queries.ClearBlockedBuyers(ctx, current.BuyerID); err != nil {
		return err
	}
	if _, err := queries.ClearVisit(ctx, current.BuyerID); err != nil {
		return err
	}
	if err := queries.CancelRestock(ctx, current.BuyerID); err != nil {
		return err
	}
	if err := service.retireAvatar(ctx, current); err != nil {
		return err
	}
	return events.Publish(ctx, service.deps.Events, model.BuyerDeleted{
		EventID:    uuid.NewV7(),
		OccurredAt: now,
		BuyerID:    current.BuyerID,
		AccountID:  current.AccountID,
	})
}

func (service *Service) retireAvatar(ctx context.Context, current store.BuyerBuyer) error {
	if current.AvatarAssetID == nil {
		return nil
	}
	return service.deps.Media.MarkDeleted(ctx, []uuid.UUID{*current.AvatarAssetID})
}

func (service *Service) CleanupPII(ctx context.Context) error {
	cutoff := service.deps.Now().UTC().AddDate(0, 0, -30)
	for {
		count := 0
		err := service.deps.DB.InTx(ctx, func(ctx context.Context) error {
			queries := store.New(service.deps.DB.Conn(ctx))
			buyerIDs, err := queries.CleanupBatch(ctx, store.CleanupBatchParams{DeletedAt: &cutoff, Limit: 100})
			if err != nil {
				return err
			}
			count = len(buyerIDs)
			now := service.deps.Now().UTC()
			for _, buyerID := range buyerIDs {
				if err := service.deps.Evidence.PurgeForBuyer(ctx, buyerID); err != nil {
					return err
				}
				if err := queries.ClearPII(ctx, store.ClearPIIParams{BuyerID: buyerID, PiiClearedAt: &now}); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
		if count < 100 {
			return nil
		}
	}
}
