package review

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"log/slog"
	"maps"
	"slices"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/review/internal/evidence"
	"github.com/Will413028/hawkr/backend/internal/modules/review/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/review/internal/purge"
	"github.com/Will413028/hawkr/backend/internal/modules/review/internal/rating"
	"github.com/Will413028/hawkr/backend/internal/modules/review/internal/read"
	"github.com/Will413028/hawkr/backend/internal/modules/review/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/review/internal/write"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/required"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

//go:embed db/migrations/*.sql db/migrations/atlas.sum
var migrationFiles embed.FS

func Migrations() fs.FS {
	sub, err := fs.Sub(migrationFiles, "db/migrations")
	if err != nil {
		panic(err)
	}
	return sub
}

var ErrOrderNotFound = model.ErrOrderNotFound

type Deps struct {
	DB     *db.DB
	Events *events.Bus

	Media   *media.Module
	Jobs    *jobs.Client
	Buyers  *buyer.Module
	Stores  *seller.Module
	Orders  *ordering.Reader
	Catalog *catalog.Module

	NewID func() uuid.UUID

	Now          func() time.Time
	Logger       *slog.Logger
	Preservation *preservation.Module
}

type ports struct {
	DB     *db.DB
	Events *events.Bus

	Media   model.Media
	Jobs    jobs.Enqueuer
	Buyers  write.Buyers
	Stores  write.Stores
	Parties retention.PartyAccounts
	Orders  model.Orders
	Catalog model.Catalog

	NewID func() uuid.UUID

	Now          func() time.Time
	Logger       *slog.Logger
	Preservation *preservation.Module
}

type (
	Review         = model.Review
	ReviewStore    = model.ReviewStore
	ReportedReview = model.ReportedReview
	Image          = model.Image
	Reply          = model.Reply
	Cursor         = model.Cursor
	Page           = model.Page
	Filter         = model.Filter
	SubmitInput    = model.SubmitInput
	ReplyInput     = model.ReplyInput
	ContentPreview = model.ContentPreview

	TakedownContentError = write.TakedownContentError
	EvidenceSnapshot     = evidence.Snapshot
	EvidenceExcerpt      = evidence.Excerpt
	EvidenceContent      = evidence.Content
	EvidenceImage        = evidence.Image
	EvidenceRef          = evidence.Ref
	EvidenceFreezeInput  = evidence.FreezeInput
	ReportEvidenceInput  = evidence.ReportInput
	EvidenceTarget       = evidence.Target
	ProductStats         = model.ProductStats
	StoreStats           = model.StoreStats
	StoreRating          = model.StoreRating
	OrderForReview       = model.OrderForReview
	OrderItem            = model.OrderItem
	ItemState            = model.ItemState
	StateCandidate       = model.StateCandidate
	Reason               = model.Reason
	ReviewCreated        = model.ReviewCreated
)

const (
	MaxContentRunes          = model.MaxContentRunes
	MaxImages                = model.MaxImages
	MaxPageSize              = model.MaxPageSize
	MaxStoreRatingStatsBatch = model.MaxStoreRatingStatsBatch
	OrderStatusCompleted     = model.OrderStatusCompleted
	ReviewWindow             = model.ReviewWindow

	ItemReviewable    = model.ItemReviewable
	ItemReviewed      = model.ItemReviewed
	ItemNotReviewable = model.ItemNotReviewable

	ReasonAlreadyExists      = model.ReasonAlreadyExists
	ReasonOrderNotFound      = model.ReasonOrderNotFound
	ReasonOrderNotReviewable = model.ReasonOrderNotReviewable
	ReasonItemHasNoProduct   = model.ReasonItemHasNoProduct
	ReasonWindowExpired      = model.ReasonWindowExpired
	ReasonHidden             = model.ReasonHidden
	ReasonReplyTakenDown     = model.ReasonReplyTakenDown
	ReasonModerationRejected = model.ReasonModerationRejected
)

func ReasonOf(err error) Reason { return model.ReasonOf(err) }

type Module struct {
	write    *write.Service
	read     *read.Service
	purge    *purge.Service
	rating   *rating.Service
	evidence *evidence.Service
}

