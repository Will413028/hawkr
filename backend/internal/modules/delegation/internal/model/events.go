package model

import (
	"time"
	"uuid"
)

type DelegationOperationCompleted struct {
	AuditLogID            uuid.UUID
	SessionID             int64
	SessionDisplayCode    string
	ActorAdminID          int64
	ActorDisplayName      string
	TargetStoreID         int64
	TargetSellerAccountID int64
	Capability            Capability
	Action                AuditAction

	ActionLabel     string
	RiskLevel       RiskLevel
	ResourceType    AuditResourceType
	ResourceID      *string
	ResourceName    *string
	OperationReason *string
	CaseReference   *string

	CorrelationID string

	OccurredAt time.Time
	NotifiedAt time.Time
}
