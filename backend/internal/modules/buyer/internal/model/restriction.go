package model

import (
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
)

const ReleaseReasonAccountDeleted = "ACCOUNT_DELETED"

const MaxSourceRefRunes = 200

type RestrictInput struct {
	BuyerID int64

	Category policy.Category

	Reason string

	SourceRef string
}

type Restriction struct {
	ID       uuid.UUID
	BuyerID  int64
	Category policy.Category
	Reason   string

	SourceRef    string
	RestrictedAt time.Time

	ReleasedAt    *time.Time
	ReleaseReason string
}

type BuyerRestricted struct {
	EventID       uuid.UUID
	OccurredAt    time.Time
	BuyerID       int64
	AccountID     int64
	RestrictionID uuid.UUID
	Category      policy.Category
}

type BuyerRestrictionLifted struct {
	EventID       uuid.UUID
	OccurredAt    time.Time
	BuyerID       int64
	AccountID     int64
	RestrictionID uuid.UUID
	Category      policy.Category
}

func RestrictedError() error {
	return apperr.DeveloperOnly(apperr.KindPermissionDenied, "the buyer identity is restricted and cannot perform this action").WithReason(apperr.ReasonBuyerRestricted)
}
