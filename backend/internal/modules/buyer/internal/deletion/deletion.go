package deletion

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/evidence"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

type Deps struct {
	DB       *db.DB
	Events   *events.Bus
	Media    model.Media
	Evidence *evidence.Service
	Jobs     jobs.Enqueuer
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
	if err := service.withdrawAvatar(ctx, queries, current); err != nil {
		return err
	}
	productIDs, err := queries.FavoriteIDs(ctx, current.BuyerID)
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
	if err := queries.CancelRestock(ctx, current.BuyerID); err != nil {
		return err
	}
	return events.Publish(ctx, service.deps.Events, model.BuyerDeleted{
		EventID:    uuid.NewV7(),
		OccurredAt: now,
		BuyerID:    current.BuyerID,
		AccountID:  current.AccountID,
	})
}

func (service *Service) OnAccountErasable(ctx context.Context, e identity.AccountErasable) error {
	if service.deps.Jobs == nil {
		return errors.New("buyer：放行清除需要 Jobs 才能排入清除")
	}
	return service.deps.DB.InTx(ctx, func(ctx context.Context) error {
		queries := store.New(service.deps.DB.Conn(ctx))
		current, err := queries.LockBuyerByAccount(ctx, e.AccountID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if current.Status != string(model.Closed) {
			return fmt.Errorf("buyer：帳號 %d 已放行清除，買家 %d 卻沒有關閉", e.AccountID, current.BuyerID)
		}
		if current.ErasableAt != nil {
			return nil
		}
		now := service.deps.Now().UTC()
		if err := queries.MarkErasable(ctx, store.MarkErasableParams{BuyerID: current.BuyerID, ErasableAt: now}); err != nil {
			return err
		}
		if err := events.Publish(ctx, service.deps.Events, model.BuyerErasable{
			EventID:    uuid.NewV7(),
			OccurredAt: now,
			BuyerID:    current.BuyerID,
			AccountID:  current.AccountID,
		}); err != nil {
			return err
		}
		args := EraseArgs{BuyerID: current.BuyerID}
		opts := args.InsertOpts()
		return service.deps.Jobs.Enqueue(ctx, args, &opts)
	})
}

func (service *Service) Erase(ctx context.Context, buyerID int64) error {
	if err := model.Positive(buyerID); err != nil {
		return err
	}
	return service.deps.DB.InTx(ctx, func(ctx context.Context) error {
		queries := store.New(service.deps.DB.Conn(ctx))
		current, err := queries.LockBuyerForTransition(ctx, buyerID)
		if err != nil {
			return model.Error(ctx, err)
		}
		if current.ErasableAt == nil || current.PiiClearedAt != nil {
			return nil
		}
		if err := queries.DeleteAddresses(ctx, buyerID); err != nil {
			return err
		}
		if _, err := queries.ClearFavorite(ctx, buyerID); err != nil {
			return err
		}
		if _, err := queries.ClearFollow(ctx, buyerID); err != nil {
			return err
		}
		if err := queries.ClearBlockedStores(ctx, buyerID); err != nil {
			return err
		}
		if err := queries.ClearBlockedBuyers(ctx, buyerID); err != nil {
			return err
		}
		if _, err := queries.ClearVisit(ctx, buyerID); err != nil {
			return err
		}
		if err := queries.CancelRestock(ctx, buyerID); err != nil {
			return err
		}
		if err := service.retireAvatar(ctx, current); err != nil {
			return err
		}
		if err := service.deps.Evidence.PurgeForBuyer(ctx, buyerID); err != nil {
			return err
		}
		now := service.deps.Now().UTC()
		return queries.ClearPII(ctx, store.ClearPIIParams{BuyerID: buyerID, PiiClearedAt: &now})
	})
}

func (service *Service) withdrawAvatar(ctx context.Context, queries *store.Queries, current store.BuyerBuyer) error {
	if current.AvatarAssetID == nil {
		return nil
	}
	published := *current.AvatarAssetID
	kept, err := service.deps.Media.CopyToSecure(ctx, media.Uploader{ID: current.AccountID}, published)
	if apperr.KindOf(err) == apperr.KindNotFound {
		return nil
	}
	if err != nil {
		return fmt.Errorf("buyer：保留買家 %d 的頭像：%w", current.BuyerID, err)
	}
	if err := queries.KeepAvatarPrivately(ctx, store.KeepAvatarPrivatelyParams{BuyerID: current.BuyerID, AvatarAssetID: kept}); err != nil {
		return err
	}
	return service.deps.Media.MarkDeleted(ctx, []uuid.UUID{published})
}

func (service *Service) retireAvatar(ctx context.Context, current store.BuyerBuyer) error {
	if current.AvatarAssetID == nil {
		return nil
	}
	return service.deps.Media.MarkDeleted(ctx, []uuid.UUID{*current.AvatarAssetID})
}

const eraseSweepBatch int32 = 100

func (service *Service) CleanupPII(ctx context.Context) error {
	var cursor int64
	var failures []error
	for {
		buyerIDs, err := store.New(service.deps.DB.Conn(ctx)).ListErasureBacklog(ctx, store.ListErasureBacklogParams{AfterBuyerID: cursor, MaxRows: eraseSweepBatch})
		if err != nil {
			return errors.Join(append(failures, err)...)
		}
		for _, buyerID := range buyerIDs {
			if err := service.Erase(ctx, buyerID); err != nil {
				failures = append(failures, fmt.Errorf("買家 %d：%w", buyerID, err))
			}
			cursor = buyerID
		}
		if len(buyerIDs) < int(eraseSweepBatch) {
			return errors.Join(failures...)
		}
	}
}
