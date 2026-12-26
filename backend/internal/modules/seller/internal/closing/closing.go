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
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/retain"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/stint"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/suspension"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Identity interface {
	LockAccount(context.Context, int64) (bool, error)
	RemoveRole(context.Context, identity.RemoveRoleInput) error
	GrantRole(context.Context, identity.GrantRoleInput) error
	Account(context.Context, int64) (identity.Account, error)
}

type Payment interface {
	StoreClosed(context.Context, int64, time.Time) error
	StoreReopened(context.Context, int64) error
}

type Deps struct {
	DB          *db.DB
	Events      *events.Bus
	Jobs        jobs.Enqueuer
	Identity    Identity
	Suspensions *suspension.Service
	Payment     Payment
	Now         func() time.Time
}

type Service struct {
	d      Deps
	pres   *preservation.Registry
	retain *retain.Retainer
}

func New(d Deps) *Service {
	return &Service{d: d, pres: preservation.New(d.DB, d.Now), retain: retain.New(d.DB, d.Now)}
}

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
		return nil, apperr.DeveloperOnly(apperr.KindInvalidInput, "store page parameters are invalid")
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
		return s.enter(ctx, q, current, model.DeletionClosing())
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
		if current.Status == string(model.Closed) {
			return nil
		}
		if _, err := s.addReason(ctx, q, current.StoreID, model.DeletionClosing()); err != nil {
			return err
		}
		return s.close(ctx, q, current)
	})
}

func (s *Service) ListClosingStores(ctx context.Context, afterStoreID int64, limit int) ([]model.StoreAccount, error) {
	if afterStoreID < 0 || limit < 1 || limit > model.MaxLiveStoresPage {
		return nil, apperr.DeveloperOnly(apperr.KindInvalidInput, "store page parameters are invalid")
	}
	rows, err := store.New(s.d.DB.Conn(ctx)).ListClosingStoreAccounts(ctx, store.ListClosingStoreAccountsParams{AfterStoreID: afterStoreID, PageSize: int32(limit)}) //nolint:gosec // 上面已限制在 1 到 1000
	if err != nil {
		return nil, err
	}
	out := make([]model.StoreAccount, len(rows))
	for i, r := range rows {
		out[i] = model.StoreAccount{StoreID: r.StoreID, AccountID: r.AccountID}
	}
	return out, nil
}

func (s *Service) StoreIsClosing(ctx context.Context, storeID int64) (bool, error) {
	if err := model.Positive(storeID); err != nil {
		return false, err
	}
	return store.New(s.d.DB.Conn(ctx)).StoreIsClosing(ctx, storeID)
}

func (s *Service) CancelsUnshippedOrders(ctx context.Context, storeID int64) (bool, error) {
	if err := model.Positive(storeID); err != nil {
		return false, err
	}
	return store.New(s.d.DB.Conn(ctx)).ClosingCancelsUnshippedOrders(ctx, storeID)
}

func (s *Service) CloseIfClosing(ctx context.Context, storeID int64) (bool, error) {
	if err := model.Positive(storeID); err != nil {
		return false, err
	}
	if _, ok := db.TxFrom(ctx); !ok {
		return false, errors.New("seller：CloseIfClosing 必須在 transaction 內呼叫")
	}
	q := store.New(s.d.DB.Conn(ctx))
	owner, err := q.StoreByID(ctx, storeID)
	if err != nil {
		return false, model.Error(ctx, err)
	}
	if _, err := s.d.Identity.LockAccount(ctx, owner.AccountID); err != nil {
		return false, err
	}
	current, err := stint.LockAccountOf(ctx, q, storeID)
	if err != nil {
		return false, err
	}
	if current.Status != string(model.Closing) {
		return false, nil
	}
	return true, s.close(ctx, q, current)
}

func (s *Service) CloseCurrent(ctx context.Context, accountID int64) (model.Store, error) {
	return s.changeOwnStore(ctx, accountID, func(ctx context.Context, q *store.Queries, current store.SellerStore, now time.Time) error {
		loaded, err := stint.Load(ctx, q, current, now)
		if err != nil {
			return err
		}
		if err := model.Authorize(uitext.LocaleFrom(ctx), loaded, model.CapAccountClose); err != nil {
			return err
		}
		return s.enter(ctx, q, current, model.OwnerClosing())
	})
}

