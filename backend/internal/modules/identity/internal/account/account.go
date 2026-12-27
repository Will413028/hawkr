package account

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/identity/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/identity/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/identity/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/auditreason"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/emailaddr"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func errAccountNotFound(ctx context.Context, id int64) error {
	return apperr.ForUser(apperr.KindNotFound, text.IdentityAccountNotFound(uitext.LocaleFrom(ctx), text.IdentityAccountNotFoundArgs{Id: strconv.FormatInt(id, 10)}))
}

func (m *Service) Account(ctx context.Context, id int64) (model.Account, error) {
	accounts, err := m.Accounts(ctx, []int64{id})
	if err != nil {
		return model.Account{}, err
	}
	if len(accounts) == 0 {
		return model.Account{}, errAccountNotFound(ctx, id)
	}
	return accounts[0], nil
}

func (m *Service) Accounts(ctx context.Context, ids []int64) ([]model.Account, error) {
	q := m.q(ctx)
	rows, err := q.GetAccounts(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("identity：讀取帳號：%w", err)
	}
	roles, err := q.ListRolesOfAccounts(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("identity：讀取角色：%w", err)
	}
	byAccount := map[int64][]model.Role{}
	for _, r := range roles {
		byAccount[r.AccountID] = append(byAccount[r.AccountID], model.Role(r.Role))
	}
	out := make([]model.Account, len(rows))
	for i, r := range rows {
		email := deref(r.Email)
		if r.DeletedAt != nil {
			email = ""
		}
		out[i] = model.Account{
			ID:        r.ID,
			Email:     email,
			Roles:     byAccount[r.ID],
			Suspended: r.SuspendedAt != nil,
			Lifecycle: lifecycle(r),
			Deleted:   r.DeletedAt != nil,
			Erasable:  r.ErasableAt != nil,
			CreatedAt: r.CreatedAt,
		}
	}
	return out, nil
}

func (m *Service) ContactEmail(ctx context.Context, accountID int64) (model.ContactEmail, bool, error) {
	r, err := m.q(ctx).GetAccount(ctx, accountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.ContactEmail{}, false, errAccountNotFound(ctx, accountID)
	}
	if err != nil {
		return model.ContactEmail{}, false, fmt.Errorf("identity：讀取帳號 %d：%w", accountID, err)
	}
	c, ok := contactEmail(r)
	return c, ok, nil
}

func contactEmail(r store.IdentityAccount) (model.ContactEmail, bool) {
	if r.DeletedAt != nil {
		return model.ContactEmail{}, false
	}
	if email, ok := validEmail(r.Email); ok {
		return model.ContactEmail{Address: email, Source: model.ContactEmailVerified}, true
	}
	if email, ok := validEmail(r.SelfEnteredEmail); ok {
		return model.ContactEmail{Address: email, Source: model.ContactEmailSelfEntered}, true
	}
	return model.ContactEmail{}, false
}

func validEmail(raw *string) (string, bool) {
	if raw == nil {
		return "", false
	}
	return emailaddr.Normalize(*raw)
}

func (m *Service) PreferredLocale(ctx context.Context, accountID int64) (uitext.Locale, error) {
	r, err := m.q(ctx).GetAccount(ctx, accountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", errAccountNotFound(ctx, accountID)
	}
	if err != nil {
		return "", fmt.Errorf("identity：讀取帳號 %d：%w", accountID, err)
	}
	return uitext.Locale(r.PreferredLocale), nil
}

func (m *Service) SetPreferredLocale(ctx context.Context, accountID int64, locale uitext.Locale) (bool, error) {
	if !model.ValidLocale(locale) {
		return false, apperr.DeveloperOnly(apperr.KindInvalidInput, fmt.Sprintf("unsupported locale %q", locale)).On("Locale")
	}
	n, err := m.q(ctx).SetPreferredLocale(ctx, store.SetPreferredLocaleParams{ID: accountID, Locale: string(locale), Now: m.d.Now()})
	if err != nil {
		return false, fmt.Errorf("identity：設定帳號 %d 的語系：%w", accountID, err)
	}
	return n > 0, nil
}

