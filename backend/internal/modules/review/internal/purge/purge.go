package purge

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/review/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/review/internal/rows"
	"github.com/Will413028/hawkr/backend/internal/modules/review/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/revalidate"
)

const batchSize = 200

const sweepBatch = 100

const SweepInterval = 15 * time.Minute

type Stores interface {
	Store(ctx context.Context, storeID int64) (seller.Store, error)
}

type Buyers interface {
	AccountIDByBuyerID(ctx context.Context, buyerID int64) (int64, error)
}

type Deps struct {
	DB     *db.DB
	Jobs   jobs.Enqueuer
	Media  model.Media
	Stores Stores
	Buyers Buyers
	NewID  func() uuid.UUID
	Now    func() time.Time
	Logger *slog.Logger
}

type Service struct {
	d    Deps
	pres *preservation.Registry
}

func New(d Deps) *Service { return &Service{d: d, pres: preservation.New(d.DB, d.Now)} }

func (s *Service) q(ctx context.Context) *store.Queries { return store.New(s.d.DB.Conn(ctx)) }

type PurgeAuthorArgs struct {
	BuyerID int64 `json:"buyer_id" river:"unique"`
}

func (PurgeAuthorArgs) Kind() string { return "review.purge_author" }

func (PurgeAuthorArgs) InsertOpts() river.InsertOpts {
	return jobs.UniqueByArgs(10)
}

func (s *Service) EnqueuePurge(ctx context.Context, buyerID int64) error {
	if buyerID <= 0 {
		return fmt.Errorf("review：可清除的買家 %d 不合法", buyerID)
	}
	return s.enqueuePurge(ctx, buyerID)
}

func (s *Service) enqueuePurge(ctx context.Context, buyerID int64) error {
	opts := PurgeAuthorArgs{}.InsertOpts()
	return s.d.Jobs.Enqueue(ctx, PurgeAuthorArgs{BuyerID: buyerID}, &opts)
}

func (s *Service) Sweep(ctx context.Context) (int, error) {
	total := 0
	after := int64(0)
	for {
		var ids []int64
		err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
			var err error
			ids, err = s.q(ctx).ListErasableBuyersWithReviews(ctx, store.ListErasableBuyersWithReviewsParams{AfterID: after, MaxRows: sweepBatch})
			if err != nil {
				return err
			}
			for _, id := range ids {
				if err := s.enqueuePurge(ctx, id); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return total, err
		}
		total += len(ids)
		if len(ids) < sweepBatch {
			return total, nil
		}
		after = ids[len(ids)-1]
	}
}

func (s *Service) Purge(ctx context.Context, buyerID int64) error {
	var after uuid.UUID
	for {
		next, n, err := s.purgeBatch(ctx, buyerID, after)
		if err != nil {
			return err
		}
		if n < batchSize {
			return nil
		}
		after = next
	}
}

func (s *Service) releasable(ctx context.Context, buyerID int64, batch []store.LockBuyerReviewBatchRow) ([]store.LockBuyerReviewBatchRow, error) {
	storeIDs := make([]int64, len(batch))
	for i, r := range batch {
		storeIDs[i] = r.StoreID
	}
	held, err := s.pres.HeldParties(ctx, preservation.PartyAccounts{Buyer: s.d.Buyers.AccountIDByBuyerID, Store: s.storeAccount}, []int64{buyerID}, storeIDs, s.d.Now().UTC())
	if err != nil {
		return nil, fmt.Errorf("review：讀取依法保留：%w", err)
	}
	if held.Buyers[buyerID] {
		return nil, nil
	}
	return slices.DeleteFunc(slices.Clone(batch), func(r store.LockBuyerReviewBatchRow) bool { return held.Stores[r.StoreID] }), nil
}

func (s *Service) storeAccount(ctx context.Context, storeID int64) (int64, error) {
	st, err := s.d.Stores.Store(ctx, storeID)
	return st.AccountID, err
}

