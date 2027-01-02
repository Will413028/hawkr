package account

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"

	"github.com/jackc/pgx/v5"

	"cmp"

	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/inbox"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

const (
	callTimeout            = 20 * time.Second
	maxProviderCallsPerJob = 2
	jobTimeout             = maxProviderCallsPerJob*callTimeout + 4*writeTimeout
	writeTimeout           = 15 * time.Second
	maxAttempts            = 8
	sweepBatch             = 100
	eventGrace             = time.Minute
	createIdle             = 10 * time.Minute

	IdempotencyRetention = 30 * 24 * time.Hour

	UnresolvedDeadline = 7 * 24 * time.Hour

	PurgeDeadline = 7 * 24 * time.Hour

	EventRetention = 30 * 24 * time.Hour
	syncProcessor  = "payment.account_sync"
	eventProcessor = "payment.account_event"
	purgeProcessor = "payment.account_purge"
)

const _ = uint64(IdempotencyRetention - UnresolvedDeadline - 1)

type Identity interface {
	ContactEmail(ctx context.Context, accountID ids.AccountID) (identity.ContactEmail, bool, error)
}

type Deps struct {
	DB     *db.DB
	Events *events.Bus
	Jobs   jobs.Enqueuer
	Inbox  *inbox.Inbox

	Audit    *adminaudit.Log
	Provider Provider
	Identity Identity
	Now      func() time.Time
	Logger   *slog.Logger

	OnTransfersActivated func(ctx context.Context, storeID ids.StoreID) error
	Gate                 retention.Gate
}

type Service struct{ d Deps }

func detachedWrite(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(db.WithLockWait(context.WithoutCancel(ctx), writeTimeout), writeTimeout)
}

func New(d Deps) *Service {
	if d.DB == nil || d.Events == nil || d.Jobs == nil || d.Audit == nil || d.Now == nil || d.Logger == nil {
		panic("payment/account: missing dependency")
	}
	if d.Provider != nil && (d.Inbox == nil || d.Identity == nil) {
		panic("payment/account: Inbox and Identity are required with a provider")
	}
	s := &Service{d: d}
	if d.Provider != nil {
		d.Inbox.Register(inbox.Source{Provider: d.Provider.Name(), Retention: EventRetention, Handle: s.handleEvent})
	}
	return s
}

func (s *Service) Configured() bool { return s.d.Provider != nil }

func (s *Service) RequestAccount(ctx context.Context, storeID ids.StoreID, ownerAccountID ids.AccountID, now time.Time) error {
	if s.d.Provider == nil {
		return nil
	}
	if err := cmp.Or(model.Positive(storeID), model.NonNil(ownerAccountID)); err != nil {
		return err
	}
	q := store.New(s.d.DB.Conn(ctx))
	_, err := q.InsertPaymentAccount(ctx, store.InsertPaymentAccountParams{
		StoreID: storeID, OwnerAccountID: ownerAccountID, Provider: s.d.Provider.Name(), RequirementCollection: string(s.d.Provider.Capabilities().RequirementCollection), Now: now,
	})
	if err != nil {
		return err
	}
	row, err := q.PaymentAccountByStore(ctx, storeID)
	if err != nil {
		return err
	}
	enqueue, err := requestOutcome(row, ownerAccountID)
	if err != nil || !enqueue {
		return err
	}
	return enqueueEnsure(ctx, s.d.Jobs, storeID)
}

func requestOutcome(row store.PaymentAccount, ownerAccountID ids.AccountID) (enqueue bool, err error) {
	if row.OwnerAccountID != ownerAccountID {
		return false, apperr.DeveloperOnly(apperr.KindInternal, fmt.Sprintf("payment account of store %s belongs to account %s, not %s", row.StoreID, row.OwnerAccountID, ownerAccountID))
	}
	if row.PurgePendingAt != nil {
		return false, apperr.ForUser(apperr.KindFailedPrecondition, text.PaymentApprovalPurgePending())
	}
	return createWanted(row), nil
}