func (m *Service) SetSelfEnteredEmail(ctx context.Context, accountID int64, raw string) (model.ContactEmail, error) {
	email, ok := emailaddr.Normalize(raw)
	if !ok {
		return model.ContactEmail{}, apperr.ForUser(apperr.KindInvalidInput, text.IdentityEmailInvalid(uitext.LocaleFrom(ctx), text.IdentityEmailInvalidArgs{Max: emailaddr.MaxLen})).On("Email")
	}
	var out model.ContactEmail
	err := m.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := m.q(ctx)
		r, err := lockLiveAccount(ctx, q, accountID)
		if err != nil {
			return err
		}
		if _, verified := validEmail(r.Email); verified {
			return apperr.ForUser(apperr.KindFailedPrecondition, text.IdentityEmailVerifiedExists(uitext.LocaleFrom(ctx)))
		}
		n, err := q.SetSelfEnteredEmail(ctx, store.SetSelfEnteredEmailParams{ID: accountID, SelfEnteredEmail: &email, Now: m.d.Now()})
		if err != nil {
			return fmt.Errorf("identity：設定帳號 %d 的聯絡信箱：%w", accountID, err)
		}
		if n != 1 {
			return fmt.Errorf("identity：設定帳號 %d 的聯絡信箱：更新了 %d 列，預期 1", accountID, n)
		}
		out = model.ContactEmail{Address: email, Source: model.ContactEmailSelfEntered}
		return nil
	})
	return out, err
}

func lifecycle(r store.IdentityAccount) model.Lifecycle {
	switch {
	case r.DeletedAt != nil:
		return model.LifecycleDeleted
	case r.DeletionPendingAt != nil:
		return model.LifecyclePendingDeletion
	default:
		return model.LifecycleActive
	}
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func (m *Service) GrantRole(ctx context.Context, in model.GrantRoleInput) error {
	if err := knownRole(in.Role); err != nil {
		return err
	}
	return m.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := m.q(ctx)
		a, err := lockLiveAccount(ctx, q, in.AccountID)
		if err != nil {
			return err
		}
		if a.DeletionPendingAt != nil {
			return apperr.ForUser(apperr.KindFailedPrecondition, text.IdentityRoleGrantWhileDeleting(uitext.LocaleFrom(ctx)))
		}
		if err := q.GrantAccountRole(ctx, store.GrantAccountRoleParams{
			AccountID: in.AccountID, Role: string(in.Role), Now: m.d.Now(),
		}); err != nil {
			return fmt.Errorf("identity：授予角色：%w", err)
		}
		return nil
	})
}

func (m *Service) LockAccount(ctx context.Context, id int64) (deleted bool, err error) {
	if _, ok := db.TxFrom(ctx); !ok {
		return false, errors.New("identity：LockAccount 必須在 transaction 內呼叫")
	}
	a, err := m.q(ctx).LockAccountRow(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, errAccountNotFound(ctx, id)
	}
	if err != nil {
		return false, fmt.Errorf("identity：鎖定帳號：%w", err)
	}
	return a.DeletedAt != nil, nil
}

func (m *Service) ShareLockAccount(ctx context.Context, id int64) (deleted bool, err error) {
	if _, ok := db.TxFrom(ctx); !ok {
		return false, errors.New("identity：ShareLockAccount 必須在 transaction 內呼叫")
	}
	deletedAt, err := m.q(ctx).ShareLockAccountRow(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, errAccountNotFound(ctx, id)
	}
	if err != nil {
		return false, fmt.Errorf("identity：共享鎖定帳號：%w", err)
	}
	return deletedAt != nil, nil
}

func lockLiveAccount(ctx context.Context, q *store.Queries, id int64) (store.IdentityAccount, error) {
	a, err := q.LockLiveAccount(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, errAccountNotFound(ctx, id)
	}
	if err != nil {
		return a, fmt.Errorf("identity：鎖定帳號：%w", err)
	}
	return a, nil
}

