package account

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func (s *Service) Sync(ctx context.Context, storeID ids.StoreID) (again bool, err error) {
	if s.d.Provider == nil {
		return false, nil
	}
	row, err := store.New(s.d.DB.Conn(ctx)).PaymentAccountByStore(ctx, storeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return s.syncRow(ctx, row)
}

func (s *Service) syncRow(ctx context.Context, row store.PaymentAccount) (again bool, err error) {
	p := s.d.Provider
	if row.ExternalAccountID == nil || row.CreateCompletedAt == nil || row.Provider != p.Name() || row.PurgePendingAt != nil {
		return false, nil
	}
	storeID := row.StoreID
	external := *row.ExternalAccountID
	startedAt := s.d.Now().UTC()
	callCtx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	snap, err := p.FetchAccount(callCtx, external)
	if err != nil {
		return false, err
	}
	wctx, cancelWrite := detachedWrite(ctx)
	defer cancelWrite()
	err = s.d.DB.InTx(wctx, func(ctx context.Context) error {
		again = false
		q := store.New(s.d.DB.Conn(ctx))
		before, err := q.LockPaymentAccount(ctx, storeID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if before.ExternalAccountID == nil || before.CreateCompletedAt == nil || *before.ExternalAccountID != external {
			return nil
		}
		now := s.d.Now().UTC()
		status, reasonCode, note := StatusOf(snap)
		if note != NoteNone {
			s.d.Logger.WarnContext(ctx, "payment.account_snapshot_unrecognized", "store_id", storeID, "external_account_id", external, "note", string(note), "transfers", string(snap.Transfers), "detail_count", len(snap.Details))
		}
		raw := snap.Requirements
		if len(raw) == 0 || !json.Valid(raw) {
			raw = json.RawMessage(`{}`)
		}
		var reason *string
		if reasonCode != "" {
			reason = &reasonCode
		}
		enabled := status == model.PaymentEnabled
		applied, err := q.ApplyPaymentSnapshot(ctx, store.ApplyPaymentSnapshotParams{
			StoreID: storeID, Status: string(status), TransfersActive: enabled, PayoutsActive: snap.PayoutsActive && enabled,
			Requirements: raw, RequirementsDeadline: snap.RequirementsDeadline, StatusReason: reason, FetchedAt: &startedAt, Now: now,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			again, err = s.d.Inbox.RoutePending(ctx, before.Provider, external)
			return err
		} else if err != nil {
			return err
		}
		if !before.TransfersActive && enabled && s.d.OnTransfersActivated != nil {
			if err := s.d.OnTransfersActivated(ctx, storeID); err != nil {
				return err
			}
		}
		err = events.Publish(ctx, s.d.Events, model.PayoutAccountChanged{
			OccurredAt: now, StoreID: storeID, Provider: before.Provider, TransfersActive: enabled, BankFingerprints: snap.BankFingerprints,
			FirstActivation: before.FirstActivatedAt == nil && applied.FirstActivatedAt != nil, RequirementsDeadline: snap.RequirementsDeadline,
		})
		if err != nil {
			return err
		}
		if _, err := s.d.Inbox.MarkRouteProcessed(ctx, before.Provider, external, startedAt, syncProcessor); err != nil {
			return err
		}
		again, err = s.d.Inbox.RoutePending(ctx, before.Provider, external)
		return err
	})
	return again, err
}

const ReadDebounce = 10 * time.Second

func staleBefore(now time.Time) time.Time { return now.Add(-ReadDebounce) }

func busyRetryAfter(claimedAt, fetchedAt *time.Time, now time.Time) time.Duration {
	if claimedAt == nil || (fetchedAt != nil && !fetchedAt.Before(*claimedAt)) {
		return 0
	}
	return max(claimedAt.Add(ReadDebounce).Sub(now), time.Second)
}

func busyOutcome(l uitext.Locale, claimedAt, fetchedAt *time.Time, now time.Time) error {
	if wait := busyRetryAfter(claimedAt, fetchedAt, now); wait > 0 {
		return apperr.ForUser(apperr.KindResourceExhausted, text.PaymentAccountRefreshing(l)).WithRetryAfter(wait)
	}
	return nil
}

func (s *Service) SyncUnlessFresh(ctx context.Context, storeID ids.StoreID) error {
	l := uitext.LocaleFrom(ctx)
	if s.d.Provider == nil {
		return apperr.ForUser(apperr.KindFailedPrecondition, text.PaymentOnboardingNotConfigured(l))
	}
	now := s.d.Now().UTC()
	cutoff := staleBefore(now)
	q := store.New(s.d.DB.Conn(ctx))
	row, err := q.ClaimPaymentAccountSellerRead(ctx, store.ClaimPaymentAccountSellerReadParams{
		StoreID: storeID, Now: &now, StaleBefore: &cutoff,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		cur, err := q.PaymentAccountByStore(ctx, storeID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if cur.CreateCompletedAt == nil {
			return nil
		}
		return busyOutcome(l, cur.SellerReadClaimedAt, cur.FetchedAt, now)
	}
	if err != nil {
		return err
	}
	if row.Provider != s.d.Provider.Name() {
		return apperr.ForUser(apperr.KindFailedPrecondition, text.PaymentAccountOtherProvider(l))
	}
	again, err := s.syncRow(ctx, row)
	if err != nil {
		switch {
		case ctx.Err() != nil:
			return err
		case errors.Is(err, ErrPermanent):
			return apperr.WithCause(apperr.ForUser(apperr.KindFailedPrecondition, text.PaymentAccountUnknownToProvider(l)), err)
		default:
			return apperr.WithCause(apperr.ForUser(apperr.KindUnavailable, text.PaymentAccountReadUnavailable(l)), err)
		}
	}
	if again {
		return s.d.DB.InTx(context.WithoutCancel(ctx), func(ctx context.Context) error { return enqueueSync(ctx, s.d.Jobs, storeID) })
	}
	return nil
}

func (s *Service) Refresh(ctx context.Context, storeID ids.StoreID) (model.PaymentAccount, error) {
	if s.d.Provider == nil {
		return model.PaymentAccount{}, apperr.ForUser(apperr.KindFailedPrecondition, text.PaymentAdminOnboardingNotConfigured())
	}
	row, err := store.New(s.d.DB.Conn(ctx)).PaymentAccountByStore(ctx, storeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.PaymentAccount{}, apperr.ForUser(apperr.KindNotFound, text.PaymentAdminAccountMissing())
	}
	if err != nil {
		return model.PaymentAccount{}, err
	}
	if row.CreateCompletedAt == nil {
		return model.PaymentAccount{}, apperr.ForUser(apperr.KindFailedPrecondition, text.PaymentAdminAccountNotCreated())
	}
	if row.PurgePendingAt != nil {
		return model.PaymentAccount{}, apperr.ForUser(apperr.KindFailedPrecondition, text.PaymentAdminAccountClosing())
	}
	if err := s.SyncUnlessFresh(ctx, storeID); err != nil {
		return model.PaymentAccount{}, err
	}
	return s.Account(ctx, storeID)
}

func (s *Service) RetryCreate(ctx context.Context, actor adminaudit.Actor, storeID ids.StoreID, acknowledgeNoProviderAccount bool) (model.PaymentAccount, error) {
	if s.d.Provider == nil {
		return model.PaymentAccount{}, apperr.ForUser(apperr.KindFailedPrecondition, text.PaymentAdminOnboardingNotConfigured())
	}
	if err := model.Positive(storeID); err != nil {
		return model.PaymentAccount{}, err
	}
	var out store.PaymentAccount
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		locked, err := q.LockPaymentAccount(ctx, storeID)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.ForUser(apperr.KindNotFound, text.PaymentAdminAccountMissing())
		}
		if err != nil {
			return err
		}
		if locked.CreateCompletedAt != nil || locked.CreateFailedAt == nil {
			return apperr.ForUser(apperr.KindFailedPrecondition, text.PaymentCreateNotFailed())
		}
		if locked.PurgePendingAt != nil {
			return apperr.ForUser(apperr.KindFailedPrecondition, text.PaymentAdminAccountClosing())
		}
		now := s.d.Now().UTC()
		rotated, replay := false, unresolvedExpired(locked, now) && !keyExpired(locked, now)
		if keyExpired(locked, now) {
			if !acknowledgeNoProviderAccount {
				return apperr.ForUser(apperr.KindFailedPrecondition, text.PaymentCreateKeyExpired())
			}
			if _, err := q.RotatePaymentAccountIdempotencyKey(ctx, store.RotatePaymentAccountIdempotencyKeyParams{StoreID: storeID, Now: now}); err != nil {
				return err
			}
			rotated = true
		}
		if err := s.audit(ctx, actor, storeID, map[string]any{"outcome": "requested", "acknowledged_no_provider_account": rotated, "key_rotated": rotated, "replayed_same_key": replay}); err != nil {
			return err
		}
		if replay {
			if err := enqueueReplay(ctx, s.d.Jobs, storeID); err != nil {
				return err
			}
		} else {
			if _, err := q.ClearPaymentAccountCreateFailed(ctx, store.ClearPaymentAccountCreateFailedParams{StoreID: storeID, Now: now}); err != nil {
				return err
			}
			if err := enqueueEnsure(ctx, s.d.Jobs, storeID); err != nil {
				return err
			}
		}
		out, err = q.PaymentAccountByStore(ctx, storeID)
		return err
	})
	if err != nil {
		return model.PaymentAccount{}, err
	}
	return ToModel(out, s.d.Now().UTC()), nil
}

func (s *Service) CreateOnboardingSession(ctx context.Context, storeID ids.StoreID, returnURL, refreshURL string, runtimes []model.EmbeddedRuntime) (model.OnboardingSession, error) {
	l := uitext.LocaleFrom(ctx)
	if s.d.Provider == nil {
		return nil, apperr.ForUser(apperr.KindFailedPrecondition, text.PaymentOnboardingNotConfigured(l))
	}
	if err := model.Positive(storeID); err != nil {
		return nil, err
	}
	row, err := store.New(s.d.DB.Conn(ctx)).PaymentAccountByStore(ctx, storeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.ForUser(apperr.KindNotFound, text.PaymentAccountMissing(l))
	}
	if err != nil {
		return nil, err
	}
	return s.openSession(ctx, row, returnURL, refreshURL, runtimes)
}

func (s *Service) CreatePayoutViewSession(ctx context.Context, storeID ids.StoreID, runtimes []model.EmbeddedRuntime) (model.StripeEmbeddedSession, error) {
	l := uitext.LocaleFrom(ctx)
	var none model.StripeEmbeddedSession
	if s.d.Provider == nil {
		return none, apperr.ForUser(apperr.KindFailedPrecondition, text.PaymentOnboardingNotConfigured(l))
	}
	if err := model.Positive(storeID); err != nil {
		return none, err
	}
	row, err := store.New(s.d.DB.Conn(ctx)).PaymentAccountByStore(ctx, storeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return none, apperr.ForUser(apperr.KindNotFound, text.PaymentAccountMissing(l))
	}
	if err != nil {
		return none, err
	}
	acct, err := sessionTarget(l, row, s.d.Provider.Name())
	if err != nil {
		return none, err
	}
	if !canEmbed(s.d.Provider.Capabilities().EmbeddedRuntimes, runtimes) {
		return none, apperr.DeveloperOnly(apperr.KindFailedPrecondition, "this provider or client cannot use the embedded payout components")
	}
	callCtx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	session, err := s.d.Provider.CreatePayoutViewSession(callCtx, *acct.ExternalAccountID, acct.RequirementCollection)
	if errors.Is(err, ErrPermanent) {
		return none, apperr.DeveloperOnly(apperr.KindFailedPrecondition, "the provider refused the payout component session")
	}
	if err != nil {
		return none, err
	}
	return session, nil
}

func (s *Service) openSession(ctx context.Context, row store.PaymentAccount, returnURL, refreshURL string, runtimes []model.EmbeddedRuntime) (model.OnboardingSession, error) {
	l := uitext.LocaleFrom(ctx)
	acct, err := sessionTarget(l, row, s.d.Provider.Name())
	if err != nil {
		return nil, err
	}
	callCtx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	kind := ChooseSession(acct.RequirementCollection, s.d.Provider.Capabilities().EmbeddedRuntimes, runtimes)
	session, err := s.d.Provider.CreateOnboardingSession(callCtx, SessionInput{
		ExternalAccountID: *acct.ExternalAccountID, Kind: kind, ReturnURL: returnURL, RefreshURL: refreshURL,
	})
	if errors.Is(err, ErrPermanent) {
		return nil, apperr.ForUser(apperr.KindFailedPrecondition, text.PaymentOnboardingUnavailable(l))
	}
	if err != nil {
		return nil, err
	}
	if !sessionMatchesKind(session, kind) {
		return nil, fmt.Errorf("payment：provider %s 回傳 %T，與要求的 session 形狀 %d 不一致", s.d.Provider.Name(), session, kind)
	}
	return session, nil
}

func sessionMatchesKind(session model.OnboardingSession, kind SessionKind) bool {
	switch session.(type) {
	case model.HostedSession:
		return kind == SessionHosted
	case model.StripeEmbeddedSession:
		return kind == SessionEmbedded
	}
	return false
}

func sessionTarget(l uitext.Locale, row store.PaymentAccount, providerName string) (model.PaymentAccount, error) {
	if row.PurgePendingAt != nil {
		return model.PaymentAccount{}, apperr.ForUser(apperr.KindFailedPrecondition, text.PaymentAccountClosing(l))
	}
	acct := ToModel(row, time.Time{})
	if row.CreateCompletedAt == nil || acct.ExternalAccountID == nil || acct.Provider != providerName {
		return model.PaymentAccount{}, apperr.ForUser(apperr.KindFailedPrecondition, text.PaymentAccountNotCreated(l))
	}
	if acct.Status == model.PaymentDisabled {
		return model.PaymentAccount{}, apperr.ForUser(apperr.KindFailedPrecondition, text.PaymentAccountDisabled(l))
	}
	return acct, nil
}
