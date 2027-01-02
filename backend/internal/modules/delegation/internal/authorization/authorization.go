package authorization

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
)

func authorizationEffective(a store.DelegationSellerDelegationAuthorization, now time.Time) bool {
	return model.IsAuthorizationEffective(a.RevokedAt, a.EffectiveFrom, a.EffectiveUntil, now)
}

func toDelegationAuthorization(a store.DelegationSellerDelegationAuthorization, admins map[ids.AdminID]identity.Admin, now time.Time) model.DelegationAuthorization {
	out := model.DelegationAuthorization{
		ID:                    a.ID,
		StoreID:               a.TargetStoreID,
		Source:                model.AuthorizationSource(a.Source),
		SourceReference:       a.SourceReference,
		Capabilities:          model.ToCapabilities(a.GrantedCapabilities),
		EffectiveFrom:         a.EffectiveFrom,
		EffectiveUntil:        a.EffectiveUntil,
		ApprovedByAdminID:     a.ApprovedByAdminID,
		ApprovedByDisplayName: admins[a.ApprovedByAdminID].Email,
		ApprovedAt:            a.ApprovedAt,
		RevokedAt:             a.RevokedAt,
		RevokedByAdminID:      a.RevokedByAdminID,
		RevokeReason:          a.RevokeReason,
		Effective:             authorizationEffective(a, now),
		CreatedAt:             a.CreatedAt,
		UpdatedAt:             a.UpdatedAt,
	}
	if a.RevokedByAdminID != nil {
		if revoker, ok := admins[*a.RevokedByAdminID]; ok {
			out.RevokedByDisplayName = &revoker.Email
		}
	}
	return out
}

func toAuthorizationAuditEntry(e store.DelegationDelegationAuthorizationAuditLog) model.AuthorizationAuditEntry {
	out := model.AuthorizationAuditEntry{
		ID:                   e.ID,
		AuthorizationID:      e.AuthorizationID,
		StoreID:              e.TargetStoreID,
		Action:               model.AuthorizationAction(e.Action),
		ActorAdminID:         e.ActorAdminID,
		ActorDisplayName:     e.ActorDisplayName,
		OperationReason:      e.OperationReason,
		SourceReference:      e.SourceReference,
		EffectiveUntilBefore: e.EffectiveUntilBefore,
		EffectiveUntilAfter:  e.EffectiveUntilAfter,
		CreatedAt:            e.CreatedAt,
	}
	if e.Source != nil {
		s := model.AuthorizationSource(*e.Source)
		out.Source = &s
	}
	if e.CapabilitiesBefore != nil {
		out.CapabilitiesBefore = model.ToCapabilities(e.CapabilitiesBefore)
	}
	if e.CapabilitiesAfter != nil {
		out.CapabilitiesAfter = model.ToCapabilities(e.CapabilitiesAfter)
	}
	return out
}

func (m *Module) governingAdmin(ctx context.Context, adminID ids.AdminID) (identity.Admin, error) {
	if adminID.IsZero() {
		return identity.Admin{}, model.DenyDeveloper(model.DenialAdminRequired, "admin identity is missing")
	}
	a, err := m.d.Identity.Admin(ctx, adminID)
	if err != nil {
		return a, fmt.Errorf("delegation：讀取管理員 %s：%w", adminID, err)
	}
	return a, nil
}

func (m *Module) authorizationAdmins(ctx context.Context, rows []store.DelegationSellerDelegationAuthorization) (map[ids.AdminID]identity.Admin, error) {
	ids := make([]ids.AdminID, 0, len(rows)*2)
	for _, row := range rows {
		ids = append(ids, row.ApprovedByAdminID)
		if row.RevokedByAdminID != nil {
			ids = append(ids, *row.RevokedByAdminID)
		}
	}
	admins, err := m.d.Identity.Admins(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("delegation：讀取授權管理員：%w", err)
	}
	return admins, nil
}