func (m *Service) BeginDeletion(ctx context.Context, id int64) error {
	return m.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := m.q(ctx)
		if _, err := lockLiveAccount(ctx, q, id); err != nil {
			return err
		}
		if _, err := q.MarkDeletionPending(ctx, store.MarkDeletionPendingParams{ID: id, Now: m.d.Now()}); err != nil {
			return fmt.Errorf("identity：進入等待刪除：%w", err)
		}
		return nil
	})
}

func (m *Service) RemoveRole(ctx context.Context, in model.RemoveRoleInput) error {
	if err := knownRole(in.Role); err != nil {
		return err
	}
	return m.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := m.q(ctx)
		_, err := lockLiveAccount(ctx, q, in.AccountID)
		if apperr.KindOf(err) == apperr.KindNotFound {
			deleted, derr := m.isDeleted(ctx, q, in.AccountID)
			if derr != nil || !deleted {
				return errors.Join(err, derr)
			}
			return nil
		} else if err != nil {
			return err
		}
		if err := q.RevokeAccountRole(ctx, store.RevokeAccountRoleParams{AccountID: in.AccountID, Role: string(in.Role)}); err != nil {
			return fmt.Errorf("identity：移除角色：%w", err)
		}
		return nil
	})
}

func knownRole(r model.Role) error {
	if !slices.Contains(model.Roles(), r) {
		return apperr.DeveloperOnly(apperr.KindInvalidInput, fmt.Sprintf("%q is not a role that can be granted or removed", r))
	}
	return nil
}

func (m *Service) isDeleted(ctx context.Context, q *store.Queries, id int64) (bool, error) {
	a, err := q.GetAccount(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("identity：讀取帳號：%w", err)
	}
	return a.DeletedAt != nil, nil
}

func (m *Service) SuspendAccount(ctx context.Context, in model.SuspendInput) (rec model.AccountSuspension, created bool, err error) {
	row, err := suspensionRow(ctx, in)
	if err != nil {
		return rec, false, err
	}
	err = m.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := m.q(ctx)
		a, err := lockLiveAccount(ctx, q, in.AccountID)
		if err != nil {
			return err
		}
		cur, err := q.AccountSuspensionBySource(ctx, store.AccountSuspensionBySourceParams{AccountID: in.AccountID, SourceRef: row.SourceRef})
		if err == nil {
			rec, created = suspensionOf(cur), false
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("identity：讀取停權紀錄：%w", err)
		}
		now := m.d.Now()
		row.Now = now
		inserted, err := q.InsertAccountSuspension(ctx, row)
		if err != nil {
			return fmt.Errorf("identity：寫入停權紀錄：%w", err)
		}
		rec, created = suspensionOf(inserted), true
		if a.SuspendedAt != nil {
			return nil
		}
		if _, err := q.SuspendAccount(ctx, store.SuspendAccountParams{ID: in.AccountID, Now: now}); err != nil {
			return fmt.Errorf("identity：停權：%w", err)
		}
		if _, err := q.DeleteSessionsOfAccount(ctx, in.AccountID); err != nil {
			return fmt.Errorf("identity：停權時刪除 session：%w", err)
		}
		return events.Publish(ctx, m.d.Events, model.AccountSuspended{
			AccountID: in.AccountID, SuspensionID: inserted.ID, Category: policy.Category(inserted.ReasonCategory), SuspendedAt: inserted.SuspendedAt,
		})
	})
	if err != nil {
		return model.AccountSuspension{}, false, err
	}
	if created {
		m.d.Logger.InfoContext(ctx, "identity：停權帳號", "account_id", in.AccountID, "category", in.Category)
	}
	return rec, created, nil
}

