package model

import (
	"context"
	"errors"
	"io"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type Media interface {
	Confirm(ctx context.Context, uploader media.Uploader, token string, want media.Visibility) (media.ConfirmedAsset, error)
	CopyToSecure(ctx context.Context, uploader media.Uploader, sourceID ids.AssetID) (ids.AssetID, error)
	MarkDeleted(ctx context.Context, assetIDs []ids.AssetID) error
	ReadSecure(ctx context.Context, assetID ids.AssetID) (io.ReadCloser, string, error)
}

func ReadSecure(ctx context.Context, m Media, assetID ids.AssetID) (FileContent, error) {
	body, contentType, err := m.ReadSecure(ctx, assetID)
	if err != nil {
		if errors.Is(err, media.ErrNotSecure) || apperr.KindOf(err) != apperr.KindNotFound {
			return FileContent{}, err
		}
		return FileContent{}, ErrFileMissing
	}
	return FileContent{Body: body, ContentType: contentType}, nil
}

type ConfirmItem = media.ConfirmItem

func ConfirmAll(ctx context.Context, m Media, uploader media.Uploader, items []ConfirmItem, want media.Visibility) ([]media.ConfirmedAsset, error) {
	return media.ConfirmFields(ctx, m, uploader, items, want)
}
