package model

import (
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type AuditLogFilter struct {
	SessionID    *ids.DelegationSessionID
	AdminID      *ids.AdminID
	StoreID      *ids.StoreID
	Action       AuditAction
	ResourceType AuditResourceType
	Result       AuditResult
	From         *time.Time
	To           *time.Time
}

type AuditLogPage struct {
	Logs   []AuditLog
	Total  int64
	Paging DelegationPaging[ids.AdminAuditLogID]
	Next   *PageKey[ids.AdminAuditLogID]
}

func ValidateRange(from, to *time.Time) error {
	if from != nil && to != nil && from.After(*to) {
		return Deny(DenialInvalidCommand, text.DelegationAdminDateRangeInvalid())
	}
	return nil
}

type ActionCount struct {
	Action         AuditAction
	SucceededCount int64
}

type DelegationSummary struct {
	Session DelegationSession

	Duration time.Duration

	OperationCount     int64
	RiskOperationCount int64

	FailedOperationCount int64
	ActionCounts         []ActionCount

	AuditRetentionDays int
	RecordsExpired     bool
}

type DelegationSessionFilter struct {
	AdminID     *ids.AdminID
	StoreID     *ids.StoreID
	DisplayCode string

	From *time.Time
	To   *time.Time
}

type DelegationSessionPage struct {
	Sessions []DelegationSession
	Total    int64
	Paging   DelegationPaging[ids.DelegationSessionID]
	Next     *PageKey[ids.DelegationSessionID]
}