func (m *Service) UnsuspendAccount(ctx context.Context, accountID int64, sourceRef, reason string) (rec model.AccountSuspension, released bool, err error) {
	sourceRef, err = suspensionSourceRef(ctx, sourceRef)
	if err != nil {
		return rec, false, err
	}
	reason, err = auditreason.Required(reason, "Reason")
	if err != nil {
		return rec, false, err
	}
	if reason == model.ReleaseReasonAccountDeleted {
		return rec, false, apperr.ForUser(apperr.KindInvalidInput, text.IdentityReleaseReasonReserved(uitext.LocaleFrom(ctx))).On("Reason")
	}
	err = m.d.DB.InTx(ctx, func(ctx context.Context) error {
		rec, released = model.AccountSuspension{}, false
		q := m.q(ctx)
		if _, err := lockLiveAccount(ctx, q, accountID); err != nil {
			return err
		}
		now := m.d.Now()
		row, err := q.ReleaseAccountSuspension(ctx, store.ReleaseAccountSuspensionParams{AccountID: accountID, SourceRef: sourceRef, Now: now, ReleaseReason: &reason})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("identity：記錄解除停權：%w", err)
		}
		n, err := q.UnsuspendAccount(ctx, store.UnsuspendAccountParams{ID: accountID, Now: now})
		if err != nil {
			return fmt.Errorf("identity：解除停權：%w", err)
		}
		rec, released = suspensionOf(row), true
		if n == 0 {
			return nil
		}
		return events.Publish(ctx, m.d.Events, model.AccountUnsuspended{
			AccountID: accountID, SuspensionID: row.ID, Category: policy.Category(row.ReasonCategory), ReleasedAt: now,
		})
	})
	if err != nil {
		return model.AccountSuspension{}, false, err
	}
	if released {
		m.d.Logger.InfoContext(ctx, "identity：解除停權", "account_id", accountID)
	}
	return rec, released, nil
}

func (m *Service) CurrentSuspension(ctx context.Context, accountID int64) (rec model.AccountSuspension, ok bool, err error) {
	q := m.q(ctx)
	row, err := q.CurrentAccountSuspension(ctx, accountID)
	if errors.Is(err, pgx.ErrNoRows) {
		if _, err := m.Account(ctx, accountID); err != nil {
			return rec, false, err
		}
		return rec, false, nil
	}
	if err != nil {
		return rec, false, fmt.Errorf("identity：讀取停權紀錄：%w", err)
	}
	return suspensionOf(row), true, nil
}

func suspensionRow(ctx context.Context, in model.SuspendInput) (store.InsertAccountSuspensionParams, error) {
	if !slices.Contains(policy.Values(), in.Category) {
		return store.InsertAccountSuspensionParams{}, apperr.ForUser(apperr.KindInvalidInput, text.IdentitySuspensionCategoryInvalid(text.IdentitySuspensionCategoryInvalidArgs{Category: string(in.Category)})).On("Category")
	}
	reason, err := auditreason.Optional(in.Reason, "Reason")
	if err != nil {
		return store.InsertAccountSuspensionParams{}, err
	}
	ref, err := suspensionSourceRef(ctx, in.SourceRef)
	if err != nil {
		return store.InsertAccountSuspensionParams{}, err
	}
	return store.InsertAccountSuspensionParams{
		AccountID: in.AccountID, ReasonCategory: string(in.Category), ReasonText: reason, SourceRef: ref,
	}, nil
}

func suspensionSourceRef(ctx context.Context, raw string) (string, error) {
	ref := trimtext.Trim(raw)
	if ref == "" {
		return "", apperr.DeveloperOnly(apperr.KindInvalidInput, "a suspension needs a source reference").On("SourceRef")
	}
	if utf8.RuneCountInString(ref) > maxSourceRefRunes {
		return "", apperr.ForUser(apperr.KindInvalidInput, text.IdentitySuspensionSourceRefTooLong(text.IdentitySuspensionSourceRefTooLongArgs{Max: maxSourceRefRunes})).On("SourceRef")
	}
	return ref, nil
}

const maxSourceRefRunes = 200

func suspensionOf(r store.IdentityAccountSuspension) model.AccountSuspension {
	return model.AccountSuspension{
		ID: r.ID, AccountID: r.AccountID, Kind: model.SuspensionKind(r.Kind), Category: policy.Category(r.ReasonCategory),
		Reason: r.ReasonText, SourceRef: r.SourceRef, SuspendedAt: r.SuspendedAt,
		ReleasedAt: r.ReleasedAt, ReleaseReason: deref(r.ReleaseReason),
	}
}