func (m *Module) DelegationAuthorizations(ctx context.Context, in model.ListDelegationAuthorizationsInput) (model.DelegationAuthorizationPage, error) {
	adminID, f, p := in.AdminID, in.Filter, in.Paging
	q := m.q(ctx)
	if _, err := m.governingAdmin(ctx, adminID); err != nil {
		return model.DelegationAuthorizationPage{}, err
	}
	switch f.Status {
	case model.AuthorizationAny, model.AuthorizationEffective, model.AuthorizationIneffective:
	default:
		return model.DelegationAuthorizationPage{}, model.DenyDeveloper(model.DenialInvalidCommand, "status filter is invalid")
	}
	if f.StoreID != nil && f.StoreID.IsZero() {
		return model.DelegationAuthorizationPage{}, model.DenyDeveloper(model.DenialInvalidCommand, "storeId is invalid")
	}
	p, err := p.Normalize()
	if err != nil {
		return model.DelegationAuthorizationPage{}, err
	}
	now := m.d.Now()
	rows, err := q.ListDelegationAuthorizations(ctx, store.ListDelegationAuthorizationsParams{
		TargetStoreID: ids.UUIDPtr(f.StoreID), Status: string(f.Status), Now: now,
		AfterCreatedAt: afterTime(p.After), AfterID: afterUUID(p.After), RowLimit: p.Limit(),
	})
	if err != nil {
		return model.DelegationAuthorizationPage{}, fmt.Errorf("delegation：列出代行授權：%w", err)
	}
	rows, next := model.TrimPage(rows, p, func(r store.DelegationSellerDelegationAuthorization) model.PageKey {
		return model.PageKey{CreatedAt: r.CreatedAt, ID: r.ID.String()}
	})
	total, err := q.CountDelegationAuthorizations(ctx, store.CountDelegationAuthorizationsParams{
		TargetStoreID: ids.UUIDPtr(f.StoreID), Status: string(f.Status), Now: now,
	})
	if err != nil {
		return model.DelegationAuthorizationPage{}, fmt.Errorf("delegation：計算代行授權數：%w", err)
	}
	page := model.DelegationAuthorizationPage{Total: total, Paging: p, Next: next, Authorizations: []model.DelegationAuthorization{}}
	admins, err := m.authorizationAdmins(ctx, rows)
	if err != nil {
		return model.DelegationAuthorizationPage{}, err
	}
	for _, r := range rows {
		page.Authorizations = append(page.Authorizations, toDelegationAuthorization(r, admins, now))
	}
	return page, nil
}

func (m *Module) DelegationAuthorizationOfStore(ctx context.Context, adminID ids.AdminID, storeID ids.StoreID) (model.DelegationAuthorizationPanel, error) {
	q := m.q(ctx)
	if _, err := m.governingAdmin(ctx, adminID); err != nil {
		return model.DelegationAuthorizationPanel{}, err
	}
	if storeID.IsZero() {
		return model.DelegationAuthorizationPanel{}, model.DenyDeveloper(model.DenialInvalidCommand, "storeId is invalid")
	}
	now := m.d.Now()
	count, err := m.d.Session.ActiveSessionsOfStore(ctx, storeID, now)
	if err != nil {
		return model.DelegationAuthorizationPanel{}, fmt.Errorf("delegation：計算店家進行中的代行：%w", err)
	}
	a, ok, err := m.authorizationOfStore(ctx, q, storeID, now)
	if err != nil {
		return model.DelegationAuthorizationPanel{}, err
	}
	return model.DelegationAuthorizationPanel{Exists: ok, Authorization: a, ActiveSessions: count}, nil
}

func (m *Module) authorizationOfStore(ctx context.Context, q *store.Queries, storeID ids.StoreID, now time.Time) (model.DelegationAuthorization, bool, error) {
	r, err := q.GetDelegationAuthorizationOfStore(ctx, storeID.UUID())
	if errors.Is(err, pgx.ErrNoRows) {
		return model.DelegationAuthorization{}, false, nil
	}
	if err != nil {
		return model.DelegationAuthorization{}, false, fmt.Errorf("delegation：讀取代行授權：%w", err)
	}
	admins, err := m.authorizationAdmins(ctx, []store.DelegationSellerDelegationAuthorization{r})
	if err != nil {
		return model.DelegationAuthorization{}, false, err
	}
	return toDelegationAuthorization(r, admins, now), true, nil
}

