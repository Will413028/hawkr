package follow

import (
	"cmp"
	"context"
	"fmt"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/stint"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/pagination"
)

type Restrictions interface {
	Require(ctx context.Context, buyerID ids.BuyerID) error
}

type Deps struct {
	DB           *db.DB
	Events       *events.Bus
	Restrictions Restrictions
	Now          func() time.Time
}

type Service struct {
	deps Deps
}

func New(deps Deps) *Service { return &Service{deps: deps} }

func (service *Service) Add(ctx context.Context, buyerID ids.BuyerID, id ids.StoreID) error {
	if err := cmp.Or(model.Positive(buyerID), model.Positive(id)); err != nil {
		return err
	}
	return service.deps.DB.InTx(ctx, func(ctx context.Context) error {
		queries := store.New(service.deps.DB.Conn(ctx))
		if _, err := stint.Require(ctx, queries, buyerID, true); err != nil {
			return err
		}
		followed, err := queries.CheckFollow(ctx, store.CheckFollowParams{BuyerID: buyerID, StoreID: id})
		if err != nil {
			return err
		}
		if followed {
			return nil
		}
		if err := service.deps.Restrictions.Require(ctx, buyerID); err != nil {
			return err
		}
		count, err := queries.AddFollow(ctx, store.AddFollowParams{BuyerID: buyerID, StoreID: id, CreatedAt: service.deps.Now().UTC()})
		if err != nil {
			return err
		}
		if count == 0 {
			return nil
		}
		return events.Publish(ctx, service.deps.Events, model.SellerFollowed{
			OccurredAt: service.deps.Now().UTC(),
			EventID:    uuid.NewV7(),
			BuyerID:    buyerID,
			StoreID:    id,
		})
	})
}

func (service *Service) List(ctx context.Context, input model.ListInput) (model.Page, error) {
	if input.After != nil {
		if err := model.Positive(input.After.ID); err != nil {
			return model.Page{}, err
		}
	}
	if err := model.Positive(input.BuyerID); err != nil {
		return model.Page{}, err
	}
	count, err := pagination.PageSize(input.PageSize, 20, 100)
	if err != nil {
		return model.Page{}, err
	}
	cursor := model.Cursor{}
	if input.After != nil {
		cursor = *input.After
	}
	rows, err := store.New(service.deps.DB.Conn(ctx)).ListFollow(ctx, store.ListFollowParams{
		BuyerID:   input.BuyerID,
		HasAfter:  input.After != nil,
		AfterTime: cursor.Time,
		AfterID:   cursor.ID,
		PageLimit: count + 1,
	})
	if err != nil {
		return model.Page{}, err
	}
	items := make([]model.Item, 0, len(rows))
	for _, row := range rows {
		items = append(items, model.Item{ID: row.StoreID, Time: row.CreatedAt})
	}
	return model.PageOf(items, count), nil
}

func (service *Service) Remove(ctx context.Context, buyerID ids.BuyerID, id ids.StoreID) error {
	if err := cmp.Or(model.Positive(buyerID), model.Positive(id)); err != nil {
		return err
	}
	return service.deps.DB.InTx(ctx, func(ctx context.Context) error {
		queries := store.New(service.deps.DB.Conn(ctx))
		if _, err := stint.Require(ctx, queries, buyerID, false); err != nil {
			return err
		}
		count, err := queries.RemoveFollow(ctx, store.RemoveFollowParams{BuyerID: buyerID, StoreID: id})
		if err != nil {
			return err
		}
		_ = count
		return nil
	})
}

func (service *Service) Check(ctx context.Context, buyerID ids.BuyerID, id ids.StoreID) (bool, error) {
	if err := cmp.Or(model.Positive(buyerID), model.Positive(id)); err != nil {
		return false, err
	}
	return store.New(service.deps.DB.Conn(ctx)).CheckFollow(ctx, store.CheckFollowParams{BuyerID: buyerID, StoreID: id})
}

func (service *Service) BatchCheck(ctx context.Context, buyerID ids.BuyerID, storeIDs []ids.StoreID) (map[ids.StoreID]bool, error) {
	if err := model.Positive(buyerID); err != nil {
		return nil, err
	}
	if err := model.BatchIDs(storeIDs); err != nil {
		return nil, err
	}
	rows, err := store.New(service.deps.DB.Conn(ctx)).BatchFollow(ctx, store.BatchFollowParams{BuyerID: buyerID, Column2: ids.UUIDs(storeIDs)})
	if err != nil {
		return nil, err
	}
	result := make(map[ids.StoreID]bool, len(rows))
	for _, id := range rows {
		result[id] = true
	}
	return result, nil
}

func (service *Service) Count(ctx context.Context, buyerID ids.BuyerID) (int64, error) {
	if err := model.Positive(buyerID); err != nil {
		return 0, err
	}
	return store.New(service.deps.DB.Conn(ctx)).FollowCount(ctx, buyerID)
}

