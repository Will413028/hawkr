package purge

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

type HideBuyerArgs struct {
	BuyerID int64 `json:"buyer_id" river:"unique"`
}

func (HideBuyerArgs) Kind() string { return "im.hide_buyer" }

func (HideBuyerArgs) InsertOpts() river.InsertOpts {
	return jobs.UniqueByArgs(10)
}

type image struct {
	messageID uuid.UUID
	assetID   uuid.UUID
}

func (s *Service) EnqueueHide(ctx context.Context, buyerID int64) error {
	if buyerID <= 0 {
		return fmt.Errorf("im：停用的買家 %d 不合法", buyerID)
	}
	opts := HideBuyerArgs{}.InsertOpts()
	return s.d.Jobs.Enqueue(ctx, HideBuyerArgs{BuyerID: buyerID}, &opts)
}

func (s *Service) Hide(ctx context.Context, buyerID int64) error {
	account, err := s.partyAccount(ctx, model.PartyBuyer, buyerID)
	if err != nil {
		return fmt.Errorf("im：讀取買家 %d 的帳號：%w", buyerID, err)
	}
	var after uuid.UUID
	for {
		var n int
		var next uuid.UUID
		err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
			n, next = 0, uuid.UUID{}
			q := s.q(ctx)
			rs, err := q.LockBuyerImageBatch(ctx, store.LockBuyerImageBatchParams{BuyerID: buyerID, AfterID: after, MaxRows: batchSize})
			if err != nil {
				return fmt.Errorf("im：鎖定買家的圖片訊息：%w", err)
			}
			if len(rs) == 0 {
				return nil
			}
			n, next = len(rs), rs[len(rs)-1].ID
			images := make([]image, len(rs))
			for i, r := range rs {
				images[i] = image{r.ID, *r.ImageAssetID}
			}
			return s.withdraw(ctx, q, account, images)
		})
		if err != nil {
			return err
		}
		if n < batchSize {
			return nil
		}
		after = next
	}
}

func (s *Service) withdraw(ctx context.Context, q *store.Queries, accountID int64, images []image) error {
	var published []uuid.UUID
	for _, img := range images {
		kept, err := s.d.Media.CopyToSecure(ctx, media.Uploader{ID: accountID}, img.assetID)
		if apperr.KindOf(err) == apperr.KindNotFound {
			if err := q.MarkMessageImageWithdrawn(ctx, store.MarkMessageImageWithdrawnParams{ID: img.messageID, AssetID: img.assetID}); err != nil {
				return fmt.Errorf("im：標記訊息 %s 的圖片已下架：%w", img.messageID, err)
			}
			continue
		}
		if err != nil {
			return fmt.Errorf("im：保留訊息 %s 的圖片：%w", img.messageID, err)
		}
		if err := q.RepointMessageImage(ctx, store.RepointMessageImageParams{ID: img.messageID, AssetID: img.assetID, KeptAssetID: kept}); err != nil {
			return fmt.Errorf("im：改指訊息 %s 的圖片副本：%w", img.messageID, err)
		}
		published = append(published, img.assetID)
	}
	return s.d.Media.MarkDeleted(ctx, published)
}

type hideWorker struct {
	river.WorkerDefaults[HideBuyerArgs]
	svc *Service
}

func (w *hideWorker) Work(ctx context.Context, job *river.Job[HideBuyerArgs]) error {
	return w.svc.Hide(ctx, job.Args.BuyerID)
}

func (w *hideWorker) Timeout(*river.Job[HideBuyerArgs]) time.Duration { return 5 * time.Minute }