func validateAuthorizationChange(in model.DelegationAuthorizationChange) error {
	switch {
	case in.StoreID.IsZero():
		return model.DenyDeveloper(model.DenialInvalidCommand, "storeId is invalid")
	case !in.Source.Valid():
		return model.DenyDeveloper(model.DenialInvalidCommand, "source is not an allowed value")
	}
	if n := utf8.RuneCountInString(in.SourceReference); n < 4 || n > 200 {
		return model.Deny(model.DenialInvalidCommand, text.DelegationAdminSourceReferenceLength())
	}
	if !strings.ContainsAny(in.SourceReference, "0123456789") {
		return model.Deny(model.DenialInvalidCommand, text.DelegationAdminSourceReferenceDigit())
	}
	if n := utf8.RuneCountInString(in.OperationReason); n < 1 || n > 200 {
		return model.Deny(model.DenialInvalidCommand, text.DelegationAdminOperationReasonLength())
	}
	if err := model.ValidateCapabilities("grantedCapabilities", in.Capabilities); err != nil {
		return err
	}
	if slices.Contains(in.Capabilities, model.CapabilityOrdersRefund) && !in.Source.SellerConsented() {
		return model.Deny(model.DenialInvalidCommand, text.DelegationAdminAuthorizationConsentRequired())
	}
	return nil
}

func (m *Module) GrantDelegationAuthorization(ctx context.Context, in model.DelegationAuthorizationChange) (model.GrantedAuthorization, error) {
	admin, err := m.governingAdmin(ctx, in.AdminID)
	if err != nil {
		return model.GrantedAuthorization{}, err
	}
	if err := validateAuthorizationChange(in); err != nil {
		return model.GrantedAuthorization{}, err
	}
	now := m.d.Now()
	if in.EffectiveUntil != nil && !in.EffectiveUntil.After(now) {
		return model.GrantedAuthorization{}, model.Deny(model.DenialInvalidCommand, text.DelegationAdminEffectiveUntilPast())
	}
	st, err := m.d.StoreState(ctx, in.StoreID)
	switch {
	case err != nil:
		return model.GrantedAuthorization{}, err
	case !st.Found:
		return model.GrantedAuthorization{}, model.Deny(model.DenialStoreNotDelegable, text.DelegationAdminStoreGone())
	case st.Closed:
		return model.GrantedAuthorization{}, model.Deny(model.DenialStoreClosed, st.UnavailableText)
	}

	var out model.GrantedAuthorization
	err = m.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := m.q(ctx)
		before, found, err := lockAuthorization(ctx, q, in.StoreID)
		if err != nil {
			return err
		}
		id := ids.New[ids.DelegationAuthorizationID](m.d.NewID)
		granted, err := q.GrantDelegationAuthorization(ctx, store.GrantDelegationAuthorizationParams{
			ID: id, TargetStoreID: in.StoreID.UUID(), Source: string(in.Source), SourceReference: in.SourceReference,
			GrantedCapabilities: model.FromCapabilities(in.Capabilities), Now: now, EffectiveUntil: in.EffectiveUntil,
			ApprovedByAdminID: in.AdminID,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return model.Deny(model.DenialAuthorizationAlreadyActive, text.DelegationAdminAuthorizationActive())
		}
		if err != nil {
			return fmt.Errorf("delegation：開通代行授權：%w", err)
		}
		outcome, action := model.GrantReinstated, model.AuthorizationReinstate
		if granted.ID == id {
			outcome, action = model.GrantCreated, model.AuthorizationGrant
		}
		out.Outcome = outcome
		if err := m.writeAuthorizationAudit(ctx, q, authorizationAudit{
			action: action, admin: admin, row: granted, before: before, found: found,
			reason: in.OperationReason, requestID: in.RequestID, correlationID: in.CorrelationID,
		}, now); err != nil {
			return err
		}
		out.Authorization, _, err = m.authorizationOfStore(ctx, q, in.StoreID, now)
		return err
	})
	return out, err
}