func ToModel(r store.PaymentAccount, now time.Time) model.PaymentAccount {
	return model.PaymentAccount{
		PurgePendingAt: r.PurgePendingAt, CreateUnresolved: createUnresolved(r, now), PurgeReplayPending: r.PurgeReplayRequestedAt != nil,
		StoreID: r.StoreID, Provider: r.Provider, ExternalAccountID: r.ExternalAccountID,
		RequirementCollection: model.RequirementCollection(r.RequirementCollection), Status: model.PaymentAccountStatus(r.Status),
		TransfersActive: r.TransfersActive, PayoutsActive: r.PayoutsActive, Requirements: r.Requirements, StatusReason: r.StatusReason,
		FetchedAt: r.FetchedAt, RequirementsDeadline: r.RequirementsDeadline, FirstActivatedAt: r.FirstActivatedAt, CreateFailedAt: r.CreateFailedAt, PurgeBlockedAt: r.PurgeBlockedAt, PurgeBlockedReason: r.PurgeBlockedReason,
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}

func createUnresolved(r store.PaymentAccount, now time.Time) bool {
	if !keyExpired(r, now) {
		return false
	}
	if r.PurgePendingAt != nil {
		return r.PurgeBlockedAt != nil && blockedAsUnresolved(r)
	}
	return r.CreateFailedAt != nil
}

func blockedAsUnresolved(r store.PaymentAccount) bool {
	return r.PurgeBlockedReason != nil && strings.HasPrefix(*r.PurgeBlockedReason, blockUnresolvedCreation)
}

func (s *Service) Account(ctx context.Context, storeID ids.StoreID) (model.PaymentAccount, error) {
	if err := model.Positive(storeID); err != nil {
		return model.PaymentAccount{}, err
	}
	row, err := store.New(s.d.DB.Conn(ctx)).PaymentAccountByStore(ctx, storeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.PaymentAccount{}, apperr.ForUser(apperr.KindNotFound, text.PaymentAccountMissing(uitext.LocaleFrom(ctx)))
	}
	if err != nil {
		return model.PaymentAccount{}, err
	}
	return ToModel(row, s.d.Now().UTC()), nil
}

func (s *Service) Ensure(ctx context.Context, storeID ids.StoreID, final bool) error {
	p := s.d.Provider
	if p == nil {
		return nil
	}
	row, err := store.New(s.d.DB.Conn(ctx)).PaymentAccountByStore(ctx, storeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if !createWanted(row) || row.Provider != p.Name() {
		return nil
	}
	if unresolvedExpired(row, s.d.Now().UTC()) {
		return s.createFailed(ctx, storeID, fmt.Errorf("%w：建立結果不明，超過 %s 仍沒有取回外部 ID", ErrPermanent, UnresolvedDeadline), final)
	}
	active, err := s.served(ctx, storeID)
	if err != nil {
		return err
	}
	if !active {
		return nil
	}
	email, hasEmail, err := s.contactEmail(ctx, row.OwnerAccountID)
	if err != nil {
		return err
	}
	if !hasEmail {
		return s.createFailed(ctx, storeID, fmt.Errorf("%w：擁有者沒有可用的聯絡信箱", ErrPermanent), final)
	}
	row, ok, err := s.markCalled(ctx, storeID)
	if err != nil || !ok {
		return err
	}
	externalID := ""
	if row.ExternalAccountID != nil {
		externalID = *row.ExternalAccountID
	} else {
		id, stored, err := s.acquire(ctx, row)
		if err != nil {
			return s.createFailed(ctx, storeID, err, final)
		}
		if !stored {
			return nil
		}
		externalID = id
	}
	callCtx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	if err := p.ConfigureAccount(callCtx, ConfigureInput{ExternalID: externalID, ContactEmail: email, Collection: model.RequirementCollection(row.RequirementCollection)}); err != nil {
		return s.createFailed(ctx, storeID, err, final)
	}
	wctx, cancelWrite := detachedWrite(ctx)
	defer cancelWrite()
	return s.d.DB.InTx(wctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		if _, err := q.LockPaymentAccount(ctx, storeID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			return err
		}
		if _, err := q.CompletePaymentAccountCreate(ctx, store.CompletePaymentAccountCreateParams{StoreID: storeID, Now: s.d.Now().UTC()}); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			return err
		}
		return enqueueSync(ctx, s.d.Jobs, storeID)
	})
}

