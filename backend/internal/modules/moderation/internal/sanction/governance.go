package sanction

import (
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
)

type Severity = policy.Severity

const (
	SeverityLow = policy.SeverityLow

	SeverityMedium = policy.SeverityMedium

	SeverityHigh = policy.SeverityHigh

	SeverityCritical = policy.SeverityCritical
)

func SeverityValues() []Severity { return policy.SeverityValues() }

type ViolationStatus string

const (
	ViolationStatusEnforced ViolationStatus = "ENFORCED"

	ViolationStatusRevoked ViolationStatus = "REVOKED"
)

func ViolationStatusValues() []ViolationStatus {
	return []ViolationStatus{ViolationStatusEnforced, ViolationStatusRevoked}
}

type RevokeReason string

const (
	RevokeAppealAccepted RevokeReason = "APPEAL_ACCEPTED"

	RevokeAdminCorrection RevokeReason = "ADMIN_CORRECTION"

	RevokeExternalDecision RevokeReason = "EXTERNAL_DECISION"

	RevokeOther    RevokeReason = "OTHER"
	RevokeCascaded RevokeReason = "CASCADED"
)

func RevokeReasonValues() []RevokeReason {
	return []RevokeReason{RevokeAppealAccepted, RevokeAdminCorrection, RevokeExternalDecision, RevokeOther, RevokeCascaded}
}

func ManualRevokeReasonValues() []RevokeReason {
	return []RevokeReason{RevokeAdminCorrection, RevokeExternalDecision, RevokeOther}
}

const (
	EscalationWindow = 90 * 24 * time.Hour
	EscalationCount  = 3
)

const MaxEvidence = 5

type Evidence struct {
	AssetID   ids.AssetID
	ObjectKey string

	Position int
}

type EvidenceKind string

const (
	EvidenceReport EvidenceKind = "REPORT"

	EvidenceRequest EvidenceKind = "REQUEST"

	EvidenceInquiry EvidenceKind = "INQUIRY"
)

type ReadEvidenceInput struct {
	AdminID       ids.AdminID
	Kind          EvidenceKind
	RefID         uuid.UUID
	SubmissionSeq int
	Position      int
}

type ReadSnapshotImageInput struct {
	AdminID    ids.AdminID
	SnapshotID uuid.UUID
	AssetID    ids.AssetID
}

type Violation struct {
	ID                          uuid.UUID
	StoreID                     ids.StoreID
	AccountID                   ids.AccountID
	CaseID                      *ids.CaseID
	Category                    policy.Category
	Severity                    Severity
	EscalatedFrom               *Severity
	Status                      ViolationStatus
	OriginMeasureID             ids.MeasureID
	CreatedByAdminID            ids.AdminID
	CreatedAt, UpdatedAt        time.Time
	RevokedReason               *RevokeReason
	RevokedBy                   MeasureActor
	RevokedAt                   *time.Time
	RevokedCascadeFromMeasureID *ids.MeasureID
}

func LeadFindingOf(cited []Violation) (lead Violation, ok bool) {
	for i, v := range cited {
		if i == 0 || leadsOver(v, lead) {
			lead, ok = v, true
		}
	}
	return lead, ok
}

func leadsOver(a, b Violation) bool {
	if ra, rb := a.Severity.Rank(), b.Severity.Rank(); ra != rb {
		return ra > rb
	}
	if !a.CreatedAt.Equal(b.CreatedAt) {
		return a.CreatedAt.After(b.CreatedAt)
	}
	return a.ID.Compare(b.ID) > 0
}

type ViolationCursor struct {
	CreatedAt time.Time
	ID        uuid.UUID
}

func (c ViolationCursor) Valid() bool { return c.ID != uuid.Nil() && !c.CreatedAt.IsZero() }

type ViolationListInput struct {
	StoreID   ids.StoreID
	AccountID ids.AccountID
	Status    *ViolationStatus
	PageSize  int32
	After     *ViolationCursor
}

type ViolationPage struct {
	Items []Violation
	Next  *ViolationCursor
}
