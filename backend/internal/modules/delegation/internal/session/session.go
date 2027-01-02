package session

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/platform/adminperm"
)

func idleExpired(s store.DelegationDelegatedOperationSession, now time.Time) bool {
	return model.IdleExpired(s.LastActiveAt, now)
}

func delegationStatus(s store.DelegationDelegatedOperationSession, now time.Time) model.DelegationStatus {
	return model.SessionStatus(s.Status, s.EndedAt, s.ExpiresAt, s.LastActiveAt, now)
}

func toDelegationSession(s store.DelegationDelegatedOperationSession, now time.Time) model.DelegationSession {
	return model.DelegationSession{
		ID:               s.ID,
		DisplayCode:      s.DisplayCode,
		Actor:            model.DelegationActor{AdminID: s.ActorAdminID, DisplayName: s.ActorDisplayName},
		Target:           model.DelegationTarget{StoreID: s.TargetStoreID, SellerAccountID: s.TargetSellerAccountID, StoreName: s.TargetStoreName},
		Reason:           model.DelegationReason(s.ReasonCode),
		CaseReference:    s.CaseReference,
		Capabilities:     model.ToCapabilities(s.Capabilities),
		IssuedAt:         s.IssuedAt,
		ExpiresAt:        s.ExpiresAt,
		EndedAt:          s.EndedAt,
		Status:           delegationStatus(s, now),
		Revision:         s.Revision,
		RevokedAt:        s.RevokedAt,
		RevokedByAdminID: s.RevokedByAdminID,
		RevokeReason:     s.RevokeReason,
		EndReason:        endReasonOf(s.EndReason),
	}
}

func (m *Module) DelegationPreflight(ctx context.Context, in model.DelegationPreflightInput) (model.DelegationPreflight, error) {
	return m.preflight(ctx, m.q(ctx), in, m.d.Now(), true)
}

func (m *Module) preflight(ctx context.Context, q *store.Queries, in model.DelegationPreflightInput, now time.Time, checkPermission bool) (model.DelegationPreflight, error) {
	st, err := m.checkAuthority(ctx, q, authorityIn{AdminID: in.AdminID, StoreID: in.StoreID, Now: now, Permission: checkPermission})
	if err != nil {
		return model.DelegationPreflight{}, err
	}
	res := model.DelegationPreflight{
		Target:        model.DelegationTarget{StoreID: in.StoreID},
		Actor:         model.DelegationActor{AdminID: st.Admin.ID, DisplayName: st.Admin.Email},
		ReasonOptions: model.DelegationReasonOptions(),
		Capabilities:  model.DefaultCapabilities(),
		TTL:           model.DelegationTTL,
		IdleTimeout:   model.DelegationIdleTimeout,
	}
	if st.StoreFound {
		res.Target = model.DelegationTarget{StoreID: st.Store.StoreID, SellerAccountID: st.Store.SellerAccountID, StoreName: st.Store.Name}
		if res.Target.StoreID.IsZero() {
			res.Target.StoreID = in.StoreID
		}
		res.TargetKnown = true
	}
	if st.HasAuth && len(st.Auth.GrantedCapabilities) > 0 {
		res.Capabilities = st.Granted
	}
	if !st.holds() {
		res.Denial, res.DeniedLabel = st.Denial, st.Label
		return res, nil
	}
	denied := func(d model.DelegationDenial) (model.DelegationPreflight, error) {
		res.Denial, res.DeniedLabel = d, model.DeniedLabel(d)
		return res, nil
	}
	if _, err := q.GetActiveDelegationSessionOfActor(ctx, store.GetActiveDelegationSessionOfActorParams{
		ActorAdminID: in.AdminID, Now: now, IdleSince: model.IdleSince(now),
	}); err == nil {
		return denied(model.DenialActorBusy)
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return model.DelegationPreflight{}, fmt.Errorf("delegation：查詢管理員進行中的代行：%w", err)
	}
	if _, err := q.GetActiveDelegationSessionOfStore(ctx, store.GetActiveDelegationSessionOfStoreParams{
		TargetStoreID: in.StoreID, Now: now, IdleSince: model.IdleSince(now),
	}); err == nil {
		return denied(model.DenialStoreBusy)
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return model.DelegationPreflight{}, fmt.Errorf("delegation：查詢店家進行中的代行：%w", err)
	}
	res.Allowed = true
	return res, nil
}