func (s *Service) contactEmail(ctx context.Context, accountID ids.AccountID) (string, bool, error) {
	c, ok, err := s.d.Identity.ContactEmail(ctx, accountID)
	if apperr.KindOf(err) == apperr.KindNotFound {
		return "", false, nil
	}
	if err != nil || !ok {
		return "", false, err
	}
	return c.Address, true, nil
}

func (s *Service) markCalled(ctx context.Context, storeID ids.StoreID) (row store.PaymentAccount, ok bool, err error) {
	wctx, cancel := detachedWrite(ctx)
	defer cancel()
	err = s.d.DB.InTx(wctx, func(ctx context.Context) error {
		row, ok = store.PaymentAccount{}, false
		q := store.New(s.d.DB.Conn(ctx))
		if _, err := q.LockPaymentAccount(ctx, storeID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			return err
		}
		r, err := q.MarkPaymentAccountCreateCalled(ctx, store.MarkPaymentAccountCreateCalledParams{StoreID: storeID, Now: s.d.Now().UTC()})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		row, ok = r, err == nil
		return err
	})
	return row, ok && err == nil, err
}

func (s *Service) acquire(ctx context.Context, row store.PaymentAccount) (id string, stored bool, err error) {
	if id, err = s.callAcquire(ctx, row); err != nil {
		return "", false, err
	}
	if stored, err = s.storeExternal(ctx, row.StoreID, id, false); err != nil || stored {
		return id, stored, err
	}
	stored, err = s.holdsExternal(ctx, row.StoreID, id)
	return id, stored, err
}

func (s *Service) callAcquire(ctx context.Context, row store.PaymentAccount) (string, error) {
	callCtx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	return s.d.Provider.AcquireAccount(callCtx, AcquireInput{StoreID: row.StoreID, IdempotencyKey: row.CreateIdempotencyKey.String()})
}

