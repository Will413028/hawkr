package purge

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/review/internal/rows"
	"github.com/Will413028/hawkr/backend/internal/modules/review/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

type HideAuthorArgs struct {
	BuyerID int64 `json:"buyer_id" river:"unique"`
}

func (HideAuthorArgs) Kind() string { return "review.hide_author" }

func (HideAuthorArgs) InsertOpts() river.InsertOpts {
	return jobs.UniqueByArgs(10)
}

func (s *Service) EnqueueHide(ctx context.Context, buyerID int64) error {
	if buyerID <= 0 {
		return fmt.Errorf("review：停用的買家 %d 不合法", buyerID)
	}
	opts := HideAuthorArgs{}.InsertOpts()
	return s.d.Jobs.Enqueue(ctx, HideAuthorArgs{BuyerID: buyerID}, &opts)
}

func (s *Service) Hide(ctx context.Context, buyerID int64) error {
	account, err := s.d.Buyers.AccountIDByBuyerID(ctx, buyerID)
	if err != nil {
		return fmt.Errorf("review：讀取買家 %d 的帳號：%w", buyerID, err)
	}
	var after uuid.UUID
	for {
		next, n, err := s.hideBatch(ctx, buyerID, account, after)
		if err != nil {
			return err
		}
		if n < batchSize {
			return nil
		}
		after = next
	}
}

func (s *Service) hideBatch(ctx context.Context, buyerID, accountID int64, after uuid.UUID) (uuid.UUID, int, error) {
	var next uuid.UUID
	n := 0
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		next, n = uuid.UUID{}, 0
		q := s.q(ctx)
		batch, err := q.LockBuyerReviewBatch(ctx, store.LockBuyerReviewBatchParams{BuyerID: buyerID, AfterID: after, MaxRows: batchSize})
		if err != nil {
			return fmt.Errorf("review：鎖定買家的評價：%w", err)
		}
		if len(batch) == 0 {
			return nil
		}
		next, n = batch[len(batch)-1].ID, len(batch)
		ids := make([]uuid.UUID, len(batch))
		stores, products := make([]int64, 0, len(batch)), make([]uuid.UUID, 0, len(batch))
		for i, r := range batch {
			ids[i] = r.ID
			stores, products = append(stores, r.StoreID), append(products, r.ProductID)
		}
		if err := s.withdrawImages(ctx, q, accountID, ids); err != nil {
			return err
		}
		if err := rows.RequestRatingRecompute(ctx, q, s.d.Now().UTC(), distinctProductIDs(products)...); err != nil {
			return err
		}
		return s.bust(ctx, stores, products)
	})
	return next, n, err
}

func (s *Service) withdrawImages(ctx context.Context, q *store.Queries, accountID int64, reviewIDs []uuid.UUID) error {
	imageRows, err := q.ListReviewImages(ctx, reviewIDs)
	if err != nil {
		return fmt.Errorf("review：列出附圖：%w", err)
	}
	images := rows.Images(imageRows)
	var published []uuid.UUID
	for _, id := range reviewIDs {
		for _, image := range images[id] {
			kept, err := s.d.Media.CopyToSecure(ctx, media.Uploader{ID: accountID}, image.AssetID)
			if apperr.KindOf(err) == apperr.KindNotFound {
				if err := q.MarkReviewImageWithdrawn(ctx, store.MarkReviewImageWithdrawnParams{ReviewID: id, AssetID: image.AssetID}); err != nil {
					return fmt.Errorf("review：標記評價 %s 的附圖已下架：%w", id, err)
				}
				continue
			}
			if err != nil {
				return fmt.Errorf("review：保留評價 %s 的附圖：%w", id, err)
			}
			if err := q.RepointReviewImage(ctx, store.RepointReviewImageParams{ReviewID: id, AssetID: image.AssetID, KeptAssetID: kept}); err != nil {
				return fmt.Errorf("review：改指評價 %s 的附圖副本：%w", id, err)
			}
			published = append(published, image.AssetID)
		}
	}
	return s.d.Media.MarkDeleted(ctx, published)
}

type hideWorker struct {
	river.WorkerDefaults[HideAuthorArgs]
	svc *Service
}

func (w *hideWorker) Work(ctx context.Context, job *river.Job[HideAuthorArgs]) error {
	return w.svc.Hide(ctx, job.Args.BuyerID)
}

func (w *hideWorker) Timeout(*river.Job[HideAuthorArgs]) time.Duration { return 5 * time.Minute }