const displayCodeAttempts = 3

func (m *Module) StartDelegation(ctx context.Context, in model.StartDelegationInput) (model.StartedDelegation, error) {
	if err := validateStart(in); err != nil {
		return model.StartedDelegation{}, err
	}
	now := m.d.Now()
	q := m.q(ctx)
	pre, err := m.preflight(ctx, q, model.DelegationPreflightInput{AdminID: in.AdminID, StoreID: in.StoreID}, now, false)
	if err != nil {
		return model.StartedDelegation{}, err
	}
	if !pre.Allowed {
		return model.StartedDelegation{}, model.Deny(pre.Denial, pre.DeniedLabel)
	}
	for _, c := range in.Capabilities {
		if !slices.Contains(pre.Capabilities, c) {
			return model.StartedDelegation{}, model.Deny(model.DenialCapabilityDenied, text.DelegationAdminCapabilityNotGranted())
		}
	}

	displayName := in.AdminDisplayName
	if displayName == "" {
		displayName = pre.Actor.DisplayName
	}
	params := store.InsertDelegationSessionParams{
		ID:                    ids.New[ids.DelegationSessionID](m.d.NewID),
		ActorAdminID:          in.AdminID,
		ActorDisplayName:      displayName,
		TargetStoreID:         pre.Target.StoreID,
		TargetSellerAccountID: pre.Target.SellerAccountID,
		TargetStoreName:       pre.Target.StoreName,
		ReasonCode:            string(in.Reason),
		CaseReference:         in.CaseReference,
		Capabilities:          model.FromCapabilities(in.Capabilities),
		IssuedAt:              now,
		ExpiresAt:             now.Add(time.Duration(in.TTLSeconds) * time.Second),
		RequestID:             in.RequestID,
		CorrelationID:         in.CorrelationID,
		UserAgent:             model.Optional(in.UserAgent),
		Now:                   now,
	}
	var out model.StartedDelegation
	err = m.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := m.q(ctx)
		allowed, err := m.d.Identity.AdminAllows(ctx, in.AdminID, adminperm.DelegationSessionsCreate)
		if err != nil {
			return fmt.Errorf("delegation：檢查管理員的權限：%w", err)
		}
		if !allowed {
			return model.Deny(model.DenialAdminNotAllowlisted, text.DelegationAdminDeniedPermission())
		}
		if _, err := m.finish(ctx, finishInput{Scope: scopeStale, ActorAdminID: &in.AdminID}); err != nil {
			return fmt.Errorf("delegation：結束到期的代行：%w", err)
		}
		if _, err := m.finish(ctx, finishInput{Scope: scopeStale, StoreID: &pre.Target.StoreID}); err != nil {
			return fmt.Errorf("delegation：結束到期的代行：%w", err)
		}
		for attempt := 1; ; attempt++ {
			params.DisplayCode = model.NewDisplayCode()
			row, err := q.InsertDelegationSession(ctx, params)
			if err == nil {
				out = model.StartedDelegation{Session: toDelegationSession(row, now)}
				return nil
			}
			if !errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("delegation：建立代行：%w", err)
			}
			if taken, err := q.DelegationActorSlotTaken(ctx, in.AdminID); err != nil {
				return fmt.Errorf("delegation：查詢管理員進行中的代行：%w", err)
			} else if taken {
				return model.Deny(model.DenialActorBusy, model.DeniedLabel(model.DenialActorBusy))
			}
			if taken, err := q.DelegationStoreSlotTaken(ctx, pre.Target.StoreID); err != nil {
				return fmt.Errorf("delegation：查詢店家進行中的代行：%w", err)
			} else if taken {
				return model.Deny(model.DenialStoreBusy, model.DeniedLabel(model.DenialStoreBusy))
			}
			if attempt == displayCodeAttempts {
				return errors.New("delegation：代行的 display_code 連續撞號")
			}
		}
	})
	return out, err
}