func (s *Service) holdsExternal(ctx context.Context, storeID ids.StoreID, id string) (bool, error) {
	row, err := store.New(s.d.DB.Conn(ctx)).PaymentAccountByStore(ctx, storeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return row.ExternalAccountID != nil && *row.ExternalAccountID == id && row.CreateCompletedAt == nil && row.PurgePendingAt == nil, nil
}

func calledWithoutID(row store.PaymentAccount) bool {
	return row.ExternalAccountID == nil && row.CreateCompletedAt == nil && row.CreateCalledAt != nil
}

func unresolvedExpired(row store.PaymentAccount, now time.Time) bool {
	return calledWithoutID(row) && now.Sub(*row.CreateCalledAt) > UnresolvedDeadline
}

func keyExpired(row store.PaymentAccount, now time.Time) bool {
	return calledWithoutID(row) && now.Sub(*row.CreateCalledAt) > IdempotencyRetention
}

func (s *Service) storeExternal(ctx context.Context, storeID ids.StoreID, external string, forPurge bool) (stored bool, err error) {
	wctx, cancel := detachedWrite(ctx)
	defer cancel()
	err = s.d.DB.InTx(wctx, func(ctx context.Context) error {
		stored = false
		q := store.New(s.d.DB.Conn(ctx))
		if _, err := q.LockPaymentAccount(ctx, storeID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			return err
		}
		var err error
		if forPurge {
			_, err = q.SetPaymentAccountExternalForPurge(ctx, store.SetPaymentAccountExternalForPurgeParams{StoreID: storeID, ExternalAccountID: &external, Now: s.d.Now().UTC()})
		} else {
			_, err = q.SetPaymentAccountExternal(ctx, store.SetPaymentAccountExternalParams{StoreID: storeID, ExternalAccountID: &external, Now: s.d.Now().UTC()})
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		stored = err == nil
		return err
	})
	return stored && err == nil, err
}

func (s *Service) createFailed(ctx context.Context, storeID ids.StoreID, callErr error, final bool) error {
	permanent := errors.Is(callErr, ErrPermanent)
	if !permanent && !final {
		return callErr
	}
	wctx, cancel := detachedWrite(ctx)
	defer cancel()
	return s.d.DB.InTx(wctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		if _, err := q.LockPaymentAccount(ctx, storeID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			return err
		}
		s.d.Logger.WarnContext(ctx, "payment.account_create_failed", "store_id", storeID, "permanent", permanent, "error", callErr)
		now := s.d.Now().UTC()
		_, err := q.MarkPaymentAccountCreateFailed(ctx, store.MarkPaymentAccountCreateFailedParams{StoreID: storeID, Now: now, Refused: permanent})
		return err
	})
}

func (s *Service) Resolve(ctx context.Context, storeID ids.StoreID, final bool) error {
	p := s.d.Provider
	if p == nil {
		return nil
	}
	row, err := store.New(s.d.DB.Conn(ctx)).PaymentAccountByStore(ctx, storeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if row.Provider != p.Name() || row.PurgePendingAt != nil || row.CreateCalledAt == nil || row.ExternalAccountID != nil || row.CreateCompletedAt != nil || row.CreateRefusedAt != nil {
		return nil
	}
	if unresolvedExpired(row, s.d.Now().UTC()) {
		return s.createFailed(ctx, storeID, fmt.Errorf("%w：建立結果不明，超過 %s 仍沒有取回外部 ID", ErrPermanent, UnresolvedDeadline), final)
	}
	id, err := s.callAcquire(ctx, row)
	if err != nil {
		switch {
		case errors.Is(err, ErrPermanent):
			return s.createFailed(ctx, storeID, err, final)
		case !final:
			return err
		}
		s.d.Logger.WarnContext(ctx, "payment.account_resolve_failed", "store_id", storeID, "error", err)
		return nil
	}
	wctx, cancelWrite := detachedWrite(ctx)
	defer cancelWrite()
	return s.d.DB.InTx(wctx, func(ctx context.Context) error {
		return s.storeResolved(ctx, storeID, id)
	})
}

func (s *Service) storeResolved(ctx context.Context, storeID ids.StoreID, id string) error {
	q := store.New(s.d.DB.Conn(ctx))
	locked, err := q.LockPaymentAccount(ctx, storeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	now := s.d.Now().UTC()
	if locked.PurgePendingAt != nil {
		return s.replayIntoPurge(ctx, q, locked, id, now)
	}
	if _, err := q.SetPaymentAccountExternal(ctx, store.SetPaymentAccountExternalParams{StoreID: storeID, ExternalAccountID: &id, Now: now}); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	return nil
}

func (s *Service) Replay(ctx context.Context, storeID ids.StoreID, final bool) error {
	err := s.replay(ctx, storeID, final)
	if err != nil && !final {
		return err
	}
	if cerr := s.clearReplayRequest(ctx, storeID); cerr != nil {
		return errors.Join(err, cerr)
	}
	return err
}

func (s *Service) clearReplayRequest(ctx context.Context, storeID ids.StoreID) error {
	wctx, cancel := detachedWrite(ctx)
	defer cancel()
	return s.d.DB.InTx(wctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		if _, err := q.LockPaymentAccount(ctx, storeID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			return err
		}
		_, err := q.ClearPaymentAccountPurgeReplay(ctx, store.ClearPaymentAccountPurgeReplayParams{StoreID: storeID, Now: s.d.Now().UTC()})
		return err
	})
}

func (s *Service) replay(ctx context.Context, storeID ids.StoreID, final bool) error {
	p := s.d.Provider
	if p == nil {
		return nil
	}
	row, err := store.New(s.d.DB.Conn(ctx)).PaymentAccountByStore(ctx, storeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if row.Provider != p.Name() || !replayable(row) || !calledWithoutID(row) || keyExpired(row, s.d.Now().UTC()) {
		return nil
	}
	callCtx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	id, err := p.AcquireAccount(callCtx, AcquireInput{StoreID: row.StoreID, IdempotencyKey: row.CreateIdempotencyKey.String()})
	if err != nil {
		if errors.Is(err, ErrPermanent) || final {
			s.d.Logger.WarnContext(ctx, "payment.account_admin_retry_failed", "store_id", storeID, "error", err)
			return nil
		}
		return err
	}
	wctx, cancelWrite := detachedWrite(ctx)
	defer cancelWrite()
	rowGone := false
	err = s.d.DB.InTx(wctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		locked, err := q.LockPaymentAccount(ctx, storeID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				rowGone = true
				return nil
			}
			return err
		}
		now := s.d.Now().UTC()
		if locked.PurgePendingAt != nil {
			return s.replayIntoPurge(ctx, q, locked, id, now)
		}
		if _, err := q.SetPaymentAccountExternal(ctx, store.SetPaymentAccountExternalParams{StoreID: storeID, ExternalAccountID: &id, Now: now}); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			return err
		}
		if _, err := q.ClearPaymentAccountCreateFailed(ctx, store.ClearPaymentAccountCreateFailedParams{StoreID: storeID, Now: now}); err != nil {
			return err
		}
		return enqueueEnsure(ctx, s.d.Jobs, storeID)
	})
	if err != nil {
		return err
	}
	if rowGone {
		return s.closeOrphan(ctx, storeID, id)
	}
	return nil
}

