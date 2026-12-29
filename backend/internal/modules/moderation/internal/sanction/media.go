package sanction

import (
	"context"
	"errors"
	"io"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
)

type Media interface {
	media.Confirmer
	media.Vault
	ReadSecure(ctx context.Context, assetID uuid.UUID) (io.ReadCloser, string, error)
	CopyStatus(ctx context.Context, copyID uuid.UUID) (media.CopyStatus, error)
}

type FileContent struct {
	Body        io.ReadCloser
	ContentType string
}

var ErrFileMissing = errors.New("moderation：機敏檔在 media 找不到")