func validateStart(in model.StartDelegationInput) error {
	switch {
	case in.StoreID.IsZero():
		return model.DenyDeveloper(model.DenialInvalidCommand, "storeId is invalid")
	case in.Reason.Label() == "":
		return model.DenyDeveloper(model.DenialInvalidCommand, "reasonCode is not an allowed value")
	}
	if err := model.ValidateCaseReference(in.CaseReference); err != nil {
		return err
	}
	if err := model.ValidateCapabilities("capabilities", in.Capabilities); err != nil {
		return err
	}
	if in.TTLSeconds < 1 || time.Duration(in.TTLSeconds)*time.Second > model.DelegationTTL {
		return model.Deny(model.DenialInvalidCommand, text.DelegationAdminTtlOutOfRange(text.DelegationAdminTtlOutOfRangeArgs{Max: int(model.DelegationTTL.Seconds())}))
	}
	return nil
}

var capabilityPermissions = map[model.Capability]adminperm.Permission{
	model.CapabilityOrdersFulfill: adminperm.DelegationOrdersFulfill,
	model.CapabilityOrdersRefund:  adminperm.DelegationOrdersRefund,
}

func (m *Module) roleAllowed(ctx context.Context, adminID ids.AdminID, granted []model.Capability) ([]model.Capability, error) {
	out := make([]model.Capability, 0, len(granted))
	for _, c := range granted {
		if perm, gated := capabilityPermissions[c]; gated {
			allowed, err := m.d.RoleAllows(ctx, adminID, perm)
			if err != nil {
				return nil, fmt.Errorf("delegation：檢查管理員的權限：%w", err)
			}
			if !allowed {
				continue
			}
		}
		out = append(out, c)
	}
	return out, nil
}