func (s *Service) purgeBatch(ctx context.Context, buyerID int64, after uuid.UUID) (uuid.UUID, int, error) {
	var next uuid.UUID
	n := 0
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		next, n = uuid.UUID{}, 0
		q := s.q(ctx)
		locked, err := q.LockBuyerReviewBatch(ctx, store.LockBuyerReviewBatchParams{BuyerID: buyerID, AfterID: after, MaxRows: batchSize})
		if err != nil {
			return fmt.Errorf("review：鎖定買家的評價：%w", err)
		}
		if len(locked) == 0 {
			return nil
		}
		next, n = locked[len(locked)-1].ID, len(locked)
		batch, err := s.releasable(ctx, buyerID, locked)
		if err != nil || len(batch) == 0 {
			return err
		}
		ids := make([]uuid.UUID, len(batch))
		stores, products := make([]int64, 0, len(batch)), make([]uuid.UUID, 0, len(batch))
		for i, r := range batch {
			ids[i] = r.ID
			stores, products = append(stores, r.StoreID), append(products, r.ProductID)
		}
		imageRows, err := q.ListReviewImages(ctx, ids)
		if err != nil {
			return fmt.Errorf("review：列出附圖：%w", err)
		}
		images := rows.Images(imageRows)
		if _, err := q.DeleteReviewsByID(ctx, ids); err != nil {
			return fmt.Errorf("review：刪除評價：%w", err)
		}
		var assets []uuid.UUID
		for _, id := range ids {
			for _, im := range images[id] {
				assets = append(assets, im.AssetID)
			}
		}
		if err := s.d.Media.MarkDeleted(ctx, assets); err != nil {
			return err
		}
		if err := rows.RequestRatingRecompute(ctx, q, s.d.Now().UTC(), distinctProductIDs(products)...); err != nil {
			return err
		}
		return s.bust(ctx, stores, products)
	})
	return next, n, err
}

func distinctProductIDs(productIDs []uuid.UUID) []uuid.UUID {
	out := slices.Clone(productIDs)
	slices.SortFunc(out, uuid.UUID.Compare)
	return slices.Compact(out)
}

func (s *Service) bust(ctx context.Context, storeIDs []int64, productIDs []uuid.UUID) error {
	slices.Sort(storeIDs)
	slices.SortFunc(productIDs, uuid.UUID.Compare)
	var tags []string
	for _, id := range slices.Compact(productIDs) {
		tags = append(tags, revalidate.ProductTag(id))
	}
	for _, id := range slices.Compact(storeIDs) {
		st, err := s.d.Stores.Store(ctx, id)
		switch {
		case err == nil:
			tags = append(tags, revalidate.StoreTags(st.StoreID, st.StoreCode)...)
		case apperr.KindOf(err) == apperr.KindNotFound:
		default:
			return err
		}
	}
	return s.d.Jobs.Enqueue(ctx, revalidate.Args{Tags: tags}, nil)
}

type worker struct {
	river.WorkerDefaults[PurgeAuthorArgs]
	svc *Service
}

func (w *worker) Work(ctx context.Context, job *river.Job[PurgeAuthorArgs]) error {
	return w.svc.Purge(ctx, job.Args.BuyerID)
}

func (w *worker) Timeout(*river.Job[PurgeAuthorArgs]) time.Duration { return 5 * time.Minute }

func AddWorkers(workers *river.Workers, s *Service) {
	river.AddWorker(workers, &hideWorker{svc: s})
	river.AddWorker(workers, &hideSweepWorker{svc: s})
	river.AddWorker(workers, &worker{svc: s})
	river.AddWorker(workers, &sweepWorker{svc: s})
}

type SweepArgs struct{}

func (SweepArgs) Kind() string { return "review.purge_sweep" }

func (SweepArgs) InsertOpts() river.InsertOpts {
	o := jobs.SweepOpts(SweepInterval)
	o.MaxAttempts = 1
	return o
}

type sweepWorker struct {
	river.WorkerDefaults[SweepArgs]
	svc *Service
}

func (w *sweepWorker) Work(ctx context.Context, _ *river.Job[SweepArgs]) error {
	_, err := w.svc.Sweep(ctx)
	return err
}

func (w *sweepWorker) Timeout(*river.Job[SweepArgs]) time.Duration { return time.Minute }

func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{river.NewPeriodicJob(
		river.PeriodicInterval(SweepInterval),
		func() (river.JobArgs, *river.InsertOpts) { return SweepArgs{}, nil },
		&river.PeriodicJobOpts{ID: "review.purge_sweep", RunOnStart: true},
	), river.NewPeriodicJob(
		river.PeriodicInterval(SweepInterval),
		func() (river.JobArgs, *river.InsertOpts) { return HideSweepArgs{}, nil },
		&river.PeriodicJobOpts{ID: "review.hide_sweep", RunOnStart: true},
	)}
}
