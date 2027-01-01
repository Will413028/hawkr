package turn

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"

	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/refimage"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	proctext "github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func (d Direct) attach(ctx context.Context, q *store.Queries, in AnswerSlotInput) ([]uuid.UUID, error) {
	if d.Media == nil {
		return nil, errors.New("turn：附參考圖需要 Direct.Media")
	}
	images := *in.ReferenceImages
	ids := make([]uuid.UUID, len(images))
	var kept []uuid.UUID
	var uploads []media.ConfirmItem
	var positions []int
	for i, image := range images {
		if image.StagedToken != "" {
			uploads = append(uploads, media.ConfirmItem{Field: imageField(i) + ".staged_token", Token: image.StagedToken})
			positions = append(positions, i)
			continue
		}
		ids[i] = image.ID
		kept = append(kept, image.ID)
	}
	if len(kept) > 0 {
		rows, err := q.ListReferenceImages(ctx, kept)
		if err != nil {
			return nil, fmt.Errorf("turn：讀取參考圖：%w", err)
		}
		owned := make(map[uuid.UUID]bool, len(rows))
		for _, row := range rows {
			owned[row.ID] = row.RequestID == in.RequestID && row.DeletedAt == nil
		}
		for i, image := range images {
			if image.StagedToken == "" && !owned[image.ID] {
				return nil, apperr.ForUser(apperr.KindInvalidInput, proctext.ErrorReferenceImageNotFound(in.Locale)).On(imageField(i) + ".reference_image_id")
			}
		}
	}
	if len(uploads) == 0 {
		return ids, nil
	}
	assets, err := media.ConfirmFields(ctx, d.Media, media.Uploader{AccountID: in.UploaderID}, uploads, media.VisibilityPublic)
	if err != nil {
		return nil, err
	}
	for n, asset := range assets {
		id := uuid.NewV7()
		if err := q.InsertReferenceImage(ctx, store.InsertReferenceImageParams{
			ID: id, RequestID: in.RequestID, AssetID: asset.ID, ObjectKey: asset.ObjectKey,
			UploadDigest: refimage.TokenDigest(uploads[n].Token), Now: d.Now(),
		}); err != nil {
			return nil, fmt.Errorf("turn：寫入參考圖：%w", err)
		}
		ids[positions[n]] = id
	}
	return ids, nil
}

func sameImages(ctx context.Context, q *store.Queries, images *[]ReferenceImageInput, revs []store.ProcurementRequestRevision, expected uuid.UUID, result []uuid.UUID) (bool, error) {
	if images == nil {
		for _, r := range revs {
			if r.ID == expected {
				return slices.Equal(r.ReferenceImageIds, result), nil
			}
		}
		return false, nil
	}
	if len(*images) != len(result) {
		return false, nil
	}
	if len(result) == 0 {
		return true, nil
	}
	rows, err := q.ListReferenceImages(ctx, result)
	if err != nil {
		return false, fmt.Errorf("turn：讀取參考圖：%w", err)
	}
	digests := make(map[uuid.UUID][]byte, len(rows))
	for _, row := range rows {
		digests[row.ID] = row.UploadDigest
	}
	for i, image := range *images {
		if image.StagedToken == "" {
			if image.ID != result[i] {
				return false, nil
			}
		} else if !bytes.Equal(digests[result[i]], refimage.TokenDigest(image.StagedToken)) {
			return false, nil
		}
	}
	return true, nil
}

func (d Direct) ReferenceImages(ctx context.Context, buyerID ids.BuyerID, ids []uuid.UUID) ([]model.ReferenceImage, error) {
	return refimage.OfBuyer(ctx, store.New(d.DB.Conn(ctx)), buyerID, ids)
}
