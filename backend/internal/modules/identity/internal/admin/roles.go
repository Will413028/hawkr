package admin

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/identity/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/identity/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/adminperm"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/auditreason"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func (m *Service) GrantRole(ctx context.Context, in model.AdminRoleChangeInput) (model.AdminRoleChange, error) {
	reason, err := m.validate(in)
	if err != nil {
		return model.AdminRoleChange{}, err
	}
	var out model.AdminRoleChange
	err = m.d.DB.InTx(ctx, func(ctx context.Context) error {
		id, err := m.resolve(ctx, in)
		if err != nil {
			return err
		}
		q := m.q(ctx)
		now := m.d.Now()
		n, err := q.InsertAdminRole(ctx, store.InsertAdminRoleParams{AdminID: id, Role: string(in.Role), Now: now})
		if err != nil {
			return fmt.Errorf("identity：授予管理員角色：%w", err)
		}
		if n == 0 {
			return apperr.DeveloperOnly(apperr.KindAlreadyExists, fmt.Sprintf("admin %s already has role %s", id, in.Role))
		}
		if err := m.insertEvent(ctx, id, in, model.AdminRoleActionGrant, reason, now); err != nil {
			return err
		}
		out = model.AdminRoleChange{AdminID: id, Role: in.Role, Action: model.AdminRoleActionGrant}
		m.d.Logger.InfoContext(ctx, "identity.admin_role_granted", "admin_id", id, "role", in.Role, "source", in.Source)
		return nil
	})
	return out, err
}

func (m *Service) RevokeRole(ctx context.Context, in model.AdminRoleChangeInput) (model.AdminRoleChange, error) {
	reason, err := m.validate(in)
	if err != nil {
		return model.AdminRoleChange{}, err
	}
	var out model.AdminRoleChange
	err = m.d.DB.InTx(ctx, func(ctx context.Context) error {
		id, err := m.resolve(ctx, in)
		if err != nil {
			return err
		}
		q := m.q(ctx)
		now := m.d.Now()
		n, err := q.DeleteAdminRole(ctx, store.DeleteAdminRoleParams{AdminID: id, Role: string(in.Role)})
		if err != nil {
			return fmt.Errorf("identity：撤銷管理員角色：%w", err)
		}
		if n == 0 {
			return apperr.DeveloperOnly(apperr.KindFailedPrecondition, fmt.Sprintf("admin %s does not have role %s", id, in.Role))
		}
		if err := m.insertEvent(ctx, id, in, model.AdminRoleActionRevoke, reason, now); err != nil {
			return err
		}
		if err := events.Publish(ctx, m.d.Events, model.AdminRoleRevoked{AdminID: id, Role: in.Role, RevokedAt: now}); err != nil {
			return err
		}
		held, err := q.AdminRoleHolderExists(ctx, string(in.Role))
		if err != nil {
			return fmt.Errorf("identity：查詢角色的持有者：%w", err)
		}
		out = model.AdminRoleChange{AdminID: id, Role: in.Role, Action: model.AdminRoleActionRevoke, HolderRemains: held}
		m.d.Logger.InfoContext(ctx, "identity.admin_role_revoked", "admin_id", id, "role", in.Role, "source", in.Source)
		return nil
	})
	return out, err
}

func (m *Service) AdminAllows(ctx context.Context, adminID ids.AdminID, perm adminperm.Permission) (bool, error) {
	if _, ok := db.TxFrom(ctx); !ok {
		return false, errors.New("identity：AdminAllows 必須在呼叫方的 transaction 內呼叫")
	}
	rows, err := m.q(ctx).ListAdminRolesForShare(ctx, adminID)
	if err != nil {
		return false, fmt.Errorf("identity：讀取管理員的角色：%w", err)
	}
	roles := make([]adminperm.Role, len(rows))
	for i, r := range rows {
		roles[i] = adminperm.Role(r)
	}
	return adminperm.Allows(roles, perm), nil
}

func (m *Service) AdminAllowsNow(ctx context.Context, adminID ids.AdminID, perm adminperm.Permission) (bool, error) {
	rows, err := m.q(ctx).ListAdminRoles(ctx, adminID)
	if err != nil {
		return false, fmt.Errorf("identity：讀取管理員的角色：%w", err)
	}
	roles := make([]adminperm.Role, len(rows))
	for i, r := range rows {
		roles[i] = adminperm.Role(r)
	}
	return adminperm.Allows(roles, perm), nil
}

func (m *Service) validate(in model.AdminRoleChangeInput) (string, error) {
	switch {
	case (!in.AdminID.IsZero()) == (in.Email != ""):
		return "", apperr.DeveloperOnly(apperr.KindInvalidInput, "specify the admin by exactly one of ID or email").On("AdminID", "Email")
	case !slices.Contains(adminperm.Roles(), in.Role):
		return "", apperr.DeveloperOnly(apperr.KindInvalidInput, fmt.Sprintf("%q is not an admin role", in.Role)).On("Role")
	case in.Source != model.AdminRoleSourceCLI:
		return "", apperr.DeveloperOnly(apperr.KindInvalidInput, fmt.Sprintf("unknown source %q", in.Source)).On("Source")
	}
	return auditreason.Required(in.Reason, "Reason")
}

func (m *Service) resolve(ctx context.Context, in model.AdminRoleChangeInput) (ids.AdminID, error) {
	q := m.q(ctx)
	if !in.AdminID.IsZero() {
		if _, err := q.GetAdmin(ctx, in.AdminID); errors.Is(err, pgx.ErrNoRows) {
			return ids.AdminID{}, apperr.DeveloperOnly(apperr.KindNotFound, fmt.Sprintf("admin %s does not exist", in.AdminID))
		} else if err != nil {
			return ids.AdminID{}, fmt.Errorf("identity：讀取管理員：%w", err)
		}
		return in.AdminID, nil
	}
	adminIDs, err := q.AdminIDsByEmail(ctx, in.Email)
	if err != nil {
		return ids.AdminID{}, fmt.Errorf("identity：以 email 讀取管理員：%w", err)
	}
	switch len(adminIDs) {
	case 0:
		return ids.AdminID{}, apperr.DeveloperOnly(apperr.KindNotFound, fmt.Sprintf("no admin has email %s; sign in through Access once first", in.Email))
	case 1:
		return adminIDs[0], nil
	}
	return ids.AdminID{}, apperr.DeveloperOnly(apperr.KindInvalidInput, fmt.Sprintf("email %s matches more than one admin; use the ID instead", in.Email)).On("Email")
}

func (m *Service) insertEvent(ctx context.Context, adminID ids.AdminID, in model.AdminRoleChangeInput, action model.AdminRoleAction, reason string, now time.Time) error {
	var osUser *string
	if in.OSUser != "" {
		osUser = &in.OSUser
	}
	err := m.q(ctx).InsertAdminRoleEvent(ctx, store.InsertAdminRoleEventParams{
		AdminID: adminID, Role: string(in.Role), Action: string(action), Reason: reason,
		Source: string(in.Source), OsUser: osUser, Now: now,
	})
	if err != nil {
		return fmt.Errorf("identity：寫入管理員角色的事件：%w", err)
	}
	return nil
}
