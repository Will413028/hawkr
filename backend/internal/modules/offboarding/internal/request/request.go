package request

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/offboarding/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/offboarding/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/offboarding/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/auditreason"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/required"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Buyer interface {
	CurrentBuyerID(context.Context, ids.AccountID) (ids.BuyerID, error)
	ProfileByBuyerID(context.Context, ids.BuyerID) (buyer.Profile, error)
	LockForDeletion(context.Context, ids.BuyerID) error
	BeginDeletion(context.Context, ids.BuyerID) error
	CloseForDeletion(context.Context, ids.BuyerID) error
}

type Seller interface {
	CurrentStore(context.Context, ids.AccountID) (seller.Store, error)
	LockForDeletion(context.Context, ids.StoreID) error
	BeginDeletion(context.Context, ids.StoreID) error
	CloseForDeletion(context.Context, ids.StoreID) error
	ListClosingStores(context.Context, ids.StoreID, int) ([]seller.StoreAccount, error)
	Store(context.Context, ids.StoreID) (seller.Store, error)
	StoreIsClosing(context.Context, ids.StoreID) (bool, error)
	CancelsUnshippedOrders(context.Context, ids.StoreID) (bool, error)
	CloseIfClosing(context.Context, ids.StoreID) (bool, error)
}
type Identity interface {
	Account(context.Context, ids.AccountID) (identity.Account, error)
	LockAccount(context.Context, ids.AccountID) (bool, error)
	BeginDeletion(context.Context, ids.AccountID) error
	DeleteAccount(context.Context, ids.AccountID) error
}

type Ordering interface {
	ListPaidStoreOrderIDs(ctx context.Context, storeID ids.StoreID, after ids.OrderID, limit int) ([]ids.OrderID, error)
	CancelTerminatedStoreOrder(ctx context.Context, storeID ids.StoreID, orderID ids.OrderID) error
}

type Deps struct {
	DB                 *db.DB
	Identity           Identity
	Buyer              Buyer
	Seller             Seller
	HasUnsettledOrders func(ctx context.Context, buyerID ids.BuyerID, storeID ids.StoreID) (bool, error)
	Ordering           Ordering
	Events             *events.Bus
	Jobs               jobs.Enqueuer
	Now                func() time.Time
	NewID              func() uuid.UUID
	Logger             *slog.Logger
}
type Service struct{ d Deps }

func New(d Deps) *Service {
	required.Deps("request.New", map[string]bool{"Logger": d.Logger == nil})
	return &Service{d: d}
}

func normalize(in model.RequestInput) (model.RequestInput, error) {
	if in.AccountID.IsZero() {
		return in, apperr.DeveloperOnly(apperr.KindInvalidInput, "account ID must be positive").On("AccountID")
	}
	switch in.Requester {
	case model.Admin:
		if in.OperatorAdminID == nil || in.OperatorAdminID.IsZero() {
			return in, apperr.DeveloperOnly(apperr.KindInvalidInput, "operator admin ID is required").On("OperatorAdminID")
		}
		reason, err := auditreason.Required(in.Reason, "Reason")
		if err != nil {
			return in, err
		}
		in.Reason = reason
	case model.AccountOwner:
		if in.OperatorAdminID != nil {
			return in, apperr.DeveloperOnly(apperr.KindInvalidInput, "an account owner request must not name an operator admin").On("OperatorAdminID")
		}
		if len([]rune(in.Reason)) > auditreason.MaxRunes {
			return in, apperr.DeveloperOnly(apperr.KindInvalidInput, "deletion reason must be at most 1000 characters").On("Reason")
		}
	default:
		return in, apperr.DeveloperOnly(apperr.KindInvalidInput, "invalid deletion requester").On("Requester")
	}
	return in, nil
}

func (s *Service) lockAccount(ctx context.Context, accountID ids.AccountID) error {
	_, err := s.d.Identity.LockAccount(ctx, accountID)
	return err
}

type snapshot struct {
	deleted, seller bool
	buyerID         ids.BuyerID
	store           *seller.Store
}

func (s *Service) snapshot(ctx context.Context, accountID ids.AccountID) (snapshot, error) {
	a, err := s.d.Identity.Account(ctx, accountID)
	if err != nil {
		return snapshot{}, err
	}
	snap := snapshot{deleted: a.Deleted, seller: slices.Contains(a.Roles, identity.RoleSeller)}
	if snap.deleted {
		return snap, nil
	}
	buyerID, err := s.d.Buyer.CurrentBuyerID(ctx, accountID)
	if apperr.KindOf(err) == apperr.KindNotFound {
		again, aerr := s.d.Identity.Account(ctx, accountID)
		if aerr == nil && again.Deleted {
			return snapshot{deleted: true}, nil
		}
		return snapshot{}, s.brokenInvariant(accountID, "存活的帳號沒有現任買家", err)
	}
	if err != nil {
		return snapshot{}, err
	}
	snap.buyerID = buyerID
	return snap, nil
}

