package sanction

import (
	"context"
	"strings"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func CheckEvidenceTokens(l uitext.Locale, tokens []string) error {
	if len(tokens) > MaxEvidence {
		return apperr.ForUser(apperr.KindInvalidInput, text.GovernanceEvidenceCount(l, text.GovernanceEvidenceCountArgs{Max: MaxEvidence})).On("EvidenceTokens")
	}
	for i, token := range tokens {
		if strings.TrimSpace(token) == "" {
			return apperr.ForUser(apperr.KindInvalidInput, text.GovernanceEvidenceBlank(l)).On(apperr.IndexedField("EvidenceTokens", i))
		}
	}
	return nil
}

func ConfirmEvidence(ctx context.Context, m seller.Media, uploader media.Uploader, tokens []string) ([]Evidence, error) {
	items := make([]media.ConfirmItem, len(tokens))
	for i, token := range tokens {
		items[i] = media.ConfirmItem{Field: apperr.IndexedField("EvidenceTokens", i), Token: strings.TrimSpace(token)}
	}
	assets, err := media.ConfirmFields(ctx, m, uploader, items, media.VisibilitySecure)
	if err != nil {
		return nil, err
	}
	evidence := make([]Evidence, 0, len(assets))
	for _, a := range assets {
		evidence = append(evidence, Evidence{AssetID: a.ID, ObjectKey: a.ObjectKey})
	}
	return evidence, nil
}
