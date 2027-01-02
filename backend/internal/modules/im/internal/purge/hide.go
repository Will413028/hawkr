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
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

type HideBuyerArgs struct {
	BuyerID ids.BuyerID `json:"buyer_id" river:"unique"`
}

func (HideBuyerArgs) Kind() string { return "im.hide_buyer" }

func (HideBuyerArgs) InsertOpts() river.InsertOpts {
	return jobs.UniqueByArgs(10)
}

type image struct {
	messageID uuid.UUID
	assetID   ids.AssetID
}

func (s *Service) EnqueueHide(ctx context.Context, buyerID ids.BuyerID) error {
	if buyerID.IsZero() {
		return fmt.Errorf("im：停用的買家 %s 不合法", buyerID)
	}
	opts := HideBuyerArgs{}.InsertOpts()
	return s.d.Jobs.Enqueue(ctx, HideBuyerArgs{BuyerID: buyerID}, &opts)
}

func (s *Service) Hide(ctx context.Context, buyerID ids.BuyerID) error {
	account, err := s.partyAccount(ctx, model.BuyerRef(buyerID))
	if err != nil {
		return fmt.Errorf("im：讀取買家 %s 的帳號：%w", buyerID, err)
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

func (s *Service) withdraw(ctx context.Context, q *store.Queries, accountID ids.AccountID, images []image) error {
	published := make([]media.Published, len(images))
	for i, img := range images {
		published[i] = media.Published{
			AssetID: img.assetID,
			Missing: func(ctx context.Context) error {
				return q.MarkMessageImageWithdrawn(ctx, store.MarkMessageImageWithdrawnParams{ID: img.messageID, AssetID: img.assetID.UUID()})
			},
			Repoint: func(ctx context.Context, kept ids.AssetID) error {
				return q.RepointMessageImage(ctx, store.RepointMessageImageParams{ID: img.messageID, AssetID: img.assetID.UUID(), KeptAssetID: kept.UUID()})
			},
		}
	}
	return media.Withdraw(ctx, s.d.Media, media.Uploader{AccountID: accountID}, published)
}

type hideWorker struct {
	river.WorkerDefaults[HideBuyerArgs]
	svc *Service
}

func (w *hideWorker) Work(ctx context.Context, job *river.Job[HideBuyerArgs]) error {
	return w.svc.Hide(ctx, job.Args.BuyerID)
}

func (w *hideWorker) Timeout(*river.Job[HideBuyerArgs]) time.Duration { return 5 * time.Minute }