func (s *Service) withStore(ctx context.Context, accountID ids.AccountID, snap *snapshot) error {
	if snap.deleted {
		return nil
	}
	current, err := s.d.Seller.CurrentStore(ctx, accountID)
	switch {
	case apperr.KindOf(err) == apperr.KindNotFound:
		if snap.seller {
			return s.brokenInvariant(accountID, "帳號有 SELLER 但沒有目前的店家", nil)
		}
		return nil
	case err != nil:
		return err
	case !snap.seller:
		return s.brokenInvariant(accountID, "帳號有目前的店家但沒有 SELLER", nil)
	}
	snap.store = &current
	return nil
}

func (s *Service) openOrders(ctx context.Context, snap snapshot) (bool, error) {
	var storeID ids.StoreID
	if snap.store != nil {
		storeID = snap.store.StoreID
	}
	open, err := s.d.HasUnsettledOrders(ctx, snap.buyerID, storeID)
	if err != nil {
		return false, apperr.WithCause(apperr.ForUser(apperr.KindUnavailable, text.OffboardingOpenOrdersCheckUnavailable(uitext.LocaleFrom(ctx))), err)
	}
	return open, nil
}

func sameStore(before, current *seller.Store) bool {
	if before == nil || current == nil {
		return before == current
	}
	return before.StoreID == current.StoreID
}

func errStoreChanged(ctx context.Context) error {
	return apperr.ForUser(apperr.KindUnavailable, text.OffboardingStoreChanged(uitext.LocaleFrom(ctx)))
}

func pendingStore(snap snapshot) bool {
	return snap.store != nil && snap.store.Status == seller.Closing
}

func (s *Service) brokenInvariant(accountID ids.AccountID, what string, cause error) error {
	if cause != nil {
		return fmt.Errorf("offboarding: account %s: %s (%s)", accountID, what, cause.Error())
	}
	return fmt.Errorf("offboarding: account %s: %s", accountID, what)
}

func (s *Service) Request(ctx context.Context, in model.RequestInput) (model.State, error) {
	in, err := normalize(in)
	if err != nil {
		return "", err
	}
	before, err := s.snapshot(ctx, in.AccountID)
	if err != nil {
		return "", err
	}
	if !before.deleted {
		if err := s.withStore(ctx, in.AccountID, &before); err != nil {
			return "", err
		}
	}
	var state model.State
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		if err := s.lockAccount(ctx, in.AccountID); err != nil {
			return err
		}
		current, err := s.snapshot(ctx, in.AccountID)
		if err != nil {
			return err
		}
		q := store.New(s.d.DB.Conn(ctx))
		now := s.d.Now().UTC()
		if current.deleted {
			row, err := s.recordCompleted(ctx, q, in.AccountID, now)
			if err != nil {
				return err
			}
			if err := s.attempt(ctx, q, row.ID, in, now); err != nil {
				return err
			}
			state = model.Completed
			return nil
		}
		if err := s.withStore(ctx, in.AccountID, &current); err != nil {
			return err
		}
		if !sameStore(before.store, current.store) {
			return errStoreChanged(ctx)
		}
		if err := s.lockParticipants(ctx, current); err != nil {
			return err
		}
		open, err := s.openOrders(ctx, current)
		if err != nil {
			return err
		}
		if open {
			if err := s.d.Identity.BeginDeletion(ctx, in.AccountID); err != nil {
				return err
			}
			if err := s.d.Buyer.BeginDeletion(ctx, current.buyerID); err != nil {
				return err
			}
			if current.store != nil {
				if err := s.d.Seller.BeginDeletion(ctx, current.store.StoreID); err != nil {
					return err
				}
			}
			_, err := q.PendingRequest(ctx, in.AccountID)
			first := errors.Is(err, pgx.ErrNoRows)
			if err != nil && !first {
				return err
			}
			row, err := q.UpsertPendingRequest(ctx, store.UpsertPendingRequestParams{ID: ids.New[ids.DeletionRequestID](s.d.NewID), AccountID: in.AccountID, RequestedAt: now})
			if err != nil {
				return err
			}
			if first && current.store != nil {
				if err := events.Publish(ctx, s.d.Events, model.StoreDeletionPending{
					EventID: uuid.NewV7(), OccurredAt: now, AccountID: in.AccountID, StoreID: current.store.StoreID,
				}); err != nil {
					return err
				}
			}
			if err := s.attempt(ctx, q, row.ID, in, now); err != nil {
				return err
			}
			state = model.PendingOrders
			return nil
		}
		if err := s.closeParticipants(ctx, current); err != nil {
			return err
		}
		row, err := s.recordCompleted(ctx, q, in.AccountID, now)
		if err != nil {
			return err
		}
		if err := s.attempt(ctx, q, row.ID, in, now); err != nil {
			return err
		}
		if err := s.d.Identity.DeleteAccount(ctx, in.AccountID); err != nil {
			return err
		}
		state = model.Completed
		return nil
	})
	return state, err
}

