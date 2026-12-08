package screen

import (
	"context"
	"errors"
	"slices"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

type FingerprintReader interface {
	ImageFingerprints(context.Context, db.DBTX, []uuid.UUID) (map[uuid.UUID]media.ImageFingerprint, error)
}

type CandidateSource interface {
	Candidates(context.Context, db.DBTX, time.Time, int64, contentkind.Kind) ([]contentmatch.Candidate, error)
}

type Freeze func(context.Context, store.SocialPost, map[uuid.UUID]media.ImageFingerprint, int64) (seller.EvidenceSnapshotRef, error)

type Deps struct {
	DB           *db.DB
	Jobs         jobs.Enqueuer
	Fingerprints FingerprintReader
	Candidates   CandidateSource
	StoreAccount func(context.Context, int64) (int64, error)
	Assess       func(context.Context, seller.AssessRepostInput) (seller.AssessRepostResult, error)
	Freeze       Freeze
	Unchanged    func(context.Context, store.SocialPost, seller.EvidenceSnapshotRef) (bool, error)
	OpenReview   func(context.Context, uuid.UUID) (bool, error)
	Now          func() time.Time
}

type Service struct{ d Deps }

func New(d Deps) *Service { return &Service{d: d} }

type Args struct {
	PostID uuid.UUID                   `json:"post_id"`
	Since  *seller.EvidenceSnapshotRef `json:"since,omitempty"`
}

func (Args) Kind() string { return "social.screen_post" }

func (s *Service) Enqueue(ctx context.Context, postID uuid.UUID) error {
	return s.EnqueueSince(ctx, postID, nil)
}

func (s *Service) EnqueueSince(ctx context.Context, postID uuid.UUID, since *seller.EvidenceSnapshotRef) error {
	if _, ok := db.TxFrom(ctx); !ok {
		return errors.New("social: screen job must be enqueued in the post write transaction")
	}
	if s.d.Jobs == nil {
		return errors.New("social: screen job enqueuer is not configured")
	}
	return s.d.Jobs.Enqueue(ctx, Args{PostID: postID, Since: since}, nil)
}

func (s *Service) Ready() error {
	if s.d.DB == nil || s.d.Fingerprints == nil || s.d.Candidates == nil || s.d.StoreAccount == nil || s.d.Assess == nil || s.d.Freeze == nil || s.d.Unchanged == nil || s.d.OpenReview == nil || s.d.Now == nil {
		return errors.New("social: screen dependencies are not configured")
	}
	return nil
}

func (s *Service) Screen(ctx context.Context, postID uuid.UUID, since *seller.EvidenceSnapshotRef) error {
	if _, ok := db.TxFrom(ctx); ok {
		return errors.New("social: screen must run outside a transaction")
	}
	if err := s.Ready(); err != nil {
		return err
	}
	conn := s.d.DB.Conn(ctx)
	row, err := store.New(conn).GetPost(ctx, postID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	p := row.SocialPost
	if model.PostStatus(p.Status) != model.StatusPublished || p.ImageAssetID == nil {
		return nil
	}
	if since != nil {
		unchanged, err := s.d.Unchanged(ctx, p, *since)
		if err != nil || unchanged {
			return err
		}
	}
	byAsset, err := s.d.Fingerprints.ImageFingerprints(ctx, conn, []uuid.UUID{*p.ImageAssetID})
	if err != nil {
		return err
	}
	fp, ok := byAsset[*p.ImageAssetID]
	if !ok {
		return nil
	}
	accountID, err := s.d.StoreAccount(ctx, p.StoreID)
	if err != nil {
		return err
	}
	candidates, err := s.d.Candidates.Candidates(ctx, conn, s.d.Now(), accountID, contentkind.Post)
	if err != nil {
		return err
	}
	hit, ok := contentmatch.BestMatch(candidates, []contentmatch.ImageFingerprint{{Hash: fp.Hash, Quality: fp.Quality}}, p.Body)
	if !ok {
		return nil
	}
	if open, err := s.d.OpenReview(ctx, p.ID); err != nil || open {
		return err
	}
	if down, err := store.New(conn).PostIsTakenDown(ctx, &p.ID); err != nil || down {
		return err
	}
	var evidence seller.EvidenceSnapshotRef
	if err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		evidence, err = s.d.Freeze(ctx, p, byAsset, accountID)
		return err
	}); err != nil {
		return err
	}
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		_, err := s.d.Assess(ctx, seller.AssessRepostInput{
			StoreID: p.StoreID, Content: seller.ContentRef{Kind: seller.ContentPost, ID: p.ID}, EvidenceRef: &evidence,
			Candidate: hit.Candidate, PDQDistance: hit.PDQDistance, TitleJaccard: hit.TitleJaccard,
		})
		return err
	})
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
	err := w.service.Screen(ctx, job.Args.PostID, job.Args.Since)
	if err != nil && slices.Contains(terminal, apperr.KindOf(err)) {
		return river.JobCancel(err)
	}
	return err
}

func (w *worker) Timeout(*river.Job[Args]) time.Duration { return 2 * time.Minute }
