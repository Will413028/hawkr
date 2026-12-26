package contentkind

import "uuid"

type ContentRef struct {
	Kind Kind
	ID   uuid.UUID
}

type EvidenceOwnerKind string

const (
	EvidenceOwnerSocial  EvidenceOwnerKind = "SOCIAL"
	EvidenceOwnerIM      EvidenceOwnerKind = "IM"
	EvidenceOwnerReview  EvidenceOwnerKind = "REVIEW"
	EvidenceOwnerCatalog EvidenceOwnerKind = "CATALOG"
)

type EvidenceSnapshotRef struct {
	OwnerKind  EvidenceOwnerKind
	SnapshotID uuid.UUID
}