func New(d Deps) *Module {
	required.Deps("review.New", map[string]bool{"DB": d.DB == nil, "Events": d.Events == nil, "Media": d.Media == nil, "Jobs": d.Jobs == nil, "Buyers": d.Buyers == nil, "Stores": d.Stores == nil, "Orders": d.Orders == nil, "Catalog": d.Catalog == nil, "NewID": d.NewID == nil, "Now": d.Now == nil, "Preservation": d.Preservation == nil})
	return newModule(portsOf(d))
}

func portsOf(d Deps) ports {
	return ports{
		Preservation: d.Preservation,
		DB:           d.DB, Events: d.Events, Media: d.Media, Jobs: d.Jobs, Buyers: d.Buyers, Stores: d.Stores, Orders: reviewOrders{d.Orders},
		Catalog: d.Catalog, NewID: d.NewID, Now: d.Now, Logger: d.Logger,
		Parties: retention.PartyAccounts{Buyers: buyer.AccountLookup(d.DB), Stores: seller.AccountLookup(d.DB)},
	}
}

func newModule(d ports) *Module {
	if d.Now == nil || d.NewID == nil {
		panic("review: Now 與 NewID 是必要的")
	}
	if d.Orders == nil || d.Buyers == nil || d.Stores == nil || d.Catalog == nil {
		panic("review: Orders、Buyers、Stores 與 Catalog 是必要的")
	}
	required.Deps("review.newModule", map[string]bool{"Logger": d.Logger == nil})
	return &Module{
		evidence: evidence.New(d.DB, d.Preservation, d.Media, d.Parties, d.Now, d.NewID),
		write: write.New(write.Deps{
			DB: d.DB, Events: d.Events, Media: d.Media, Jobs: d.Jobs, Buyers: d.Buyers, Stores: d.Stores, Orders: d.Orders,
			NewID: d.NewID, Now: d.Now, Logger: d.Logger,
		}),
		read:   read.New(read.Deps{DB: d.DB}),
		rating: rating.New(rating.Deps{DB: d.DB, Jobs: d.Jobs, Catalog: d.Catalog, Stores: d.Stores, NewID: d.NewID, Now: d.Now, Logger: d.Logger}),
		purge: purge.New(purge.Deps{Preservation: d.Preservation, Parties: d.Parties,
			DB: d.DB, Jobs: d.Jobs, Media: d.Media, Stores: d.Stores, Buyers: d.Buyers, NewID: d.NewID, Now: d.Now, Logger: d.Logger,
		}),
	}
}

func (m *Module) Submit(ctx context.Context, in SubmitInput) (Review, error) {
	return m.write.Submit(ctx, in)
}

func (m *Module) ItemStates(ctx context.Context, buyerID ids.BuyerID, items []StateCandidate) (map[ids.OrderItemID]ItemState, error) {
	return m.write.ItemStates(ctx, buyerID, items)
}

func (m *Module) Reply(ctx context.Context, in ReplyInput) (Review, error) {
	return m.write.Reply(ctx, in)
}

func (m *Module) ContentPreviews(ctx context.Context, reviewIDs []uuid.UUID) ([]ContentPreview, error) {
	return m.read.ContentPreviews(ctx, reviewIDs)
}

func (m *Module) ListProductReviews(ctx context.Context, productID ids.ProductID, viewerBuyerID ids.BuyerID, f Filter, after *Cursor, size int32) (Page, error) {
	return m.read.ListProductReviews(ctx, productID, viewerBuyerID, f, after, size)
}

func (m *Module) ListStoreReviews(ctx context.Context, storeID ids.StoreID, viewerBuyerID ids.BuyerID, f Filter, after *Cursor, size int32) (Page, error) {
	return m.read.ListStoreReviews(ctx, storeID, viewerBuyerID, f, after, size)
}

func (m *Module) ListOwnStoreReviews(ctx context.Context, storeID ids.StoreID, f Filter, after *Cursor, size int32) (Page, error) {
	return m.read.ListOwnStoreReviews(ctx, storeID, f, after, size)
}

