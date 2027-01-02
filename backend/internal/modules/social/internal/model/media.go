package model

import (
	"context"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type Media interface {
	Confirm(ctx context.Context, uploader media.Uploader, token string, want media.Visibility) (media.ConfirmedAsset, error)
	MarkDeleted(ctx context.Context, assetIDs []ids.AssetID) error
	CopyToSecure(ctx context.Context, uploader media.Uploader, sourceID ids.AssetID) (ids.AssetID, error)
}