func (s *Service) closeOrphan(ctx context.Context, storeID ids.StoreID, id string) error {
	s.d.Logger.ErrorContext(ctx, "payment.account_row_missing", "store_id", storeID, "external_account_id", id)
	callCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), callTimeout)
	defer cancel()
	return s.d.Provider.CloseAccount(callCtx, id)
}

func replayable(row store.PaymentAccount) bool {
	if row.PurgePendingAt != nil {
		return row.PurgeBlockedAt != nil && blockedAsUnresolved(row)
	}
	return row.CreateFailedAt != nil
}

func (s *Service) replayIntoPurge(ctx context.Context, q *store.Queries, locked store.PaymentAccount, id string, now time.Time) error {
	if _, err := q.SetPaymentAccountExternalForPurge(ctx, store.SetPaymentAccountExternalForPurgeParams{StoreID: locked.StoreID, ExternalAccountID: &id, Now: now}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	}
	if locked.PurgeBlockedAt != nil {
		if !blockedAsUnresolved(locked) {
			return nil
		}
		if _, err := q.RestartPaymentAccountPurge(ctx, store.RestartPaymentAccountPurgeParams{StoreID: locked.StoreID, Now: now}); err != nil {
			return err
		}
	}
	return enqueuePurge(ctx, s.d.Jobs, locked.StoreID)
}

func (s *Service) ForgetOwners(ctx context.Context, storeIDs []ids.StoreID) error {
	if len(storeIDs) == 0 {
		return nil
	}
	if err := model.Positive(storeIDs...); err != nil {
		return err
	}
	for _, id := range storeIDs {
		if err := enqueuePurge(ctx, s.d.Jobs, id); err != nil {
			return err
		}
	}
	return nil
}

type purgePlan int

const (
	purgeDelete purgePlan = iota
	purgeClose
	purgeReplay
	purgeUnresolved
	purgeDefer
)

func planPurge(row store.PaymentAccount, provider string, now time.Time) purgePlan {
	switch {
	case row.CreateCalledAt == nil:
		return purgeDelete
	case provider == "" || row.Provider != provider:
		return purgeDefer
	case row.ExternalAccountID != nil:
		return purgeClose
	case now.Sub(*row.CreateCalledAt) <= UnresolvedDeadline:
		return purgeReplay
	default:
		return purgeUnresolved
	}
}

const (
	blockProviderRefused     = "provider_refused"
	blockProviderUnreachable = "provider_unconfigured"
	blockDeadlineExceeded    = "deadline_exceeded"
	blockUnresolvedCreation  = "unresolved_creation"
)

var accountPurgeHolds = retention.Policy[ids.StoreID]{Job: "payment.account_purge", Stores: retention.Self[ids.StoreID]}

func StoreAccounts(database *db.DB) func(context.Context, []ids.StoreID) (map[ids.StoreID]ids.AccountID, error) {
	return func(ctx context.Context, storeIDs []ids.StoreID) (map[ids.StoreID]ids.AccountID, error) {
		q := store.New(database.Conn(ctx))
		out := make(map[ids.StoreID]ids.AccountID, len(storeIDs))
		for _, id := range storeIDs {
			row, err := q.PaymentAccountByStore(ctx, id)
			if errors.Is(err, pgx.ErrNoRows) {
				continue
			}
			if err != nil {
				return nil, err
			}
			out[id] = row.OwnerAccountID
		}
		return out, nil
	}
}

