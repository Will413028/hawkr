package repost

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

type Owner interface {
	MatchContent(context.Context, contentkind.ContentRef, ids.MeasureID, ...ids.BankEntryID) (contentmatch.ContentHit, error)
	FreezeMatched(context.Context, contentkind.ContentRef, string) (contentkind.EvidenceSnapshotRef, bool, error)
	ReleaseHold(context.Context, contentkind.ContentRef, string) error
	ListScreenable(context.Context, []ids.AccountID, uuid.UUID, int32) ([]uuid.UUID, error)
}

type Decisions interface {
	LockRepostParties(context.Context, ids.StoreID, contentmatch.Candidate) (bool, error)
	AssessRepostInTx(context.Context, sanction.AssessRepostInput) (sanction.AssessRepostResult, error)
	DisabledSamples(context.Context, ids.MatchCorrectionID) ([]ids.BankEntryID, error)
	ReassessContent(context.Context, contentkind.ContentRef, ids.MatchCorrectionID) error
}

type Samples interface {
	SampleScope(context.Context, ids.MeasureID) (contentmatch.SampleScope, error)
	ContentsAffectedBy(context.Context, []ids.BankEntryID, contentkind.ContentRef, int32) ([]contentkind.ContentRef, error)
}

type Deps struct {
	DB       *db.DB
	Owners   map[contentkind.Kind]Owner
	Measures Decisions
	Samples  Samples
	Jobs     jobs.Enqueuer
	Logger   *slog.Logger
}

type Service struct{ d Deps }

func New(d Deps) *Service { return &Service{d: d} }

const (
	sourceAttempts         = 3
	exhaustedRetryInterval = time.Hour
)

var (
	errNoDecision = errors.New("repost: nothing to decide")
	errSourceGone = errors.New("repost: the matched source is no longer enforced")
	errStale      = errors.New("repost: the content changed since it was matched")
)

func (s *Service) owner(kind contentkind.Kind) (Owner, error) {
	owner, ok := s.d.Owners[kind]
	if !ok {
		return nil, apperr.DeveloperOnly(apperr.KindInvalidInput, fmt.Sprintf("content kind %q is not screened", kind))
	}
	return owner, nil
}

func (s *Service) Screen(ctx context.Context, args Args) error {
	if _, ok := db.TxFrom(ctx); ok {
		return errors.New("moderation: screen must run outside a transaction")
	}
	owner, err := s.owner(args.ContentKind)
	if err != nil {
		return err
	}
	identity, err := s.screen(ctx, owner, args)
	if err == nil || identity == "" || args.Backfilled() || !isTerminal(err) {
		return err
	}
	if releaseErr := owner.ReleaseHold(ctx, contentkind.ContentRef{Kind: args.ContentKind, ID: args.ContentID}, identity); releaseErr != nil {
		return fmt.Errorf("repost: release the hold of content %s before cancelling (%s): %s", args.ContentID, err.Error(), releaseErr.Error())
	}
	return err
}

func (s *Service) screen(ctx context.Context, owner Owner, args Args) (string, error) {
	for range sourceAttempts {
		hit, err := owner.MatchContent(ctx, contentkind.ContentRef{Kind: args.ContentKind, ID: args.ContentID}, args.MeasureID)
		if err != nil {
			return hit.Identity, err
		}
		if !hit.Found {
			if args.Backfilled() || hit.Identity == "" {
				return "", nil
			}
			return hit.Identity, owner.ReleaseHold(ctx, contentkind.ContentRef{Kind: args.ContentKind, ID: args.ContentID}, hit.Identity)
		}
		err = s.decide(ctx, owner, args, hit)
		switch {
		case errors.Is(err, errSourceGone):
			continue
		case errors.Is(err, errStale):
			return "", nil
		case errors.Is(err, errNoDecision):
			if args.Backfilled() {
				return "", nil
			}
			return hit.Identity, owner.ReleaseHold(ctx, contentkind.ContentRef{Kind: args.ContentKind, ID: args.ContentID}, hit.Identity)
		}
		return hit.Identity, err
	}
	return "", fmt.Errorf("repost: the source of content %s kept disappearing after %d matches", args.ContentID, sourceAttempts)
}

func (s *Service) decide(ctx context.Context, owner Owner, args Args, hit contentmatch.ContentHit) error {
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		enforced, err := s.d.Measures.LockRepostParties(ctx, hit.StoreID, hit.Candidate)
		if err != nil {
			return err
		}
		if !enforced {
			return errSourceGone
		}
		evidence, current, err := owner.FreezeMatched(ctx, contentkind.ContentRef{Kind: args.ContentKind, ID: args.ContentID}, hit.Identity)
		if err != nil {
			return err
		}
		if !current {
			return errStale
		}
		result, err := s.d.Measures.AssessRepostInTx(ctx, sanction.AssessRepostInput{
			StoreID: hit.StoreID, Content: contentkind.ContentRef{Kind: args.ContentKind, ID: args.ContentID}, Identity: hit.Identity, EvidenceRef: &evidence,
			Candidate: hit.Candidate, PDQDistance: hit.PDQDistance, TitleJaccard: hit.TitleJaccard, ContentAssetID: hit.ContentAssetID, ReviewOnly: args.Backfilled(),
		})
		if err != nil {
			return err
		}
		if result.Action == sanction.AssessActionNone {
			return errNoDecision
		}
		if args.Backfilled() {
			return nil
		}
		return owner.ReleaseHold(ctx, contentkind.ContentRef{Kind: args.ContentKind, ID: args.ContentID}, hit.Identity)
	})
}

func AddWorkers(workers *river.Workers, service *Service) {
	river.AddWorker(workers, &worker{service: service})
	river.AddWorker(workers, &backfillWorker{service: service})
	river.AddWorker(workers, &rematchWorker{service: service})
	river.AddWorker(workers, &reassessWorker{service: service})
}

var terminal = []apperr.Kind{apperr.KindInvalidInput, apperr.KindNotFound, apperr.KindFailedPrecondition, apperr.KindPermissionDenied}

func isTerminal(err error) bool { return slices.Contains(terminal, apperr.KindOf(err)) }

type worker struct {
	river.WorkerDefaults[Args]
	service *Service
}

func (s *Service) outcome(ctx context.Context, err error, exhausted bool, report func(error)) error {
	if err != nil && isTerminal(err) {
		return river.JobCancel(err)
	}
	if err != nil && exhausted {
		report(err)
		return river.JobSnooze(exhaustedRetryInterval)
	}
	return err
}

func (w *worker) Work(ctx context.Context, job *river.Job[Args]) error {
	err := w.service.Screen(ctx, job.Args)
	return w.service.outcome(ctx, err, job.Attempt >= job.MaxAttempts, func(err error) {
		w.service.d.Logger.ErrorContext(ctx, "moderation.repost_screen_failing", "content_kind", job.Args.ContentKind, "content_id", job.Args.ContentID, "error", err)
	})
}

func (w *worker) Timeout(*river.Job[Args]) time.Duration { return 2 * time.Minute }