func (m *Module) UpdateDelegationAuthorization(ctx context.Context, in model.DelegationAuthorizationChange) (model.DelegationAuthorization, error) {
	admin, err := m.governingAdmin(ctx, in.AdminID)
	if err != nil {
		return model.DelegationAuthorization{}, err
	}
	if err := validateAuthorizationChange(in); err != nil {
		return model.DelegationAuthorization{}, err
	}
	now := m.d.Now()
	var out model.DelegationAuthorization
	err = m.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := m.q(ctx)
		before, found, err := lockAuthorization(ctx, q, in.StoreID)
		switch {
		case err != nil:
			return err
		case !found:
			return model.Deny(model.DenialAuthorizationNotFound, text.DelegationAdminAuthorizationNotFound())
		case before.RevokedAt != nil:
			return model.Deny(model.DenialAuthorizationRevoked, text.DelegationAdminAuthorizationRevoked())
		case in.EffectiveUntil != nil && !in.EffectiveUntil.After(before.EffectiveFrom):
			return model.Deny(model.DenialInvalidCommand, text.DelegationAdminEffectiveUntilBeforeStart())
		}
		updated, err := q.UpdateDelegationAuthorization(ctx, store.UpdateDelegationAuthorizationParams{
			Source: string(in.Source), SourceReference: in.SourceReference, GrantedCapabilities: model.FromCapabilities(in.Capabilities),
			EffectiveUntil: in.EffectiveUntil, Now: now, TargetStoreID: in.StoreID.UUID(),
		})
		if err != nil {
			return fmt.Errorf("delegation：調整代行授權：%w", err)
		}
		if err := m.writeAuthorizationAudit(ctx, q, authorizationAudit{
			action: model.AuthorizationUpdate, admin: admin, row: updated, before: before, found: true,
			reason: in.OperationReason, requestID: in.RequestID, correlationID: in.CorrelationID,
		}, now); err != nil {
			return err
		}
		out, _, err = m.authorizationOfStore(ctx, q, in.StoreID, now)
		return err
	})
	return out, err
}

func (m *Module) RevokeDelegationAuthorization(ctx context.Context, in model.DelegationAuthorizationRevocation) (model.RevokedAuthorization, error) {
	admin, err := m.governingAdmin(ctx, in.AdminID)
	if err != nil {
		return model.RevokedAuthorization{}, err
	}
	if in.StoreID.IsZero() {
		return model.RevokedAuthorization{}, model.DenyDeveloper(model.DenialInvalidCommand, "storeId is invalid")
	}
	if n := utf8.RuneCountInString(in.Reason); n < 1 || n > 200 {
		return model.RevokedAuthorization{}, model.Deny(model.DenialInvalidCommand, text.DelegationAdminAuthorizationRevokeReasonLength())
	}
	now := m.d.Now()
	var out model.RevokedAuthorization
	err = m.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := m.q(ctx)
		if err := m.d.CancelSchedulesOfStore(ctx, in.StoreID); err != nil {
			return err
		}
		before, found, err := lockAuthorization(ctx, q, in.StoreID)
		if err != nil {
			return err
		}
		if !found {
			return model.Deny(model.DenialAuthorizationNotFound, text.DelegationAdminAuthorizationNotFound())
		}
		revoked, err := q.RevokeDelegationAuthorization(ctx, store.RevokeDelegationAuthorizationParams{
			Now: now, RevokedByAdminID: in.AdminID.UUID(), RevokeReason: in.Reason, TargetStoreID: in.StoreID.UUID(),
		})
		if errors.Is(err, pgx.ErrNoRows) {
			out = model.RevokedAuthorization{AlreadyRevoked: true, RevokedSessions: []ids.DelegationSessionID{}}
			out.Authorization, _, err = m.authorizationOfStore(ctx, q, in.StoreID, now)
			return err
		}
		if err != nil {
			return fmt.Errorf("delegation：撤回代行授權：%w", err)
		}
		sessions, err := m.d.Session.RevokeActiveOfStore(ctx, model.RevokeStoreSessionsInput{StoreID: in.StoreID, AdminID: in.AdminID, Now: now})
		if err != nil {
			return fmt.Errorf("delegation：撤銷店家的代行：%w", err)
		}
		if err := m.writeAuthorizationAudit(ctx, q, authorizationAudit{
			action: model.AuthorizationRevoke, admin: admin, row: revoked, before: before, found: true,
			reason: in.Reason, requestID: in.RequestID, correlationID: in.CorrelationID,
		}, now); err != nil {
			return err
		}
		out = model.RevokedAuthorization{RevokedSessions: append([]ids.DelegationSessionID{}, sessions...)}
		out.Authorization, _, err = m.authorizationOfStore(ctx, q, in.StoreID, now)
		return err
	})
	return out, err
}

