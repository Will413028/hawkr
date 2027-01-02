package session

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func (m *Module) ownSessionRow(ctx context.Context, q *store.Queries, id ids.DelegationSessionID, adminID ids.AdminID) (store.DelegationDelegatedOperationSession, error) {
	row, err := q.GetOwnDelegationSession(ctx, store.GetOwnDelegationSessionParams{ID: id, ActorAdminID: adminID})
	if errors.Is(err, pgx.ErrNoRows) {
		other, oerr := q.DelegationSessionOwnedByAnother(ctx, store.DelegationSessionOwnedByAnotherParams{ID: id, ActorAdminID: adminID})
		if oerr != nil {
			return row, fmt.Errorf("delegation：查詢代行的所屬管理員：%w", oerr)
		}
		m.d.Logger.WarnContext(ctx, "delegation.session_read_denied", "security_event", "delegation_session_not_owned",
			"admin_id", adminID, "delegation_session_id", id, "owned_by_another", other)
		return row, model.SessionNotFound(ctx)
	}
	if err != nil {
		return row, fmt.Errorf("delegation：讀取代行：%w", err)
	}
	return row, nil
}

func (m *Module) ownSessionView(ctx context.Context, q *store.Queries, row store.DelegationDelegatedOperationSession) (model.DelegationSession, error) {
	now := m.d.Now()
	out := toDelegationSession(row, now)
	if out.Status != model.DelegationActive {
		out.Capabilities = []model.Capability{}
	} else {
		var err error
		if out.Capabilities, err = m.effectiveCapabilities(ctx, q, out.Actor.AdminID, out.Target.StoreID, out.Capabilities, now); err != nil {
			return model.DelegationSession{}, err
		}
	}
	if row.RevokedByAdminID != nil {
		admins, err := m.d.Identity.Admins(ctx, []ids.AdminID{*row.RevokedByAdminID})
		if err != nil {
			return model.DelegationSession{}, fmt.Errorf("delegation：讀取撤銷的管理員：%w", err)
		}
		out.RevokedByDisplayName = revokerDisplayName(admins, row.RevokedByAdminID)
	}
	return out, nil
}

func (m *Module) OwnSession(ctx context.Context, id ids.DelegationSessionID, adminID ids.AdminID) (model.DelegationSession, error) {
	q := m.q(ctx)
	row, err := m.ownSessionRow(ctx, q, id, adminID)
	if err != nil {
		return model.DelegationSession{}, err
	}
	return m.ownSessionView(ctx, q, row)
}

func (m *Module) EndOwnSession(ctx context.Context, id ids.DelegationSessionID, adminID ids.AdminID) (model.DelegationSession, error) {
	var out model.DelegationSession
	err := m.d.DB.InTx(ctx, func(ctx context.Context) error {
		if _, err := m.finish(ctx, finishInput{Scope: scopeStale, ID: &id, ActorAdminID: &adminID}); err != nil {
			return fmt.Errorf("delegation：結束已到期的代行：%w", err)
		}
		if _, err := m.finish(ctx, finishInput{Scope: scopeAny, Reason: model.EndedByOperator, ID: &id, ActorAdminID: &adminID}); err != nil {
			return fmt.Errorf("delegation：結束代行：%w", err)
		}
		q := m.q(ctx)
		row, err := m.ownSessionRow(ctx, q, id, adminID)
		if err != nil {
			return err
		}
		out, err = m.ownSessionView(ctx, q, row)
		return err
	})
	return out, err
}
