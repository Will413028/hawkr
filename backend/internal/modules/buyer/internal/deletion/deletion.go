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
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
)

type Deps struct {
	DB           *db.DB
	Events       *events.Bus
	Media        model.Media
	Evidence     *evidence.Service
	Jobs         jobs.Enqueuer
	Buyers       func(context.Context, []ids.BuyerID) (map[ids.BuyerID]ids.AccountID, error)
	Now          func() time.Time
	Preservation *preservation.Module
}

var eraseHolds = retention.Policy[erasedBuyer]{Job: "buyer.erase", Accounts: func(b erasedBuyer) []ids.AccountID { return retention.Self(b.accountID) }}

var blockHolds = retention.Policy[blockOfBuyer]{
	Job:      "buyer.cleanup_pii",
	Accounts: func(b blockOfBuyer) []ids.AccountID { return retention.Self(b.blockerAccountID) },
	Buyers:   func(b blockOfBuyer) []ids.BuyerID { return retention.Self(b.blockedBuyerID) },
}

type erasedBuyer struct{ accountID ids.AccountID }

type blockOfBuyer struct {
	blockedBuyerID, blockerBuyerID ids.BuyerID
	blockerAccountID               ids.AccountID
}

type Service struct {
	deps Deps
	gate retention.Gate
}

func New(deps Deps) *Service {
	return &Service{deps: deps, gate: retention.NewBuyerGate(deps.Preservation, deps.Buyers)}
}

func (service *Service) Lock(ctx context.Context, buyerID ids.BuyerID) error {
	if err := model.Positive(buyerID); err != nil {
		return err
	}
	_, err := store.New(service.deps.DB.Conn(ctx)).LockBuyerForTransition(ctx, buyerID)
	return model.Error(ctx, err)
}

func (service *Service) BeginDeletion(ctx context.Context, buyerID ids.BuyerID) error {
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

func (service *Service) CloseForDeletion(ctx context.Context, buyerID ids.BuyerID) error {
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
	if err := queries.ReleaseAllRestrictions(ctx, store.ReleaseAllRestrictionsParams{BuyerID: current.BuyerID, Now: now}); err != nil {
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
			return fmt.Errorf("buyer：帳號 %s 已放行清除，買家 %s 卻沒有關閉", e.AccountID, current.BuyerID)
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

func (service *Service) Erase(ctx context.Context, buyerID ids.BuyerID) error {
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
		releasable, err := eraseHolds.Releasable(ctx, service.gate, erasedBuyer{current.AccountID})
		if err != nil || !releasable {
			return err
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
		if err := service.clearBlocksAgainst(ctx, queries, buyerID); err != nil {
			return err
		}
		if _, err := queries.ClearVisit(ctx, buyerID); err != nil {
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
	return media.Withdraw(ctx, service.deps.Media, media.Uploader{AccountID: current.AccountID}, []media.Published{{
		AssetID: *current.AvatarAssetID,
		Repoint: func(ctx context.Context, kept ids.AssetID) error {
			return queries.KeepAvatarPrivately(ctx, store.KeepAvatarPrivatelyParams{BuyerID: current.BuyerID, AvatarAssetID: kept.UUID()})
		},
	}})
}

func (service *Service) retireAvatar(ctx context.Context, current store.BuyerBuyer) error {
	if current.AvatarAssetID == nil {
		return nil
	}
	return service.deps.Media.MarkDeleted(ctx, []ids.AssetID{*current.AvatarAssetID})
}

func (service *Service) clearBlocksAgainst(ctx context.Context, queries *store.Queries, buyerID ids.BuyerID) error {
	blocks, err := queries.LockBlocksAgainstBuyer(ctx, buyerID)
	if err != nil {
		return err
	}
	rows := make([]blockOfBuyer, len(blocks))
	for i, b := range blocks {
		rows[i] = blockOfBuyer{blockedBuyerID: buyerID, blockerBuyerID: b.BlockerBuyerID, blockerAccountID: b.BlockerAccountID}
	}
	free, _, err := blockHolds.Split(ctx, service.gate, rows)
	if err != nil || len(free) == 0 {
		return err
	}
	releasable := make([]uuid.UUID, len(free))
	for i, row := range free {
		releasable[i] = row.blockerBuyerID.UUID()
	}
	return queries.DeleteBlocksAgainstBuyer(ctx, store.DeleteBlocksAgainstBuyerParams{BuyerID: buyerID, BlockerBuyerIds: releasable})
}

func (service *Service) sweepBlocksAgainst(ctx context.Context) []error {
	var cursor ids.BuyerID
	var failures []error
	for {
		buyerIDs, err := store.New(service.deps.DB.Conn(ctx)).ListErasableBlockedBuyers(ctx, store.ListErasableBlockedBuyersParams{AfterBuyerID: cursor, MaxRows: eraseSweepBatch})
		if err != nil {
			return append(failures, err)
		}
		for _, buyerID := range buyerIDs {
			err := service.deps.DB.InTx(ctx, func(ctx context.Context) error {
				return service.clearBlocksAgainst(ctx, store.New(service.deps.DB.Conn(ctx)), buyerID)
			})
			if err != nil {
				failures = append(failures, fmt.Errorf("對買家 %s 的封鎖：%w", buyerID, err))
			}
			cursor = buyerID
		}
		if len(buyerIDs) < int(eraseSweepBatch) {
			return failures
		}
	}
}

const eraseSweepBatch int32 = 100

func (service *Service) CleanupPII(ctx context.Context) error {
	var cursor ids.BuyerID
	var failures []error
	for {
		buyerIDs, err := store.New(service.deps.DB.Conn(ctx)).ListErasureBacklog(ctx, store.ListErasureBacklogParams{AfterBuyerID: cursor, MaxRows: eraseSweepBatch})
		if err != nil {
			return errors.Join(append(failures, err)...)
		}
		for _, buyerID := range buyerIDs {
			if err := service.Erase(ctx, buyerID); err != nil {
				failures = append(failures, fmt.Errorf("買家 %s：%w", buyerID, err))
			}
			cursor = buyerID
		}
		if len(buyerIDs) < int(eraseSweepBatch) {
			return errors.Join(append(failures, service.sweepBlocksAgainst(ctx)...)...)
		}
	}
}
