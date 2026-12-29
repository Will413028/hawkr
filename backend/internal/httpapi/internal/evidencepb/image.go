package evidencepb

import (
	"uuid"

	catalogpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/catalog/v1alpha1"
)

func viewURI(snapshotID, assetID uuid.UUID) string {
	return "/api/files/admin/moderation/evidence_snapshots/" + snapshotID.String() + "/images/" + assetID.String()
}

func Image(snapshotID, originalID, secureID uuid.UUID, alt string, detectable bool) *catalogpb.EvidenceImage {
	return &catalogpb.EvidenceImage{OriginalAssetId: originalID.String(), SecureAssetId: secureID.String(), Alt: alt, ViewUri: viewURI(snapshotID, secureID), RepostDetectable: detectable}
}
