package session

import (
	"context"
	"errors"
	"fmt"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/model"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/platform/adminperm"
)

func idleExpired(s store.DelegationDelegatedOperationSession, now time.Time) bool {
	return model.IdleExpired(s.LastActiveAt, now)
}

func delegationStatus(s store.DelegationDelegatedOperationSession, now time.Time) model.DelegationStatus {
	return model.SessionStatus(s.Status, s.ExpiresAt, s.LastActiveAt, now)
}

func toDelegationSession(s store.DelegationDelegatedOperationSession, now time.Time) model.DelegationSession {
	return model.DelegationSession{
		ID:               s.ID,
		DisplayCode:      s.DisplayCode,
		Actor:            model.DelegationActor{AdminID: s.ActorAdminID, DisplayName: s.ActorDisplayName},
		Target:           model.DelegationTarget{StoreID: s.TargetStoreID, SellerAccountID: s.TargetSellerAccountID, StoreName: s.TargetStoreName},
		Reason:           model.DelegationReason(s.ReasonCode),
		ReasonLabel:      s.ReasonLabel,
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
	}
}

func (m *Module) DelegationPreflight(ctx context.Context, in model.DelegationPreflightInput) (model.DelegationPreflight, error) {
	return m.preflight(ctx, m.q(ctx), in, m.d.Now(), true)
}

