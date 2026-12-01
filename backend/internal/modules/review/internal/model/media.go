package model

import (
	"context"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
)

// Media 是 review 對 media 的依賴：附圖在寫入的 transaction 內 Confirm，刪帳清除的評價的附圖 MarkDeleted。兩個方法的 ctx 都必須帶 transaction。
type Media interface {
	Confirm(ctx context.Context, uploader media.Uploader, token string, want media.Visibility) (media.ConfirmedAsset, error)
	CopyToSecure(ctx context.Context, uploader media.Uploader, assetID uuid.UUID) (uuid.UUID, error)
	Hold(ctx context.Context, assetIDs []uuid.UUID, source string, sourceID uuid.UUID, until time.Time) error
	HoldIndefinitely(ctx context.Context, assetIDs []uuid.UUID, source string, sourceID uuid.UUID) error
	ReleaseHold(ctx context.Context, source string, sourceID uuid.UUID) error
	MarkDeleted(ctx context.Context, assetIDs []uuid.UUID) error
}