func (s *Service) deferIfHeld(ctx context.Context, q *store.Queries, storeID ids.StoreID) (bool, error) {
	releasable, err := accountPurgeHolds.Releasable(ctx, s.d.Gate, storeID)
	if err != nil || releasable {
		return false, err
	}
	_, err = q.DeferPaymentAccountPurge(ctx, store.DeferPaymentAccountPurgeParams{StoreID: storeID, Now: s.d.Now().UTC()})
	return true, err
}

func (s *Service) Purge(ctx context.Context, storeID ids.StoreID, final bool) error {
	q := store.New(s.d.DB.Conn(ctx))
	row, err := q.PaymentAccountByStore(ctx, storeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if row.PurgeBlockedAt != nil {
		return nil
	}
	provider := ""
	if s.d.Provider != nil {
		provider = s.d.Provider.Name()
	}
	marked, err := s.markPurgePendingIfSettled(ctx, storeID)
	if err != nil || !marked {
		return err
	}
	if row, err = q.PaymentAccountByStore(ctx, storeID); errors.Is(err, pgx.ErrNoRows) {
		return nil
	} else if err != nil {
		return err
	}
	now := s.d.Now().UTC()
	expired := row.PurgePendingAt != nil && now.After(row.PurgePendingAt.Add(PurgeDeadline))
	switch planPurge(row, provider, now) {
	case purgeDelete:
		return s.deleteRow(ctx, row, nil)
	case purgeDefer:
		if expired {
			return s.blockPurge(ctx, row, blockProviderUnreachable+"：金流商沒有設定或與列的 provider 不同")
		}
		s.d.Logger.WarnContext(ctx, "payment.account_cleanup_provider_mismatch", "store_id", storeID, "row_provider", row.Provider, "configured_provider", provider)
		return nil
	case purgeClose:
		return s.closeThenDelete(ctx, row, *row.ExternalAccountID, final, expired)
	case purgeReplay:
		callCtx, cancel := context.WithTimeout(ctx, callTimeout)
		external, err := s.d.Provider.AcquireAccount(callCtx, AcquireInput{StoreID: storeID, IdempotencyKey: row.CreateIdempotencyKey.String()})
		cancel()
		if err != nil {
			return s.purgeFailed(ctx, row, nil, err, final, expired)
		}
		return s.storeThenClose(ctx, row, external, final, expired)
	case purgeUnresolved:
		return s.blockPurge(ctx, row, blockUnresolvedCreation+"：建立結果不明，超過 "+UnresolvedDeadline.String()+" 仍沒有取回外部 ID，不再重送")
	}
	return nil
}

func (s *Service) storeThenClose(ctx context.Context, row store.PaymentAccount, external string, final, expired bool) error {
	if _, err := s.storeExternal(ctx, row.StoreID, external, true); err != nil {
		return err
	}
	fresh, err := store.New(s.d.DB.Conn(ctx)).PaymentAccountByStore(ctx, row.StoreID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if fresh.ExternalAccountID == nil || *fresh.ExternalAccountID != external {
		return nil
	}
	marked, err := s.markPurgePendingIfSettled(ctx, row.StoreID)
	if err != nil || !marked {
		return err
	}
	return s.closeThenDelete(ctx, fresh, external, final, expired)
}

func (s *Service) closeThenDelete(ctx context.Context, row store.PaymentAccount, external string, final, expired bool) error {
	callCtx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	if err := s.d.Provider.CloseAccount(callCtx, external); err != nil {
		return s.purgeFailed(ctx, row, &external, err, final, expired)
	}
	return s.deleteRow(ctx, row, &external)
}

func (s *Service) purgeFailed(ctx context.Context, row store.PaymentAccount, external *string, err error, final, expired bool) error {
	permanent := errors.Is(err, ErrPermanent)
	ext := ""
	if external != nil {
		ext = *external
	}
	switch {
	case permanent:
		return s.blockPurge(ctx, row, blockProviderRefused+"："+err.Error())
	case expired && ctx.Err() == nil:
		return s.blockPurge(ctx, row, blockDeadlineExceeded+"："+err.Error())
	case !final:
		return err
	}
	s.d.Logger.WarnContext(ctx, "payment.account_cleanup_failed", "store_id", row.StoreID, "external_account_id", ext, "permanent", permanent, "error", err)
	return nil
}

func lockedRowMayBeBlocked(locked, planRow store.PaymentAccount) error {
	sameExternal := (locked.ExternalAccountID == nil) == (planRow.ExternalAccountID == nil) &&
		(locked.ExternalAccountID == nil || *locked.ExternalAccountID == *planRow.ExternalAccountID)
	sameCall := (locked.CreateCalledAt == nil) == (planRow.CreateCalledAt == nil) &&
		(locked.CreateCalledAt == nil || locked.CreateCalledAt.Equal(*planRow.CreateCalledAt))
	if !sameExternal || !sameCall {
		return errRowChanged
	}
	return nil
}

func (s *Service) blockPurge(ctx context.Context, row store.PaymentAccount, reason string) error {
	storeID := row.StoreID
	reason = clipReason(reason)
	wctx, cancel := detachedWrite(ctx)
	defer cancel()
	err := s.d.DB.InTx(wctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		locked, err := q.LockPaymentAccount(ctx, storeID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := lockedRowMayBeBlocked(locked, row); err != nil {
			return err
		}
		_, err = q.BlockPaymentAccountPurge(ctx, store.BlockPaymentAccountPurgeParams{StoreID: storeID, Now: s.d.Now().UTC(), Reason: reason})
		return err
	})
	if err == nil {
		s.d.Logger.WarnContext(ctx, "payment.account_cleanup_terminal", "store_id", storeID, "reason", reason)
	}
	return err
}

func (s *Service) RetryPurge(ctx context.Context, actor adminaudit.Actor, storeID ids.StoreID) (model.PaymentAccount, error) {
	if err := model.Positive(storeID); err != nil {
		return model.PaymentAccount{}, err
	}
	var out store.PaymentAccount
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		outstanding, err := s.lockMoneyOutstanding(ctx, q, storeID)
		if err != nil {
			return err
		}
		locked, err := q.LockPaymentAccount(ctx, storeID)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.ForUser(apperr.KindNotFound, text.PaymentAdminAccountMissing())
		}
		if err != nil {
			return err
		}
		if locked.PurgeBlockedAt == nil {
			return apperr.ForUser(apperr.KindFailedPrecondition, text.PaymentPurgeNotClosable())
		}
		if locked.PurgeReplayRequestedAt != nil {
			return apperr.ForUser(apperr.KindFailedPrecondition, text.PaymentPurgeRecoveringRetry())
		}
		if outstanding {
			return errMoneyOutstanding
		}
		now := s.d.Now().UTC()
		replay := blockedAsUnresolved(locked) && calledWithoutID(locked)
		if replay && keyExpired(locked, now) {
			return apperr.ForUser(apperr.KindFailedPrecondition, text.PaymentPurgeKeyExpired())
		}
		if err := s.audit(ctx, actor, storeID, map[string]any{"outcome": "requested", "blocked_reason": codeOf(locked.PurgeBlockedReason), "replayed_same_key": replay}); err != nil {
			return err
		}
		if replay {
			if _, err := q.RequestPaymentAccountPurgeReplay(ctx, store.RequestPaymentAccountPurgeReplayParams{StoreID: storeID, Now: now}); err != nil {
				return err
			}
			if err := enqueueReplay(ctx, s.d.Jobs, storeID); err != nil {
				return err
			}
			if out, err = q.PaymentAccountByStore(ctx, storeID); err != nil {
				return err
			}
			return nil
		}
		if out, err = q.RestartPaymentAccountPurge(ctx, store.RestartPaymentAccountPurgeParams{StoreID: storeID, Now: now}); err != nil {
			return err
		}
		return enqueuePurge(ctx, s.d.Jobs, storeID)
	})
	if err != nil {
		return model.PaymentAccount{}, err
	}
	return ToModel(out, s.d.Now().UTC()), nil
}

