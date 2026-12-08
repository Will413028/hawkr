package closing

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/exposure"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/stint"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/suspension"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

type Identity interface {
	LockAccount(context.Context, int64) error
	RemoveRole(context.Context, identity.RemoveRoleInput) error
	GrantRole(context.Context, identity.GrantRoleInput) error
	Account(context.Context, int64) (identity.Account, error)
}

type Orders interface {
	HasOpenStoreOrders(ctx context.Context, storeID int64) (bool, error)
}

type Deps struct {
	DB       *db.DB
	Events   *events.Bus
	Jobs     jobs.Enqueuer
	Identity Identity
	Orders   Orders
	Exposure *exposure.Service
	Now      func() time.Time
}

type Service struct{ d Deps }

func New(d Deps) *Service { return &Service{d: d} }

func (s *Service) now() time.Time { return s.d.Now().UTC().Truncate(time.Microsecond) }

func (s *Service) Lock(ctx context.Context, storeID int64) error {
	_, err := stint.LockAccountOf(ctx, store.New(s.d.DB.Conn(ctx)), storeID)
	return err
}

func (s *Service) LockNotRetired(ctx context.Context, storeID int64) error {
	if err := model.Positive(storeID); err != nil {
		return err
	}
	if _, ok := db.TxFrom(ctx); !ok {
		return errors.New("seller：LockNotRetired 必須在 transaction 內呼叫")
	}
	return stint.RequireNotRetiredShared(ctx, store.New(s.d.DB.Conn(ctx)), storeID)
}

func (s *Service) ListLiveStoreAccounts(ctx context.Context, afterStoreID int64, limit int) ([]model.StoreAccount, error) {
	if afterStoreID < 0 || limit < 1 || limit > model.MaxLiveStoresPage {
		return nil, apperr.InvalidInput("店家分頁參數不合法")
	}
	rows, err := store.New(s.d.DB.Conn(ctx)).ListLiveStoreAccounts(ctx, store.ListLiveStoreAccountsParams{AfterStoreID: afterStoreID, PageSize: int32(limit)}) //nolint:gosec // 上面已限制在 1 到 1000
	if err != nil {
		return nil, err
	}
	out := make([]model.StoreAccount, len(rows))
	for i, r := range rows {
		out[i] = model.StoreAccount{StoreID: r.StoreID, AccountID: r.AccountID}
	}
	return out, nil
}

func (s *Service) BeginDeletion(ctx context.Context, storeID int64) error {
	if err := model.Positive(storeID); err != nil {
		return err
	}
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		current, err := stint.LockAccountOf(ctx, q, storeID)
		if err != nil {
			return err
		}
		if current.Status != string(model.Active) {
			return nil
		}
		now := s.now()
		if err := q.MarkPendingDeletion(ctx, store.MarkPendingDeletionParams{StoreID: storeID, Now: now}); err != nil {
			return err
		}
		if err := events.Publish(ctx, s.d.Events, model.StorePendingDeletion{
			EventID: uuid.NewV7(), OccurredAt: now,
			StoreID: current.StoreID, StoreCode: current.StoreCode, AccountID: current.AccountID,
		}); err != nil {
			return err
		}
		if err := s.d.Exposure.Announce(ctx, q, now, current.StoreID); err != nil {
			return err
		}
		return stint.Invalidate(ctx, s.d.Jobs, current)
	})
}

func (s *Service) CloseForDeletion(ctx context.Context, storeID int64) error {
	if err := model.Positive(storeID); err != nil {
		return err
	}
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		current, err := stint.LockAccountOf(ctx, q, storeID)
		if err != nil {
			return err
		}
		return s.close(ctx, q, current, closer{by: model.ClosedByDeletion})
	})
}

type closer struct {
	by        model.ClosedBy
	measureID *uuid.UUID
}

