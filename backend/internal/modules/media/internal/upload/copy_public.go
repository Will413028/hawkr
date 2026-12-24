package upload

import (
	"context"
	"errors"
	"fmt"
	"io"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/media/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/media/internal/storage"
	"github.com/Will413028/hawkr/backend/internal/modules/media/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

func (s *Service) CopyPublic(ctx context.Context, uploader model.Uploader, sourceID uuid.UUID) (PublicPutResult, error) {
	if err := model.RequireNoTx(ctx); err != nil {
		return PublicPutResult{}, err
	}
	if uploader.ID <= 0 {
		return PublicPutResult{}, apperr.ForUser(apperr.KindInvalidInput, text.MediaUploaderInvalid(loc(ctx))).On("uploader")
	}
	src, err := s.q(ctx).GetAssetView(ctx, sourceID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return PublicPutResult{}, fmt.Errorf("media：讀取來源資產：%w", err)
	}
	if err != nil || deriveState(src) != model.AssetActive || model.Visibility(src.Visibility) != model.VisibilityPublic {
		return PublicPutResult{}, apperr.ForUser(apperr.KindNotFound, text.MediaAssetNotFound(loc(ctx)))
	}
	rc, err := s.d.Store.Get(ctx, src.ObjectKey)
	if errors.Is(err, storage.ErrNotFound) {
		return PublicPutResult{}, apperr.ForUser(apperr.KindNotFound, text.MediaAssetNotFound(loc(ctx)))
	}
	if err != nil {
		return PublicPutResult{}, fmt.Errorf("media：讀取來源物件：%w", err)
	}
	defer func() { _ = rc.Close() }()
	data, err := io.ReadAll(&capReader{r: rc, max: model.MaxPublicUploadSize})
	if err != nil {
		return PublicPutResult{}, fmt.Errorf("media：複製來源物件 %s：%w", sourceID, err)
	}
	if len(data) == 0 {
		return PublicPutResult{}, fmt.Errorf("media：來源資產 %s 的物件是空的", sourceID)
	}
	return s.stagePublic(ctx, uploader, data, src.ContentType, src.PdqHash, src.PdqQuality)
}
