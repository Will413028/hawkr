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
	SeenSampleIDs []ids.BankEntryID
}

type SameImageSubject struct {
	MeasureID ids.MeasureID
	ReviewID  ids.MatchReviewID
}

type SameImageSample struct {
	SampleID        ids.BankEntryID
	SourceMeasureID ids.MeasureID
	StoreID         ids.StoreID
	StoreName       string
	Snapshot        contentkind.EvidenceSnapshotRef
	OriginalAssetID ids.AssetID
	SecureAssetID   ids.AssetID

	SourceNeedsManualReview bool
}

type SampleCorrection struct {
	ID                   ids.MatchCorrectionID
	Entry                CorrectionEntry
	Reason               CorrectionReason
	DisabledSampleIDs    []ids.BankEntryID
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
	CorrectionID ids.MatchCorrectionID
	AdminID      ids.AdminID
}

type CorrectionStats struct {
	LiftedMeasures         int64
	WrongSample            int64
	ImageChoices           int64
	WithoutViolatingImages int64
}

type ContentRematchArgs struct {
	CorrectionID ids.MatchCorrectionID `json:"correction_id"`
	AfterKind    contentkind.Kind      `json:"after_kind,omitempty"`
	AfterID      uuid.UUID             `json:"after_id,omitzero"`
}

func (ContentRematchArgs) Kind() string { return "moderation.rematch_content" }

type ContentReassessArgs struct {
	CorrectionID ids.MatchCorrectionID `json:"correction_id"`
	ContentKind  contentkind.Kind      `json:"content_kind"`
	ContentID    uuid.UUID             `json:"content_id"`
}

func (ContentReassessArgs) Kind() string { return "moderation.reassess_content" }
