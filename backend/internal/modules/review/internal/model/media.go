package model

import (
	"context"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
)

type Media interface {
	Confirm(ctx context.Context, uploader media.Uploader, token string, want media.Visibility) (media.ConfirmedAsset, error)
	CopyToSecure(ctx context.Context, uploader media.Uploader, assetID uuid.UUID) (uuid.UUID, error)
	MarkDeleted(ctx context.Context, assetIDs []uuid.UUID) error
}