func (s *Service) CloseCurrent(ctx context.Context, accountID int64) (model.Store, error) {
	if err := model.Positive(accountID); err != nil {
		return model.Store{}, err
	}
	checked, err := s.checkClosable(ctx, accountID)
	if err != nil {
		return model.Store{}, err
	}
	var closed model.Store
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		if err := s.d.Identity.LockAccount(ctx, accountID); err != nil {
			return err
		}
		q := store.New(s.d.DB.Conn(ctx))
		stores, err := q.LockAccountStores(ctx, accountID)
		if err != nil {
			return err
		}
		current, ok := currentOf(stores)
		if !ok {
			return apperr.NotFound("找不到店家")
		}
		if current.StoreID != checked {
			return apperr.Unavailable("店家剛剛有變動，請重試")
		}
		now := s.now()
		loaded, err := stint.Load(ctx, q, current, now)
		if err != nil {
			return err
		}
		if err := model.Authorize(loaded, model.CapAccountClose); err != nil {
			return err
		}
		if err := s.close(ctx, q, current, closer{by: model.ClosedByOwner}); err != nil {
			return err
		}
		row, err := q.StoreByID(ctx, current.StoreID)
		if err != nil {
			return err
		}
		closed, err = stint.Load(ctx, q, row, now)
		return err
	})
	if err != nil {
		return model.Store{}, err
	}
	return closed, nil
}

func currentOf(stores []store.SellerStore) (store.SellerStore, bool) {
	for _, row := range stores {
		if row.Status != string(model.Closed) {
			return row, true
		}
	}
	return store.SellerStore{}, false
}

func (s *Service) checkClosable(ctx context.Context, accountID int64) (int64, error) {
	q := store.New(s.d.DB.Conn(ctx))
	current, err := q.CurrentStore(ctx, accountID)
	if err != nil {
		return 0, model.Error(err)
	}
	loaded, err := stint.Load(ctx, q, current, s.now())
	if err != nil {
		return 0, err
	}
	if err := model.Authorize(loaded, model.CapAccountClose); err != nil {
		return 0, err
	}
	open, err := s.d.Orders.HasOpenStoreOrders(ctx, current.StoreID)
	if err != nil {
		return 0, apperr.WithCause(apperr.Unavailable("暫時無法確認店家未完成的訂單"), err)
	}
	if open {
		return 0, apperr.FailedPrecondition("店家還有未完成的訂單，請等訂單結束後再關店")
	}
	return current.StoreID, nil
}

func (s *Service) close(ctx context.Context, q *store.Queries, current store.SellerStore, by closer) error {
	if current.Status == string(model.Closed) {
		return nil
	}
	now := s.now()
	if err := q.CloseStore(ctx, store.CloseStoreParams{StoreID: current.StoreID, Now: now}); err != nil {
		return err
	}
	if err := q.OpenStoreClosure(ctx, store.OpenStoreClosureParams{
		StoreID: current.StoreID, Now: now, ClosedBy: string(by.by), ClosedByMeasureID: by.measureID,
	}); err != nil {
		return err
	}
	ended, err := s.endNotices(ctx, q, current.AccountID, now)
	if err != nil {
		return err
	}
	if ended > 0 {
		if err := suspension.Recompute(ctx, q, s.d.Events, s.d.Jobs, s.d.Exposure, current.AccountID, now); err != nil {
			return err
		}
	}
	if err := s.d.Identity.RemoveRole(ctx, identity.RemoveRoleInput{
		AccountID: current.AccountID, Role: identity.RoleSeller,
	}); err != nil {
		return err
	}
	if err := events.Publish(ctx, s.d.Events, model.StoreClosed{
		EventID: uuid.NewV7(), OccurredAt: now,
		StoreID: current.StoreID, StoreCode: current.StoreCode, AccountID: current.AccountID,
	}); err != nil {
		return err
	}
	if err := s.d.Exposure.Announce(ctx, q, now, current.StoreID); err != nil {
		return err
	}
	return stint.Invalidate(ctx, s.d.Jobs, current)
}

