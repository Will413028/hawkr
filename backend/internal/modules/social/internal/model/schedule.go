package model

import (
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

const (
	MinScheduleLead = 5 * time.Minute
	MaxScheduleLead = 90 * 24 * time.Hour
)

const ScheduleExpiry = 24 * time.Hour

const MaxScheduledByRefRunes = 200

type ScheduleKind string

const (
	ScheduleByOwner ScheduleKind = "OWNER"

	ScheduleByDelegation ScheduleKind = "DELEGATION"
)

func ScheduleKindValues() []ScheduleKind {
	return []ScheduleKind{ScheduleByOwner, ScheduleByDelegation}
}

type ScheduleState string

const (
	SchedulePending   ScheduleState = "PENDING"
	SchedulePublished ScheduleState = "PUBLISHED"
	ScheduleCanceled  ScheduleState = "CANCELED"
)

func ScheduleStateValues() []ScheduleState {
	return []ScheduleState{SchedulePending, SchedulePublished, ScheduleCanceled}
}

type CancelReason string

const (
	CancelAuthorityLost CancelReason = "AUTHORITY_LOST"
	CancelDeleted       CancelReason = "DELETED"
	CancelTakenDown     CancelReason = "TAKEN_DOWN"
	CancelReplaced      CancelReason = "REPLACED"
	CancelOwnerCanceled CancelReason = "OWNER_CANCELED"

	CancelDelegationCanceled CancelReason = "DELEGATION_CANCELED"

	CancelNotPublishable CancelReason = "NOT_PUBLISHABLE"

	CancelRetryExhausted CancelReason = "RETRY_EXHAUSTED"

	CancelExpired CancelReason = "EXPIRED"
)

func CancelReasonValues() []CancelReason {
	return []CancelReason{CancelAuthorityLost, CancelDeleted, CancelTakenDown, CancelReplaced, CancelOwnerCanceled, CancelDelegationCanceled, CancelNotPublishable, CancelRetryExhausted, CancelExpired}
}

type ScheduledBy struct {
	Kind ScheduleKind
	Ref  string
}

type Schedule struct {
	ID           uuid.UUID
	PostID       uuid.UUID
	StoreID      ids.StoreID
	PublishAt    time.Time
	By           ScheduledBy
	State        ScheduleState
	CancelReason CancelReason
	CreatedAt    time.Time
	ResolvedAt   *time.Time
}

type ScheduledPost struct {
	Schedule    Schedule
	PostVersion int64
	Post        Post
}

type SchedulePostInput struct {
	PostID    uuid.UUID
	Version   int64
	PublishAt time.Time
	By        ScheduledBy
}

type PostOrigin string

const (
	OriginDirect PostOrigin = "DIRECT"

	OriginScheduled PostOrigin = "SCHEDULED"
)
