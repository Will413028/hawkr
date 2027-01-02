package model

import (
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type DelegationTarget struct {
	StoreID         ids.StoreID
	SellerAccountID ids.AccountID
	StoreName       string
}

type DelegationActor struct {
	AdminID     ids.AdminID
	DisplayName string
}

type DelegationSession struct {
	ID            ids.DelegationSessionID
	DisplayCode   string
	Actor         DelegationActor
	Target        DelegationTarget
	Reason        DelegationReason
	CaseReference string
	Capabilities  []Capability
	IssuedAt      time.Time

	ExpiresAt time.Time
	EndedAt   *time.Time

	Status DelegationStatus

	Revision         int32
	RevokedAt        *time.Time
	RevokedByAdminID *ids.AdminID

	RevokedByDisplayName *string
	RevokeReason         *string

	EndReason EndReason
}

type DelegationPreflightInput struct {
	AdminID ids.AdminID
	StoreID ids.StoreID
}

type DelegationPreflight struct {
	Allowed bool

	Denial      DelegationDenial
	DeniedLabel uitext.Message

	Target        DelegationTarget
	TargetKnown   bool
	Actor         DelegationActor
	ReasonOptions []DelegationReasonOption
	Capabilities  []Capability
	TTL           time.Duration
	IdleTimeout   time.Duration
}

type StartDelegationInput struct {
	AdminID ids.AdminID

	AdminDisplayName string
	StoreID          ids.StoreID
	Reason           DelegationReason
	CaseReference    string
	Capabilities     []Capability
	TTLSeconds       int32

	RequestID     string
	CorrelationID string
	UserAgent     string
}

type StartedDelegation struct {
	Session DelegationSession
}

type RevokeDelegationInput struct {
	SessionID ids.DelegationSessionID

	AdminID ids.AdminID

	Reason string
}

type RevokeStoreSessionsInput struct {
	StoreID ids.StoreID
	AdminID ids.AdminID
	Now     time.Time
}

type AuditSessionInput struct {
	ID  ids.DelegationSessionID
	Now time.Time
}

type EndReason string

const (
	EndedByOperator          EndReason = "ENDED_BY_OPERATOR"
	OperatorSignedOut        EndReason = "OPERATOR_SIGNED_OUT"
	StoreUnavailable         EndReason = "STORE_UNAVAILABLE"
	EndRevoked               EndReason = "REVOKED"
	OperatorDeauthorized     EndReason = "OPERATOR_DEAUTHORIZED"
	StoreAuthorizationRevoke EndReason = "STORE_AUTHORIZATION_REVOKED"
	EndExpired               EndReason = "EXPIRED"
	EndIdleExpired           EndReason = "IDLE_EXPIRED"
)

func (r EndReason) Valid() bool {
	switch r {
	case EndedByOperator, OperatorSignedOut, StoreUnavailable, EndRevoked, OperatorDeauthorized, StoreAuthorizationRevoke, EndExpired, EndIdleExpired:
		return true
	}
	return false
}

func (r EndReason) Revokes() bool {
	return r == EndRevoked || r == OperatorDeauthorized || r == StoreAuthorizationRevoke
}

type SessionEnded struct {
	EventID    uuid.UUID
	OccurredAt time.Time

	SessionID       ids.DelegationSessionID
	StoreID         ids.StoreID
	SellerAccountID ids.AccountID
	Reason          DelegationReason
	EndReason       EndReason

	ReadCount   int64
	ChangeCount int64
	RevealCount int64
}

type SellerSession struct {
	ID            ids.DelegationSessionID
	DisplayCode   string
	AdminName     string
	Reason        DelegationReason
	CaseReference string
	Capabilities  []Capability
	IssuedAt      time.Time
	EndedAt       *time.Time
	EndReason     EndReason
	Active        bool
	Revoked       bool
	ReadCount     int64
	ChangeCount   int64
	RevealCount   int64

	RecordsExpired bool
}

type SellerSessionPage struct {
	Sessions []SellerSession
	Next     *PageKey[ids.DelegationSessionID]

	AuditRetentionDays int
}

type SellerAction struct {
	ID           ids.AdminAuditLogID
	Action       AuditAction
	Capability   Capability
	ResourceType AuditResourceType
	ResourceID   string
	ResourceName string
	Result       AuditResult
	OccurredAt   time.Time
}

type SellerActionPage struct {
	Actions []SellerAction
	Next    *PageKey[ids.AdminAuditLogID]
}