func (s *Service) endNotices(ctx context.Context, q *store.Queries, accountID int64, now time.Time) (int, error) {
	notices, err := q.OpenNoticeTerminations(ctx, accountID)
	if err != nil {
		return 0, err
	}
	cause := string(model.MeasureSystemCauseStoreClosed)
	for _, m := range notices {
		if _, err := q.AdvanceMeasureRevision(ctx, store.AdvanceMeasureRevisionParams{
			ID: m.ID, ExpectedVersion: m.Version, StatementToSeller: m.StatementToSeller, EndsAt: &now, SystemCause: &cause, Now: now,
		}); err != nil {
			return 0, err
		}
		if err := events.Publish(ctx, s.d.Events, model.MeasureEnded{
			EventID: uuid.NewV7(), OccurredAt: now, MeasureID: m.ID, StoreID: m.StoreID, AccountID: m.AccountID,
		}); err != nil {
			return 0, err
		}
	}
	return len(notices), nil
}

func (s *Service) ReopenPlan(ctx context.Context, q *store.Queries, accountID int64, revoking []uuid.UUID, now time.Time) (int64, error) {
	target, err := q.LatestStoreOfAccount(ctx, accountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if target.Status != string(model.Closed) || target.RetiredAt != nil {
		return 0, nil
	}
	closures, err := q.CurrentStoreClosures(ctx, []int64{target.StoreID})
	if err != nil {
		return 0, err
	}
	if len(closures) != 1 {
		return 0, fmt.Errorf("seller：已關閉的 stint %d 沒有目前的關店紀錄", target.StoreID)
	}
	closure := closures[0]
	if closure.ClosedBy != string(model.ClosedByTermination) || closure.ClosedByMeasureID == nil {
		return 0, nil
	}
	closedBy := *closure.ClosedByMeasureID
	if !slices.Contains(revoking, closedBy) {
		closing, err := q.MeasureByID(ctx, closedBy)
		if err != nil {
			return 0, err
		}
		if closing.Status != string(model.MeasureStatusRevoked) {
			return 0, nil
		}
	}
	sanctions, err := stint.Effective(ctx, q, accountID, now)
	if err != nil {
		return 0, err
	}
	for _, m := range sanctions.Measures {
		if m.Kind == model.MeasureTermination && !slices.Contains(revoking, m.MeasureID) {
			return 0, nil
		}
	}
	due, err := q.RetireDueStores(ctx, store.RetireDueStoresParams{
		StoreIds: []int64{target.StoreID}, Now: now, AppealWindowHours: model.AppealWindowHours, Hours: model.StoreRetireAfterHours, BatchLimit: 1,
	})
	if err != nil {
		return 0, err
	}
	if len(due) > 0 {
		held, err := q.StoreHolds(ctx, store.StoreHoldsParams{StoreIds: []int64{target.StoreID}, Now: now})
		if err != nil {
			return 0, err
		}
		if len(held) == 0 || !held[0].AppealHold {
			return 0, nil
		}
	}
	account, err := s.d.Identity.Account(ctx, target.AccountID)
	if err != nil {
		return 0, err
	}
	if account.Lifecycle != identity.LifecycleActive || account.Suspended {
		return 0, nil
	}
	return target.StoreID, nil
}

func (s *Service) Reopen(ctx context.Context, q *store.Queries, storeID int64, now time.Time) error {
	ended, err := q.EndStoreClosure(ctx, store.EndStoreClosureParams{StoreID: storeID, Now: &now})
	if err != nil {
		return err
	}
	if ended != 1 {
		return apperr.FailedPrecondition("店家不是關閉狀態，不能恢復")
	}
	reopened, err := q.ReopenStore(ctx, store.ReopenStoreParams{StoreID: storeID, Now: now})
	if err != nil {
		return model.Error(err)
	}
	if err := s.d.Identity.GrantRole(ctx, identity.GrantRoleInput{
		AccountID: reopened.AccountID, Role: identity.RoleSeller,
	}); err != nil {
		return err
	}
	if err := events.Publish(ctx, s.d.Events, model.StoreReopened{
		EventID: uuid.NewV7(), OccurredAt: now, StoreID: reopened.StoreID, StoreCode: reopened.StoreCode, AccountID: reopened.AccountID,
	}); err != nil {
		return err
	}
	if err := s.d.Exposure.Announce(ctx, q, now, storeID); err != nil {
		return err
	}
	return stint.Invalidate(ctx, s.d.Jobs, reopened)
}
