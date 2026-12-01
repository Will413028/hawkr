package model

import (
	"context"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
)

// Media 是 social 對 media 的依賴：貼文圖在寫入的 transaction 內 Confirm，被換掉、清掉或終態的資產 MarkDeleted。兩個方法的 ctx 都必須帶 transaction。
type Media interface {
	Confirm(ctx context.Context, uploader media.Uploader, token string, want media.Visibility) (media.ConfirmedAsset, error)
	MarkDeleted(ctx context.Context, assetIDs []uuid.UUID) error
	CopyToSecure(ctx context.Context, uploader media.Uploader, sourceID uuid.UUID) (uuid.UUID, error)
	Hold(ctx context.Context, assetIDs []uuid.UUID, source string, sourceID uuid.UUID, until time.Time) error
	HoldIndefinitely(ctx context.Context, assetIDs []uuid.UUID, source string, sourceID uuid.UUID) error
	ReleaseHold(ctx context.Context, source string, sourceID uuid.UUID) error
}