func (m *Module) preflight(ctx context.Context, q *store.Queries, in model.DelegationPreflightInput, now time.Time, checkEligibility bool) (model.DelegationPreflight, error) {
	st, err := m.checkAuthority(ctx, q, authorityIn{AdminID: in.AdminID, StoreID: in.StoreID, Now: now, Eligibility: checkEligibility})
	if err != nil {
		return model.DelegationPreflight{}, err
	}
	res := model.DelegationPreflight{
		Target:                model.DelegationTarget{StoreID: in.StoreID},
		Actor:                 model.DelegationActor{AdminID: st.Admin.ID, DisplayName: st.Admin.Email},
		ReasonOptions:         model.DelegationReasonOptions(),
		Capabilities:          model.DefaultCapabilities(),
		TTL:                   model.DelegationTTL,
		IdleTimeout:           model.DelegationIdleTimeout,
		CaseReferenceRequired: model.AnyCaseReferenceRequired(),
	}
	if st.StoreFound {
		res.Target = model.DelegationTarget{StoreID: st.Store.StoreID, SellerAccountID: st.Store.SellerAccountID, StoreName: st.Store.Name}
		if res.Target.StoreID == 0 {
			res.Target.StoreID = in.StoreID
		}
		res.TargetKnown = true
	}
	if st.HasAuth && len(st.Auth.GrantedCapabilities) > 0 {
		res.Capabilities = model.ToCapabilities(st.Auth.GrantedCapabilities)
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
	existing, err := q.GetDelegationSessionByIdempotencyKey(ctx, store.GetDelegationSessionByIdempotencyKeyParams{
		ActorAdminID: in.AdminID, IdempotencyKey: in.IdempotencyKey,
	})
	if err == nil {
		return m.replayDelegation(ctx, q, existing, in, now)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return model.StartedDelegation{}, fmt.Errorf("delegation：讀取代行的冪等鍵：%w", err)
	}

	pre, err := m.preflight(ctx, q, model.DelegationPreflightInput{AdminID: in.AdminID, StoreID: in.StoreID}, now, false)
	if err != nil {
		return model.StartedDelegation{}, err
	}
	if !pre.Allowed {
		existing, err := q.GetDelegationSessionByIdempotencyKey(ctx, store.GetDelegationSessionByIdempotencyKeyParams{
			ActorAdminID: in.AdminID, IdempotencyKey: in.IdempotencyKey,
		})
		if err == nil {
			return m.replayDelegation(ctx, q, existing, in, now)
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return model.StartedDelegation{}, fmt.Errorf("delegation：讀取代行的冪等鍵：%w", err)
		}
		return model.StartedDelegation{}, model.Deny(pre.Denial, "%s", pre.DeniedLabel)
	}
	for _, c := range in.Capabilities {
		if !slices.Contains(pre.Capabilities, c) {
			return model.StartedDelegation{}, model.Deny(model.DenialCapabilityDenied, "請求的能力不在本次核發範圍內")
		}
	}

	issued := now.Truncate(time.Second)
	handoff := model.NewHandoffCode()
	displayName := in.AdminDisplayName
	if displayName == "" {
		displayName = pre.Actor.DisplayName
	}
	params := store.InsertDelegationSessionParams{
		HandoffCodeHash:       model.TokenHash(handoff),
		HandoffExpiresAt:      issued.Add(model.DelegationHandoffTTL),
		ActorAdminID:          in.AdminID,
		ActorDisplayName:      displayName,
		TargetStoreID:         pre.Target.StoreID,
		TargetSellerAccountID: pre.Target.SellerAccountID,
		TargetStoreName:       pre.Target.StoreName,
		ReasonCode:            string(in.Reason),
		ReasonLabel:           in.Reason.Label(),
		CaseReference:         in.CaseReference,
		Capabilities:          model.FromCapabilities(in.Capabilities),
		IssuedAt:              issued,
		ExpiresAt:             issued.Add(time.Duration(in.TTLSeconds) * time.Second),
		IdempotencyKey:        in.IdempotencyKey,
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
			return model.Deny(model.DenialAdminNotAllowlisted, "此管理員沒有開始代行營運的權限")
		}
		if _, err := q.LockAdminDelegationEligibility(ctx, in.AdminID); errors.Is(err, pgx.ErrNoRows) {
			return model.Deny(model.DenialAdminNotAllowlisted, "此管理員未開通代行營運權限")
		} else if err != nil {
			return fmt.Errorf("delegation：鎖定管理員代行資格：%w", err)
		}
		if _, err := q.EndStaleDelegationSessions(ctx, store.EndStaleDelegationSessionsParams{
			Now: now, IdleSince: model.IdleSince(now), ActorAdminID: in.AdminID, TargetStoreID: in.StoreID,
		}); err != nil {
			return fmt.Errorf("delegation：結束到期的代行：%w", err)
		}
		for attempt := 1; ; attempt++ {
			params.DisplayCode = model.NewDisplayCode()
			row, err := q.InsertDelegationSession(ctx, params)
			if err == nil {
				out = model.StartedDelegation{HandoffCode: handoff, Session: toDelegationSession(row, now)}
				return nil
			}
			if !errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("delegation：建立代行：%w", err)
			}
			existing, err := q.GetDelegationSessionByIdempotencyKey(ctx, store.GetDelegationSessionByIdempotencyKeyParams{
				ActorAdminID: in.AdminID, IdempotencyKey: in.IdempotencyKey,
			})
			if err == nil {
				out, err = m.replayDelegation(ctx, q, existing, in, now)
				return err
			}
			if !errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("delegation：讀取代行的冪等鍵：%w", err)
			}
			if taken, err := q.DelegationActorSlotTaken(ctx, in.AdminID); err != nil {
				return fmt.Errorf("delegation：查詢管理員進行中的代行：%w", err)
			} else if taken {
				return model.Deny(model.DenialActorBusy, "%s", model.DeniedLabel(model.DenialActorBusy))
			}
			if taken, err := q.DelegationStoreSlotTaken(ctx, pre.Target.StoreID); err != nil {
				return fmt.Errorf("delegation：查詢店家進行中的代行：%w", err)
			} else if taken {
				return model.Deny(model.DenialStoreBusy, "%s", model.DeniedLabel(model.DenialStoreBusy))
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
	case in.IdempotencyKey == "":
		return model.Deny(model.DenialInvalidCommand, "缺少 Idempotency-Key")
	case in.StoreID <= 0:
		return model.Deny(model.DenialInvalidCommand, "storeId 不正確")
	case in.Reason.Label() == "":
		return model.Deny(model.DenialInvalidCommand, "reasonCode 不在允許的選項內")
	}
	if err := model.ValidateCaseReference(in.CaseReference); err != nil {
		return err
	}
	if err := model.ValidateCapabilities("capabilities", in.Capabilities); err != nil {
		return err
	}
	if in.TTLSeconds < 1 || time.Duration(in.TTLSeconds)*time.Second > model.DelegationTTL {
		return model.Deny(model.DenialInvalidCommand, "ttlSeconds 必須介於 1 與 %d 之間", int(model.DelegationTTL.Seconds()))
	}
	return nil
}

