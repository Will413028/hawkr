package retention

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

const hideTimeout = 5 * time.Minute

type HideBuyerArgs struct {
	BuyerID ids.BuyerID `json:"buyer_id" river:"unique"`
}

func (HideBuyerArgs) Kind() string { return "procurement.hide_buyer" }

func (HideBuyerArgs) InsertOpts() river.InsertOpts { return jobs.UniqueByArgs(10) }

func (s *Service) EnqueueHide(ctx context.Context, buyerID ids.BuyerID) error {
	if buyerID.IsZero() {
		return fmt.Errorf("retention：停用的買家 %s 不合法", buyerID)
	}
	opts := HideBuyerArgs{}.InsertOpts()
	return s.jobs.Enqueue(ctx, HideBuyerArgs{BuyerID: buyerID}, &opts)
}

func (s *Service) Hide(ctx context.Context, buyerID ids.BuyerID) error {
	accounts, err := s.parties.Buyers(ctx, []ids.BuyerID{buyerID})
	if err != nil {
		return fmt.Errorf("retention：讀取買家 %s 的帳號：%w", buyerID, err)
	}
	return s.db.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.db.Conn(ctx))
		images, err := q.LockBuyerPublicReferenceImages(ctx, &buyerID)
		if err != nil {
			return fmt.Errorf("retention：鎖買家 %s 的參考圖：%w", buyerID, err)
		}
		published := make([]media.Published, len(images))
		for i, image := range images {
			published[i] = media.Published{
				AssetID: image.AssetID,
				Missing: func(ctx context.Context) error { return q.MarkReferenceImageWithdrawn(ctx, image.ID) },
				Repoint: func(ctx context.Context, kept uuid.UUID) error {
					return q.RepointReferenceImage(ctx, store.RepointReferenceImageParams{ID: image.ID, KeptAssetID: kept})
				},
			}
		}
		return media.Withdraw(ctx, s.media, media.Uploader{AccountID: accounts[buyerID]}, published)
	})
}

type hideBuyerWorker struct {
	river.WorkerDefaults[HideBuyerArgs]
	s *Service
}

func (w *hideBuyerWorker) Work(ctx context.Context, job *river.Job[HideBuyerArgs]) error {
	return w.s.Hide(ctx, job.Args.BuyerID)
}

func (w *hideBuyerWorker) Timeout(*river.Job[HideBuyerArgs]) time.Duration { return hideTimeout }