func (m *Module) DelegationAuthorizationHistory(ctx context.Context, in model.DelegationAuthorizationHistoryInput) (model.AuthorizationHistoryPage, error) {
	adminID, storeID, p := in.AdminID, in.StoreID, in.Paging
	q := m.q(ctx)
	if _, err := m.governingAdmin(ctx, adminID); err != nil {
		return model.AuthorizationHistoryPage{}, err
	}
	if storeID.IsZero() {
		return model.AuthorizationHistoryPage{}, model.DenyDeveloper(model.DenialInvalidCommand, "storeId is invalid")
	}
	p, err := p.Normalize()
	if err != nil {
		return model.AuthorizationHistoryPage{}, err
	}
	if _, ok, err := m.authorizationOfStore(ctx, q, storeID, m.d.Now()); err != nil {
		return model.AuthorizationHistoryPage{}, err
	} else if !ok {
		return model.AuthorizationHistoryPage{}, model.Deny(model.DenialAuthorizationNotFound, text.DelegationAdminAuthorizationNotFound())
	}
	rows, err := q.ListDelegationAuthorizationAuditLogs(ctx, store.ListDelegationAuthorizationAuditLogsParams{
		TargetStoreID: storeID, AfterCreatedAt: afterTime(p.After), AfterID: afterUUID(p.After),
		RowLimit: p.Limit(),
	})
	if err != nil {
		return model.AuthorizationHistoryPage{}, fmt.Errorf("delegation：列出治理歷史：%w", err)
	}
	rows, next := model.TrimPage(rows, p, func(r store.DelegationDelegationAuthorizationAuditLog) model.PageKey {
		return model.PageKey{CreatedAt: r.CreatedAt, ID: r.ID.String()}
	})
	total, err := q.CountDelegationAuthorizationAuditLogs(ctx, storeID)
	if err != nil {
		return model.AuthorizationHistoryPage{}, fmt.Errorf("delegation：計算治理歷史數：%w", err)
	}
	page := model.AuthorizationHistoryPage{Total: total, Paging: p, Next: next, Entries: []model.AuthorizationAuditEntry{}}
	for _, r := range rows {
		page.Entries = append(page.Entries, toAuthorizationAuditEntry(r))
	}
	return page, nil
}

func lockAuthorization(ctx context.Context, q *store.Queries, storeID ids.StoreID) (store.DelegationSellerDelegationAuthorization, bool, error) {
	a, err := q.LockDelegationAuthorizationOfStore(ctx, storeID.UUID())
	if errors.Is(err, pgx.ErrNoRows) {
		return a, false, nil
	}
	if err != nil {
		return a, false, fmt.Errorf("delegation：鎖定代行授權：%w", err)
	}
	return a, true, nil
}

type authorizationAudit struct {
	action        model.AuthorizationAction
	admin         identity.Admin
	row           store.DelegationSellerDelegationAuthorization
	before        store.DelegationSellerDelegationAuthorization
	found         bool
	reason        string
	requestID     string
	correlationID string
}

func (m *Module) writeAuthorizationAudit(ctx context.Context, q *store.Queries, a authorizationAudit, now time.Time) error {
	params := store.InsertDelegationAuthorizationAuditLogParams{
		ID:                  ids.New[ids.DelegationAuditLogID](m.d.NewID),
		AuthorizationID:     a.row.ID,
		TargetStoreID:       a.row.TargetStoreID,
		Action:              string(a.action),
		ActorAdminID:        a.admin.ID,
		ActorDisplayName:    a.admin.Email,
		OperationReason:     a.reason,
		CapabilitiesAfter:   a.row.GrantedCapabilities,
		EffectiveUntilAfter: a.row.EffectiveUntil,
		RequestID:           model.Optional(a.requestID),
		CorrelationID:       model.Optional(a.correlationID),
		Now:                 now,
	}
	if a.found {
		params.CapabilitiesBefore = a.before.GrantedCapabilities
		params.EffectiveUntilBefore = a.before.EffectiveUntil
	}
	if a.action != model.AuthorizationRevoke {
		params.Source, params.SourceReference = &a.row.Source, &a.row.SourceReference
	}
	if _, err := q.InsertDelegationAuthorizationAuditLog(ctx, params); err != nil {
		return fmt.Errorf("delegation：寫入治理歷史：%w", err)
	}
	return nil
}

func afterTime(k *model.PageKey) *time.Time {
	if k == nil {
		return nil
	}
	return &k.CreatedAt
}

func afterUUID(k *model.PageKey) *uuid.UUID {
	if k == nil {
		return nil
	}
	id, err := uuid.Parse(k.ID)
	if err != nil {
		return nil
	}
	return &id
}
