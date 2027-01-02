package account

import (
	"uuid"

	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/identity/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/identity/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/identity/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/emailaddr"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func errAccountNotFound(ctx context.Context, id ids.AccountID) error {
	return apperr.ForUser(apperr.KindNotFound, text.IdentityAccountNotFound(uitext.LocaleFrom(ctx)))
}

func (m *Service) Account(ctx context.Context, id ids.AccountID) (model.Account, error) {
	accounts, err := m.Accounts(ctx, []ids.AccountID{id})
	if err != nil {
		return model.Account{}, err
	}
	if len(accounts) == 0 {
		return model.Account{}, errAccountNotFound(ctx, id)
	}
	return accounts[0], nil
}

func (m *Service) Accounts(ctx context.Context, accountIDs []ids.AccountID) ([]model.Account, error) {
	q := m.q(ctx)
	rows, err := q.GetAccounts(ctx, ids.UUIDs(accountIDs))
	if err != nil {
		return nil, fmt.Errorf("identity：讀取帳號：%w", err)
	}
	roles, err := q.ListRolesOfAccounts(ctx, ids.UUIDs(accountIDs))
	if err != nil {
		return nil, fmt.Errorf("identity：讀取角色：%w", err)
	}
	suspendedIDs, err := q.SuspendedAccountIDs(ctx, store.SuspendedAccountIDsParams{AccountIds: ids.UUIDs(accountIDs), Now: m.d.Now()})
	if err != nil {
		return nil, fmt.Errorf("identity：讀取停權紀錄：%w", err)
	}
	suspended := map[ids.AccountID]bool{}
	for _, id := range suspendedIDs {
		suspended[id] = true
	}
	byAccount := map[ids.AccountID][]model.Role{}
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
			Suspended: suspended[r.ID],
			Lifecycle: lifecycle(r),
			Deleted:   r.DeletedAt != nil,
			Erasable:  r.ErasableAt != nil,
			CreatedAt: r.CreatedAt,
		}
	}
	return out, nil
}

func (m *Service) ContactEmail(ctx context.Context, accountID ids.AccountID) (model.ContactEmail, bool, error) {
	r, err := m.q(ctx).GetAccount(ctx, accountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.ContactEmail{}, false, errAccountNotFound(ctx, accountID)
	}
	if err != nil {
		return model.ContactEmail{}, false, fmt.Errorf("identity：讀取帳號 %s：%w", accountID, err)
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

func (m *Service) PreferredLocale(ctx context.Context, accountID ids.AccountID) (uitext.Locale, error) {
	r, err := m.q(ctx).GetAccount(ctx, accountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", errAccountNotFound(ctx, accountID)
	}
	if err != nil {
		return "", fmt.Errorf("identity：讀取帳號 %s：%w", accountID, err)
	}
	return uitext.Locale(r.PreferredLocale), nil
}

func (m *Service) SetPreferredLocale(ctx context.Context, accountID ids.AccountID, locale uitext.Locale) (bool, error) {
	if !model.ValidLocale(locale) {
		return false, apperr.DeveloperOnly(apperr.KindInvalidInput, fmt.Sprintf("unsupported locale %q", locale)).On("Locale")
	}
	n, err := m.q(ctx).SetPreferredLocale(ctx, store.SetPreferredLocaleParams{ID: accountID, Locale: string(locale), Now: m.d.Now()})
	if err != nil {
		return false, fmt.Errorf("identity：設定帳號 %s 的語系：%w", accountID, err)
	}
	return n > 0, nil
}

func (m *Service) SetSelfEnteredEmail(ctx context.Context, accountID ids.AccountID, raw string) (model.ContactEmail, error) {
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
			return fmt.Errorf("identity：設定帳號 %s 的聯絡信箱：%w", accountID, err)
		}
		if n != 1 {
			return fmt.Errorf("identity：設定帳號 %s 的聯絡信箱：更新了 %d 列，預期 1", accountID, n)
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

func (m *Service) LockAccount(ctx context.Context, id ids.AccountID) (deleted bool, err error) {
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

func (m *Service) ShareLockAccount(ctx context.Context, id ids.AccountID) (deleted bool, err error) {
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

func lockLiveAccount(ctx context.Context, q *store.Queries, id ids.AccountID) (store.IdentityAccount, error) {
	a, err := q.LockLiveAccount(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, errAccountNotFound(ctx, id)
	}
	if err != nil {
		return a, fmt.Errorf("identity：鎖定帳號：%w", err)
	}
	return a, nil
}

func (m *Service) BeginDeletion(ctx context.Context, id ids.AccountID) error {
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

func (m *Service) isDeleted(ctx context.Context, q *store.Queries, id ids.AccountID) (bool, error) {
	a, err := q.GetAccount(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("identity：讀取帳號：%w", err)
	}
	return a.DeletedAt != nil, nil
}

func (m *Service) SuspendAccount(ctx context.Context, in model.SuspendInput) error {
	return m.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := m.q(ctx)
		if _, err := lockLiveAccount(ctx, q, in.AccountID); err != nil {
			return err
		}
		already, err := m.suspendedAt(ctx, q, in.AccountID, in.At)
		if err != nil {
			return err
		}
		n, err := q.InsertAccountSuspension(ctx, store.InsertAccountSuspensionParams{
			MeasureID: in.MeasureID, AccountID: in.AccountID, Now: in.At, EndsAt: in.EndsAt,
		})
		if err != nil {
			return fmt.Errorf("identity：寫入停權紀錄：%w", err)
		}
		if n == 0 || already {
			return nil
		}
		if _, err := q.DeleteSessionsOfAccount(ctx, in.AccountID); err != nil {
			return fmt.Errorf("identity：停權時刪除 session：%w", err)
		}
		return events.Publish(ctx, m.d.Events, model.AccountSuspended{
			AccountID: in.AccountID, SuspensionID: in.MeasureID.UUID(), SuspendedAt: in.At,
		})
	})
}

func (m *Service) suspendedAt(ctx context.Context, q *store.Queries, accountID ids.AccountID, at time.Time) (bool, error) {
	_, err := q.CurrentAccountSuspension(ctx, store.CurrentAccountSuspensionParams{AccountID: accountID, Now: at})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("identity：讀取停權紀錄：%w", err)
	}
	return true, nil
}

func (m *Service) RescheduleSuspension(ctx context.Context, accountID ids.AccountID, measureID ids.MeasureID, endsAt *time.Time) error {
	return m.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := m.q(ctx)
		if _, err := lockLiveAccount(ctx, q, accountID); err != nil {
			return err
		}
		n, err := q.RescheduleAccountSuspension(ctx, store.RescheduleAccountSuspensionParams{AccountID: accountID, MeasureID: measureID, EndsAt: endsAt})
		if err != nil {
			return fmt.Errorf("identity：改停權期限：%w", err)
		}
		if n != 1 {
			return fmt.Errorf("identity：帳號 %s 沒有措施 %s 的未解除停權", accountID, measureID)
		}
		return nil
	})
}

func (m *Service) UnsuspendAccount(ctx context.Context, accountID ids.AccountID, measureID ids.MeasureID, at time.Time) error {
	return m.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := m.q(ctx)
		if _, err := q.LockAccountRow(ctx, accountID); err != nil {
			return fmt.Errorf("identity：鎖定帳號：%w", err)
		}
		if _, err := q.ReleaseAccountSuspension(ctx, store.ReleaseAccountSuspensionParams{AccountID: accountID, MeasureID: measureID, Now: at}); err != nil {
			return fmt.Errorf("identity：記錄解除停權：%w", err)
		}
		return nil
	})
}