func (s *Service) DeleteMapping(ctx context.Context, actor adminaudit.Actor, storeID ids.StoreID) error {
	if err := model.Positive(storeID); err != nil {
		return err
	}
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		outstanding, err := s.lockMoneyOutstanding(ctx, q, storeID)
		if err != nil {
			return err
		}
		locked, err := q.LockPaymentAccount(ctx, storeID)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.ForUser(apperr.KindNotFound, text.PaymentAdminAccountMissing())
		}
		if err != nil {
			return err
		}
		if locked.PurgeBlockedAt == nil {
			return apperr.ForUser(apperr.KindFailedPrecondition, text.PaymentPurgeNotClosable())
		}
		if locked.PurgeReplayRequestedAt != nil {
			return apperr.ForUser(apperr.KindFailedPrecondition, text.PaymentPurgeRecoveringDelete())
		}
		if outstanding {
			return errMoneyOutstanding
		}
		releasable, err := accountPurgeHolds.Releasable(ctx, s.d.Gate, storeID)
		if err != nil {
			return err
		}
		if !releasable {
			return apperr.ForUser(apperr.KindFailedPrecondition, text.PaymentPurgeHeld())
		}
		detail := map[string]any{"provider": locked.Provider, "blocked_reason": codeOf(locked.PurgeBlockedReason)}
		if locked.ExternalAccountID != nil {
			detail["external_account_id"] = *locked.ExternalAccountID
		}
		if err := s.audit(ctx, actor, storeID, detail); err != nil {
			return err
		}
		return s.deleteLocked(ctx, q, storeID)
	})
}

