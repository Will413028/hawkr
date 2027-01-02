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

func (d Direct) attach(ctx context.Context, q *store.Queries, in AnswerSlotInput) ([]ids.ReferenceImageID, error) {
	if d.Media == nil {
		return nil, errors.New("turn：附參考圖需要 Direct.Media")
	}
	images := *in.ReferenceImages
	imageIDs := make([]ids.ReferenceImageID, len(images))
	var kept []ids.ReferenceImageID
	var uploads []media.ConfirmItem
	var positions []int
	for i, image := range images {
		if image.StagedToken != "" {
			uploads = append(uploads, media.ConfirmItem{Field: imageField(i) + ".staged_token", Token: image.StagedToken})
			positions = append(positions, i)
			continue
		}
		imageIDs[i] = image.ID
		kept = append(kept, image.ID)
	}
	if len(kept) > 0 {
		rows, err := q.ListReferenceImages(ctx, ids.UUIDs(kept))
		if err != nil {
			return nil, fmt.Errorf("turn：讀取參考圖：%w", err)
		}
		owned := make(map[ids.ReferenceImageID]bool, len(rows))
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
		return imageIDs, nil
	}
	assets, err := media.ConfirmFields(ctx, d.Media, media.Uploader{AccountID: in.UploaderID}, uploads, media.VisibilityPublic)
	if err != nil {
		return nil, err
	}
	for n, asset := range assets {
		id := ids.New[ids.ReferenceImageID](uuid.NewV7)
		if err := q.InsertReferenceImage(ctx, store.InsertReferenceImageParams{
			ID: id, RequestID: in.RequestID, AssetID: asset.ID, ObjectKey: asset.ObjectKey,
			UploadDigest: refimage.TokenDigest(uploads[n].Token), Now: d.Now(),
		}); err != nil {
			return nil, fmt.Errorf("turn：寫入參考圖：%w", err)
		}
		imageIDs[positions[n]] = id
	}
	return imageIDs, nil
}

func sameImages(ctx context.Context, q *store.Queries, images *[]ReferenceImageInput, revs []store.ProcurementRequestRevision, expected ids.RequestRevisionID, result []ids.ReferenceImageID) (bool, error) {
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
	rows, err := q.ListReferenceImages(ctx, ids.UUIDs(result))
	if err != nil {
		return false, fmt.Errorf("turn：讀取參考圖：%w", err)
	}
	digests := make(map[ids.ReferenceImageID][]byte, len(rows))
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

func (d Direct) ReferenceImages(ctx context.Context, buyerID ids.BuyerID, ids []ids.ReferenceImageID) ([]model.ReferenceImage, error) {
	return refimage.OfBuyer(ctx, store.New(d.DB.Conn(ctx)), buyerID, ids)
}
