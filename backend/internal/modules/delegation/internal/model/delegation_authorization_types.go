package model

import (
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type AuthorizationSource string

const (
	AuthorizationContract       AuthorizationSource = "CONTRACT"
	AuthorizationTicket         AuthorizationSource = "TICKET"
	AuthorizationPlatformPolicy AuthorizationSource = "PLATFORM_POLICY"
)

func (s AuthorizationSource) SellerConsented() bool {
	return s == AuthorizationContract || s == AuthorizationTicket
}

func (s AuthorizationSource) Valid() bool {
	return s == AuthorizationContract || s == AuthorizationTicket || s == AuthorizationPlatformPolicy
}

type AuthorizationAction string

const (
	AuthorizationGrant     AuthorizationAction = "GRANT"
	AuthorizationReinstate AuthorizationAction = "REINSTATE"
	AuthorizationUpdate    AuthorizationAction = "UPDATE"
	AuthorizationRevoke    AuthorizationAction = "REVOKE"
)

func (a AuthorizationAction) Label() string {
	switch a {
	case AuthorizationGrant:
		return "開通授權"
	case AuthorizationReinstate:
		return "重新開通授權"
	case AuthorizationUpdate:
		return "調整授權範圍"
	case AuthorizationRevoke:
		return "撤回授權"
	}
	return string(a)
}

type AuthorizationStatusFilter string

const (
	AuthorizationAny         AuthorizationStatusFilter = ""
	AuthorizationEffective   AuthorizationStatusFilter = "effective"
	AuthorizationIneffective AuthorizationStatusFilter = "ineffective"
)

type GrantOutcome string

const (
	GrantCreated    GrantOutcome = "created"
	GrantReinstated GrantOutcome = "reinstated"
)

type DelegationAuthorization struct {
	ID                    ids.DelegationAuthorizationID
	StoreID               ids.StoreID
	Source                AuthorizationSource
	SourceReference       string
	Capabilities          []Capability
	EffectiveFrom         time.Time
	EffectiveUntil        *time.Time
	ApprovedByAdminID     ids.AdminID
	ApprovedByDisplayName string
	ApprovedAt            time.Time
	RevokedAt             *time.Time
	RevokedByAdminID      *ids.AdminID

	RevokedByDisplayName *string
	RevokeReason         *string

	Effective bool
	CreatedAt time.Time
	UpdatedAt time.Time
}

type AuthorizationAuditEntry struct {
	ID              ids.DelegationAuditLogID
	AuthorizationID ids.DelegationAuthorizationID
	StoreID         ids.StoreID
	Action          AuthorizationAction
	ActorAdminID    ids.AdminID

	ActorDisplayName string
	OperationReason  string

	Source          *AuthorizationSource
	SourceReference *string

	CapabilitiesBefore   []Capability
	CapabilitiesAfter    []Capability
	EffectiveUntilBefore *time.Time
	EffectiveUntilAfter  *time.Time
	CreatedAt            time.Time
}

type DelegationAuthorizationFilter struct {
	Status AuthorizationStatusFilter

	StoreID *ids.StoreID
}

type ListDelegationAuthorizationsInput struct {
	AdminID ids.AdminID
	Filter  DelegationAuthorizationFilter
	Paging  DelegationPaging[ids.DelegationAuthorizationID]
}

type DelegationAuthorizationHistoryInput struct {
	AdminID ids.AdminID
	StoreID ids.StoreID
	Paging  DelegationPaging[ids.DelegationAuditLogID]
}

type DelegationAuthorizationPage struct {
	Authorizations []DelegationAuthorization
	Total          int64
	Paging         DelegationPaging[ids.DelegationAuthorizationID]
	Next           *PageKey[ids.DelegationAuthorizationID]
}

type DelegationAuthorizationPanel struct {
	Exists        bool
	Authorization DelegationAuthorization

	ActiveSessions int64
}

type DelegationAuthorizationChange struct {
	AdminID         ids.AdminID
	StoreID         ids.StoreID
	Source          AuthorizationSource
	SourceReference string
	Capabilities    []Capability

	EffectiveUntil *time.Time

	OperationReason string
	RequestID       string
	CorrelationID   string
}

type GrantedAuthorization struct {
	Authorization DelegationAuthorization
	Outcome       GrantOutcome
}

type DelegationAuthorizationRevocation struct {
	AdminID ids.AdminID
	StoreID ids.StoreID

	Reason        string
	RequestID     string
	CorrelationID string
}

type RevokedAuthorization struct {
	Authorization DelegationAuthorization

	AlreadyRevoked bool

	RevokedSessions []ids.DelegationSessionID
}

type AuthorizationHistoryPage struct {
	Entries []AuthorizationAuditEntry
	Total   int64
	Paging  DelegationPaging[ids.DelegationAuditLogID]
	Next    *PageKey[ids.DelegationAuditLogID]
}
