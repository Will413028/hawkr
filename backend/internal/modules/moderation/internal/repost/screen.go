package repost

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

type Owner interface {
	MatchContent(context.Context, uuid.UUID) (contentmatch.ContentHit, bool, error)
	FreezeMatched(context.Context, uuid.UUID, string) (contentkind.EvidenceSnapshotRef, bool, error)
}

type Decisions interface {
	LockRepostParties(context.Context, int64, contentmatch.Candidate) (bool, error)
	AssessRepostInTx(context.Context, sanction.AssessRepostInput) (sanction.AssessRepostResult, error)
}

type Deps struct {
	DB       *db.DB
	Owners   map[contentkind.Kind]Owner
	Measures Decisions
}

type Service struct{ d Deps }

func New(d Deps) *Service { return &Service{d: d} }

var errNoDecision = errors.New("repost: nothing to decide")

func (s *Service) Screen(ctx context.Context, args Args) error {
	if _, ok := db.TxFrom(ctx); ok {
		return errors.New("moderation: screen must run outside a transaction")
	}
	owner, ok := s.d.Owners[args.ContentKind]
	if !ok {
		return apperr.DeveloperOnly(apperr.KindInvalidInput, fmt.Sprintf("content kind %q is not screened", args.ContentKind))
	}
	hit, ok, err := owner.MatchContent(ctx, args.ContentID)
	if err != nil || !ok {
		return err
	}
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		enforced, err := s.d.Measures.LockRepostParties(ctx, hit.StoreID, hit.Candidate)
		if err != nil {
			return err
		}
		if !enforced {
			return errNoDecision
		}
		evidence, current, err := owner.FreezeMatched(ctx, args.ContentID, hit.Identity)
		if err != nil {
			return err
		}
		if !current {
			return errNoDecision
		}
		result, err := s.d.Measures.AssessRepostInTx(ctx, sanction.AssessRepostInput{
			StoreID: hit.StoreID, Content: contentkind.ContentRef{Kind: args.ContentKind, ID: args.ContentID}, EvidenceRef: &evidence,
			Candidate: hit.Candidate, PDQDistance: hit.PDQDistance, TitleJaccard: hit.TitleJaccard,
		})
		if err != nil {
			return err
		}
		if result.Action == sanction.AssessActionNone {
			return errNoDecision
		}
		return nil
	})
	if errors.Is(err, errNoDecision) {
		return nil
	}
	return err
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
	err := w.service.Screen(ctx, job.Args)
	if err != nil && slices.Contains(terminal, apperr.KindOf(err)) {
		return river.JobCancel(err)
	}
	return err
}

func (w *worker) Timeout(*river.Job[Args]) time.Duration { return 2 * time.Minute }