func (s *Service) CompletePending(ctx context.Context, accountID ids.AccountID) (model.State, error) {
	if accountID.IsZero() {
		return "", apperr.DeveloperOnly(apperr.KindInvalidInput, "account ID must be positive")
	}
	before, err := s.snapshot(ctx, accountID)
	if err != nil {
		return "", err
	}
	if !before.deleted {
		if _, err := store.New(s.d.DB.Conn(ctx)).PendingRequest(ctx, accountID); errors.Is(err, pgx.ErrNoRows) {
			return "", apperr.DeveloperOnly(apperr.KindFailedPrecondition, "the account has no pending deletion")
		} else if err != nil {
			return "", err
		}
		if err := s.withStore(ctx, accountID, &before); err != nil {
			return "", err
		}
	}
	var state model.State
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		if err := s.lockAccount(ctx, accountID); err != nil {
			return err
		}
		current, err := s.snapshot(ctx, accountID)
		if err != nil {
			return err
		}
		if err := s.withStore(ctx, accountID, &current); err != nil {
			return err
		}
		if !current.deleted && !sameStore(before.store, current.store) {
			return errStoreChanged(ctx)
		}
		if current.seller && !current.deleted && !pendingStore(current) {
			return s.brokenInvariant(accountID, "等待中的申請，店家卻不在等待刪除", nil)
		}
		q := store.New(s.d.DB.Conn(ctx))
		pending, err := q.PendingRequest(ctx, accountID)
		if errors.Is(err, pgx.ErrNoRows) {
			if current.deleted {
				state = model.Completed
				return nil
			}
			return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "the account has no pending deletion")
		}
		if err != nil {
			return err
		}
		if current.deleted {
			now := s.d.Now().UTC()
			_, err = s.completeRequest(ctx, q, pending, now)
			state = model.Completed
			return err
		}
		if err := s.lockParticipants(ctx, current); err != nil {
			return err
		}
		open, err := s.openOrders(ctx, current)
		if err != nil {
			return err
		}
		if open {
			state = model.PendingOrders
			return nil
		}
		if err := s.closeParticipants(ctx, current); err != nil {
			return err
		}
		if _, err := s.recordCompleted(ctx, q, accountID, s.d.Now().UTC()); err != nil {
			return err
		}
		if err := s.d.Identity.DeleteAccount(ctx, accountID); err != nil {
			return err
		}
		state = model.Completed
		return nil
	})
	return state, err
}

func (s *Service) lockParticipants(ctx context.Context, snap snapshot) error {
	if err := s.d.Buyer.LockForDeletion(ctx, snap.buyerID); err != nil {
		return err
	}
	if snap.store == nil {
		return nil
	}
	return s.d.Seller.LockForDeletion(ctx, snap.store.StoreID)
}

func (s *Service) closeParticipants(ctx context.Context, snap snapshot) error {
	if err := s.lockParticipants(ctx, snap); err != nil {
		return err
	}
	if err := s.d.Buyer.CloseForDeletion(ctx, snap.buyerID); err != nil {
		return err
	}
	if snap.store == nil {
		return nil
	}
	return s.d.Seller.CloseForDeletion(ctx, snap.store.StoreID)
}

func (s *Service) recordCompleted(ctx context.Context, q *store.Queries, accountID ids.AccountID, now time.Time) (store.OffboardingDeletionRequest, error) {
	pending, err := q.PendingRequest(ctx, accountID)
	if err == nil {
		return s.completeRequest(ctx, q, pending, now)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return store.OffboardingDeletionRequest{}, err
	}
	last, err := q.LatestRequest(ctx, accountID)
	if err == nil {
		return last, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return store.OffboardingDeletionRequest{}, err
	}
	return q.InsertCompletedRequest(ctx, store.InsertCompletedRequestParams{ID: ids.New[ids.DeletionRequestID](s.d.NewID), AccountID: accountID, RequestedAt: now})
}

func (s *Service) completeRequest(ctx context.Context, q *store.Queries, pending store.OffboardingDeletionRequest, now time.Time) (store.OffboardingDeletionRequest, error) {
	row, err := q.CompleteRequest(ctx, store.CompleteRequestParams{ID: pending.ID, CompletedAt: &now})
	if errors.Is(err, pgx.ErrNoRows) {
		return q.RequestByID(ctx, pending.ID)
	}
	return row, err
}

func (s *Service) attempt(ctx context.Context, q *store.Queries, requestID ids.DeletionRequestID, in model.RequestInput, now time.Time) error {
	return q.InsertRequestAttempt(ctx, store.InsertRequestAttemptParams{ID: ids.New[ids.RequestAttemptID](s.d.NewID), RequestID: requestID, Requester: string(in.Requester), OperatorAdminID: in.OperatorAdminID, Reason: in.Reason, AttemptedAt: now})
}
