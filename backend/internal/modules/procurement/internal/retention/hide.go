package retention

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

type HideBuyerArgs struct {
	BuyerID int64 `json:"buyer_id" river:"unique"`
}

func (HideBuyerArgs) Kind() string { return "procurement.hide_buyer" }

func (HideBuyerArgs) InsertOpts() river.InsertOpts { return jobs.UniqueByArgs(10) }

func (s *Service) EnqueueHide(ctx context.Context, buyerID int64) error {
	if buyerID <= 0 {
		return fmt.Errorf("retention：停用的買家 %d 不合法", buyerID)
	}
	opts := HideBuyerArgs{}.InsertOpts()
	return s.jobs.Enqueue(ctx, HideBuyerArgs{BuyerID: buyerID}, &opts)
}

func (s *Service) Hide(ctx context.Context, buyerID int64) error {
	account, err := s.parties.Buyer(ctx, buyerID)
	if err != nil {
		return fmt.Errorf("retention：讀取買家 %d 的帳號：%w", buyerID, err)
	}
	return s.db.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.db.Conn(ctx))
		images, err := q.LockBuyerPublicReferenceImages(ctx, &buyerID)
		if err != nil {
			return fmt.Errorf("retention：鎖買家 %d 的參考圖：%w", buyerID, err)
		}
		var published []uuid.UUID
		for _, image := range images {
			kept, err := s.media.CopyToSecure(ctx, media.Uploader{ID: account}, image.AssetID)
			if apperr.KindOf(err) == apperr.KindNotFound {
				if err := q.MarkReferenceImageWithdrawn(ctx, image.ID); err != nil {
					return fmt.Errorf("retention：標記參考圖 %s 已下架：%w", image.ID, err)
				}
				continue
			}
			if err != nil {
				return fmt.Errorf("retention：保留參考圖 %s：%w", image.ID, err)
			}
			if err := q.RepointReferenceImage(ctx, store.RepointReferenceImageParams{ID: image.ID, KeptAssetID: kept}); err != nil {
				return fmt.Errorf("retention：改指參考圖 %s 的副本：%w", image.ID, err)
			}
			published = append(published, image.AssetID)
		}
		if len(published) == 0 {
			return nil
		}
		return s.media.MarkDeleted(ctx, published)
	})
}

type hideBuyerWorker struct {
	river.WorkerDefaults[HideBuyerArgs]
	s *Service
}

func (w *hideBuyerWorker) Work(ctx context.Context, job *river.Job[HideBuyerArgs]) error {
	return w.s.Hide(ctx, job.Args.BuyerID)
}

func (w *hideBuyerWorker) Timeout(*river.Job[HideBuyerArgs]) time.Duration { return 5 * time.Minute }