func (s *Service) CancelClosing(ctx context.Context, accountID int64) (model.Store, error) {
	return s.changeOwnStore(ctx, accountID, func(ctx context.Context, q *store.Queries, current store.SellerStore, _ time.Time) error {
		return s.release(ctx, q, current, model.OwnerClosing())
	})
}

func (s *Service) changeOwnStore(ctx context.Context, accountID int64, change func(context.Context, *store.Queries, store.SellerStore, time.Time) error) (model.Store, error) {
	if err := model.Positive(accountID); err != nil {
		return model.Store{}, err
	}
	var out model.Store
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		if _, err := s.d.Identity.LockAccount(ctx, accountID); err != nil {
			return err
		}
		q := store.New(s.d.DB.Conn(ctx))
		stores, err := q.LockAccountStores(ctx, accountID)
		if err != nil {
			return err
		}
		current, ok := currentOf(stores)
		if !ok {
			return apperr.ForUser(apperr.KindNotFound, text.StoreNotFound(uitext.LocaleFrom(ctx)))
		}
		now := s.now()
		if err := change(ctx, q, current, now); err != nil {
			return err
		}
		row, err := q.StoreByID(ctx, current.StoreID)
		if err != nil {
			return err
		}
		out, err = stint.Load(ctx, q, row, now)
		return err
	})
	if err != nil {
		return model.Store{}, err
	}
	return out, nil
}

func (s *Service) addReason(ctx context.Context, q *store.Queries, storeID int64, reason model.ClosingReason) (bool, error) {
	added, err := q.AddClosingReason(ctx, store.AddClosingReasonParams{StoreID: storeID, Kind: string(reason.Kind), SourceID: reason.SourceID, Now: s.now(), CancelUnshippedOrders: reason.CancelUnshippedOrders})
	return added == 1, err
}

func (s *Service) enter(ctx context.Context, q *store.Queries, current store.SellerStore, reason model.ClosingReason) error {
	if current.Status == string(model.Closed) {
		return nil
	}
	added, err := s.addReason(ctx, q, current.StoreID, reason)
	if err != nil {
		return err
	}
	now := s.now()
	if current.Status == string(model.Active) {
		if err := s.startClosing(ctx, q, current, reason, now); err != nil {
			return err
		}
	}
	if !added {
		return nil
	}
	return events.Publish(ctx, s.d.Events, model.StoreClosingReasonAdded{
		EventID: uuid.NewV7(), OccurredAt: now, StoreID: current.StoreID, AccountID: current.AccountID, Reason: reason.Kind,
	})
}

func (s *Service) startClosing(ctx context.Context, q *store.Queries, current store.SellerStore, reason model.ClosingReason, now time.Time) error {
	if err := q.MarkClosing(ctx, store.MarkClosingParams{StoreID: current.StoreID, Now: now}); err != nil {
		return err
	}
	if err := s.publishClosing(ctx, current, reason, now); err != nil {
		return err
	}
	return stint.Invalidate(ctx, s.d.Jobs, current)
}

func (s *Service) publishClosing(ctx context.Context, current store.SellerStore, reason model.ClosingReason, now time.Time) error {
	return events.Publish(ctx, s.d.Events, model.StoreClosing{
		EventID: uuid.NewV7(), OccurredAt: now,
		StoreID: current.StoreID, StoreCode: current.StoreCode, AccountID: current.AccountID, Reason: reason.Kind,
	})
}

