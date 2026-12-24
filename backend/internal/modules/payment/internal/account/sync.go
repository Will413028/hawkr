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
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
)

func (s *Service) Sync(ctx context.Context, storeID int64) (again bool, err error) {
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
	wctx, cancelWrite := context.WithTimeout(context.WithoutCancel(ctx), writeTimeout)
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
			s.d.Logger.WarnContext(ctx, "payment：收款帳戶的快照不認得或不完整，視為審核中", "store_id", storeID, "external_account_id", external, "note", string(note), "transfers", string(snap.Transfers), "details", len(snap.Details))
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

func busyOutcome(claimedAt, fetchedAt *time.Time, now time.Time) error {
	if wait := busyRetryAfter(claimedAt, fetchedAt, now); wait > 0 {
		return apperr.ResourceExhausted(wait, "收款帳戶正在重新整理，請稍後再試")
	}
	return nil
}

func (s *Service) SyncUnlessFresh(ctx context.Context, storeID int64) error {
	if s.d.Provider == nil {
		return apperr.FailedPrecondition("尚未設定收款開通")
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
		return busyOutcome(cur.SellerReadClaimedAt, cur.FetchedAt, now)
	}
	if err != nil {
		return err
	}
	if row.Provider != s.d.Provider.Name() {
		return apperr.FailedPrecondition("收款帳戶不是由目前的金流商建立")
	}
	again, err := s.syncRow(ctx, row)
	if err != nil {
		switch {
		case ctx.Err() != nil:
			return err
		case errors.Is(err, ErrPermanent):
			return apperr.WithCause(apperr.FailedPrecondition("金流商沒有這個收款帳戶"), err)
		default:
			return apperr.WithCause(apperr.Unavailable("暫時無法向金流商讀取收款帳戶，請稍後再試"), err)
		}
	}
	if again {
		return s.d.DB.InTx(context.WithoutCancel(ctx), func(ctx context.Context) error { return enqueueSync(ctx, s.d.Jobs, storeID) })
	}
	return nil
}

func (s *Service) Refresh(ctx context.Context, storeID int64) (model.PaymentAccount, error) {
	if s.d.Provider == nil {
		return model.PaymentAccount{}, apperr.FailedPrecondition("尚未設定收款開通")
	}
	row, err := store.New(s.d.DB.Conn(ctx)).PaymentAccountByStore(ctx, storeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.PaymentAccount{}, apperr.NotFound("店家還沒有收款帳戶")
	}
	if err != nil {
		return model.PaymentAccount{}, err
	}
	if row.CreateCompletedAt == nil {
		return model.PaymentAccount{}, apperr.FailedPrecondition("收款帳戶還沒有建立")
	}
	if row.PurgePendingAt != nil {
		return model.PaymentAccount{}, apperr.FailedPrecondition("收款帳戶正在關閉")
	}
	if err := s.SyncUnlessFresh(ctx, storeID); err != nil {
		return model.PaymentAccount{}, err
	}
	return s.Account(ctx, storeID)
}

func (s *Service) RetryCreate(ctx context.Context, actor adminaudit.Actor, storeID int64, acknowledgeNoProviderAccount bool) (model.PaymentAccount, error) {
	if s.d.Provider == nil {
		return model.PaymentAccount{}, apperr.FailedPrecondition("尚未設定收款開通")
	}
	if err := model.Positive(storeID); err != nil {
		return model.PaymentAccount{}, err
	}
	var out store.PaymentAccount
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		locked, err := q.LockPaymentAccount(ctx, storeID)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound("店家還沒有收款帳戶")
		}
		if err != nil {
			return err
		}
		if locked.CreateCompletedAt != nil || locked.CreateFailedAt == nil {
			return apperr.FailedPrecondition("收款帳戶不是建立失敗的狀態")
		}
		if locked.PurgePendingAt != nil {
			return apperr.FailedPrecondition("收款帳戶正在關閉")
		}
		now := s.d.Now().UTC()
		rotated, replay := false, unresolvedExpired(locked, now) && !keyExpired(locked, now)
		if keyExpired(locked, now) {
			if !acknowledgeNoProviderAccount {
				return apperr.FailedPrecondition("建立結果不明且已超過金流商保存冪等鍵的期限；重試會建立新的收款帳戶，需要先確認金流商那邊沒有這家店的帳戶")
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

func (s *Service) CreateOnboardingSession(ctx context.Context, storeID int64, returnURL, refreshURL string, runtimes []model.EmbeddedRuntime) (model.OnboardingSession, error) {
	if s.d.Provider == nil {
		return nil, apperr.FailedPrecondition("尚未設定收款開通")
	}
	if err := model.Positive(storeID); err != nil {
		return nil, err
	}
	row, err := store.New(s.d.DB.Conn(ctx)).PaymentAccountByStore(ctx, storeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.NotFound("店家還沒有收款帳戶")
	}
	if err != nil {
		return nil, err
	}
	return s.openSession(ctx, row, returnURL, refreshURL, runtimes)
}

func (s *Service) openSession(ctx context.Context, row store.PaymentAccount, returnURL, refreshURL string, runtimes []model.EmbeddedRuntime) (model.OnboardingSession, error) {
	acct, err := sessionTarget(row, s.d.Provider.Name())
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
		return nil, apperr.FailedPrecondition("目前無法開通收款帳戶")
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

func sessionTarget(row store.PaymentAccount, providerName string) (model.PaymentAccount, error) {
	if row.PurgePendingAt != nil {
		return model.PaymentAccount{}, apperr.FailedPrecondition("收款帳戶正在關閉")
	}
	acct := ToModel(row, time.Time{})
	if row.CreateCompletedAt == nil || acct.ExternalAccountID == nil || acct.Provider != providerName {
		return model.PaymentAccount{}, apperr.FailedPrecondition("收款帳戶還沒有建立")
	}
	if acct.Status == model.PaymentDisabled {
		return model.PaymentAccount{}, apperr.FailedPrecondition("收款帳戶已被金流商停用")
	}
	return acct, nil
}