func (m *Module) replayDelegation(ctx context.Context, q *store.Queries, s store.DelegationDelegatedOperationSession, in model.StartDelegationInput, now time.Time) (model.StartedDelegation, error) {
	if !sameStartPayload(s, in) {
		return model.StartedDelegation{}, model.Deny(model.DenialIdempotencyKeyReused, "冪等鍵已用於不同的請求內容")
	}
	if len(s.CredentialHash) != 0 {
		return model.StartedDelegation{Session: toDelegationSession(s, now)}, nil
	}
	handoff := model.NewHandoffCode()
	row, err := q.ReissueDelegationHandoff(ctx, store.ReissueDelegationHandoffParams{
		HandoffCodeHash: model.TokenHash(handoff), HandoffExpiresAt: now.Truncate(time.Second).Add(model.DelegationHandoffTTL), ID: s.ID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		row, err = q.GetDelegationSession(ctx, s.ID)
		if err != nil {
			return model.StartedDelegation{}, fmt.Errorf("delegation：讀取已兌換的代行：%w", err)
		}
		return model.StartedDelegation{Session: toDelegationSession(row, now)}, nil
	}
	if err != nil {
		return model.StartedDelegation{}, fmt.Errorf("delegation：重簽 handoff code：%w", err)
	}
	return model.StartedDelegation{HandoffCode: handoff, Session: toDelegationSession(row, now)}, nil
}

func sameStartPayload(s store.DelegationDelegatedOperationSession, in model.StartDelegationInput) bool {
	if s.TargetStoreID != in.StoreID || s.ReasonCode != string(in.Reason) {
		return false
	}
	if s.CaseReference != in.CaseReference {
		return false
	}
	if !model.SameCapabilitySet(model.ToCapabilities(s.Capabilities), in.Capabilities) {
		return false
	}
	return s.ExpiresAt.Sub(s.IssuedAt) == time.Duration(in.TTLSeconds)*time.Second
}

func (m *Module) IssueDelegationHandoff(ctx context.Context, in model.IssueHandoffInput) (model.IssuedHandoff, error) {
	now := m.d.Now()
	code := model.NewHandoffCode()
	var out model.IssuedHandoff
	err := m.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := m.q(ctx)
		row, err := q.IssueDelegationHandoff(ctx, store.IssueDelegationHandoffParams{
			HandoffCodeHash: model.TokenHash(code), HandoffExpiresAt: now.Truncate(time.Second).Add(model.DelegationHandoffTTL),
			ID: in.SessionID, ActorAdminID: in.AdminID, Now: now, IdleSince: model.IdleSince(now),
		})
		if errors.Is(err, pgx.ErrNoRows) {
			existing, gerr := q.GetDelegationSession(ctx, in.SessionID)
			if errors.Is(gerr, pgx.ErrNoRows) || (gerr == nil && existing.ActorAdminID != in.AdminID) {
				return model.Deny(model.DenialSessionNotFound, "delegation session not found")
			}
			if gerr != nil {
				return fmt.Errorf("delegation：讀取代行：%w", gerr)
			}
			return model.DenyWithReason(model.DenialHandoffInvalid, apperr.ReasonDelegationHandoffUnavailable, "the delegation session can no longer issue a handoff")
		}
		if err != nil {
			return fmt.Errorf("delegation：簽發 handoff code：%w", err)
		}
		out = model.IssuedHandoff{HandoffCode: code, Session: toDelegationSession(row, now)}
		return nil
	})
	return out, err
}

