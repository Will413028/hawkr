package contentkind

import (
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type ContentRef struct {
	Kind Kind
	ID   uuid.UUID
}

func (r ContentRef) Product() (ids.ProductID, bool) {
	if r.Kind != Product {
		return ids.ProductID{}, false
	}
	return ids.From[ids.ProductID](r.ID), true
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
