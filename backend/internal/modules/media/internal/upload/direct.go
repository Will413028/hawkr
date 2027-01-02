package upload

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"github.com/Will413028/hawkr/backend/internal/modules/media/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/media/internal/storage"
	"github.com/Will413028/hawkr/backend/internal/modules/media/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/media/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

func (s *Service) commitDirect(ctx context.Context, uploadID ids.UploadID, asset store.InsertAssetParams, body io.Reader, size int64, objectType string) error {
	putCtx, cancel := context.WithTimeout(ctx, model.DirectPutTimeout)
	defer cancel()
	if err := s.d.Store.Put(putCtx, storage.PutInput{Key: asset.ObjectKey, Body: body, Size: size, ContentType: objectType}); err != nil {
		return s.abortDirect(ctx, uploadID, asset.ObjectKey, fmt.Errorf("media：寫入物件：%w", err))
	}
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		now := s.d.Now()
		q := s.q(ctx)
		asset.Now = now
		if err := q.InsertAsset(ctx, asset); err != nil {
			return fmt.Errorf("media：建立資產：%w", err)
		}
		n, err := q.MarkUploadReady(ctx, store.MarkUploadReadyParams{ID: uploadID, AssetID: &asset.ID, Now: now})
		if err != nil {
			return fmt.Errorf("media：標記就緒：%w", err)
		}
		if n == 0 {
			return errLost
		}
		return nil
	})
	if err != nil {
		return s.abortDirect(ctx, uploadID, asset.ObjectKey, err)
	}
	return nil
}

func (s *Service) abortDirect(ctx context.Context, uploadID ids.UploadID, finalKey string, cause error) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), model.DirectAbortTimeout)
	defer cancel()
	if errors.Is(cause, errLost) {
		cause = errors.New("media：直接上傳的暫存列已被別處轉走，沒有完成")
	}
	reason := string(model.RejectProcessingFailed)
	n, err := s.q(ctx).MarkUploadRejected(ctx, store.MarkUploadRejectedParams{ID: uploadID, Reason: &reason, Now: s.d.Now()})
	if err != nil {
		s.d.Logger.WarnContext(ctx, "media.direct_upload_reject_failed", "upload_id", uploadID, "error", err)
		return cause
	}
	if n == 1 {
		if err := s.d.Store.Delete(ctx, finalKey); err != nil {
			s.d.Logger.WarnContext(ctx, "media.failed_object_delete_failed", "upload_id", uploadID, "error", err)
		}
		return cause
	}
	cur, err := s.q(ctx).GetUpload(ctx, uploadID)
	if err != nil {
		return fmt.Errorf("media：直接上傳失敗後重讀暫存列：%w（原因：%w）", err, cause)
	}
	state := model.UploadState(cur.State)
	if state == model.StateReady {
		return nil
	}
	if state == model.StateDeleting || state == model.StateDeleted {
		return apperr.ForUser(apperr.KindFailedPrecondition, text.MediaUploadExpired(loc(ctx)))
	}
	return cause
}