func (service *Service) IDs(ctx context.Context, buyerID ids.BuyerID) ([]ids.StoreID, error) {
	if err := model.Positive(buyerID); err != nil {
		return nil, err
	}
	result, err := store.New(service.deps.DB.Conn(ctx)).FollowIDs(ctx, buyerID)
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (service *Service) Subscribers(ctx context.Context, input model.SubscribersInput) (model.SubscriberPage, error) {
	if input.After != nil {
		if err := model.Positive(input.After.ID); err != nil {
			return model.SubscriberPage{}, err
		}
	}
	if err := model.Positive(input.StoreID); err != nil {
		return model.SubscriberPage{}, err
	}
	count, err := pagination.PageSize(input.PageSize, 20, 100)
	if err != nil {
		return model.SubscriberPage{}, err
	}
	cursor := model.Cursor{}
	if input.After != nil {
		cursor = *input.After
	}
	rows, err := store.New(service.deps.DB.Conn(ctx)).Subscribers(ctx, store.SubscribersParams{
		StoreID:   input.StoreID,
		HasAfter:  input.After != nil,
		AfterTime: cursor.Time,
		AfterID:   cursor.ID,
		PageLimit: count + 1,
	})
	if err != nil {
		return model.SubscriberPage{}, err
	}
	result := make([]model.Subscriber, 0, len(rows))
	for _, row := range rows {
		result = append(result, model.Subscriber{BuyerID: row.BuyerID, Time: row.CreatedAt})
	}
	return model.SubscriberPageOf(result, count), nil
}

func (service *Service) SubscriberCounts(ctx context.Context, storeIDs []ids.StoreID) (map[ids.StoreID]int64, error) {
	if err := model.BatchIDs(storeIDs); err != nil {
		return nil, err
	}
	rows, err := store.New(service.deps.DB.Conn(ctx)).SubscriberCounts(ctx, ids.UUIDs(storeIDs))
	if err != nil {
		return nil, err
	}
	result := map[ids.StoreID]int64{}
	for _, id := range storeIDs {
		result[id] = 0
	}
	for _, row := range rows {
		result[row.StoreID] = row.Count
	}
	return result, err
}

func (service *Service) SubscriberStats(ctx context.Context, storeID ids.StoreID, windows []model.TimeWindow) (model.SubscriberStats, error) {
	if err := model.Positive(storeID); err != nil {
		return model.SubscriberStats{}, err
	}
	if len(windows) < 1 || len(windows) > model.MaxStatsWindows {
		return model.SubscriberStats{}, apperr.DeveloperOnly(apperr.KindInvalidInput, fmt.Sprintf("time windows must number 1 to %d", model.MaxStatsWindows))
	}
	starts, ends := make([]time.Time, len(windows)), make([]time.Time, len(windows))
	for i, w := range windows {
		if !w.Start.Before(w.End) {
			return model.SubscriberStats{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "a time window must start before it ends")
		}
		starts[i], ends[i] = w.Start, w.End
	}
	rows, err := store.New(service.deps.DB.Conn(ctx)).SubscriberStats(ctx, store.SubscriberStatsParams{StoreID: storeID, WindowStarts: starts, WindowEnds: ends})
	if err != nil {
		return model.SubscriberStats{}, err
	}
	if len(rows) != len(windows) {
		return model.SubscriberStats{}, fmt.Errorf("follow：粉絲統計回了 %d 列，請求 %d 個時間窗", len(rows), len(windows))
	}
	out := model.SubscriberStats{Total: rows[0].Total, New: make([]int64, len(rows))}
	for i, row := range rows {
		out.New[i] = row.NewCount
	}
	return out, nil
}

func (service *Service) ListLiveFollowerAccounts(ctx context.Context, storeID ids.StoreID, afterBuyerID ids.BuyerID, limit int, followedBy time.Time) ([]model.AccountRef, error) {
	if storeID.IsZero() || limit < 1 || limit > model.MaxLiveAccountsPage || followedBy.IsZero() {
		return nil, apperr.DeveloperOnly(apperr.KindInvalidInput, "invalid subscriber page parameters")
	}
	rows, err := store.New(service.deps.DB.Conn(ctx)).ListLiveFollowerAccounts(ctx, store.ListLiveFollowerAccountsParams{
		StoreID: storeID, AfterBuyerID: afterBuyerID, FollowedBy: followedBy, PageSize: int32(limit), //nolint:gosec // 上面已限制在 1 到 1000
	})
	if err != nil {
		return nil, err
	}
	out := make([]model.AccountRef, len(rows))
	for i, r := range rows {
		out[i] = model.AccountRef{BuyerID: r.BuyerID, AccountID: r.AccountID}
	}
	return out, nil
}
