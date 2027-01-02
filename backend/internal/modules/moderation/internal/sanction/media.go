package sanction

import (
	"context"
	"errors"
	"io"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type Media interface {
	media.Confirmer
	media.Vault
	ReadSecure(ctx context.Context, assetID ids.AssetID) (io.ReadCloser, string, error)
	CopyStatus(ctx context.Context, copyID ids.AssetID) (media.CopyStatus, error)
}

type FileContent struct {
	Body        io.ReadCloser
	ContentType string
}

var ErrFileMissing = errors.New("moderation：機敏檔在 media 找不到")
