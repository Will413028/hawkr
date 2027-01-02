package model

import (
	"context"
	"strings"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
)

type Media interface {
	Confirm(ctx context.Context, uploader media.Uploader, token string, want media.Visibility) (media.ConfirmedAsset, error)
	MarkDeleted(ctx context.Context, assetIDs []ids.AssetID) error
}

type ConfirmItem = media.ConfirmItem

func ConfirmAll(ctx context.Context, m Media, uploader media.Uploader, items []ConfirmItem, want media.Visibility) ([]media.ConfirmedAsset, error) {
	return media.ConfirmFields(ctx, m, uploader, items, want)
}

func Positive[I comparable](ids ...I) error {
	var zero I
	for _, id := range ids {
		if id == zero {
			return apperr.DeveloperOnly(apperr.KindInvalidInput, "ID must be positive")
		}
	}
	return nil
}

func NonNil[I comparable](ids ...I) error {
	var zero I
	for _, id := range ids {
		if id == zero {
			return apperr.DeveloperOnly(apperr.KindInvalidInput, "ID is required")
		}
	}
	return nil
}

func Text(value string) *string {
	value = trimtext.Trim(value)
	if value == "" {
		return nil
	}
	return &value
}

func LikePattern(keyword string) *string {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return nil
	}
	pattern := "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(keyword) + "%"
	return &pattern
}