func (m *Module) effectiveCapabilities(ctx context.Context, q *store.Queries, adminID ids.AdminID, storeID ids.StoreID, held []model.Capability, now time.Time) ([]model.Capability, error) {
	auth, err := q.GetDelegationAuthorizationOfStore(ctx, storeID.UUID())
	if errors.Is(err, pgx.ErrNoRows) {
		return []model.Capability{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("delegation：讀取代行授權：%w", err)
	}
	if !model.IsAuthorizationEffective(auth.RevokedAt, auth.EffectiveFrom, auth.EffectiveUntil, now) {
		return []model.Capability{}, nil
	}
	granted, err := m.roleAllowed(ctx, adminID, model.ToCapabilities(auth.GrantedCapabilities))
	if err != nil {
		return nil, err
	}
	return model.IntersectCapabilities(held, granted), nil
}

func (m *Module) TouchDelegation(ctx context.Context, sessionID ids.DelegationSessionID) error {
	now := m.d.Now()
	if err := m.q(ctx).TouchDelegationSessionByID(ctx, store.TouchDelegationSessionByIDParams{Now: now, IdleSince: model.IdleSince(now), ID: sessionID}); err != nil {
		return fmt.Errorf("delegation：順延閒置逾時：%w", err)
	}
	return nil
}

func (m *Module) RevokeDelegation(ctx context.Context, in model.RevokeDelegationInput) (model.DelegationSession, error) {
	if n := utf8.RuneCountInString(in.Reason); n < 1 || n > 200 {
		return model.DelegationSession{}, model.Deny(model.DenialInvalidCommand, text.DelegationAdminSessionRevokeReasonLength())
	}
	var out model.DelegationSession
	err := m.d.DB.InTx(ctx, func(ctx context.Context) error {
		if err := m.d.CancelSchedules(ctx, []ids.DelegationSessionID{in.SessionID}); err != nil {
			return err
		}
		now := m.d.Now()
		q := m.q(ctx)
		id, by, reason := in.SessionID, in.AdminID, in.Reason
		rows, err := m.finish(ctx, finishInput{
			Scope: scopeAny, Reason: model.EndRevoked, ID: &id, Revoke: &revocation{ByAdminID: &by, Reason: reason},
		})
		if err != nil {
			return fmt.Errorf("delegation：撤銷代行：%w", err)
		}
		var row store.DelegationDelegatedOperationSession
		if len(rows) == 1 {
			row = rows[0]
		} else {
			row, err = q.MarkEndedDelegationRevoked(ctx, store.MarkEndedDelegationRevokedParams{
				Now: now, RevokeReason: in.Reason, RevokedByAdminID: in.AdminID.UUID(), ID: in.SessionID,
			})
			if errors.Is(err, pgx.ErrNoRows) {
				row, err = q.GetDelegationSession(ctx, in.SessionID)
				if errors.Is(err, pgx.ErrNoRows) {
					return model.Deny(model.DenialSessionNotFound, text.DelegationSessionNotFound(uitext.LocaleFrom(ctx)))
				}
			}
			if err != nil {
				return fmt.Errorf("delegation：撤銷代行：%w", err)
			}
		}
		out = toDelegationSession(row, now)
		return nil
	})
	return out, err
}

func (m *Module) EndDelegationsOfAdmin(ctx context.Context, adminID ids.AdminID) error {
	rows, err := m.finish(ctx, finishInput{Scope: scopeLive, Reason: model.OperatorSignedOut, ActorAdminID: &adminID})
	if err != nil {
		return fmt.Errorf("delegation：結束管理員進行中的代行：%w", err)
	}
	if len(rows) > 0 {
		m.d.Logger.InfoContext(ctx, "delegation.admin_sessions_ended", "admin_id", adminID, "session_count", len(rows))
	}
	return nil
}

func (m *Module) EndDelegationsOfStore(ctx context.Context, storeID ids.StoreID) error {
	ids, err := m.finish(ctx, finishInput{Scope: scopeLive, Reason: model.StoreUnavailable, StoreID: &storeID})
	if err != nil {
		return fmt.Errorf("delegation：結束店家進行中的代行：%w", err)
	}
	if len(ids) > 0 {
		m.d.Logger.InfoContext(ctx, "delegation.store_sessions_ended", "store_id", storeID, "session_count", len(ids))
	}
	return nil
}

func (m *Module) OnAdminRoleRevoked(ctx context.Context, e identity.AdminRoleRevoked) error {
	allowed, err := m.d.Identity.AdminAllows(ctx, e.AdminID, adminperm.DelegationSessionsCreate)
	if err != nil {
		return fmt.Errorf("delegation：檢查管理員剩下的權限：%w", err)
	}
	if allowed {
		return nil
	}
	return m.revokeDelegationsOfAdmin(ctx, e.AdminID)
}

func (m *Module) revokeDelegationsOfAdmin(ctx context.Context, adminID ids.AdminID) error {
	if err := m.cancelSchedulesOfAdmin(ctx, adminID); err != nil {
		return err
	}
	ids, err := m.finish(ctx, finishInput{
		Scope: scopeLive, Reason: model.OperatorDeauthorized, ActorAdminID: &adminID,
		Revoke: &revocation{Reason: model.RevokeReasonAdminRoleRevoked},
	})
	if err != nil {
		return fmt.Errorf("delegation：撤銷管理員進行中的代行：%w", err)
	}
	if len(ids) > 0 {
		m.d.Logger.InfoContext(ctx, "delegation.admin_sessions_revoked", "admin_id", adminID, "session_count", len(ids))
	}
	return nil
}

func (m *Module) cancelSchedulesOfAdmin(ctx context.Context, adminID ids.AdminID) error {
	pending, err := m.d.PendingScheduleSessionIDs(ctx)
	if err != nil {
		return err
	}
	if len(pending) == 0 {
		return nil
	}
	ids, err := m.q(ctx).ListUnrevokedDelegationSessionIDsOfActor(ctx, store.ListUnrevokedDelegationSessionIDsOfActorParams{ActorAdminID: adminID, Ids: ids.UUIDs(pending)})
	if err != nil {
		return fmt.Errorf("delegation：列出管理員的代行：%w", err)
	}
	return m.d.CancelSchedules(ctx, ids)
}

func (m *Module) RevokeActiveOfStore(ctx context.Context, in model.RevokeStoreSessionsInput) ([]ids.DelegationSessionID, error) {
	adminID := in.AdminID
	ids, err := m.finish(ctx, finishInput{
		Scope: scopeLive, Reason: model.StoreAuthorizationRevoke, StoreID: &in.StoreID,
		Revoke: &revocation{ByAdminID: &adminID, Reason: model.RevokeReasonAuthorizationRevoked},
	})
	if err != nil {
		return nil, fmt.Errorf("delegation：撤銷店家進行中的代行：%w", err)
	}
	return idsOf(ids), nil
}