func (m *Service) DeleteAccount(ctx context.Context, accountID int64) error {
	return m.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := m.q(ctx)
		a, err := lockLiveAccount(ctx, q, accountID)
		if apperr.KindOf(err) == apperr.KindNotFound {
			deleted, derr := m.isDeleted(ctx, q, accountID)
			if derr != nil || !deleted {
				return errors.Join(err, derr)
			}
			return nil
		} else if err != nil {
			return err
		}
		return m.deleteAccount(ctx, q, a)
	})
}

func (m *Service) deleteAccount(ctx context.Context, q *store.Queries, a store.IdentityAccount) error {
	if m.d.Jobs == nil {
		return errors.New("identity：刪除帳號需要 Jobs 才能排入放行清除")
	}
	now := m.d.Now()
	if a.SuspendedAt != nil {
		reason := model.ReleaseReasonAccountDeleted
		if _, err := q.ReleaseAllAccountSuspensions(ctx, store.ReleaseAllAccountSuspensionsParams{AccountID: a.ID, Now: now, ReleaseReason: &reason}); err != nil {
			return fmt.Errorf("identity：解除停權紀錄：%w", err)
		}
	}
	if err := q.DeleteAccountRoles(ctx, a.ID); err != nil {
		return fmt.Errorf("identity：刪除角色：%w", err)
	}
	if _, err := q.DeleteAccount(ctx, store.DeleteAccountParams{ID: a.ID, Now: now}); err != nil {
		return fmt.Errorf("identity：刪除帳號：%w", err)
	}
	if _, err := q.DeleteSessionsOfAccount(ctx, a.ID); err != nil {
		return fmt.Errorf("identity：刪除 session：%w", err)
	}
	args := ReleaseErasureArgs{AccountID: a.ID}
	opts := args.InsertOpts()
	if err := m.d.Jobs.Enqueue(ctx, args, &opts); err != nil {
		return fmt.Errorf("identity：排入放行清除：%w", err)
	}
	m.d.Logger.InfoContext(ctx, "identity：刪除帳號", "account_id", a.ID)
	return events.Publish(ctx, m.d.Events, model.AccountDeleted{AccountID: a.ID, DeletedAt: now})
}

type Deps struct {
	DB     *db.DB
	Events *events.Bus
	Now    func() time.Time
	Logger *slog.Logger

	Audit *adminaudit.Log
	Jobs  jobs.Enqueuer
}

type Service struct {
	d     Deps
	holds *preservation.Registry
}

func New(d Deps) *Service { return &Service{d: d, holds: preservation.New(d.DB, d.Now)} }

func (m *Service) q(ctx context.Context) *store.Queries { return store.New(m.d.DB.Conn(ctx)) }

func (m *Service) CreateDevAccount(ctx context.Context) (int64, error) {
	var id int64
	err := m.d.DB.InTx(ctx, func(ctx context.Context) error {
		var err error
		id, err = m.q(ctx).InsertFederatedAccount(ctx, store.InsertFederatedAccountParams{Now: m.d.Now()})
		if err != nil {
			return fmt.Errorf("identity：建立 dev 帳號：%w", err)
		}
		return events.Publish(ctx, m.d.Events, model.AccountCreated{AccountID: id, Name: "dev"})
	})
	return id, err
}

func (m *Service) RequireDevAccount(ctx context.Context, accountID int64) error {
	acct, err := m.q(ctx).GetAccount(ctx, accountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.DeveloperOnly(apperr.KindNotFound, fmt.Sprintf("account %d does not exist", accountID))
	} else if err != nil {
		return fmt.Errorf("identity：讀取 dev 帳號：%w", err)
	}
	if acct.DeletedAt != nil {
		return apperr.DeveloperOnly(apperr.KindUnauthenticated, fmt.Sprintf("dev account %d has been deleted", accountID))
	}
	return nil
}
