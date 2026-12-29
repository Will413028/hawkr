package evidencepb

import (
	"uuid"

	modpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/moderation/v1alpha1"
)

func viewURI(snapshotID, assetID uuid.UUID) string {
	return "/api/files/admin/moderation/evidence_snapshots/" + snapshotID.String() + "/images/" + assetID.String()
}

func Image(snapshotID, originalID, secureID uuid.UUID, alt string, detectable bool) *modpb.EvidenceImage {
	return &modpb.EvidenceImage{OriginalAssetId: originalID.String(), SecureAssetId: secureID.String(), Alt: alt, ViewUri: viewURI(snapshotID, secureID), RepostDetectable: detectable}
}
