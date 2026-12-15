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

type Deps struct {
	Products     Products
	DB           *db.DB
	Jobs         jobs.Enqueuer
	Fingerprints FingerprintReader
	Candidates   CandidateSource
	StoreAccount func(context.Context, int64) (int64, error)
	Assess       func(context.Context, seller.AssessRepostInput) (seller.AssessRepostResult, error)
	Freeze       func(context.Context, model.Product, map[uuid.UUID]media.ImageFingerprint, int64) (seller.EvidenceSnapshotRef, error)
	Now          func() time.Time
}

var errNoReviewOpened = errors.New("screen: assessment opened no review")

type Service struct{ d Deps }

func New(d Deps) *Service { return &Service{d: d} }

func (s *Service) Bind(products Products, freeze func(context.Context, model.Product, map[uuid.UUID]media.ImageFingerprint, int64) (seller.EvidenceSnapshotRef, error)) {
	s.d.Products = products
	s.d.Freeze = freeze
}

type Args struct {
	ProductID uuid.UUID `json:"product_id"`
}

func (Args) Kind() string { return "catalog.screen_product" }

func (s *Service) Enqueue(ctx context.Context, productID uuid.UUID) error {
	if _, ok := db.TxFrom(ctx); !ok {
		return errors.New("catalog: screen job must be enqueued in the product write transaction")
	}
	if s.d.Jobs == nil {
		return errors.New("catalog: screen job enqueuer is not configured")
	}
	return s.d.Jobs.Enqueue(ctx, Args{ProductID: productID}, nil)
}

func (s *Service) Ready() error {
	if s.d.Products == nil || s.d.Fingerprints == nil || s.d.Candidates == nil || s.d.StoreAccount == nil || s.d.Assess == nil || s.d.Freeze == nil {
		return errors.New("catalog: screen dependencies are not configured")
	}
	return nil
}

func (s *Service) Screen(ctx context.Context, productID uuid.UUID) error {
	if _, ok := db.TxFrom(ctx); ok {
		return errors.New("catalog: screen must run outside a transaction")
	}
	if err := s.Ready(); err != nil {
		return err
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
