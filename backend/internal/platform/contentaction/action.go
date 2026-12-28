package contentaction

import (
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
)

type Takedown struct {
	MeasureID            uuid.UUID
	DerivedFromMeasureID *uuid.UUID
	StoreID, BuyerID     int64
	AccountID            int64
	PrimaryCategory      policy.Category
	OccurredAt           time.Time
	EndsAt               *time.Time
	Contents             []contentkind.ContentRef
	EvidenceSnapshots    map[contentkind.ContentRef]contentkind.EvidenceSnapshotRef
}

type Release struct {
	MeasureID         uuid.UUID
	Contents          []contentkind.ContentRef
	EvidenceSnapshots map[contentkind.ContentRef]contentkind.EvidenceSnapshotRef
}

type ReviewOpening struct {
	ReviewID          uuid.UUID
	StoreID           int64
	Content           contentkind.ContentRef
	EvidenceSnapshots map[contentkind.ContentRef]contentkind.EvidenceSnapshotRef
}

type ReviewClosing struct {
	ReviewID       uuid.UUID
	StoreID        int64
	Content        contentkind.ContentRef
	ContentAllowed bool
	EvidenceRef    *contentkind.EvidenceSnapshotRef
}

type OrderCapture struct {
	OrderID    uuid.UUID
	AccountID  int64
	StoreID    *int64
	ProductIDs []uuid.UUID
	HoldUntil  time.Time
}

type OrderHold struct {
	OrderID    uuid.UUID
	HoldUntil  time.Time
	ProductIDs []uuid.UUID
}