func (m *Module) ListMyReviews(ctx context.Context, buyerID ids.BuyerID, orderItemID *ids.OrderItemID, after *Cursor, size int32) (Page, error) {
	return m.read.ListMyReviews(ctx, buyerID, orderItemID, after, size)
}

func (m *Module) GetReview(ctx context.Context, id uuid.UUID, viewerBuyerID ids.BuyerID) (Review, error) {
	return m.read.GetReview(ctx, id, viewerBuyerID)
}

func (m *Module) ReviewForReport(ctx context.Context, id uuid.UUID, viewerBuyerID ids.BuyerID) (ReportedReview, error) {
	return m.read.ReviewForReport(ctx, id, viewerBuyerID)
}

func (m *Module) ProductStats(ctx context.Context, productID ids.ProductID) (ProductStats, error) {
	return m.read.ProductStats(ctx, productID)
}

func (m *Module) StoreStats(ctx context.Context, storeID ids.StoreID) (StoreStats, error) {
	return m.read.StoreStats(ctx, storeID)
}

func (m *Module) StoreRatingStats(ctx context.Context, storeIDs []ids.StoreID) (map[ids.StoreID]StoreRating, error) {
	return m.read.StoreRatingStats(ctx, storeIDs)
}

func (m *Module) SweepPurge(ctx context.Context) (int, error) { return m.purge.Sweep(ctx) }

func (m *Module) SweepHidden(ctx context.Context) (int, error) { return m.purge.SweepHide(ctx) }

func (m *Module) OnBuyerDeletionRequested(ctx context.Context, e buyer.BuyerDeletionRequested) error {
	return m.purge.EnqueueHide(ctx, e.BuyerID)
}

func (m *Module) OnBuyerDeleted(ctx context.Context, e buyer.BuyerDeleted) error {
	return m.purge.EnqueueHide(ctx, e.BuyerID)
}

func (m *Module) OnBuyerErasable(ctx context.Context, e buyer.BuyerErasable) error {
	return m.purge.EnqueuePurge(ctx, e.BuyerID)
}

func (m *Module) HideAuthor(ctx context.Context, buyerID ids.BuyerID) error {
	return m.purge.Hide(ctx, buyerID)
}

func (m *Module) PurgeAuthor(ctx context.Context, buyerID ids.BuyerID) error {
	return m.purge.Purge(ctx, buyerID)
}

func (m *Module) ReviewStore(ctx context.Context, id uuid.UUID) (ReviewStore, error) {
	return m.read.ReviewStore(ctx, id)
}

func (m *Module) AddWorkers(workers *river.Workers) {
	purge.AddWorkers(workers, m.purge)
	evidence.AddWorkers(workers, m.evidence)
	rating.AddWorkers(workers, m.rating)
}

func (m *Module) PeriodicJobs() []*river.PeriodicJob {
	return slices.Concat(purge.PeriodicJobs(), rating.PeriodicJobs(), evidence.PeriodicJobs())
}

func (m *Module) RunRatingProjection(ctx context.Context) error { return m.rating.Run(ctx) }

func (m *Module) ReconcileRatings(ctx context.Context) (int, error) { return m.rating.Reconcile(ctx) }

func (m *Module) ApplyTakedown(ctx context.Context, takedown contentaction.Takedown) (map[contentkind.ContentRef]contentkind.EvidenceSnapshotRef, error) {
	refs := make(map[contentkind.ContentRef]contentkind.EvidenceSnapshotRef, len(takedown.EvidenceSnapshots))
	maps.Copy(refs, takedown.EvidenceSnapshots)
	takedown.EvidenceSnapshots = refs
	if err := m.applyTakedown(ctx, takedown); err != nil {
		return nil, err
	}
	return refs, nil
}

