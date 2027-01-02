package session

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/platform/adminperm"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type authorityIn struct {
	AdminID            ids.AdminID
	StoreID            ids.StoreID
	Now                time.Time
	Permission         bool
	MissingAdminDenies bool
	Capability         model.Capability
}

type authorityState struct {
	Admin      identity.Admin
	Store      model.StoreState
	StoreFound bool
	Auth       store.DelegationSellerDelegationAuthorization
	Granted    []model.Capability
	HasAuth    bool
	Denial     model.DelegationDenial
	Label      uitext.Message
}

func (s authorityState) holds() bool { return s.Denial == 0 }

func (s *authorityState) deny(d model.DelegationDenial) {
	s.Denial, s.Label = d, model.DeniedLabel(d)
}

func (m *Module) checkAuthority(ctx context.Context, q *store.Queries, in authorityIn) (authorityState, error) {
	var s authorityState
	admin, err := m.d.Identity.Admin(ctx, in.AdminID)
	switch {
	case err == nil:
		s.Admin = admin
	case in.MissingAdminDenies && apperr.KindOf(err) == apperr.KindNotFound:
		s.deny(model.DenialAdminNotAllowlisted)
		return s, nil
	default:
		return s, fmt.Errorf("delegation：讀取管理員 %s：%w", in.AdminID, err)
	}
	if in.Permission {
		allowed, err := m.d.Identity.AdminAllowsNow(ctx, in.AdminID, adminperm.DelegationSessionsCreate)
		if err != nil {
			return s, fmt.Errorf("delegation：檢查管理員的權限：%w", err)
		}
		if !allowed {
			s.deny(model.DenialAdminNotAllowlisted)
			return s, nil
		}
	}
	st, err := m.d.StoreState(ctx, in.StoreID)
	switch {
	case err != nil:
		return s, err
	case !st.Found:
		s.deny(model.DenialStoreNotDelegable)
		return s, nil
	}
	s.Store, s.StoreFound = st, true

	auth, err := q.GetDelegationAuthorizationOfStore(ctx, in.StoreID.UUID())
	s.HasAuth = err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return s, fmt.Errorf("delegation：讀取代行授權：%w", err)
	}
	s.Auth = auth
	if s.HasAuth {
		if s.Granted, err = m.roleAllowed(ctx, in.AdminID, model.ToCapabilities(auth.GrantedCapabilities)); err != nil {
			return s, err
		}
	}
	if !st.Operable {
		if st.UnavailableText.String() == "" {
			return s, fmt.Errorf("delegation：店家 %s 不可營運但 seller 沒有給原因", in.StoreID)
		}
		d := model.DenialStoreNotOperable
		if st.Closed {
			d = model.DenialStoreClosed
		}
		s.Denial, s.Label = d, st.UnavailableText
		return s, nil
	}
	switch {
	case !s.HasAuth:
		s.deny(model.DenialAuthorizationNotFound)
	case !model.IsAuthorizationEffective(auth.RevokedAt, auth.EffectiveFrom, auth.EffectiveUntil, in.Now):
		s.deny(model.DenialAuthorizationRevoked)
	case in.Capability != "" && !slices.Contains(s.Granted, in.Capability):
		s.deny(model.DenialCapabilityDenied)
	}
	return s, nil
}

func (m *Module) SessionAuthority(ctx context.Context, sessionID ids.DelegationSessionID, storeID ids.StoreID) (ok bool, reason string, err error) {
	q := m.q(ctx)
	row, err := q.GetDelegationSession(ctx, sessionID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, "找不到代行工作階段", nil
	}
	if err != nil {
		return false, "", fmt.Errorf("delegation：讀取代行：%w", err)
	}
	if model.DelegationStatus(row.Status) == model.DelegationRevoked || row.RevokedAt != nil {
		return false, "代行工作階段已被撤銷", nil
	}
	if row.TargetStoreID != storeID {
		return false, "排程的店家不是代行工作階段的店家", nil
	}
	st, err := m.checkAuthority(ctx, q, authorityIn{
		AdminID: row.ActorAdminID, StoreID: row.TargetStoreID, Now: m.d.Now(),
		Permission: true, MissingAdminDenies: true, Capability: model.CapabilityPostsPublish,
	})
	if err != nil {
		return false, "", err
	}
	return st.holds(), st.Label.String(), nil
}
