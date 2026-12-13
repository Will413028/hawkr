package model

import (
	"time"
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

	IdempotencyKey string
	RequestID      string
	CorrelationID  string
	UserAgent      string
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
