package model

import (
	"time"
	"uuid"
)

type DelegationTarget struct {
	StoreID         int64
	SellerAccountID int64
	StoreName       string
}

type DelegationActor struct {
	AdminID     int64
	DisplayName string
}

type DelegationSession struct {
	ID            int64
	DisplayCode   string
	Actor         DelegationActor
	Target        DelegationTarget
	Reason        DelegationReason
	ReasonLabel   string
	CaseReference string
	Capabilities  []Capability
	IssuedAt      time.Time

	ExpiresAt time.Time
	EndedAt   *time.Time

	Status DelegationStatus

	Revision         int32
	RevokedAt        *time.Time
	RevokedByAdminID *int64

	RevokedByDisplayName *string
	RevokeReason         *string

	EndReason EndReason
}

type DelegationPreflightInput struct {
	AdminID int64
	StoreID int64
}

type DelegationPreflight struct {
	Allowed bool

	Denial      DelegationDenial
	DeniedLabel string

	Target                DelegationTarget
	TargetKnown           bool
	Actor                 DelegationActor
	ReasonOptions         []DelegationReasonOption
	Capabilities          []Capability
	TTL                   time.Duration
	IdleTimeout           time.Duration
	CaseReferenceRequired bool
}

type StartDelegationInput struct {
	AdminID int64

	AdminDisplayName string
	StoreID          int64
	Reason           DelegationReason
	CaseReference    string
	Capabilities     []Capability
	TTLSeconds       int32

	RequestID     string
	CorrelationID string
	UserAgent     string
}

type StartedDelegation struct {
	HandoffCode string
	Session     DelegationSession
}

type RedeemedDelegation struct {
	Credential string
	Session    DelegationSession
}

type AdminEligibilityChange struct {
	AdminID         int64
	OperatorAdminID int64
	Enabled         bool
}

type RevokeDelegationInput struct {
	SessionID int64

	AdminID int64

	Reason string
}

type RevokeStoreSessionsInput struct {
	StoreID int64
	AdminID int64
	Now     time.Time
}

type AuditSessionInput struct {
	ID     int64
	Origin AuditOrigin
	Now    time.Time
}

type IssueHandoffInput struct {
	SessionID int64
	AdminID   int64
}

type IssuedHandoff struct {
	HandoffCode string
	Session     DelegationSession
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

	SessionID       int64
	StoreID         int64
	SellerAccountID int64
	Reason          DelegationReason
	EndReason       EndReason

	ReadCount   int64
	ChangeCount int64
	RevealCount int64
}

type SellerSession struct {
	ID            int64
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
}

type SellerSessionPage struct {
	Sessions []SellerSession
	Next     *PageKey
}

type SellerAction struct {
	ID           uuid.UUID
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
	Next    *PageKey
}