func (s *Service) ReleaseTermination(ctx context.Context, q *store.Queries, accountID int64, measureID uuid.UUID) error {
	current, err := q.CurrentStore(ctx, accountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return s.release(ctx, q, current, model.TerminationClosing(measureID))
}

func (s *Service) release(ctx context.Context, q *store.Queries, current store.SellerStore, reason model.ClosingReason) error {
	if err := q.DeleteClosingReason(ctx, store.DeleteClosingReasonParams{StoreID: current.StoreID, Kind: string(reason.Kind), SourceID: reason.SourceID}); err != nil {
		return err
	}
	now := s.now()
	resumed, err := q.ResumeStore(ctx, store.ResumeStoreParams{StoreID: current.StoreID, Now: now})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := events.Publish(ctx, s.d.Events, model.StoreResumed{
		EventID: uuid.NewV7(), OccurredAt: now, StoreID: resumed.StoreID, StoreCode: resumed.StoreCode, AccountID: resumed.AccountID,
	}); err != nil {
		return err
	}
	return stint.Invalidate(ctx, s.d.Jobs, resumed)
}

func currentOf(stores []store.SellerStore) (store.SellerStore, bool) {
	for _, row := range stores {
		if row.Status != string(model.Closed) {
			return row, true
		}
	}
	return store.SellerStore{}, false
}

func (s *Service) close(ctx context.Context, q *store.Queries, current store.SellerStore) error {
	if current.Status == string(model.Closed) {
		return nil
	}
	now := s.now()
	if err := q.CloseStore(ctx, store.CloseStoreParams{StoreID: current.StoreID, Now: now}); err != nil {
		return err
	}
	if err := q.OpenStoreClosure(ctx, store.OpenStoreClosureParams{StoreID: current.StoreID, Now: now}); err != nil {
		return err
	}
	archived, err := q.ArchiveClosingReasons(ctx, store.ArchiveClosingReasonsParams{StoreID: current.StoreID, Now: now})
	if err != nil {
		return err
	}
	if archived == 0 {
		return fmt.Errorf("seller：stint %d 沒有關閉原因", current.StoreID)
	}
	ended, err := s.endNotices(ctx, q, current.AccountID, now)
	if err != nil {
		return err
	}
	if err := s.retain.TerminationClosedStores(ctx, current.AccountID); err != nil {
		return err
	}
	if ended > 0 {
		if err := s.d.Suspensions.Recompute(ctx, current.AccountID, now); err != nil {
			return err
		}
	}
	if err := s.d.Identity.RemoveRole(ctx, identity.RemoveRoleInput{
		AccountID: current.AccountID, Role: identity.RoleSeller,
	}); err != nil {
		return err
	}
	if err := s.d.Payment.StoreClosed(ctx, current.StoreID, now); err != nil {
		return err
	}
	if err := events.Publish(ctx, s.d.Events, model.StoreClosed{
		EventID: uuid.NewV7(), OccurredAt: now,
		StoreID: current.StoreID, StoreCode: current.StoreCode, AccountID: current.AccountID,
	}); err != nil {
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
		if err := suspension.WriteRestriction(ctx, q, m.ID); err != nil {
			return 0, err
		}
		if err := s.retain.MeasureEnded(ctx, m.ID); err != nil {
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
	rows, err := q.CurrentStoreClosureReasons(ctx, []int64{target.StoreID})
	if err != nil {
		return 0, err
	}
	closure := stint.ToClosure(closures[0], rows)
	revoked := slices.Clone(revoking)
	for _, id := range closure.TerminationMeasureIDs {
		if slices.Contains(revoking, id) {
			continue
		}
		measure, err := q.MeasureByID(ctx, id)
		if err != nil {
			return 0, err
		}
		if measure.Status == string(model.MeasureStatusRevoked) {
			revoked = append(revoked, id)
		}
	}
	if !closure.UndoneByRevoking(revoked) {
		return 0, nil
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
		StoreIds: []int64{target.StoreID}, Now: now, Hours: model.StoreRetireAfterHours, BatchLimit: 1,
	})
	if err != nil {
		return 0, err
	}
	if len(due) > 0 {
		held, err := s.pres.HeldSubjects(ctx, preservation.SubjectStore, []int64{target.StoreID}, now, preservation.HolderMeasure, preservation.HolderAppeal)
		if err != nil {
			return 0, err
		}
		if !held[target.StoreID] {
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
		return apperr.ForUser(apperr.KindFailedPrecondition, text.ClosingReopenNotClosed())
	}
	reopened, err := q.ReopenStore(ctx, store.ReopenStoreParams{StoreID: storeID, Now: now})
	if err != nil {
		return model.Error(ctx, err)
	}
	if err := s.d.Identity.GrantRole(ctx, identity.GrantRoleInput{
		AccountID: reopened.AccountID, Role: identity.RoleSeller,
	}); err != nil {
		return err
	}
	if err := s.d.Payment.StoreReopened(ctx, storeID); err != nil {
		return err
	}
	if err := events.Publish(ctx, s.d.Events, model.StoreReopened{
		EventID: uuid.NewV7(), OccurredAt: now, StoreID: reopened.StoreID, StoreCode: reopened.StoreCode, AccountID: reopened.AccountID,
	}); err != nil {
		return err
	}
	return stint.Invalidate(ctx, s.d.Jobs, reopened)
}
