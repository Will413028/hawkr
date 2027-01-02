package sanction

import (
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type CorrectionReason string

const (
	CorrectionNoViolation CorrectionReason = "NO_VIOLATION"
	CorrectionWrongSample CorrectionReason = "WRONG_SAMPLE"
)

func CorrectionReasonValues() []CorrectionReason {
	return []CorrectionReason{CorrectionNoViolation, CorrectionWrongSample}
}

type CorrectionEntry string

const (
	CorrectionReviewRelease  CorrectionEntry = "REVIEW_RELEASE"
	CorrectionAppealAccepted CorrectionEntry = "APPEAL_ACCEPTED"
	CorrectionRevoke         CorrectionEntry = "REVOKE"
)

func CorrectionEntryValues() []CorrectionEntry {
	return []CorrectionEntry{CorrectionReviewRelease, CorrectionAppealAccepted, CorrectionRevoke}
}

type CorrectionInput struct {
	Reason        CorrectionReason
	SeenSampleIDs []uuid.UUID
}

type SameImageSubject struct {
	MeasureID uuid.UUID
	ReviewID  uuid.UUID
}

type SameImageSample struct {
	SampleID        uuid.UUID
	SourceMeasureID uuid.UUID
	StoreID         ids.StoreID
	StoreName       string
	Snapshot        contentkind.EvidenceSnapshotRef
	OriginalAssetID ids.AssetID
	SecureAssetID   ids.AssetID

	SourceNeedsManualReview bool
}

type SampleCorrection struct {
	ID                   uuid.UUID
	Entry                CorrectionEntry
	Reason               CorrectionReason
	DisabledSampleIDs    []uuid.UUID
	ReactivatableSamples int
	AdminID              ids.AdminID
	CreatedAt            time.Time
	ReactivatedByAdminID *ids.AdminID
	ReactivatedAt        *time.Time
}

func (c SampleCorrection) CanReactivate() bool {
	return c.Reason == CorrectionWrongSample && c.ReactivatedAt == nil
}

type ReactivateSamplesInput struct {
	Action       string
	CorrectionID uuid.UUID
	AdminID      ids.AdminID
}

type CorrectionStats struct {
	LiftedMeasures         int64
	WrongSample            int64
	ImageChoices           int64
	WithoutViolatingImages int64
}

type ContentRematchArgs struct {
	CorrectionID uuid.UUID        `json:"correction_id"`
	AfterKind    contentkind.Kind `json:"after_kind,omitempty"`
	AfterID      uuid.UUID        `json:"after_id,omitzero"`
}

func (ContentRematchArgs) Kind() string { return "moderation.rematch_content" }

type ContentReassessArgs struct {
	CorrectionID uuid.UUID        `json:"correction_id"`
	ContentKind  contentkind.Kind `json:"content_kind"`
	ContentID    uuid.UUID        `json:"content_id"`
}

func (ContentReassessArgs) Kind() string { return "moderation.reassess_content" }