func (m *Module) applyTakedown(ctx context.Context, takedown contentaction.Takedown) error {
	var refs []evidence.Ref
	for _, c := range takedown.Contents {
		if c.Kind != contentkind.ReviewReply {
			continue
		}
		if _, referenced := takedown.EvidenceSnapshots[c]; !referenced {
			refs = append(refs, evidence.Ref{Kind: c.Kind, ID: c.ID})
		}
	}
	if err := m.write.TakedownCreated(ctx, takedown); err != nil {
		return err
	}
	for ref, evidenceRef := range takedown.EvidenceSnapshots {
		if evidenceRef.OwnerKind == contentkind.EvidenceOwnerReview && ref.Kind == contentkind.ReviewReply {
			if err := m.evidence.HoldEvidenceSnapshot(ctx, evidenceRef.SnapshotID, "MEASURE", takedown.MeasureID.UUID()); err != nil {
				return err
			}
		}
	}
	if len(refs) == 0 {
		return nil
	}
	rows, err := m.evidence.Freeze(ctx, evidence.FreezeInput{CaptureID: takedown.MeasureID.UUID(), Holder: preservation.Holder{Kind: preservation.HolderMeasure, ID: takedown.MeasureID.UUID()}, AccountID: takedown.AccountID, CapturedAt: takedown.OccurredAt, Refs: refs})
	if err != nil {
		return evidenceFreezeError(err)
	}
	for _, row := range rows {
		ref := contentkind.ContentRef{Kind: contentkind.Kind(row.Kind), ID: row.ContentID}
		takedown.EvidenceSnapshots[ref] = contentkind.EvidenceSnapshotRef{OwnerKind: contentkind.EvidenceOwnerReview, SnapshotID: row.ID}
	}
	return nil
}

func (m *Module) LockReportEvidenceTarget(ctx context.Context, in ReportEvidenceInput) (EvidenceTarget, error) {
	target, err := m.evidence.LockTarget(ctx, in)
	return target, evidenceFreezeError(err)
}

func (m *Module) FreezeReportEvidence(ctx context.Context, target EvidenceTarget, caseID ids.CaseID) (EvidenceSnapshot, error) {
	row, err := m.evidence.FreezeReport(ctx, target, caseID)
	return row, evidenceFreezeError(err)
}

func (m *Module) FreezeEvidence(ctx context.Context, in EvidenceFreezeInput) error {
	_, err := m.evidence.Freeze(ctx, in)
	return evidenceFreezeError(err)
}

func (m *Module) FreezeEvidenceSnapshots(ctx context.Context, in EvidenceFreezeInput) ([]EvidenceSnapshot, error) {
	rows, err := m.evidence.Freeze(ctx, in)
	return rows, evidenceFreezeError(err)
}

func (m *Module) EvidenceSnapshots(ctx context.Context, ids []uuid.UUID) ([]EvidenceSnapshot, error) {
	return m.evidence.Snapshots(ctx, ids)
}

func (m *Module) EvidenceSnapshotsByIDs(ctx context.Context, ids []uuid.UUID) ([]EvidenceSnapshot, error) {
	return m.evidence.SnapshotsByIDs(ctx, ids)
}

func (m *Module) HoldEvidenceSnapshot(ctx context.Context, id uuid.UUID, holderKind string, holderID uuid.UUID) error {
	return m.evidence.HoldEvidenceSnapshot(ctx, id, holderKind, holderID)
}

func (m *Module) EvidenceExcerpts(ctx context.Context, ids []uuid.UUID, excerptRunes int32) ([]EvidenceExcerpt, error) {
	return m.evidence.Excerpts(ctx, ids, excerptRunes)
}

func (m *Module) CleanupEvidence(ctx context.Context) (int64, error) { return m.evidence.Cleanup(ctx) }

func (m *Module) ReleaseTakedown(ctx context.Context, release contentaction.Release) error {
	if err := m.write.TakedownRevoked(ctx, release); err != nil {
		return err
	}
	return nil
}

func NotFound(ctx context.Context) error {
	return apperr.ForUser(apperr.KindNotFound, text.ReviewNotFound(uitext.LocaleFrom(ctx)))
}

func evidenceFreezeError(err error) error {
	if errors.Is(err, evidence.ErrEvidenceTargetNotFound) {
		return apperr.ForUser(apperr.KindNotFound, text.HideReviewNotFound())
	}
	return err
}
