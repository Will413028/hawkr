package evidencepb

import (
	"uuid"

	modpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/moderation/v1"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func viewURI(snapshotID uuid.UUID, assetID ids.AssetID) string {
	return "/api/files/admin/moderation/evidence_snapshots/" + snapshotID.String() + "/images/" + assetID.String()
}

func Image(snapshotID uuid.UUID, originalID ids.AssetID, secureID ids.AssetID, alt string, detectable bool) *modpb.EvidenceImage {
	return &modpb.EvidenceImage{OriginalAssetId: originalID.String(), SecureAssetId: secureID.String(), Alt: alt, ViewUri: viewURI(snapshotID, secureID), RepostDetectable: detectable}
}
