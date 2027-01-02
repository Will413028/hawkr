package buyermeasure

import (
	"slices"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
)

type Kind string

const (
	Warning     Kind = "WARNING"
	Restriction Kind = "BUYER_RESTRICTION"
	Suspension  Kind = "ACCOUNT_SUSPENSION"
	Takedown    Kind = "CONTENT_TAKEDOWN"
)

func KindValues() []Kind { return []Kind{Warning, Restriction, Suspension} }

func (k Kind) HasPeriod() bool { return k == Restriction || k == Suspension }

func (k Kind) recordOnly() bool { return k == Warning || k == Takedown }

func (k Kind) creatable(content *sanction.TakedownContent, caseID *ids.CaseID) bool {
	if k == Takedown {
		return content != nil && caseID != nil
	}
	return content == nil && slices.Contains(KindValues(), k)
}

type Period struct {
	EndsAt      *time.Time
	UntilLifted bool
}

type CreateInput struct {
	Actor     adminaudit.Actor
	RequestID *uuid.UUID
	BuyerID   ids.BuyerID
	Kind      Kind
	Category  policy.Category
	Severity  string
	Statement string
	Period    Period
	CaseID    *ids.CaseID
	Content   *sanction.TakedownContent
}

type UpdateInput struct {
	Actor           adminaudit.Actor
	MeasureID       ids.MeasureID
	ExpectedVersion int64
	Period          Period
}

type RevokeInput struct {
	Actor           adminaudit.Actor
	MeasureID       ids.MeasureID
	ExpectedVersion int64
	Reason          sanction.RevokeReason
}

type Measure struct {
	ID        ids.MeasureID
	BuyerID   ids.BuyerID
	AccountID ids.AccountID
	Kind      Kind
	Category  policy.Category
	Statement string
	Status    sanction.MeasureStatus
	Version   int64
	StartsAt  time.Time
	EndsAt    *time.Time
	RevokedAt *time.Time
}

type CreateResult struct {
	Measure  Measure
	Replayed bool
}

type EndCause string

const (
	EndRevoked        EndCause = "REVOKED"
	EndExpired        EndCause = "EXPIRED"
	EndAccountDeleted EndCause = "ACCOUNT_DELETED"
)

type BuyerMeasureCreated struct {
	EventID        uuid.UUID
	OccurredAt     time.Time
	MeasureID      ids.MeasureID
	BuyerID        ids.BuyerID
	AccountID      ids.AccountID
	Kind           Kind
	Category       policy.Category
	EndsAt         *time.Time
	OtherActive    bool
	AppealDeadline *time.Time
	ContentKind    contentkind.Kind
}

type BuyerMeasureRevised struct {
	EventID        uuid.UUID
	OccurredAt     time.Time
	MeasureID      ids.MeasureID
	BuyerID        ids.BuyerID
	AccountID      ids.AccountID
	Kind           Kind
	Revision       int32
	EndsAt         *time.Time
	OtherActive    bool
	AppealDeadline *time.Time
}

type BuyerMeasureEnded struct {
	EventID        uuid.UUID
	OccurredAt     time.Time
	MeasureID      ids.MeasureID
	BuyerID        ids.BuyerID
	AccountID      ids.AccountID
	Kind           Kind
	Cause          EndCause
	Reason         sanction.RevokeReason
	OtherActive    bool
	AppealDeadline *time.Time
	ContentKind    contentkind.Kind
}

type EnforcementAppealDecided struct {
	EventID       uuid.UUID
	OccurredAt    time.Time
	RequestID     ids.MeasureRequestID
	EnforcementID ids.MeasureID
	BuyerID       ids.BuyerID
	AccountID     ids.AccountID
	Kind          EnforcementKind
	Outcome       sanction.RequestState
	OtherActive   bool
}