func (m *Service) CurrentSuspension(ctx context.Context, accountID ids.AccountID) (rec model.AccountSuspension, ok bool, err error) {
	q := m.q(ctx)
	row, err := q.CurrentAccountSuspension(ctx, store.CurrentAccountSuspensionParams{AccountID: accountID, Now: m.d.Now()})
	if errors.Is(err, pgx.ErrNoRows) {
		if _, err := m.Account(ctx, accountID); err != nil {
			return rec, false, err
		}
		return rec, false, nil
	}
	if err != nil {
		return rec, false, fmt.Errorf("identity：讀取停權紀錄：%w", err)
	}
	return model.AccountSuspension{
		MeasureID: row.MeasureID, AccountID: row.AccountID, SuspendedAt: row.SuspendedAt, EndsAt: row.EndsAt, ReleasedAt: row.ReleasedAt,
	}, true, nil
}

func (m *Service) DeleteAccount(ctx context.Context, accountID ids.AccountID) error {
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
	if _, err := q.ReleaseAllAccountSuspensions(ctx, store.ReleaseAllAccountSuspensionsParams{AccountID: a.ID, Now: now}); err != nil {
		return fmt.Errorf("identity：解除停權紀錄：%w", err)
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
	m.d.Logger.InfoContext(ctx, "identity.account_deleted", "account_id", a.ID)
	return events.Publish(ctx, m.d.Events, model.AccountDeleted{AccountID: a.ID, DeletedAt: now})
}

type Deps struct {
	DB     *db.DB
	Events *events.Bus
	Now    func() time.Time
	Logger *slog.Logger

	Audit        *adminaudit.Log
	Jobs         jobs.Enqueuer
	Preservation *preservation.Module
	NewID        func() uuid.UUID
}

type Service struct {
	d     Deps
	holds *preservation.Module
}

func New(d Deps) *Service { return &Service{d: d, holds: d.Preservation} }

func (m *Service) q(ctx context.Context) *store.Queries { return store.New(m.d.DB.Conn(ctx)) }

func (m *Service) CreateDevAccount(ctx context.Context) (ids.AccountID, error) {
	var id ids.AccountID
	err := m.d.DB.InTx(ctx, func(ctx context.Context) error {
		var err error
		id, err = m.q(ctx).InsertFederatedAccount(ctx, store.InsertFederatedAccountParams{ID: ids.New[ids.AccountID](m.d.NewID), Now: m.d.Now()})
		if err != nil {
			return fmt.Errorf("identity：建立 dev 帳號：%w", err)
		}
		return events.Publish(ctx, m.d.Events, model.AccountCreated{AccountID: id, Name: "dev"})
	})
	return id, err
}

func (m *Service) RequireDevAccount(ctx context.Context, accountID ids.AccountID) error {
	acct, err := m.q(ctx).GetAccount(ctx, accountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.DeveloperOnly(apperr.KindNotFound, fmt.Sprintf("account %s does not exist", accountID))
	} else if err != nil {
		return fmt.Errorf("identity：讀取 dev 帳號：%w", err)
	}
	if acct.DeletedAt != nil {
		return apperr.DeveloperOnly(apperr.KindUnauthenticated, fmt.Sprintf("dev account %s has been deleted", accountID))
	}
	return nil
}
