package model

import (
	"errors"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/pdq"
)

var ErrMatchEventNotFound = errors.New("contentmatch: match event not found")

type Registration struct {
	ID               uuid.UUID
	MeasureID        uuid.UUID
	RootMeasureID    uuid.UUID
	ApplicableKinds  []contentkind.Kind
	ContentKind      contentkind.Kind
	ContentID        uuid.UUID
	OwnerAccountID   int64
	LinkedAccountIDs []int64
	Fingerprint      pdq.Hash
	Quality          int16
	Title            string
	EndsAt           *time.Time
	CreatedAt        time.Time
	SnapshotID       uuid.UUID
	AssetID          uuid.UUID
}

type Candidate struct {
	ID             uuid.UUID
	MeasureID      uuid.UUID
	RootMeasureID  uuid.UUID
	ContentKind    contentkind.Kind
	ContentID      uuid.UUID
	OwnerAccountID int64
	Fingerprint    pdq.Hash
	Quality        int16
	Title          string
	EndsAt         *time.Time
}

type MatchEventInput struct {
	ContentKind    contentkind.Kind
	ContentID      uuid.UUID
	Identity       string
	OwnerAccountID int64
	Entry          Candidate
	PDQDistance    int16
	TitleJaccard   float64
	ContentAssetID uuid.UUID
	CreatedAt      time.Time
}

type MatchEvent struct {
	ID               uuid.UUID
	CreatedAt        time.Time
	ContentKind      contentkind.Kind
	ContentID        uuid.UUID
	Identity         string
	OwnerAccountID   int64
	BankEntryID      uuid.UUID
	EntryMeasureID   uuid.UUID
	RootMeasureID    uuid.UUID
	EntryContentKind contentkind.Kind
	EntryContentID   uuid.UUID
	PDQDistance      int16
	TitleJaccard     float64
	ContentAssetID   uuid.UUID
}

func ValidContentKind(kind contentkind.Kind) bool {
	return kind == contentkind.Product || kind == contentkind.Post
}

type SampleAlignment struct {
	Retained []pdq.Hash
	Widened  bool
}

type SampleScope struct {
	AccountIDs []int64
	Kinds      []contentkind.Kind
}
