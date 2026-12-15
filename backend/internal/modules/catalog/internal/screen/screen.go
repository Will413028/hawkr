package screen

import (
	"context"
	"errors"
	"slices"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

type Products interface {
	GetAdmin(context.Context, uuid.UUID) (model.Product, error)
}

type FingerprintReader interface {
	ImageFingerprints(context.Context, db.DBTX, []uuid.UUID) (map[uuid.UUID]media.ImageFingerprint, error)
}

type CandidateSource interface {
	Candidates(context.Context, db.DBTX, time.Time, int64, contentkind.Kind) ([]contentmatch.Candidate, error)
}

type Freezer func(context.Context, model.Product, map[uuid.UUID]media.ImageFingerprint, int64) (seller.EvidenceSnapshotRef, error)

type Deps struct {
	Products     Products
	DB           *db.DB
	Fingerprints FingerprintReader
	Candidates   CandidateSource
	StoreAccount func(context.Context, int64) (int64, error)
	Assess       func(context.Context, seller.AssessRepostInput) (seller.AssessRepostResult, error)
	Freeze       Freezer
	Now          func() time.Time
}

var errNoReviewOpened = errors.New("screen: assessment opened no review")

type Service struct{ d Deps }

func New(d Deps) *Service {
	switch {
	case d.Products == nil:
		panic("catalog screen: Products is required")
	case d.DB == nil:
		panic("catalog screen: DB is required")
	case d.Fingerprints == nil:
		panic("catalog screen: Fingerprints is required")
	case d.Candidates == nil:
		panic("catalog screen: Candidates is required")
	case d.StoreAccount == nil:
		panic("catalog screen: StoreAccount is required")
	case d.Assess == nil:
		panic("catalog screen: Assess is required")
	case d.Freeze == nil:
		panic("catalog screen: Freeze is required")
	case d.Now == nil:
		panic("catalog screen: Now is required")
	}
	return &Service{d: d}
}

type Args struct {
	ProductID uuid.UUID `json:"product_id" river:"unique"`
	Version   int64     `json:"version" river:"unique"`
	Trigger   string    `json:"trigger,omitempty" river:"unique"`
}

func (Args) Kind() string { return "catalog.screen_product" }

func (Args) InsertOpts() river.InsertOpts { return jobs.UniqueByArgs(0) }

type Enqueuer struct{ jobs jobs.Enqueuer }

func NewEnqueuer(j jobs.Enqueuer) *Enqueuer {
	if j == nil {
		panic("catalog screen: job enqueuer is required")
	}
	return &Enqueuer{jobs: j}
}

func (e *Enqueuer) Enqueue(ctx context.Context, productID uuid.UUID, version int64) error {
	return e.enqueue(ctx, Args{ProductID: productID, Version: version})
}

func (e *Enqueuer) Rescreen(ctx context.Context, productID uuid.UUID, version int64, trigger uuid.UUID) error {
	return e.enqueue(ctx, Args{ProductID: productID, Version: version, Trigger: trigger.String()})
}

func (e *Enqueuer) enqueue(ctx context.Context, args Args) error {
	if _, ok := db.TxFrom(ctx); !ok {
		return errors.New("catalog: screen job must be enqueued in the product write transaction")
	}
	opts := Args{}.InsertOpts()
	return e.jobs.Enqueue(ctx, args, &opts)
}

func (s *Service) Screen(ctx context.Context, productID uuid.UUID) error {
	if _, ok := db.TxFrom(ctx); ok {
		return errors.New("catalog: screen must run outside a transaction")
	}
	p, err := s.d.Products.GetAdmin(ctx, productID)
	if errors.Is(err, model.ErrProductNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if p.Status == model.StatusDraft {
		return nil
	}
	assetIDs := imageIDs(p)
	if len(assetIDs) == 0 {
		return nil
	}
	conn := s.d.DB.Conn(ctx)
	byAsset, err := s.d.Fingerprints.ImageFingerprints(ctx, conn, assetIDs)
	if err != nil {
		return err
	}
	fingerprints := make([]contentmatch.ImageFingerprint, 0, len(byAsset))
	for _, id := range assetIDs {
		if fp, ok := byAsset[id]; ok {
			fingerprints = append(fingerprints, contentmatch.ImageFingerprint{Hash: fp.Hash, Quality: fp.Quality})
		}
	}
	if len(fingerprints) == 0 {
		return nil
	}
	accountID, err := s.d.StoreAccount(ctx, p.StoreID)
	if err != nil {
		return err
	}
	candidates, err := s.d.Candidates.Candidates(ctx, conn, s.d.Now(), accountID, contentkind.Product)
	if err != nil {
		return err
	}
	hit, ok := contentmatch.BestMatch(candidates, fingerprints, p.Title)
	if !ok {
		return nil
	}
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		evidence, err := s.d.Freeze(ctx, p, byAsset, accountID)
		if err != nil {
			return err
		}
		result, err := s.d.Assess(ctx, seller.AssessRepostInput{
			StoreID: p.StoreID, Content: seller.ContentRef{Kind: seller.ContentProduct, ID: p.ID}, EvidenceRef: &evidence,
			Candidate: hit.Candidate, PDQDistance: hit.PDQDistance, TitleJaccard: hit.TitleJaccard,
		})
		if err != nil {
			return err
		}
		if result.Action == seller.AssessActionNone {
			return errNoReviewOpened
		}
		return nil
	})
	if errors.Is(err, errNoReviewOpened) {
		return nil
	}
	return err
}

func imageIDs(p model.Product) []uuid.UUID {
	out := make([]uuid.UUID, 0, len(p.Gallery)+len(p.Description))
	add := func(image *model.Image) {
		if image != nil && image.AssetID != uuid.Nil() && !slices.Contains(out, image.AssetID) {
			out = append(out, image.AssetID)
		}
	}
	for i := range p.Gallery {
		add(&p.Gallery[i])
	}
	for i := range p.Description {
		add(p.Description[i].Image)
	}
	slices.SortFunc(out, func(a, b uuid.UUID) int { return a.Compare(b) })
	return out
}

func AddWorkers(workers *river.Workers, service *Service) {
	river.AddWorker(workers, &worker{service: service})
}

var terminal = []apperr.Kind{apperr.KindInvalidInput, apperr.KindNotFound, apperr.KindFailedPrecondition, apperr.KindPermissionDenied}

type worker struct {
	river.WorkerDefaults[Args]
	service *Service
}

func (w *worker) Work(ctx context.Context, job *river.Job[Args]) error {
	err := w.service.Screen(ctx, job.Args.ProductID)
	if err != nil && slices.Contains(terminal, apperr.KindOf(err)) {
		return river.JobCancel(err)
	}
	return err
}

func (w *worker) Timeout(*river.Job[Args]) time.Duration { return 2 * time.Minute }