func (m *Module) RedeemDelegationHandoff(ctx context.Context, code string) (model.RedeemedDelegation, error) {
	invalid := model.Deny(model.DenialHandoffInvalid, "此代行連結已失效，請回管理後台重新開始")
	if !model.WellFormedToken(code, model.HandoffPrefix) {
		return model.RedeemedDelegation{}, invalid
	}
	now := m.d.Now()
	credential := model.NewOperationCredential()
	row, err := m.q(ctx).RedeemDelegationHandoff(ctx, store.RedeemDelegationHandoffParams{
		HandoffCodeHash: model.TokenHash(code), CredentialHash: model.TokenHash(credential), Now: now, IdleSince: model.IdleSince(now),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return model.RedeemedDelegation{}, invalid
	}
	if err != nil {
		return model.RedeemedDelegation{}, fmt.Errorf("delegation：兌換 handoff code：%w", err)
	}
	return model.RedeemedDelegation{Credential: credential, Session: toDelegationSession(row, now)}, nil
}

func (m *Module) ResolveDelegation(ctx context.Context, credential string, activity bool) (model.DelegationSession, error) {
	if credential == "" {
		return model.DelegationSession{}, model.Deny(model.DenialCredentialInvalid, "缺少代行憑證")
	}
	now := m.d.Now()
	q := m.q(ctx)
	var (
		row store.DelegationDelegatedOperationSession
		err error
	)
	if activity {
		row, err = q.TouchDelegationSession(ctx, store.TouchDelegationSessionParams{
			Now: now, IdleSince: model.IdleSince(now), CredentialHash: model.TokenHash(credential),
		})
	} else {
		row, err = q.GetDelegationSessionByCredential(ctx, model.TokenHash(credential))
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return model.DelegationSession{}, model.Deny(model.DenialCredentialInvalid, "代行憑證無效，請重新建立工作階段")
	}
	if err != nil {
		return model.DelegationSession{}, fmt.Errorf("delegation：以 credential 讀取代行：%w", err)
	}
	return toDelegationSession(row, now), nil
}

func (m *Module) TouchDelegation(ctx context.Context, sessionID int64) error {
	now := m.d.Now()
	if err := m.q(ctx).TouchDelegationSessionByID(ctx, store.TouchDelegationSessionByIDParams{Now: now, IdleSince: model.IdleSince(now), ID: sessionID}); err != nil {
		return fmt.Errorf("delegation：順延閒置逾時：%w", err)
	}
	return nil
}

func (m *Module) EndDelegation(ctx context.Context, credential string) error {
	if credential == "" {
		return nil
	}
	q := m.q(ctx)
	row, err := q.GetDelegationSessionByCredential(ctx, model.TokenHash(credential))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("delegation：以 credential 讀取代行：%w", err)
	}
	if _, err := q.EndDelegationSession(ctx, store.EndDelegationSessionParams{Now: m.d.Now(), ID: row.ID}); err != nil {
		return fmt.Errorf("delegation：結束代行：%w", err)
	}
	return nil
}

