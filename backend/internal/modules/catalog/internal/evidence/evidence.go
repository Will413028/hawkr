package evidence

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
)

const (
	sourceMeasure        = "MEASURE"
	sourceAuthorityOrder = "AUTHORITY_ORDER"
	holdSource           = "catalog.evidence_snapshot"
	indefiniteHoldUntil  = "9999-12-31T23:59:59Z"
	cleanupBatchSize     = 100
)

var (
	ErrNotFound = errors.New("catalog: evidence snapshot not found")
)

type TakedownContentError struct {
	Kind contentkind.Kind
	ID   uuid.UUID
}

func (e *TakedownContentError) Error() string {
	return fmt.Sprintf("catalog：商品下架措施的對象不存在或不屬於該店家：%s %s", e.Kind, e.ID)
}

type EvidenceImageUnavailableError struct {
	ContentID uuid.UUID
}

func (e *EvidenceImageUnavailableError) Error() string {
	return fmt.Sprintf("catalog: evidence image unavailable for content %s", e.ContentID)
}

type Media interface {
	CopyToSecure(context.Context, media.Uploader, uuid.UUID) (uuid.UUID, error)
	Hold(context.Context, []uuid.UUID, string, uuid.UUID, time.Time) error
	ReleaseHold(context.Context, string, uuid.UUID) error
	MarkDeleted(context.Context, []uuid.UUID) error
}

type productLocker interface {
	LockForEvidence(context.Context, uuid.UUID) (model.Product, error)
}

type Snapshot struct {
	Source         string
	SourceID       uuid.UUID
	ProductID      uuid.UUID
	StoreID        int64
	CapturedAt     time.Time
	ContentVersion int64
	Content        SnapshotContent
	RetainUntil    *time.Time
}

type SnapshotContent struct {
	Title       string          `json:"title"`
	CategoryID  uuid.UUID       `json:"category_id"`
	MinPrice    int64           `json:"min_price"`
	MaxPrice    int64           `json:"max_price"`
	Description []SnapshotBlock `json:"description"`
	Gallery     []SnapshotImage `json:"gallery"`
	Axes        []SnapshotAxis  `json:"axes"`
	Skus        []SnapshotSku   `json:"skus"`
	Hashtags    []SnapshotTag   `json:"hashtags"`
}

type SnapshotImage struct {
	OriginalAssetID uuid.UUID `json:"original_asset_id"`
	SecureAssetID   uuid.UUID `json:"secure_asset_id"`
	Alt             string    `json:"alt"`
}

type SnapshotBlock struct {
	Kind  model.BlockKind `json:"kind"`
	Text  string          `json:"text,omitempty"`
	Image *SnapshotImage  `json:"image,omitempty"`
	Items []string        `json:"items,omitempty"`
	Rows  [][]string      `json:"rows,omitempty"`
}

type SnapshotAxis struct {
	Name   string   `json:"name"`
	Values []string `json:"values"`
}

type SnapshotSku struct {
	Option1        string `json:"option1"`
	Option2        string `json:"option2"`
	Price          int64  `json:"price"`
	CompareAtPrice *int64 `json:"compare_at_price,omitempty"`
}

type SnapshotTag struct {
	Name    string `json:"name"`
	Display string `json:"display"`
}

type Service struct {
	db       *db.DB
	media    Media
	now      func() time.Time
	newID    func() uuid.UUID
	products productLocker
}

func New(database *db.DB, media Media, now func() time.Time, newID func() uuid.UUID, products productLocker) *Service {
	return &Service{db: database, media: media, now: now, newID: newID, products: products}
}

func (s *Service) q(ctx context.Context) *store.Queries { return store.New(s.db.Conn(ctx)) }

