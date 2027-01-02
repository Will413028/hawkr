package refimage

import (
	"context"
	"crypto/sha256"
	"fmt"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type Media interface {
	Confirm(ctx context.Context, uploader media.Uploader, token string, want media.Visibility) (media.ConfirmedAsset, error)
	MarkDeleted(ctx context.Context, assetIDs []ids.AssetID) error
	CopyToSecure(ctx context.Context, uploader media.Uploader, sourceID ids.AssetID) (ids.AssetID, error)
}

func Of(imageIDs []ids.ReferenceImageID) []model.ReferenceImage {
	var out []model.ReferenceImage
	for _, id := range imageIDs {
		out = append(out, model.ReferenceImage{ID: id})
	}
	return out
}

func IDs(images []model.ReferenceImage) []ids.ReferenceImageID {
	var out []ids.ReferenceImageID
	for _, image := range images {
		out = append(out, image.ID)
	}
	return out
}

func TokenDigest(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

func Fill(ctx context.Context, q *store.Queries, lists ...[]model.ReferenceImage) error {
	var imageIDs []ids.ReferenceImageID
	for _, list := range lists {
		imageIDs = append(imageIDs, IDs(list)...)
	}
	if len(imageIDs) == 0 {
		return nil
	}
	rows, err := q.ListReferenceImages(ctx, ids.UUIDs(imageIDs))
	if err != nil {
		return fmt.Errorf("refimage：讀取參考圖：%w", err)
	}
	keys := keysOf(rows)
	for _, list := range lists {
		for i := range list {
			list[i].ObjectKey = keys[list[i].ID]
		}
	}
	return nil
}

func OfBuyer(ctx context.Context, q *store.Queries, buyerID ids.BuyerID, imageIDs []ids.ReferenceImageID) ([]model.ReferenceImage, error) {
	rows, err := q.ListBuyerReferenceImages(ctx, store.ListBuyerReferenceImagesParams{Ids: ids.UUIDs(imageIDs), BuyerID: &buyerID})
	if err != nil {
		return nil, fmt.Errorf("refimage：讀取買家 %s 的參考圖：%w", buyerID, err)
	}
	keys := keysOf(rows)
	out := Of(imageIDs)
	for i := range out {
		out[i].ObjectKey = keys[out[i].ID]
	}
	return out, nil
}

func keysOf(rows []store.ProcurementRequestReferenceImage) map[ids.ReferenceImageID]string {
	keys := make(map[ids.ReferenceImageID]string, len(rows))
	for _, row := range rows {
		if row.DeletedAt == nil && !row.PublicWithdrawn {
			keys[row.ID] = row.ObjectKey
		}
	}
	return keys
}

func DeleteOfRequest(ctx context.Context, q *store.Queries, m Media, requestID ids.ProcurementRequestID, now time.Time) error {
	assets, err := q.DeleteRequestReferenceImages(ctx, store.DeleteRequestReferenceImagesParams{RequestID: requestID, Now: &now})
	if err != nil {
		return fmt.Errorf("refimage：刪除需求 %s 的參考圖：%w", requestID, err)
	}
	return markDeleted(ctx, m, assets)
}

func DeleteOfBuyer(ctx context.Context, q *store.Queries, m Media, buyerID ids.BuyerID, requestIDs []ids.ProcurementRequestID, now time.Time) (int64, error) {
	assets, err := q.DeleteBuyerReferenceImages(ctx, store.DeleteBuyerReferenceImagesParams{BuyerID: &buyerID, RequestIds: ids.UUIDs(requestIDs), Now: &now})
	if err != nil {
		return 0, fmt.Errorf("refimage：刪除買家 %s 的參考圖：%w", buyerID, err)
	}
	return int64(len(assets)), markDeleted(ctx, m, assets)
}

func markDeleted(ctx context.Context, m Media, assets []ids.AssetID) error {
	if len(assets) == 0 {
		return nil
	}
	if err := m.MarkDeleted(ctx, assets); err != nil {
		return fmt.Errorf("refimage：標記圖片刪除：%w", err)
	}
	return nil
}
