package evidence

import (
	"context"
	"crypto/sha256"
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
	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch/pdq"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	pevidence "github.com/Will413028/hawkr/backend/internal/platform/evidence"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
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

type moduleName struct{}

func (moduleName) EvidenceModule() string { return "catalog" }

type EvidenceImageUnavailableError = pevidence.ImageUnavailableError[moduleName]

type Media interface {
	CopyToSecure(context.Context, media.Uploader, uuid.UUID) (uuid.UUID, error)
	MarkDeleted(context.Context, []uuid.UUID) error
}

type FingerprintReader interface {
	ImageFingerprints(context.Context, db.DBTX, []uuid.UUID) (map[uuid.UUID]media.ImageFingerprint, error)
}

type ContentMatcher interface {
	Register(context.Context, db.DBTX, contentmatch.Registration) error
}

var _ Media = (*media.Module)(nil)

type productLocker interface {
	LockForEvidence(context.Context, uuid.UUID) (model.Product, error)
	GetAdmin(context.Context, uuid.UUID) (model.Product, error)
}

func productBelongsToStore(product model.Product, storeID int64) bool {
	return product.StoreID == storeID
}

type Snapshot struct {
	ID             uuid.UUID
	ProductID      uuid.UUID
	StoreID        int64
	CapturedAt     time.Time
	ContentVersion int64
	Content        SnapshotContent
}

type SnapshotContent struct {
	Title       string          `json:"title"`
	CategoryID  uuid.UUID       `json:"category_id"`
	MinPrice    int64           `json:"min_price"`
	MaxPrice    int64           `json:"max_price"`
	Currency    string          `json:"currency"`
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
	PDQHash         []byte    `json:"pdq_hash,omitempty"`
	PDQQuality      *int16    `json:"pdq_quality,omitempty"`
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
	db           *db.DB
	media        Media
	fingerprints FingerprintReader
	contentmatch ContentMatcher
	linkedIDs    func(context.Context, db.DBTX, uuid.UUID, int64) ([]int64, error)
	pres         *preservation.Registry
	holds        pevidence.Holds
	retention    pevidence.Retention
	now          func() time.Time
	newID        func() uuid.UUID
	products     productLocker
	storeAccount func(context.Context, int64) (int64, error)

	recordMissing func(context.Context, uuid.UUID, []uuid.UUID) error
}

func New(database *db.DB, media Media, fingerprints FingerprintReader, matcher ContentMatcher, linkedIDs func(context.Context, db.DBTX, uuid.UUID, int64) ([]int64, error), now func() time.Time, newID func() uuid.UUID, products productLocker, storeAccount func(context.Context, int64) (int64, error), storeAccounts func(context.Context, []int64) (map[int64]int64, error), recordMissing func(context.Context, uuid.UUID, []uuid.UUID) error) *Service {
	pres := preservation.New(database, now)
	s := &Service{db: database, media: media, fingerprints: fingerprints, contentmatch: matcher, linkedIDs: linkedIDs, pres: pres, now: now, newID: newID, products: products, storeAccount: storeAccount, recordMissing: recordMissing}
	s.holds = pevidence.Holds{Registry: pres, Owner: preservation.OwnerCatalog, Lock: func(ctx context.Context, id uuid.UUID) error {
		_, err := s.q(ctx).LockEvidenceSnapshotByID(ctx, id)
		return err
	}}
	s.retention = pevidence.Retention{Gate: preservation.NewStoreGate(pres, storeAccounts), Policy: cleanupHolds, DB: database, Registry: pres, Owner: preservation.OwnerCatalog, Media: media, Now: now, SecureIDs: secureImageIDs, Delete: func(ctx context.Context, id uuid.UUID) error {
		return s.q(ctx).DeleteEvidenceSnapshot(ctx, id)
	}}
	return s
}

func (s *Service) q(ctx context.Context) *store.Queries { return store.New(s.db.Conn(ctx)) }

func (s *Service) OnMeasureCreated(ctx context.Context, event seller.MeasureCreated) error {
	if _, ok := db.TxFrom(ctx); !ok {
		return errors.New("catalog: MeasureCreated requires the seller transaction")
	}
	if event.Kind != seller.MeasureContentTakedown {
		return nil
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
	if len(ids) == 0 {
		return nil
	}
	if event.EvidenceSnapshots == nil {
		return errors.New("catalog: MeasureCreated evidence references must be writable")
	}
	for _, productID := range ids {
		if ref, ok := event.EvidenceSnapshots[seller.ContentRef{Kind: seller.ContentProduct, ID: productID}]; ok {
			if err := s.reuseSnapshot(ctx, event, productID, ref); err != nil {
				return err
			}
			continue
		}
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
		if err := s.registerFingerprints(ctx, event, p); err != nil {
			return err
		}
		prints, err := s.printsOf(ctx, p)
		if err != nil {
			return err
		}
		identityCopies := make(map[uuid.UUID]uuid.UUID)
		for _, id := range imageIDs(p) {
			identityCopies[id] = id
		}
		contentForHash := contentOf(p, identityCopies, prints)
		hashBytes, err := json.Marshal(struct {
			StoreID int64
			Version int64
			Content SnapshotContent
		}{p.StoreID, p.Version, contentForHash})
		if err != nil {
			return fmt.Errorf("catalog: encode evidence content hash: %w", err)
		}
		contentHash := sha256.Sum256(hashBytes)
		q := s.q(ctx)
		existing, err := q.LockEvidenceSnapshotByHash(ctx, store.LockEvidenceSnapshotByHashParams{CaptureID: event.MeasureID, ProductID: p.ID, ContentSha256: contentHash[:]})
		if err == nil {
			if err := s.holds.Place(ctx, existing.ID, preservation.Holder{Kind: preservation.HolderMeasure, ID: event.MeasureID}); err != nil {
				return err
			}
			event.EvidenceSnapshots[seller.ContentRef{Kind: seller.ContentProduct, ID: p.ID}] = seller.EvidenceSnapshotRef{OwnerKind: seller.EvidenceOwnerCatalog, SnapshotID: existing.ID}
			continue
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		rowID := s.newID()
		copies := make(map[uuid.UUID]uuid.UUID)
		for _, originalID := range imageIDs(p) {
			secureID, err := s.media.CopyToSecure(ctx, media.Uploader{ID: event.AccountID}, originalID)
			if err != nil {
				if apperr.KindOf(err) == apperr.KindNotFound {
					return &EvidenceImageUnavailableError{ContentID: p.ID}
				}
				return fmt.Errorf("catalog: copy evidence image %s: %w", originalID, err)
			}
			copies[originalID] = secureID
		}
		content := contentOf(p, copies, prints)
		encoded, err := json.Marshal(content)
		if err != nil {
			return fmt.Errorf("catalog: encode evidence snapshot: %w", err)
		}
		inserted, err := q.InsertEvidenceSnapshot(ctx, store.InsertEvidenceSnapshotParams{
			ID: rowID, CaptureID: event.MeasureID, ProductID: p.ID, StoreID: p.StoreID,
			CapturedAt: event.OccurredAt.UTC(), ContentVersion: p.Version, Content: encoded, ContentSha256: contentHash[:], CreatedAt: s.now().UTC(),
		})
		if err != nil {
			return err
		}
		if inserted == 0 {
			return errors.New("catalog: evidence snapshot was concurrently created despite product lock")
		}
		if err := s.holds.Place(ctx, rowID, preservation.Holder{Kind: preservation.HolderMeasure, ID: event.MeasureID}); err != nil {
			return err
		}
		event.EvidenceSnapshots[seller.ContentRef{Kind: seller.ContentProduct, ID: p.ID}] = seller.EvidenceSnapshotRef{OwnerKind: seller.EvidenceOwnerCatalog, SnapshotID: rowID}
	}
	return nil
}

func rootOf(event seller.MeasureCreated) uuid.UUID {
	if event.DerivedFromMeasureID != nil {
		return *event.DerivedFromMeasureID
	}
	return event.MeasureID
}

func (s *Service) registerFingerprints(ctx context.Context, event seller.MeasureCreated, product model.Product) error {
	rootMeasureID := rootOf(event)
	applicableKinds := event.PrimaryCategory.ApplicableContentKinds()
	assetIDs := imageIDs(product)
	if len(assetIDs) == 0 {
		return nil
	}
	if s.fingerprints == nil {
		return errors.New("catalog: media fingerprint reader is required for takedown images")
	}
	slices.SortFunc(assetIDs, func(a, b uuid.UUID) int { return a.Compare(b) })
	q := s.db.Conn(ctx)
	fingerprints, err := s.fingerprints.ImageFingerprints(ctx, q, assetIDs)
	if err != nil {
		return err
	}
	var linkedIDs []int64
	linkedIDsLoaded := false
	for _, assetID := range assetIDs {
		fingerprint, ok := fingerprints[assetID]
		if !ok || fingerprint.Quality <= 49 {
			continue
		}
		if !linkedIDsLoaded {
			if s.linkedIDs == nil || s.contentmatch == nil {
				return errors.New("catalog: content match dependencies are required for takedown images")
			}
			linkedIDs, err = s.linkedIDs(ctx, q, event.MeasureID, event.AccountID)
			if err != nil {
				return err
			}
			linkedIDsLoaded = true
		}
		if err := s.contentmatch.Register(ctx, q, contentmatch.Registration{
			ID: s.newID(), MeasureID: event.MeasureID, RootMeasureID: rootMeasureID, ApplicableKinds: applicableKinds, ContentKind: contentkind.Product, ContentID: product.ID,
			OwnerAccountID: event.AccountID, LinkedAccountIDs: linkedIDs, Fingerprint: fingerprint.Hash,
			Quality: fingerprint.Quality, Title: product.Title, EndsAt: event.EndsAt, CreatedAt: event.OccurredAt,
		}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) printsOf(ctx context.Context, p model.Product) (map[uuid.UUID]media.ImageFingerprint, error) {
	assetIDs := imageIDs(p)
	if len(assetIDs) == 0 || s.fingerprints == nil {
		return nil, nil
	}
	slices.SortFunc(assetIDs, func(a, b uuid.UUID) int { return a.Compare(b) })
	return s.fingerprints.ImageFingerprints(ctx, s.db.Conn(ctx), assetIDs)
}

func (s *Service) snapshotOf(ctx context.Context, ref seller.EvidenceSnapshotRef, productID uuid.UUID, storeID int64) (store.CatalogEvidenceSnapshot, SnapshotContent, error) {
	if ref.OwnerKind != seller.EvidenceOwnerCatalog {
		return store.CatalogEvidenceSnapshot{}, SnapshotContent{}, &TakedownContentError{Kind: contentkind.Product, ID: productID}
	}
	row, err := s.q(ctx).GetEvidenceSnapshot(ctx, ref.SnapshotID)
	if errors.Is(err, pgx.ErrNoRows) {
		return store.CatalogEvidenceSnapshot{}, SnapshotContent{}, &TakedownContentError{Kind: contentkind.Product, ID: productID}
	}
	if err != nil {
		return store.CatalogEvidenceSnapshot{}, SnapshotContent{}, err
	}
	if row.ProductID != productID || row.StoreID != storeID {
		return store.CatalogEvidenceSnapshot{}, SnapshotContent{}, &TakedownContentError{Kind: contentkind.Product, ID: productID}
	}
	var content SnapshotContent
	if err := json.Unmarshal(row.Content, &content); err != nil {
		return store.CatalogEvidenceSnapshot{}, SnapshotContent{}, fmt.Errorf("catalog: decode evidence snapshot: %w", err)
	}
	return row, content, nil
}

func (s *Service) reuseSnapshot(ctx context.Context, event seller.MeasureCreated, productID uuid.UUID, ref seller.EvidenceSnapshotRef) error {
	row, content, err := s.snapshotOf(ctx, ref, productID, event.StoreID)
	if err != nil {
		return err
	}
	if err := s.registerSnapshot(ctx, event, productID, content); err != nil {
		return err
	}
	return s.holds.Place(ctx, row.ID, preservation.Holder{Kind: preservation.HolderMeasure, ID: event.MeasureID})
}

func (s *Service) registerSnapshot(ctx context.Context, event seller.MeasureCreated, productID uuid.UUID, content SnapshotContent) error {
	rootMeasureID := rootOf(event)
	images := make([]SnapshotImage, 0, len(content.Gallery)+len(content.Description))
	images = append(images, content.Gallery...)
	for _, block := range content.Description {
		if block.Image != nil {
			images = append(images, *block.Image)
		}
	}
	slices.SortFunc(images, func(a, b SnapshotImage) int { return a.OriginalAssetID.Compare(b.OriginalAssetID) })
	images = slices.CompactFunc(images, func(a, b SnapshotImage) bool { return a.OriginalAssetID == b.OriginalAssetID })
	q := s.db.Conn(ctx)
	var linkedIDs []int64
	linkedIDsLoaded := false
	for _, image := range images {
		if len(image.PDQHash) != len(pdq.Hash{}) || image.PDQQuality == nil || *image.PDQQuality <= 49 {
			continue
		}
		if !linkedIDsLoaded {
			if s.linkedIDs == nil || s.contentmatch == nil {
				return errors.New("catalog: content match dependencies are required for takedown images")
			}
			var err error
			linkedIDs, err = s.linkedIDs(ctx, q, event.MeasureID, event.AccountID)
			if err != nil {
				return err
			}
			linkedIDsLoaded = true
		}
		var hash pdq.Hash
		copy(hash[:], image.PDQHash)
		if err := s.contentmatch.Register(ctx, q, contentmatch.Registration{
			ID: s.newID(), MeasureID: event.MeasureID, RootMeasureID: rootMeasureID, ApplicableKinds: event.PrimaryCategory.ApplicableContentKinds(), ContentKind: contentkind.Product, ContentID: productID,
			OwnerAccountID: event.AccountID, LinkedAccountIDs: linkedIDs, Fingerprint: hash,
			Quality: *image.PDQQuality, Title: content.Title, EndsAt: event.EndsAt, CreatedAt: event.OccurredAt,
		}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) ChangedSince(ctx context.Context, productID uuid.UUID, evidence *seller.EvidenceSnapshotRef) (bool, error) {
	q := s.q(ctx)
	current, err := s.products.LockForEvidence(ctx, productID)
	if errors.Is(err, model.ErrProductNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if evidence == nil || evidence.OwnerKind != seller.EvidenceOwnerCatalog {
		return true, nil
	}
	snapshotID := &evidence.SnapshotID
	row, err := q.GetEvidenceSnapshot(ctx, *snapshotID)
	if errors.Is(err, pgx.ErrNoRows) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	var frozen SnapshotContent
	if err := json.Unmarshal(row.Content, &frozen); err != nil {
		return false, fmt.Errorf("catalog: decode evidence snapshot: %w", err)
	}
	if frozen.Title != current.Title {
		return true, nil
	}
	before := make([]uuid.UUID, 0, len(frozen.Gallery)+len(frozen.Description))
	for _, image := range frozen.Gallery {
		before = append(before, image.OriginalAssetID)
	}
	for _, block := range frozen.Description {
		if block.Image != nil {
			before = append(before, block.Image.OriginalAssetID)
		}
	}
	after := imageIDs(current)
	cmp := func(a, b uuid.UUID) int { return a.Compare(b) }
	slices.SortFunc(before, cmp)
	slices.SortFunc(after, cmp)
	return !slices.Equal(slices.Compact(before), after), nil
}

func (s *Service) OnMatchReviewOpened(ctx context.Context, event seller.MatchReviewOpened) error {
	if _, ok := db.TxFrom(ctx); !ok {
		return errors.New("catalog: MatchReviewOpened requires the seller transaction")
	}
	if event.Content.Kind != seller.ContentProduct {
		return nil
	}
	ref, ok := event.EvidenceSnapshots[event.Content]
	if !ok {
		return fmt.Errorf("catalog: match review for product %s carries no frozen evidence", event.Content.ID)
	}
	row, _, err := s.snapshotOf(ctx, ref, event.Content.ID, event.StoreID)
	if err != nil {
		return err
	}
	return s.holds.Place(ctx, row.ID, preservation.Holder{Kind: preservation.HolderMatchReview, ID: event.ReviewID})
}

func (s *Service) FreezeScreened(ctx context.Context, p model.Product, prints map[uuid.UUID]media.ImageFingerprint, accountID int64) (seller.EvidenceSnapshotRef, error) {
	if _, ok := db.TxFrom(ctx); !ok {
		return seller.EvidenceSnapshotRef{}, errors.New("catalog: screened evidence must be frozen in a transaction")
	}
	copies := make(map[uuid.UUID]uuid.UUID)
	identityCopies := make(map[uuid.UUID]uuid.UUID)
	for _, originalID := range imageIDs(p) {
		identityCopies[originalID] = originalID
		secureID, err := s.media.CopyToSecure(ctx, media.Uploader{ID: accountID}, originalID)
		if err != nil {
			if apperr.KindOf(err) == apperr.KindNotFound {
				return seller.EvidenceSnapshotRef{}, &EvidenceImageUnavailableError{ContentID: p.ID}
			}
			return seller.EvidenceSnapshotRef{}, fmt.Errorf("catalog: copy screened evidence image %s: %w", originalID, err)
		}
		copies[originalID] = secureID
	}
	encoded, err := json.Marshal(contentOf(p, copies, prints))
	if err != nil {
		return seller.EvidenceSnapshotRef{}, fmt.Errorf("catalog: encode screened evidence snapshot: %w", err)
	}
	hashBytes, err := json.Marshal(struct {
		StoreID int64
		Version int64
		Content SnapshotContent
	}{p.StoreID, p.Version, contentOf(p, identityCopies, prints)})
	if err != nil {
		return seller.EvidenceSnapshotRef{}, fmt.Errorf("catalog: encode screened evidence content hash: %w", err)
	}
	contentHash := sha256.Sum256(hashBytes)
	now := s.now().UTC()
	snapshotID := s.newID()
	inserted, err := s.q(ctx).InsertEvidenceSnapshot(ctx, store.InsertEvidenceSnapshotParams{
		ID: snapshotID, CaptureID: s.newID(), ProductID: p.ID, StoreID: p.StoreID,
		CapturedAt: now, ContentVersion: p.Version, Content: encoded, ContentSha256: contentHash[:], CreatedAt: now,
	})
	if err != nil {
		return seller.EvidenceSnapshotRef{}, err
	}
	if inserted == 0 {
		return seller.EvidenceSnapshotRef{}, errors.New("catalog: screened evidence capture id collided")
	}
	return seller.EvidenceSnapshotRef{OwnerKind: seller.EvidenceOwnerCatalog, SnapshotID: snapshotID}, nil
}

func (s *Service) OnAuthorityOrderTargetsRecorded(ctx context.Context, event seller.AuthorityOrderTargetsRecorded) error {
	if _, ok := db.TxFrom(ctx); !ok {
		return errors.New("catalog: AuthorityOrderTargetsRecorded requires the seller transaction")
	}
	ids := slices.Clone(event.ProductIDs)
	slices.SortFunc(ids, func(a, b uuid.UUID) int { return a.Compare(b) })
	holder := preservation.Holder{Kind: preservation.HolderAuthorityOrder, ID: event.OrderID}
	for i, productID := range ids {
		if i > 0 && ids[i-1] == productID {
			continue
		}
		p, err := s.products.LockForEvidence(ctx, productID)
		if errors.Is(err, model.ErrProductNotFound) {
			return &TakedownContentError{Kind: contentkind.Product, ID: productID}
		}
		if err != nil {
			return err
		}
		if event.StoreID != nil && !productBelongsToStore(p, *event.StoreID) {
			return &TakedownContentError{Kind: contentkind.Product, ID: productID}
		}
		if event.StoreID == nil {
			if s.storeAccount == nil {
				return errors.New("catalog: authority account target requires a seller store lookup")
			}
			accountID, err := s.storeAccount(ctx, p.StoreID)
			if err != nil {
				return fmt.Errorf("catalog: read owner of authority evidence store %d: %w", p.StoreID, err)
			}
			if accountID != event.AccountID {
				return &TakedownContentError{Kind: contentkind.Product, ID: productID}
			}
		}
		prints, err := s.printsOf(ctx, p)
		if err != nil {
			return err
		}
		identityCopies := make(map[uuid.UUID]uuid.UUID)
		for _, id := range imageIDs(p) {
			identityCopies[id] = id
		}
		contentForHash := contentOf(p, identityCopies, prints)
		hashBytes, err := json.Marshal(struct {
			StoreID int64
			Version int64
			Content SnapshotContent
		}{p.StoreID, p.Version, contentForHash})
		if err != nil {
			return fmt.Errorf("catalog: encode authority evidence content hash: %w", err)
		}
		contentHash := sha256.Sum256(hashBytes)
		q := s.q(ctx)
		existing, err := q.LockEvidenceSnapshotByHash(ctx, store.LockEvidenceSnapshotByHashParams{CaptureID: event.OrderID, ProductID: p.ID, ContentSha256: contentHash[:]})
		if err == nil {
			if err := s.holds.Place(ctx, existing.ID, holder); err != nil {
				return err
			}
			continue
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		copies := make(map[uuid.UUID]uuid.UUID)
		uploader := media.Uploader{ID: event.AccountID}
		for _, originalID := range imageIDs(p) {
			secureID, err := s.media.CopyToSecure(ctx, uploader, originalID)
			if err != nil {
				if apperr.KindOf(err) == apperr.KindNotFound {
					return &EvidenceImageUnavailableError{ContentID: p.ID}
				}
				return fmt.Errorf("catalog: copy authority evidence image %s: %w", originalID, err)
			}
			copies[originalID] = secureID
		}
		content, err := json.Marshal(contentOf(p, copies, prints))
		if err != nil {
			return fmt.Errorf("catalog: encode authority evidence snapshot: %w", err)
		}
		snapshotID := s.newID()
		inserted, err := q.InsertEvidenceSnapshot(ctx, store.InsertEvidenceSnapshotParams{
			ID: snapshotID, CaptureID: event.OrderID, ProductID: p.ID, StoreID: p.StoreID,
			CapturedAt: s.now().UTC(), ContentVersion: p.Version, Content: content, ContentSha256: contentHash[:], CreatedAt: s.now().UTC(),
		})
		if err != nil {
			return err
		}
		if inserted == 0 {
			return errors.New("catalog: authority evidence snapshot was concurrently created despite product lock")
		}
		if err := s.holds.Place(ctx, snapshotID, holder); err != nil {
			return err
		}
	}
	return s.pres.SetUntil(ctx, preservation.OwnerCatalog, holder, event.HoldUntil)
}

func (s *Service) OnAuthorityOrderHoldExtended(ctx context.Context, event seller.AuthorityOrderHoldExtended) error {
	if _, ok := db.TxFrom(ctx); !ok {
		return errors.New("catalog: AuthorityOrderHoldExtended requires the seller transaction")
	}
	missing, err := s.lockOrderEvidence(ctx, event.OrderID, event.ProductIDs)
	if err != nil {
		return err
	}
	if err := s.pres.SetUntil(ctx, preservation.OwnerCatalog, preservation.Holder{Kind: preservation.HolderAuthorityOrder, ID: event.OrderID}, event.HoldUntil); err != nil {
		return err
	}
	if len(missing) == 0 {
		return nil
	}
	if s.recordMissing == nil {
		return errors.New("catalog: missing authority evidence requires a seller record")
	}
	return s.recordMissing(ctx, event.OrderID, missing)
}

func (s *Service) lockOrderEvidence(ctx context.Context, orderID uuid.UUID, productIDs []uuid.UUID) ([]uuid.UUID, error) {
	if len(productIDs) == 0 {
		return nil, nil
	}
	rows, err := s.q(ctx).LockEvidenceSnapshotsOfCapture(ctx, store.LockEvidenceSnapshotsOfCaptureParams{CaptureID: orderID, ProductIds: productIDs})
	if err != nil {
		return nil, err
	}
	found := make(map[uuid.UUID]bool, len(rows))
	for _, r := range rows {
		found[r.ContentID] = true
	}
	var missing []uuid.UUID
	for _, id := range productIDs {
		if !found[id] {
			missing = append(missing, id)
		}
	}
	return missing, nil
}

func (s *Service) OnAuthorityOrderRevoked(ctx context.Context, event seller.AuthorityOrderRevoked) error {
	if _, ok := db.TxFrom(ctx); !ok {
		return errors.New("catalog: AuthorityOrderRevoked requires the seller transaction")
	}
	return s.pres.Release(ctx, preservation.OwnerCatalog, preservation.Holder{Kind: preservation.HolderAuthorityOrder, ID: event.OrderID})
}

func (s *Service) Get(ctx context.Context, id uuid.UUID) (Snapshot, error) {
	if id == uuid.Nil() {
		return Snapshot{}, ErrNotFound
	}
	row, err := s.q(ctx).GetEvidenceSnapshot(ctx, id)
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
	return Snapshot{ID: row.ID, ProductID: row.ProductID, StoreID: row.StoreID, CapturedAt: row.CapturedAt, ContentVersion: row.ContentVersion, Content: content}, nil
}

func (s *Service) Cleanup(ctx context.Context) (int64, error) {
	return s.retention.Sweep(ctx, func(ctx context.Context, now time.Time, after uuid.UUID, limit int32) ([]pevidence.Row, error) {
		rows, err := s.q(ctx).ClaimOldEvidenceSnapshots(ctx, store.ClaimOldEvidenceSnapshotsParams{OlderThan: now, AfterID: after, MaxRows: limit})
		out := make([]pevidence.Row, len(rows))
		for i, r := range rows {
			out[i] = pevidence.Row{ID: r.ID, Content: r.Content, Stores: pevidence.Parties(r.StoreID)}
		}
		return out, err
	})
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

func contentOf(p model.Product, copies map[uuid.UUID]uuid.UUID, prints map[uuid.UUID]media.ImageFingerprint) SnapshotContent {
	image := func(source *model.Image) *SnapshotImage {
		if source == nil {
			return nil
		}
		out := &SnapshotImage{OriginalAssetID: source.AssetID, SecureAssetID: copies[source.AssetID], Alt: source.Alt}
		if fp, ok := prints[source.AssetID]; ok {
			quality := fp.Quality
			out.PDQHash, out.PDQQuality = slices.Clone(fp.Hash[:]), &quality
		}
		return out
	}
	out := SnapshotContent{
		Title: p.Title, CategoryID: p.CategoryID, MinPrice: p.MinPrice, MaxPrice: p.MaxPrice, Currency: p.Currency,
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

func AddWorkers(workers *river.Workers, service *Service) {
	river.AddWorker(workers, pevidence.CleanupWorker[CleanupArgs](service.Cleanup))
}

func PeriodicJobs() []*river.PeriodicJob { return pevidence.CleanupPeriodicJobs(CleanupArgs{}) }

type CleanupArgs struct{}

var cleanupHolds = preservation.Policy[pevidence.Row]{Job: "catalog.cleanup_evidence_snapshots", Stores: pevidence.StoresOf}

func (CleanupArgs) Kind() string { return "catalog.cleanup_evidence_snapshots" }

func (CleanupArgs) InsertOpts() river.InsertOpts { return pevidence.CleanupInsertOpts() }