func (s *Service) OnMeasureCreated(ctx context.Context, event seller.MeasureCreated) error {
	if _, ok := db.TxFrom(ctx); !ok {
		return errors.New("catalog: MeasureCreated requires the seller transaction")
	}
	ids := make([]uuid.UUID, 0, len(event.Contents))
	seen := make(map[uuid.UUID]struct{}, len(event.Contents))
	for _, ref := range event.Contents {
		if ref.Kind != contentkind.Product {
			continue
		}
		if _, ok := seen[ref.ID]; !ok {
			ids = append(ids, ref.ID)
			seen[ref.ID] = struct{}{}
		}
	}
	slices.SortFunc(ids, func(a, b uuid.UUID) int { return a.Compare(b) })
	for _, productID := range ids {
		p, err := s.products.LockForEvidence(ctx, productID)
		if err != nil {
			if errors.Is(err, model.ErrProductNotFound) {
				return &TakedownContentError{Kind: contentkind.Product, ID: productID}
			}
			return err
		}
		if p.StoreID != event.StoreID {
			return &TakedownContentError{Kind: contentkind.Product, ID: p.ID}
		}
		if _, err := s.q(ctx).GetEvidenceSnapshot(ctx, store.GetEvidenceSnapshotParams{Source: sourceMeasure, SourceID: event.MeasureID, ProductID: p.ID}); err == nil {
			continue
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		rowID := s.newID()
		copies := make(map[uuid.UUID]uuid.UUID)
		copyIDs := make([]uuid.UUID, 0)
		for _, originalID := range imageIDs(p) {
			secureID, err := s.media.CopyToSecure(ctx, media.Uploader{ID: event.AccountID}, originalID)
			if err != nil {
				if apperr.KindOf(err) == apperr.KindNotFound {
					return &EvidenceImageUnavailableError{ContentID: p.ID}
				}
				return fmt.Errorf("catalog: copy evidence image %s: %w", originalID, err)
			}
			copies[originalID] = secureID
			copyIDs = append(copyIDs, secureID)
		}
		if len(copyIDs) > 0 {
			if err := s.media.Hold(ctx, copyIDs, holdSource, rowID, mustParseTime(indefiniteHoldUntil)); err != nil {
				return fmt.Errorf("catalog: hold evidence copies: %w", err)
			}
		}
		snapshotContent := contentOf(p, copies)
		encoded, err := json.Marshal(snapshotContent)
		if err != nil {
			return fmt.Errorf("catalog: encode evidence snapshot: %w", err)
		}
		inserted, err := s.q(ctx).InsertEvidenceSnapshot(ctx, store.InsertEvidenceSnapshotParams{
			ID: rowID, Source: sourceMeasure, SourceID: event.MeasureID, ProductID: p.ID, StoreID: p.StoreID,
			CapturedAt: event.OccurredAt.UTC(), ContentVersion: p.Version, Content: encoded, CreatedAt: s.now().UTC(),
		})
		if err != nil {
			return err
		}
		if inserted == 0 {
			return errors.New("catalog: evidence snapshot was concurrently created despite product lock")
		}
	}
	return nil
}

func (s *Service) OnMeasureRevoked(ctx context.Context, event seller.MeasureRevoked) error {
	if _, ok := db.TxFrom(ctx); !ok {
		return errors.New("catalog: MeasureRevoked requires the seller transaction")
	}
	if !hasProductTakedown(event.Contents) {
		return nil
	}
	q := s.q(ctx)
	rows, err := q.ListEvidenceSnapshotsForSource(ctx, store.ListEvidenceSnapshotsForSourceParams{Source: sourceMeasure, SourceID: event.MeasureID})
	if err != nil {
		return err
	}
	for _, row := range rows {
		retainUntil, _ := retention.Until(retention.Applicable{Reason: retention.Appeal, From: event.OccurredAt})
		ids, err := secureImageIDs(row.Content)
		if err != nil {
			return err
		}
		if len(ids) > 0 {
			if err := s.media.ReleaseHold(ctx, holdSource, row.ID); err != nil {
				return err
			}
			if retainUntil.After(s.now()) {
				if err := s.media.Hold(ctx, ids, holdSource, row.ID, retainUntil); err != nil {
					return err
				}
			}
		}
		if err := q.UpdateEvidenceSnapshotRetention(ctx, store.UpdateEvidenceSnapshotRetentionParams{ID: row.ID, RetainUntil: &retainUntil}); err != nil {
			return err
		}
	}
	return nil
}

func hasProductTakedown(refs []seller.ContentRef) bool {
	for _, ref := range refs {
		if ref.Kind == contentkind.Product {
			return true
		}
	}
	return false
}

func (s *Service) StoreRetired(ctx context.Context, storeID int64, at time.Time) error {
	if _, ok := db.TxFrom(ctx); !ok {
		return errors.New("catalog: evidence retention requires the caller's transaction")
	}
	q := s.q(ctx)
	rows, err := q.LockHeldEvidenceSnapshotsOfStore(ctx, storeID)
	if err != nil {
		return err
	}
	closure, _ := retention.Until(retention.Applicable{Reason: retention.StoreClosure, From: at})
	for _, row := range rows {
		retainUntil := retention.Later(row.RetainUntil, &closure)
		ids, err := secureImageIDs(row.Content)
		if err != nil {
			return err
		}
		if len(ids) > 0 {
			if err := s.media.ReleaseHold(ctx, holdSource, row.ID); err != nil {
				return err
			}
			if retainUntil.After(s.now()) {
				if err := s.media.Hold(ctx, ids, holdSource, row.ID, *retainUntil); err != nil {
					return err
				}
			}
		}
		if err := q.UpdateEvidenceSnapshotRetention(ctx, store.UpdateEvidenceSnapshotRetentionParams{ID: row.ID, RetainUntil: retainUntil}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) Get(ctx context.Context, source string, sourceID, productID uuid.UUID) (Snapshot, error) {
	if (source != sourceMeasure && source != sourceAuthorityOrder) || sourceID == uuid.Nil() || productID == uuid.Nil() {
		return Snapshot{}, ErrNotFound
	}
	row, err := s.q(ctx).GetEvidenceSnapshot(ctx, store.GetEvidenceSnapshotParams{Source: source, SourceID: sourceID, ProductID: productID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Snapshot{}, ErrNotFound
	}
	if err != nil {
		return Snapshot{}, err
	}
	var content SnapshotContent
	if err := json.Unmarshal(row.Content, &content); err != nil {
		return Snapshot{}, fmt.Errorf("catalog: decode evidence snapshot: %w", err)
	}
	return Snapshot{Source: row.Source, SourceID: row.SourceID, ProductID: row.ProductID, StoreID: row.StoreID, CapturedAt: row.CapturedAt, ContentVersion: row.ContentVersion, Content: content, RetainUntil: row.RetainUntil}, nil
}

func (s *Service) Cleanup(ctx context.Context) (int64, error) {
	var total int64
	for {
		var deleted int64
		err := s.db.InTx(ctx, func(ctx context.Context) error {
			q := s.q(ctx)
			now := s.now().UTC()
			rows, err := q.ClaimExpiredEvidenceSnapshots(ctx, store.ClaimExpiredEvidenceSnapshotsParams{Now: &now, MaxRows: cleanupBatchSize})
			if err != nil {
				return err
			}
			for _, row := range rows {
				ids, err := secureImageIDs(row.Content)
				if err != nil {
					return err
				}
				if err := s.media.ReleaseHold(ctx, holdSource, row.ID); err != nil {
					return err
				}
				if err := s.media.MarkDeleted(ctx, ids); err != nil {
					return err
				}
				if err := q.DeleteEvidenceSnapshot(ctx, row.ID); err != nil {
					return err
				}
				deleted++
			}
			return nil
		})
		if err != nil {
			return total, err
		}
		total += deleted
		if deleted < cleanupBatchSize {
			return total, nil
		}
	}
}

func imageIDs(p model.Product) []uuid.UUID {
	out := make([]uuid.UUID, 0, len(p.Gallery)+len(p.Description))
	seen := make(map[uuid.UUID]struct{})
	add := func(image *model.Image) {
		if image == nil || image.AssetID == uuid.Nil() {
			return
		}
		if _, ok := seen[image.AssetID]; ok {
			return
		}
		seen[image.AssetID] = struct{}{}
		out = append(out, image.AssetID)
	}
	for i := range p.Gallery {
		add(&p.Gallery[i])
	}
	for i := range p.Description {
		add(p.Description[i].Image)
	}
	return out
}

func contentOf(p model.Product, copies map[uuid.UUID]uuid.UUID) SnapshotContent {
	image := func(source *model.Image) *SnapshotImage {
		if source == nil {
			return nil
		}
		return &SnapshotImage{OriginalAssetID: source.AssetID, SecureAssetID: copies[source.AssetID], Alt: source.Alt}
	}
	out := SnapshotContent{
		Title: p.Title, CategoryID: p.CategoryID, MinPrice: p.MinPrice, MaxPrice: p.MaxPrice,
		Description: make([]SnapshotBlock, 0, len(p.Description)), Gallery: make([]SnapshotImage, 0, len(p.Gallery)),
		Axes: make([]SnapshotAxis, 0, len(p.Axes)), Skus: make([]SnapshotSku, 0, len(p.Skus)), Hashtags: make([]SnapshotTag, 0, len(p.Hashtags)),
	}
	for _, block := range p.Description {
		out.Description = append(out.Description, SnapshotBlock{Kind: block.Kind, Text: block.Text, Image: image(block.Image), Items: slices.Clone(block.Items), Rows: cloneRows(block.Rows)})
	}
	for _, item := range p.Gallery {
		out.Gallery = append(out.Gallery, *image(&item))
	}
	for _, axis := range p.Axes {
		out.Axes = append(out.Axes, SnapshotAxis{Name: axis.Name, Values: slices.Clone(axis.Values)})
	}
	for _, sku := range p.Skus {
		out.Skus = append(out.Skus, SnapshotSku{Option1: sku.Option1, Option2: sku.Option2, Price: sku.Price, CompareAtPrice: sku.CompareAtPrice})
	}
	for _, tag := range p.Hashtags {
		out.Hashtags = append(out.Hashtags, SnapshotTag{Name: tag.Name, Display: tag.Display})
	}
	return out
}

func cloneRows(rows [][]string) [][]string {
	if rows == nil {
		return nil
	}
	out := make([][]string, len(rows))
	for i := range rows {
		out[i] = slices.Clone(rows[i])
	}
	return out
}

func secureImageIDs(raw []byte) ([]uuid.UUID, error) {
	var content SnapshotContent
	if err := json.Unmarshal(raw, &content); err != nil {
		return nil, fmt.Errorf("catalog: decode evidence copies: %w", err)
	}
	ids := make([]uuid.UUID, 0, len(content.Gallery)+len(content.Description))
	seen := make(map[uuid.UUID]struct{})
	add := func(image *SnapshotImage) {
		if image == nil || image.SecureAssetID == uuid.Nil() {
			return
		}
		if _, ok := seen[image.SecureAssetID]; ok {
			return
		}
		seen[image.SecureAssetID] = struct{}{}
		ids = append(ids, image.SecureAssetID)
	}
	for i := range content.Gallery {
		add(&content.Gallery[i])
	}
	for i := range content.Description {
		add(content.Description[i].Image)
	}
	return ids, nil
}

func mustParseTime(value string) time.Time {
	t, err := time.Parse(time.RFC3339, value)
	if err != nil {
		panic(err)
	}
	return t
}

func AddWorkers(workers *river.Workers, service *Service) {
	river.AddWorker(workers, &cleanupWorker{service: service})
}

func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{river.NewPeriodicJob(
		river.PeriodicInterval(24*time.Hour),
		func() (river.JobArgs, *river.InsertOpts) { return CleanupArgs{}, nil },
		&river.PeriodicJobOpts{ID: "catalog.cleanup_evidence_snapshots", RunOnStart: true},
	)}
}

type CleanupArgs struct{}

func (CleanupArgs) Kind() string { return "catalog.cleanup_evidence_snapshots" }

func (CleanupArgs) InsertOpts() river.InsertOpts { return jobs.SweepOpts(12 * time.Hour) }

type cleanupWorker struct {
	river.WorkerDefaults[CleanupArgs]
	service *Service
}

func (w *cleanupWorker) Work(ctx context.Context, _ *river.Job[CleanupArgs]) error {
	_, err := w.service.Cleanup(ctx)
	return err
}

func (w *cleanupWorker) Timeout(*river.Job[CleanupArgs]) time.Duration { return 30 * time.Minute }
