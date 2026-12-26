package model

import (
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
)

type PostPublished struct {
	EventID     uuid.UUID
	OccurredAt  time.Time
	PostID      uuid.UUID
	StoreID     int64
	Preview     string
	Version     int64
	Origin      PostOrigin
	ScheduleID  uuid.UUID
	ScheduledBy ScheduledBy

	Actor *delegatedactor.Actor
}

type PostScheduleCanceled struct {
	EventID    uuid.UUID
	OccurredAt time.Time
	ScheduleID uuid.UUID
	PostID     uuid.UUID
	Reason     CancelReason
}

type CommentCreated struct {
	EventID    uuid.UUID
	OccurredAt time.Time
	CommentID  uuid.UUID
	PostID     uuid.UUID
	StoreID    int64
	Actor      Actor
	Preview    string
}

type CommentReplied struct {
	EventID      uuid.UUID
	OccurredAt   time.Time
	CommentID    uuid.UUID
	PostID       uuid.UUID
	StoreID      int64
	ParentID     uuid.UUID
	ReplyToID    uuid.UUID
	Actor        Actor
	ReplyToActor Actor
	Preview      string
}

type PostLiked struct {
	EventID    uuid.UUID
	OccurredAt time.Time
	PostID     uuid.UUID
	StoreID    int64
	BuyerID    int64
}

type CommentLiked struct {
	EventID    uuid.UUID
	OccurredAt time.Time
	CommentID  uuid.UUID
	PostID     uuid.UUID
	StoreID    int64
	Actor      Actor
	Author     Actor
}

type PostWritten struct {
	EventID    uuid.UUID
	OccurredAt time.Time
	PostID     uuid.UUID
	StoreID    int64
	Preview    string
	Version    int64
	Actor      *delegatedactor.Actor
}

type PostCreated struct{ PostWritten }

type PostUpdated struct{ PostWritten }

type PostUnpublished struct{ PostWritten }

type PostScheduled struct {
	PostWritten
	ScheduleID  uuid.UUID
	PublishAt   time.Time
	ScheduledBy ScheduledBy
}

type PostUnscheduled struct{ PostWritten }

type PostUnscheduleRepeated struct{ PostWritten }

type PostDeleted struct{ PostWritten }

type PostPublishRepeated struct{ PostWritten }

type PostUnpublishRepeated struct{ PostWritten }

type ContentHidden struct {
	EventID    uuid.UUID
	OccurredAt time.Time
	SanctionID uuid.UUID
	Target     Target
	Author     Actor
	Category   policy.Category
	SourceRef  string
	AppealPath policy.AppealPath
}

type ContentRestored struct {
	EventID    uuid.UUID
	OccurredAt time.Time
	SanctionID uuid.UUID
	Target     Target
	Author     Actor
	Category   policy.Category
	SourceRef  string
	AppealPath policy.AppealPath
}

type BuyerWarned struct {
	EventID    uuid.UUID
	OccurredAt time.Time
	SanctionID uuid.UUID
	BuyerID    int64
	Category   policy.Category
	SourceRef  string
	AppealPath policy.AppealPath
}

type PostContentChanged struct{ PostID uuid.UUID }

const ContentSubscriber = "moderation.post_content"
