package purge

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/review/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/review/internal/rows"
	"github.com/Will413028/hawkr/backend/internal/modules/review/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
	"github.com/Will413028/hawkr/backend/internal/platform/revalidate"
)

const batchSize = 200

const sweepBatch = 100

const SweepInterval = 15 * time.Minute

type Stores interface {
	Store(ctx context.Context, storeID ids.StoreID) (seller.Store, error)
}

type Deps struct {
	DB           *db.DB
	Jobs         jobs.Enqueuer
	Media        model.Media
	Stores       Stores
	Buyers       Buyers
	Parties      retention.PartyAccounts
	NewID        func() uuid.UUID
	Now          func() time.Time
	Logger       *slog.Logger
	Preservation *preservation.Module
}

type Buyers interface {
	AccountIDByBuyerID(ctx context.Context, buyerID ids.BuyerID) (ids.AccountID, error)
}

type Service struct {
	d    Deps
	gate retention.Gate
}

func New(d Deps) *Service {
	return &Service{d: d, gate: retention.NewGate(d.Preservation, d.Parties)}
}

func (s *Service) q(ctx context.Context) *store.Queries { return store.New(s.d.DB.Conn(ctx)) }

type PurgeAuthorArgs struct {
	BuyerID ids.BuyerID `json:"buyer_id" river:"unique"`
}

func (PurgeAuthorArgs) Kind() string { return "review.purge_author" }

func (PurgeAuthorArgs) InsertOpts() river.InsertOpts {
	return jobs.UniqueByArgs(10)
}

func (s *Service) EnqueuePurge(ctx context.Context, buyerID ids.BuyerID) error {
	if buyerID.IsZero() {
		return fmt.Errorf("review：可清除的買家 %s 不合法", buyerID)
	}
	return s.enqueuePurge(ctx, buyerID)
}

func (s *Service) enqueuePurge(ctx context.Context, buyerID ids.BuyerID) error {
	opts := PurgeAuthorArgs{}.InsertOpts()
	return s.d.Jobs.Enqueue(ctx, PurgeAuthorArgs{BuyerID: buyerID}, &opts)
}

func (s *Service) Sweep(ctx context.Context) (int, error) {
	return jobs.EnqueuePages(ctx, s.d.DB, sweepBatch, func(ctx context.Context, after ids.BuyerID) ([]ids.BuyerID, error) {
		return s.q(ctx).ListErasableBuyersWithReviews(ctx, store.ListErasableBuyersWithReviewsParams{AfterID: after.UUID(), MaxRows: sweepBatch})
	}, s.enqueuePurge)
}

type authoredReview struct {
	buyerID ids.BuyerID
	row     store.LockBuyerReviewBatchRow
}

var purgeHolds = retention.Policy[authoredReview]{
	Job:    "review.purge_author",
	Buyers: func(r authoredReview) []ids.BuyerID { return retention.Self(r.buyerID) },
	Stores: func(r authoredReview) []ids.StoreID { return retention.Self(r.row.StoreID) },
}

func (s *Service) Purge(ctx context.Context, buyerID ids.BuyerID) error {
	_, err := retention.Drain(ctx, s.d.DB, s.gate, purgeHolds, batchSize,
		func(ctx context.Context, after uuid.UUID) ([]authoredReview, error) {
			locked, err := s.q(ctx).LockBuyerReviewBatch(ctx, store.LockBuyerReviewBatchParams{BuyerID: buyerID, AfterID: after, MaxRows: batchSize})
			if err != nil {
				return nil, fmt.Errorf("review：鎖定買家的評價：%w", err)
			}
			out := make([]authoredReview, len(locked))
			for i, r := range locked {
				out[i] = authoredReview{buyerID: buyerID, row: r}
			}
			return out, nil
		},
		func(r authoredReview) uuid.UUID { return r.row.ID },
		func(ctx context.Context, free, _ []authoredReview) (int64, error) {
			return int64(len(free)), s.purgeReviews(ctx, free)
		})
	return err
}

func (s *Service) purgeReviews(ctx context.Context, batch []authoredReview) error {
	if len(batch) == 0 {
		return nil
	}
	q := s.q(ctx)
	idList := make([]uuid.UUID, len(batch))
	stores, products := make([]ids.StoreID, 0, len(batch)), make([]ids.ProductID, 0, len(batch))
	for i, r := range batch {
		idList[i] = r.row.ID
		stores, products = append(stores, r.row.StoreID), append(products, r.row.ProductID)
	}
	imageRows, err := q.ListReviewImages(ctx, idList)
	if err != nil {
		return fmt.Errorf("review：列出附圖：%w", err)
	}
	images := rows.Images(imageRows)
	if _, err := q.DeleteReviewsByID(ctx, idList); err != nil {
		return fmt.Errorf("review：刪除評價：%w", err)
	}
	var assets []ids.AssetID
	for _, id := range idList {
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
}

func distinctProductIDs(productIDs []ids.ProductID) []ids.ProductID {
	out := slices.Clone(productIDs)
	slices.SortFunc(out, ids.ProductID.Compare)
	return slices.Compact(out)
}

func (s *Service) bust(ctx context.Context, storeIDs []ids.StoreID, productIDs []ids.ProductID) error {
	slices.SortFunc(storeIDs, ids.StoreID.Compare)
	slices.SortFunc(productIDs, ids.ProductID.Compare)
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