func (m *Module) RevokeDelegation(ctx context.Context, in model.RevokeDelegationInput) (model.DelegationSession, error) {
	if n := utf8.RuneCountInString(in.Reason); n < 1 || n > 200 {
		return model.DelegationSession{}, model.Deny(model.DenialInvalidCommand, "revokeReason 必須為 1–200 字")
	}
	var out model.DelegationSession
	err := m.d.DB.InTx(ctx, func(ctx context.Context) error {
		if err := m.d.CancelSchedules(ctx, []int64{in.SessionID}); err != nil {
			return err
		}
		now := m.d.Now()
		q := m.q(ctx)
		row, err := q.RevokeDelegationSession(ctx, store.RevokeDelegationSessionParams{
			Now: now, RevokeReason: in.Reason, RevokedByAdminID: in.AdminID, ID: in.SessionID,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			row, err = q.GetDelegationSession(ctx, in.SessionID)
			if errors.Is(err, pgx.ErrNoRows) {
				return model.Deny(model.DenialSessionNotFound, "找不到指定的代行工作階段")
			}
		}
		if err != nil {
			return fmt.Errorf("delegation：撤銷代行：%w", err)
		}
		out = toDelegationSession(row, now)
		return nil
	})
	return out, err
}

func (m *Module) EndDelegationsOfAdmin(ctx context.Context, adminID int64) error {
	now := m.d.Now()
	ids, err := m.q(ctx).EndActiveDelegationsOfActor(ctx, store.EndActiveDelegationsOfActorParams{
		ActorAdminID: adminID, Now: now, IdleSince: model.IdleSince(now),
	})
	if err != nil {
		return fmt.Errorf("delegation：結束管理員進行中的代行：%w", err)
	}
	if len(ids) > 0 {
		m.d.Logger.InfoContext(ctx, "delegation：結束管理員進行中的代行", "admin_id", adminID, "sessions", len(ids))
	}
	return nil
}

func (m *Module) EndDelegationsOfStore(ctx context.Context, storeID int64) error {
	now := m.d.Now()
	ids, err := m.q(ctx).EndActiveDelegationsOfStore(ctx, store.EndActiveDelegationsOfStoreParams{
		TargetStoreID: storeID, Now: now, IdleSince: model.IdleSince(now),
	})
	if err != nil {
		return fmt.Errorf("delegation：結束店家進行中的代行：%w", err)
	}
	if len(ids) > 0 {
		m.d.Logger.InfoContext(ctx, "delegation：店家不可代行，結束進行中的代行", "store_id", storeID, "sessions", len(ids))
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
	return m.revokeDelegationsOfAdmin(ctx, e.AdminID, nil, model.RevokeReasonAdminRoleRevoked)
}

func (m *Module) revokeDelegationsOfAdmin(ctx context.Context, adminID int64, operatorAdminID *int64, reason string) error {
	if err := m.cancelSchedulesOfAdmin(ctx, adminID); err != nil {
		return err
	}
	return m.revokeActiveDelegationsOfAdmin(ctx, adminID, operatorAdminID, reason)
}

func (m *Module) cancelSchedulesOfAdmin(ctx context.Context, adminID int64) error {
	pending, err := m.d.PendingScheduleSessionIDs(ctx)
	if err != nil {
		return err
	}
	if len(pending) == 0 {
		return nil
	}
	ids, err := m.q(ctx).ListUnrevokedDelegationSessionIDsOfActor(ctx, store.ListUnrevokedDelegationSessionIDsOfActorParams{ActorAdminID: adminID, Ids: pending})
	if err != nil {
		return fmt.Errorf("delegation：列出管理員的代行：%w", err)
	}
	return m.d.CancelSchedules(ctx, ids)
}

func (m *Module) revokeActiveDelegationsOfAdmin(ctx context.Context, adminID int64, operatorAdminID *int64, reason string) error {
	now := m.d.Now()
	ids, err := m.q(ctx).RevokeActiveDelegationsOfActor(ctx, store.RevokeActiveDelegationsOfActorParams{
		ActorAdminID: adminID, Now: now, IdleSince: model.IdleSince(now),
		RevokedByAdminID: operatorAdminID, RevokeReason: reason,
	})
	if err != nil {
		return fmt.Errorf("delegation：撤銷管理員進行中的代行：%w", err)
	}
	if len(ids) > 0 {
		m.d.Logger.InfoContext(ctx, "delegation：撤銷管理員進行中的代行", "admin_id", adminID, "sessions", len(ids))
	}
	return nil
}

func (m *Module) SetAdminEligibility(ctx context.Context, in model.AdminEligibilityChange) error {
	if in.AdminID <= 0 || in.OperatorAdminID <= 0 {
		return model.Deny(model.DenialAdminRequired, "缺少管理員身分")
	}
	if in.Enabled {
		if _, err := m.d.Identity.Admin(ctx, in.AdminID); err != nil {
			return fmt.Errorf("delegation：讀取管理員：%w", err)
		}
		if err := m.q(ctx).EnableAdminDelegation(ctx, in.AdminID); err != nil {
			return fmt.Errorf("delegation：開通管理員代行資格：%w", err)
		}
		return nil
	}
	return m.d.DB.InTx(ctx, func(ctx context.Context) error {
		if err := m.cancelSchedulesOfAdmin(ctx, in.AdminID); err != nil {
			return err
		}
		if err := m.q(ctx).DisableAdminDelegation(ctx, in.AdminID); err != nil {
			return fmt.Errorf("delegation：撤回管理員代行資格：%w", err)
		}
		return m.revokeActiveDelegationsOfAdmin(ctx, in.AdminID, &in.OperatorAdminID, model.RevokeReasonDelegationDisabled)
	})
}

func (m *Module) AdminEligible(ctx context.Context, adminID int64) (bool, error) {
	return m.q(ctx).AdminDelegationEligible(ctx, adminID)
}

func (m *Module) RevokeActiveOfStore(ctx context.Context, in model.RevokeStoreSessionsInput) ([]int64, error) {
	now := in.Now
	ids, err := m.q(ctx).RevokeActiveDelegationsOfStore(ctx, store.RevokeActiveDelegationsOfStoreParams{
		TargetStoreID: in.StoreID, Now: now, IdleSince: model.IdleSince(now),
		RevokedByAdminID: in.AdminID, RevokeReason: model.RevokeReasonAuthorizationRevoked,
	})
	if err != nil {
		return nil, fmt.Errorf("delegation：撤銷店家進行中的代行：%w", err)
	}
	return ids, nil
}
