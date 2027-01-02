package model

import (
	"errors"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/pdq"
)

var ErrMatchEventNotFound = errors.New("contentmatch: match event not found")

type Registration struct {
	ID               ids.BankEntryID
	MeasureID        ids.MeasureID
	RootMeasureID    ids.MeasureID
	ApplicableKinds  []contentkind.Kind
	ContentKind      contentkind.Kind
	ContentID        uuid.UUID
	OwnerAccountID   ids.AccountID
	LinkedAccountIDs []ids.AccountID
	Fingerprint      pdq.Hash
	Quality          int16
	Title            string
	EndsAt           *time.Time
	CreatedAt        time.Time
	SnapshotID       uuid.UUID
	AssetID          ids.AssetID
}

type Candidate struct {
	ID             ids.BankEntryID
	MeasureID      ids.MeasureID
	RootMeasureID  ids.MeasureID
	ContentKind    contentkind.Kind
	ContentID      uuid.UUID
	OwnerAccountID ids.AccountID
	Fingerprint    pdq.Hash
	Quality        int16
	Title          string
	EndsAt         *time.Time
}

type MatchEventInput struct {
	ContentKind    contentkind.Kind
	ContentID      uuid.UUID
	Identity       string
	OwnerAccountID ids.AccountID
	Entry          Candidate
	PDQDistance    int16
	TitleJaccard   float64
	ContentAssetID ids.AssetID
	CreatedAt      time.Time
}

type MatchEvent struct {
	ID               ids.MatchEventID
	CreatedAt        time.Time
	ContentKind      contentkind.Kind
	ContentID        uuid.UUID
	Identity         string
	OwnerAccountID   ids.AccountID
	BankEntryID      ids.BankEntryID
	EntryMeasureID   ids.MeasureID
	RootMeasureID    ids.MeasureID
	EntryContentKind contentkind.Kind
	EntryContentID   uuid.UUID
	PDQDistance      int16
	TitleJaccard     float64
	ContentAssetID   ids.AssetID
	EntryFingerprint pdq.Hash
}

type Sample struct {
	ID             ids.BankEntryID
	MeasureID      ids.MeasureID
	ContentKind    contentkind.Kind
	ContentID      uuid.UUID
	OwnerAccountID ids.AccountID
	Fingerprint    pdq.Hash
	SnapshotID     uuid.UUID
	AssetID        ids.AssetID
}

type SameImageSamples struct {
	Basis      pdq.Hash
	AccountIDs []ids.AccountID
	Samples    []Sample
}

type Clearance struct {
	ID         ids.ImageClearanceID
	Basis      pdq.Hash
	AccountIDs []ids.AccountID
	AdminID    ids.AdminID
}

type PriorClearance struct {
	Basis     pdq.Hash
	CreatedAt time.Time
}

func ValidContentKind(kind contentkind.Kind) bool {
	return kind == contentkind.Product || kind == contentkind.Post
}

type SampleAlignment struct {
	Retained  []pdq.Hash
	Widened   bool
	Reenabled bool
}

type SampleScope struct {
	AccountIDs []ids.AccountID
	Kinds      []contentkind.Kind
}
