package model

import (
	"context"
	"strings"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

func CheckEvidenceTokens(tokens []string) error {
	if len(tokens) > MaxEvidence {
		return apperr.InvalidInputOn([]string{"EvidenceTokens"}, "佐證最多 %d 張", MaxEvidence)
	}
	for i, token := range tokens {
		if strings.TrimSpace(token) == "" {
			return apperr.InvalidInputOn([]string{apperr.IndexedField("EvidenceTokens", i)}, "佐證不可為空白")
		}
	}
	return nil
}

func ConfirmEvidence(ctx context.Context, m Media, uploader media.Uploader, tokens []string) ([]Evidence, error) {
	items := make([]ConfirmItem, len(tokens))
	for i, token := range tokens {
		items[i] = ConfirmItem{Field: apperr.IndexedField("EvidenceTokens", i), Token: strings.TrimSpace(token)}
	}
	assets, err := ConfirmAll(ctx, m, uploader, items, media.VisibilitySecure)
	if err != nil {
		return nil, err
	}
	evidence := make([]Evidence, 0, len(assets))
	for _, a := range assets {
		evidence = append(evidence, Evidence{AssetID: a.ID, ObjectKey: a.ObjectKey})
	}
	return evidence, nil
}