const auditTargetType = "payment_account"

func (s *Service) audit(ctx context.Context, actor adminaudit.Actor, storeID ids.StoreID, detail map[string]any) error {
	return s.d.Audit.Record(ctx, adminaudit.Entry{Actor: actor, TargetType: auditTargetType, TargetID: storeID.String(), Detail: detail})
}

func codeOf(reason *string) string {
	if reason == nil {
		return ""
	}
	code, _, _ := strings.Cut(*reason, ":")
	code, _, _ = strings.Cut(code, "：")
	return code
}

func createWanted(row store.PaymentAccount) bool {
	return row.CreateCompletedAt == nil && row.CreateFailedAt == nil && row.PurgePendingAt == nil
}

var errRowChanged = errors.New("payment：清理決定之後帳戶列已經變了，重新決定清理方式")

func lockedRowMayBeDeleted(locked, planRow store.PaymentAccount, planned *string) (bool, error) {
	if planned == nil {
		sameCall := (locked.CreateCalledAt == nil) == (planRow.CreateCalledAt == nil) &&
			(locked.CreateCalledAt == nil || locked.CreateCalledAt.Equal(*planRow.CreateCalledAt))
		if locked.ExternalAccountID != nil || !sameCall {
			return false, errRowChanged
		}
		return true, nil
	}
	return locked.ExternalAccountID != nil && *locked.ExternalAccountID == *planned, nil
}

func (s *Service) deleteRow(ctx context.Context, row store.PaymentAccount, external *string) error {
	storeID := row.StoreID
	wctx, cancel := detachedWrite(ctx)
	defer cancel()
	return s.d.DB.InTx(wctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		locked, err := q.LockPaymentAccount(ctx, storeID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if ok, err := lockedRowMayBeDeleted(locked, row, external); !ok {
			return err
		}
		if held, err := s.deferIfHeld(ctx, q, storeID); err != nil || held {
			return err
		}
		return s.deleteLocked(ctx, q, storeID)
	})
}

func (s *Service) deleteLocked(ctx context.Context, q *store.Queries, storeID ids.StoreID) error {
	rows, err := q.DeletePaymentAccounts(ctx, ids.UUIDs([]ids.StoreID{storeID}))
	if err != nil || s.d.Inbox == nil {
		return err
	}
	now := s.d.Now().UTC()
	for _, r := range rows {
		if r.ExternalAccountID == nil {
			continue
		}
		if _, err := s.d.Inbox.MarkRouteProcessed(ctx, r.Provider, *r.ExternalAccountID, now, purgeProcessor); err != nil {
			return err
		}
	}
	return nil
}
