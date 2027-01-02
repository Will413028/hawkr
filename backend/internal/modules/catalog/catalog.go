package catalog

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"maps"
	"slices"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/collection"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/counter"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/evidence"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/product"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/restock"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/stock"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/taxonomy"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/views"
	"github.com/Will413028/hawkr/backend/internal/modules/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/shipping"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/required"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
	"github.com/Will413028/hawkr/backend/internal/platform/viewerkey"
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

type (
	StockItem = model.StockItem

	Category = model.Category

	InsufficientStockError = model.InsufficientStockError

	InvalidInputError = model.InvalidInputError

	ProductStatus = model.ProductStatus

	ProductInput = model.ProductInput

	Product                       = model.Product
	EvidenceSnapshot              = evidence.Snapshot
	EvidenceTarget                = evidence.Target
	ReportEvidenceInput           = evidence.ReportInput
	EvidenceSnapshotContent       = evidence.SnapshotContent
	EvidenceSnapshotImage         = evidence.SnapshotImage
	EvidenceSnapshotBlock         = evidence.SnapshotBlock
	EvidenceSnapshotAxis          = evidence.SnapshotAxis
	EvidenceSnapshotSKU           = evidence.SnapshotSku
	EvidenceSnapshotHashtag       = evidence.SnapshotTag
	TakedownContentError          = evidence.TakedownContentError
	EvidenceImageUnavailableError = evidence.EvidenceImageUnavailableError

	ProductSummary = model.ProductSummary
	ProductCard    = model.ProductCard

	ProductPage = model.ProductPage

	ListCursor = model.ListCursor

	Image = model.Image

	Block = model.Block

	BlockKind = model.BlockKind

	Axis = model.Axis

	SkuInput = model.SkuInput

	Sku = model.Sku

	Hashtag = model.Hashtag

	HashtagCount = model.HashtagCount

	ProductSort = model.ProductSort

	StockStatus = model.StockStatus

	PublicFilter = model.PublicFilter

	CappedCount   = model.CappedCount
	CategoryCount = model.CategoryCount
	PriceRange    = model.PriceRange
	FilterOptions = model.FilterOptions

	SellerFilter = model.SellerFilter

	AdminFilter = model.AdminFilter

	AdminProductStats = model.AdminProductStats

	StockMismatchError = model.StockMismatchError

	SkuState     = model.SkuState
	Availability = model.Availability

	SalesItem = model.SalesItem

	RestockTargeted = model.RestockTargeted

	RestockCursor = model.RestockCursor

	RestockListInput = model.RestockListInput

	Restock = model.Restock

	RestockPage = model.RestockPage

	SkuSnapshot               = model.SkuSnapshot
	Purchase                  = model.Purchase
	PurchaseStatus            = model.PurchaseStatus
	ProductWritten            = model.ProductWritten
	ProductCreated            = model.ProductCreated
	ProductUpdated            = model.ProductUpdated
	ProductPublished          = model.ProductPublished
	ProductContentChanged     = model.ProductContentChanged
	ProductUnpublished        = model.ProductUnpublished
	ProductPublishRepeated    = model.ProductPublishRepeated
	ProductUnpublishRepeated  = model.ProductUnpublishRepeated
	ProductsUnpublished       = model.ProductsUnpublished
	ProductDrafted            = model.ProductDrafted
	ProductDraftRepeated      = model.ProductDraftRepeated
	ProductDeleted            = model.ProductDeleted
	StockChange               = model.StockChange
	ProductStockAdjusted      = model.ProductStockAdjusted
	ProductStockSet           = model.ProductStockSet
	UnpublishedItem           = model.UnpublishedItem
	VersionedProduct          = model.VersionedProduct
	BatchVersionConflictError = model.BatchVersionConflictError
	BatchNotPublishedError    = model.BatchNotPublishedError

	CollectionKind   = model.CollectionKind
	CollectionInput  = model.CollectionInput
	Collection       = model.Collection
	CollectionPage   = model.CollectionPage
	CollectionCursor = model.CollectionCursor
)

const (
	MaxBatchIDs = model.MaxBatchIDs

	StatusDraft    = model.StatusDraft
	StatusActive   = model.StatusActive
	StatusArchived = model.StatusArchived

	AvailabilityInStock       = model.AvailabilityInStock
	AvailabilityOutOfStock    = model.AvailabilityOutOfStock
	AvailabilityDiscontinued  = model.AvailabilityDiscontinued
	PurchaseOK                = model.PurchaseOK
	PurchaseNotPurchasable    = model.PurchaseNotPurchasable
	PurchaseOutOfStock        = model.PurchaseOutOfStock
	PurchaseInsufficientStock = model.PurchaseInsufficientStock
	SortLatest                = model.SortLatest
	SortPriceAsc              = model.SortPriceAsc
	SortPriceDesc             = model.SortPriceDesc
	SortSales                 = model.SortSales
	SortRating                = model.SortRating
	SortRelevance             = model.SortRelevance

	StockLow        = model.StockLow
	StockOutOfStock = model.StockOutOfStock

	DefaultLowStockThreshold = model.DefaultLowStockThreshold
	MaxLowStockThreshold     = model.MaxLowStockThreshold

	BlockParagraph = model.BlockParagraph
	BlockImage     = model.BlockImage
	BlockList      = model.BlockList
	BlockTable     = model.BlockTable

	CollectionRule   = model.CollectionRule
	CollectionManual = model.CollectionManual

	MaxCollectionNameRunes   = model.MaxCollectionNameRunes
	MaxCollectionProducts    = model.MaxCollectionProducts
	MaxCollectionCategoryIDs = model.MaxCollectionCategoryIDs
	MaxCollectionHashtags    = model.MaxCollectionHashtags
	MaxCollectionStoreIDs    = model.MaxCollectionStoreIDs
)

func AvailabilityOf(status ProductStatus, inStock bool) Availability {
	return model.AvailabilityOf(status, inStock)
}

var (
	ErrInvalidStockInput       = model.ErrInvalidStockInput
	ErrSkuNotFound             = model.ErrSkuNotFound
	ErrProductNotPurchasable   = model.ErrProductNotPurchasable
	ErrIdempotencyKeyReused    = model.ErrIdempotencyKeyReused
	ErrDeductionNotFound       = model.ErrDeductionNotFound
	ErrRestoreExceedsDeduction = model.ErrRestoreExceedsDeduction
)

var (
	ErrProductNotFound = model.ErrProductNotFound

	ErrLinkProductUnavailable = model.ErrLinkProductUnavailable
	ErrLinkProductNotOwned    = model.ErrLinkProductNotOwned

	ErrActiveRequiresGalleryImage = model.ErrActiveRequiresGalleryImage
	ErrActiveMeasure              = model.ErrActiveMeasure
	ErrEvidenceSnapshotNotFound   = evidence.ErrNotFound
	ErrInvalidInput               = model.ErrInvalidInput

	ErrVersionConflict = model.ErrVersionConflict
	ErrNotPublished    = model.ErrNotPublished

	ErrCollectionNotFound        = model.ErrCollectionNotFound
	ErrCollectionVersionConflict = model.ErrCollectionVersionConflict
	ErrCollectionCursorStale     = model.ErrCollectionCursorStale
)

const (
	ReasonRequired         = model.ReasonRequired
	ReasonTooLong          = model.ReasonTooLong
	ReasonTooMany          = model.ReasonTooMany
	ReasonDuplicate        = model.ReasonDuplicate
	ReasonUnknown          = model.ReasonUnknown
	ReasonOutOfRange       = model.ReasonOutOfRange
	ReasonInvalid          = model.ReasonInvalid
	ReasonCurrencyMismatch = model.ReasonCurrencyMismatch
)

func Etag(version int64) string { return model.Etag(version) }

func ParseEtag(etag string) (int64, error) { return model.ParseEtag(etag) }

func ActiveRequiresGalleryImageText(ctx context.Context) uitext.Message {
	return text.GalleryActiveRequiresImage(uitext.LocaleFrom(ctx))
}

func StockBelowZeroText(ctx context.Context) uitext.Message {
	return text.StockBelowZero(uitext.LocaleFrom(ctx))
}

func StockQuantityInvalidText(ctx context.Context) uitext.Message {
	return text.StockQuantityInvalid(uitext.LocaleFrom(ctx))
}

func EvidenceImageUnavailableText(ctx context.Context) uitext.Message {
	return text.EvidenceImageUnavailable(uitext.LocaleFrom(ctx))
}

type Deps struct {
	DB           *db.DB
	Events       *events.Bus
	Jobs         *jobs.Client
	Media        *media.Module
	Buyer        *buyer.Module
	Seller       *seller.Module
	Shipping     *shipping.Module
	ContentMatch *contentmatch.Module
	NewID        func() uuid.UUID
	Now          func() time.Time
	Logger       *slog.Logger
	Preservation *preservation.Module
}

type contentMatcher interface {
	evidence.ContentMatcher
	product.Matcher
}

type ports struct {
	DB *db.DB

	NewID func() uuid.UUID

	Now                     func() time.Time
	Media                   model.Media
	Fingerprints            evidence.FingerprintReader
	ContentMatch            contentMatcher
	MeasureLinkedAccountIDs func(context.Context, db.DBTX, ids.AccountID) ([]ids.AccountID, error)
	Events                  *events.Bus
	ShippingFeeConfigured   func(context.Context, ids.StoreID) (bool, error)
	ShippingProfileInStore  func(context.Context, ids.StoreID, ids.ShippingProfileID) (bool, error)
	StoreAccount            func(context.Context, ids.StoreID) (ids.AccountID, error)
	StoreAccounts           func(context.Context, []ids.StoreID) (map[ids.StoreID]ids.AccountID, error)
	RequireStoreNotRetired  func(context.Context, ids.StoreID) error
	StoreCurrency           func(context.Context, ids.StoreID) (string, error)
	Jobs                    jobs.Enqueuer
	StoreIDsByAccount       func(context.Context, ids.AccountID) ([]ids.StoreID, error)

	BuyerAccounts  func(context.Context, []ids.BuyerID) (map[ids.BuyerID]ids.AccountID, error)
	BuyerNotClosed func(context.Context, ids.BuyerID) error
	Logger         *slog.Logger
	Preservation   *preservation.Module
}

type Module struct {
	collection *collection.Service
	stock      *stock.Service
	taxonomy   *taxonomy.Service
	product    *product.Service
	counter    *counter.Service
	restock    *restock.Service
	views      *views.Service
	evidence   *evidence.Service
	jobs       jobs.Enqueuer
}

func New(d Deps) *Module {
	required.Deps("catalog.New", map[string]bool{"DB": d.DB == nil, "Events": d.Events == nil, "Jobs": d.Jobs == nil, "Media": d.Media == nil, "Buyer": d.Buyer == nil, "Seller": d.Seller == nil, "Shipping": d.Shipping == nil, "ContentMatch": d.ContentMatch == nil, "NewID": d.NewID == nil, "Now": d.Now == nil, "Preservation": d.Preservation == nil})
	return newModule(portsOf(d))
}

func portsOf(d Deps) ports {
	stores := sellerPort{module: d.Seller}
	return ports{
		Preservation: d.Preservation,
		DB:           d.DB, Events: d.Events, Jobs: d.Jobs, NewID: d.NewID, Now: d.Now, Logger: d.Logger, StoreAccounts: seller.AccountLookup(d.DB),
		Media: d.Media, Fingerprints: d.Media,
		ContentMatch: d.ContentMatch, StoreIDsByAccount: d.Seller.StoreIDsByAccount,
		BuyerAccounts: buyer.AccountLookup(d.DB),
		BuyerNotClosed: func(ctx context.Context, buyerID ids.BuyerID) error {
			_, err := d.Buyer.ProfileByBuyerID(ctx, buyerID)
			return err
		},
		StoreAccount:  stores.accountID,
		StoreCurrency: d.Seller.StoreCurrency, RequireStoreNotRetired: d.Seller.RequireNotRetired,
		ShippingFeeConfigured: d.Shipping.ShippingFeeConfigured, ShippingProfileInStore: d.Shipping.ShippingProfileInStore,
		MeasureLinkedAccountIDs: d.Seller.MeasureLinkedAccountIDs,
	}
}

func newModule(d ports) *Module {
	if d.BuyerAccounts == nil {
		panic("catalog：BuyerAccounts 是必要的")
	}
	if d.BuyerNotClosed == nil {
		panic("catalog：BuyerNotClosed 是必要的")
	}
	if d.Events == nil {
		panic("catalog：Events 是必要的")
	}
	if d.Media == nil {
		panic("catalog：Media 是必要的")
	}
	if d.Jobs == nil {
		panic("catalog：Jobs 是必要的")
	}
	if d.ShippingFeeConfigured == nil {
		panic("catalog：ShippingFeeConfigured 是必要的")
	}
	if d.RequireStoreNotRetired == nil {
		panic("catalog：RequireStoreNotRetired 是必要的")
	}
	if d.ShippingProfileInStore == nil {
		panic("catalog：ShippingProfileInStore 是必要的")
	}
	if d.StoreCurrency == nil {
		panic("catalog：StoreCurrency 是必要的")
	}
	if d.Fingerprints == nil {
		panic("catalog：Fingerprints 是必要的")
	}
	if d.ContentMatch == nil {
		panic("catalog：ContentMatch 是必要的")
	}
	if d.StoreIDsByAccount == nil {
		panic("catalog：StoreIDsByAccount 是必要的")
	}
	if d.StoreAccount == nil {
		panic("catalog：StoreAccount 是必要的")
	}
	gate := retention.NewStoreGate(d.Preservation, d.StoreAccounts)
	rs := restock.New(restock.Deps{Preservation: d.Preservation, DB: d.DB, Now: d.Now, NewID: d.NewID, Logger: d.Logger, Jobs: d.Jobs, Events: d.Events, BuyerAccounts: d.BuyerAccounts, BuyerNotClosed: d.BuyerNotClosed})
	products := product.New(product.Deps{Gate: gate, DB: d.DB, NewID: d.NewID, Now: d.Now, Media: d.Media, Events: d.Events, ShippingFeeSet: d.ShippingFeeConfigured, ProfileInStore: d.ShippingProfileInStore, RequireStore: d.RequireStoreNotRetired, StoreCurrency: d.StoreCurrency, Jobs: d.Jobs, Matcher: d.ContentMatch, Fingerprints: d.Fingerprints, StoreAccount: d.StoreAccount, StoreIDsByAccount: d.StoreIDsByAccount})
	ev := evidence.New(d.DB, d.Preservation, d.Media, d.Fingerprints, d.ContentMatch, d.MeasureLinkedAccountIDs, d.Now, d.NewID, products, d.StoreAccount, d.StoreAccounts)
	tax := taxonomy.New(taxonomy.Deps{DB: d.DB})
	return &Module{
		collection: collection.New(collection.Deps{DB: d.DB, NewID: d.NewID, Now: d.Now, Audit: adminaudit.New(d.DB, d.Now), Categories: tax, Products: products}),
		stock:      stock.New(stock.Deps{DB: d.DB, NewID: d.NewID, Now: d.Now, Written: products.StockWritten}),
		taxonomy:   tax,
		product:    products,
		counter:    counter.New(counter.Deps{DB: d.DB, Now: d.Now}),
		restock:    rs,
		views:      views.New(views.Deps{DB: d.DB, Viewers: viewerkey.NewStore(viewerkey.Deps{DB: d.DB, Now: d.Now}), Now: d.Now}),
		evidence:   ev,
		jobs:       d.Jobs,
	}
}

func (m *Module) SubscribeRestock(ctx context.Context, buyerID ids.BuyerID, productID ids.ProductID, skuID ids.SkuID) error {
	return m.restock.Subscribe(ctx, buyerID, productID, skuID)
}

func (m *Module) UnsubscribeRestock(ctx context.Context, buyerID ids.BuyerID, skuID ids.SkuID) error {
	return m.restock.Unsubscribe(ctx, buyerID, skuID)
}

func (m *Module) ListRestock(ctx context.Context, input RestockListInput) (RestockPage, error) {
	return m.restock.List(ctx, input)
}

func (m *Module) BatchCheckRestock(ctx context.Context, buyerID ids.BuyerID, productIDs []ids.ProductID) (map[ids.ProductID]bool, error) {
	return m.restock.BatchCheck(ctx, buyerID, productIDs)
}

func (m *Module) OnBuyerErasable(ctx context.Context, e buyer.BuyerErasable) error {
	return m.restock.EnqueueBuyerPurge(ctx, e.BuyerID)
}

func (m *Module) PurgeRestockBuyer(ctx context.Context, buyerID ids.BuyerID) error {
	return m.restock.PurgeBuyer(ctx, buyerID)
}

func (m *Module) SweepRestockBuyerPurge(ctx context.Context) (int, error) {
	return m.restock.SweepBuyerPurge(ctx)
}

type ProductViewer = views.Visitor

func (m *Module) RecordProductView(ctx context.Context, productID ids.ProductID, v ProductViewer) error {
	return m.views.Record(ctx, productID, v)
}

func (m *Module) ProductViewsBetween(ctx context.Context, storeID ids.StoreID, start, end time.Time) (int64, error) {
	return m.views.Between(ctx, storeID, start, end)
}

func (m *Module) PurgeProductViews(ctx context.Context) (int, error) {
	return m.views.Purge(ctx)
}

func (m *Module) AddWorkers(workers *river.Workers) {
	views.AddWorkers(workers, m.views)
	restock.AddWorkers(workers, m.restock)
	product.AddRetireWorkers(workers, m.product)
}

func (m *Module) OnStoreRetired(ctx context.Context, e seller.StoreRetired) error {
	if err := m.product.ClearStoreHolds(ctx, e.StoreID); err != nil {
		return err
	}
	return product.EnqueueRetiredStore(ctx, m.jobs, e.StoreID)
}

func (m *Module) SweepRetiredStores(ctx context.Context) (int, error) {
	return m.product.SweepRetiredStores(ctx)
}

func (m *Module) SweepDeletedSKUs(ctx context.Context) (int, error) {
	return m.restock.SweepDeletedSKUs(ctx)
}

func (m *Module) PurgeRetiredStore(ctx context.Context, storeID ids.StoreID) (int, error) {
	return m.product.PurgeRetiredStore(ctx, storeID)
}

func (m *Module) PeriodicJobs() []*river.PeriodicJob {
	return slices.Concat(restock.PeriodicJobs(), product.RetirePeriodicJobs(), views.PeriodicJobs())
}

func (m *Module) AddEvidenceWorkers(workers *river.Workers) { evidence.AddWorkers(workers, m.evidence) }

func (m *Module) EvidencePeriodicJobs() []*river.PeriodicJob { return evidence.PeriodicJobs() }

func (m *Module) MatchContent(ctx context.Context, ref contentkind.ContentRef, onlyMeasureID ids.MeasureID, excluded ...ids.BankEntryID) (contentmatch.ContentHit, error) {
	productID, err := productContent(ref)
	if err != nil {
		return contentmatch.ContentHit{}, err
	}
	return m.product.MatchContent(ctx, productID, onlyMeasureID, excluded...)
}

func (m *Module) CurrentImages(ctx context.Context, productID ids.ProductID) (contentaction.CurrentContent, bool, error) {
	return m.product.CurrentImages(ctx, productID)
}

func (m *Module) SnapshotPrints(ctx context.Context, snapshot contentkind.EvidenceSnapshotRef, ref contentkind.ContentRef, storeID ids.StoreID) ([]contentaction.ImagePrint, error) {
	productID, err := productContent(ref)
	if err != nil {
		return nil, err
	}
	return m.evidence.SnapshotPrints(ctx, snapshot, productID, storeID)
}

func (m *Module) RegisterViolatingImages(ctx context.Context, in contentaction.SampleRegistration) (int, error) {
	return m.evidence.RegisterViolatingImages(ctx, in)
}

func (m *Module) ReleaseHold(ctx context.Context, ref contentkind.ContentRef, identity string) error {
	productID, err := productContent(ref)
	if err != nil {
		return err
	}
	return m.product.ReleaseHold(ctx, productID, identity)
}

func (m *Module) ListScreenable(ctx context.Context, accountIDs []ids.AccountID, after uuid.UUID, limit int32) ([]uuid.UUID, error) {
	return m.product.ListScreenable(ctx, accountIDs, after, limit)
}

func (m *Module) FreezeMatched(ctx context.Context, ref contentkind.ContentRef, identity string) (contentkind.EvidenceSnapshotRef, bool, error) {
	productID, err := productContent(ref)
	if err != nil {
		return contentkind.EvidenceSnapshotRef{}, false, err
	}
	return m.evidence.FreezeMatched(ctx, productID, identity)
}

func (m *Module) CloseMatchReview(ctx context.Context, closing contentaction.ReviewClosing) error {
	productID, ok := closing.Content.Product()
	if !ok || !closing.ContentAllowed {
		return nil
	}
	return m.publishIfChanged(ctx, productID, closing.EvidenceRef)
}

func (m *Module) ReleaseTakedown(ctx context.Context, release contentaction.Release) error {
	if !hasProductMeasureContent(release.Contents) {
		return nil
	}
	if err := m.product.ReleaseTakedown(ctx, release.MeasureID); err != nil {
		return err
	}
	for _, ref := range release.Contents {
		productID, ok := ref.Product()
		if !ok {
			continue
		}
		var since *contentkind.EvidenceSnapshotRef
		if snapshot, ok := release.EvidenceSnapshots[ref]; ok {
			since = &snapshot
		}
		if err := m.publishIfChanged(ctx, productID, since); err != nil {
			return err
		}
	}
	return nil
}

func (m *Module) publishIfChanged(ctx context.Context, productID ids.ProductID, since *contentkind.EvidenceSnapshotRef) error {
	changed, err := m.evidence.ChangedSince(ctx, productID, since)
	if err != nil || !changed {
		return err
	}
	return m.product.ContentChanged(ctx, productID)
}

func (m *Module) OpenMatchReview(ctx context.Context, opening contentaction.ReviewOpening) error {
	if opening.Content.Kind != contentkind.Product {
		return nil
	}
	return m.evidence.OnMatchReviewOpened(ctx, opening)
}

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
	if !hasProductMeasureContent(takedown.Contents) {
		return nil
	}
	if err := m.product.ApplyTakedown(ctx, takedown.MeasureID, productMeasureContentIDs(takedown.Contents)); err != nil {
		return err
	}
	return m.evidence.OnMeasureCreated(ctx, takedown)
}

func (m *Module) CaptureOrderEvidence(ctx context.Context, capture contentaction.OrderCapture) error {
	return m.evidence.OnAuthorityOrderTargetsRecorded(ctx, capture)
}

func (m *Module) ExtendOrderEvidence(ctx context.Context, hold contentaction.OrderHold) ([]ids.ProductID, error) {
	return m.evidence.OnAuthorityOrderHoldExtended(ctx, hold)
}

func (m *Module) ReleaseOrderEvidence(ctx context.Context, authorityOrderID ids.AuthorityOrderID) error {
	return m.evidence.OnAuthorityOrderRevoked(ctx, authorityOrderID)
}

func hasProductMeasureContent(refs []contentkind.ContentRef) bool {
	return len(productMeasureContentIDs(refs)) > 0
}

func productMeasureContentIDs(refs []contentkind.ContentRef) []ids.ProductID {
	var productIDs []ids.ProductID
	for _, ref := range refs {
		if productID, ok := ref.Product(); ok {
			productIDs = append(productIDs, productID)
		}
	}
	slices.SortFunc(productIDs, ids.ProductID.Compare)
	return slices.Compact(productIDs)
}

func productContent(ref contentkind.ContentRef) (ids.ProductID, error) {
	productID, ok := ref.Product()
	if !ok {
		return ids.ProductID{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "catalog: content is not a product")
	}
	return productID, nil
}

func (m *Module) LockReportEvidenceTarget(ctx context.Context, in ReportEvidenceInput) (EvidenceTarget, error) {
	target, err := m.evidence.LockReportTarget(ctx, in)
	if errors.Is(err, ErrProductNotFound) {
		return EvidenceTarget{}, fmt.Errorf("%w: %w", apperr.DeveloperOnly(apperr.KindNotFound, "catalog: report evidence target not found"), err)
	}
	return target, err
}

func (m *Module) FreezeReportEvidence(ctx context.Context, target EvidenceTarget, caseID ids.CaseID) (EvidenceSnapshot, error) {
	return m.evidence.FreezeReport(ctx, target, caseID)
}

func (m *Module) GetEvidenceSnapshot(ctx context.Context, snapshotID uuid.UUID) (EvidenceSnapshot, error) {
	return m.evidence.Get(ctx, snapshotID)
}

func (m *Module) EvidenceSnapshotsByIDs(ctx context.Context, ids []uuid.UUID) ([]EvidenceSnapshot, error) {
	return m.evidence.ByIDs(ctx, ids)
}

func (m *Module) RunEvidenceCleanup(ctx context.Context) (int64, error) {
	return m.evidence.Cleanup(ctx)
}

func (m *Module) SetRating(ctx context.Context, productID ids.ProductID, average float64, count int32) (storeID ids.StoreID, changed bool, err error) {
	return m.counter.SetRating(ctx, productID, average, count)
}

func (m *Module) RecordSales(ctx context.Context, orderNo string, items []SalesItem) error {
	return m.counter.RecordSales(ctx, orderNo, items)
}

func (m *Module) DeductStock(ctx context.Context, key string, items []StockItem) error {
	return m.stock.Deduct(ctx, key, items)
}

func (m *Module) RestoreStock(ctx context.Context, key, deductKey string, items []StockItem) error {
	return m.stock.Restore(ctx, key, deductKey, items)
}

func (m *Module) AdjustStock(ctx context.Context, storeID ids.StoreID, skuID ids.SkuID, delta int32, actor *delegatedactor.Actor) error {
	return m.stock.Adjust(ctx, storeID, skuID, delta, actor)
}

func (m *Module) SetStock(ctx context.Context, storeID ids.StoreID, skuID ids.SkuID, quantity, expected int32, actor *delegatedactor.Actor) error {
	return m.stock.SetQuantity(ctx, storeID, skuID, quantity, expected, actor)
}

func (m *Module) ProductCards(ctx context.Context, at time.Time, ids []ids.ProductID, includeInactive bool) (map[ids.ProductID]ProductCard, error) {
	return m.product.Cards(ctx, at, ids, includeInactive)
}

func (m *Module) VerifyLinkable(ctx context.Context, productID ids.ProductID, storeID ids.StoreID) error {
	return m.product.VerifyLinkable(ctx, productID, storeID)
}

func (m *Module) ShippingProfileUsage(ctx context.Context, storeID ids.StoreID) (map[ids.ShippingProfileID]int64, error) {
	return m.product.ProfileUsage(ctx, storeID)
}

func (m *Module) OnShippingProfileDeleted(ctx context.Context, e shipping.ShippingProfileDeleted) error {
	return m.product.ReleaseProfile(ctx, e.StoreID, e.ProfileID)
}

func (m *Module) StoreIDsByProducts(ctx context.Context, productIDs []ids.ProductID) (map[ids.ProductID]ids.StoreID, error) {
	return m.product.StoreIDsByProducts(ctx, productIDs)
}

func (m *Module) StoresWithPublicProducts(ctx context.Context, at time.Time) ([]ids.StoreID, error) {
	return m.product.StoresWithPublicProducts(ctx, at)
}

func (m *Module) CheckoutSnapshot(ctx context.Context, skuIDs []ids.SkuID) (map[ids.SkuID]SkuSnapshot, error) {
	return m.product.SkuSnapshots(ctx, skuIDs)
}

func (m *Module) SkuCartInfo(ctx context.Context, skuIDs []ids.SkuID) (map[ids.SkuID]SkuSnapshot, error) {
	return m.product.SkuSnapshots(ctx, skuIDs)
}

func (m *Module) Purchasability(ctx context.Context, quantities map[ids.SkuID]int32) (map[ids.SkuID]Purchase, error) {
	skuIDs := make([]ids.SkuID, 0, len(quantities))
	for id, quantity := range quantities {
		if quantity < 1 {
			return nil, model.Invalid("Quantity", model.ReasonInvalid)
		}
		skuIDs = append(skuIDs, id)
	}
	snapshots, err := m.product.SkuSnapshots(ctx, skuIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[ids.SkuID]Purchase, len(quantities))
	for id, quantity := range quantities {
		out[id] = snapshots[id].Purchase(quantity)
	}
	return out, nil
}

func (m *Module) AddFavorite(ctx context.Context, productID ids.ProductID) error {
	return m.product.AddFavorite(ctx, productID)
}

func (m *Module) RemoveFavorite(ctx context.Context, productID ids.ProductID) error {
	return m.product.RemoveFavorite(ctx, productID)
}

func (m *Module) OnFavoriteAdded(ctx context.Context, e buyer.FavoriteAdded) error {
	err := m.AddFavorite(ctx, e.ProductID)
	if errors.Is(err, ErrProductNotFound) {
		return apperr.DeveloperOnly(apperr.KindNotFound, "product not found")
	}
	return err
}

func (m *Module) OnFavoriteRemoved(ctx context.Context, e buyer.FavoriteRemoved) error {
	if err := m.RemoveFavorite(ctx, e.ProductID); err != nil && !errors.Is(err, ErrProductNotFound) {
		return err
	}
	return nil
}

func (m *Module) Categories(ctx context.Context) ([]Category, error) { return m.taxonomy.List(ctx) }

func (m *Module) IsLeafCategory(ctx context.Context, id ids.CategoryID) (bool, error) {
	return m.taxonomy.RequireLeaf(ctx, id)
}

func (m *Module) CreateProduct(ctx context.Context, storeID ids.StoreID, uploader media.Uploader, in ProductInput, actor *delegatedactor.Actor) (Product, error) {
	return m.product.Create(ctx, storeID, uploader, in, actor)
}

func (m *Module) UpdateProduct(ctx context.Context, storeID ids.StoreID, uploader media.Uploader, productID ids.ProductID, version int64, in ProductInput, actor *delegatedactor.Actor) (Product, error) {
	return m.product.Update(ctx, storeID, uploader, productID, version, in, actor)
}

func (m *Module) SetProductStatus(ctx context.Context, storeID ids.StoreID, productID ids.ProductID, version int64, to ProductStatus, actor *delegatedactor.Actor) (Product, error) {
	return m.product.SetStatus(ctx, storeID, productID, version, to, actor)
}

func (m *Module) UnpublishProducts(ctx context.Context, storeID ids.StoreID, items []VersionedProduct, actor *delegatedactor.Actor) ([]UnpublishedItem, error) {
	return m.product.UnpublishMany(ctx, storeID, items, actor)
}

func (m *Module) DeleteProduct(ctx context.Context, storeID ids.StoreID, productID ids.ProductID, version int64, actor *delegatedactor.Actor) error {
	return m.product.Delete(ctx, storeID, productID, version, actor)
}

func (m *Module) Product(ctx context.Context, storeID ids.StoreID, productID ids.ProductID) (Product, error) {
	return m.product.Get(ctx, storeID, productID)
}

func (m *Module) OwnSku(ctx context.Context, storeID ids.StoreID, skuID ids.SkuID) (SkuState, error) {
	return m.product.OwnSku(ctx, storeID, skuID)
}

func (m *Module) PublicProduct(ctx context.Context, productID ids.ProductID, at time.Time) (Product, error) {
	return m.product.GetPublic(ctx, productID, at)
}

func (m *Module) AdminProduct(ctx context.Context, productID ids.ProductID) (Product, error) {
	return m.product.GetAdmin(ctx, productID)
}

func (m *Module) ListSellerProducts(ctx context.Context, storeID ids.StoreID, f SellerFilter, after *ListCursor, size int32) (ProductPage, error) {
	return m.product.ListSeller(ctx, storeID, f, after, size)
}

func (m *Module) CountSellerProducts(ctx context.Context, storeID ids.StoreID, f SellerFilter) (int32, error) {
	return m.product.CountSeller(ctx, storeID, f)
}

func (m *Module) ListAdminProducts(ctx context.Context, f AdminFilter, after *ListCursor, size int32) (ProductPage, int32, error) {
	return m.product.ListAdmin(ctx, f, after, size)
}

func (m *Module) AdminProductStats(ctx context.Context, storeID *ids.StoreID) (AdminProductStats, error) {
	return m.product.AdminStats(ctx, storeID)
}

func (m *Module) ListPublicProducts(ctx context.Context, at time.Time, f PublicFilter, sort ProductSort, after *ListCursor, size int32) (ProductPage, error) {
	return m.product.ListPublic(ctx, at, f, sort, after, size)
}

func (m *Module) ListPublicProductsOfStores(ctx context.Context, at time.Time, storeIDs []ids.StoreID, after *ListCursor, size int32) (ProductPage, error) {
	if len(storeIDs) == 0 {
		return ProductPage{Items: []ProductSummary{}}, nil
	}
	return m.product.ListPublic(ctx, at, PublicFilter{StoreIDs: storeIDs}, SortLatest, after, size)
}

func (m *Module) CountPublicProducts(ctx context.Context, at time.Time, f PublicFilter, limit int32) (CappedCount, error) {
	return m.product.CountPublic(ctx, at, f, limit)
}

func (m *Module) PublicFilterOptions(ctx context.Context, at time.Time, f PublicFilter, buyerCurrency string, totalLimit int32) (FilterOptions, error) {
	return m.product.PublicFilterOptions(ctx, at, f, buyerCurrency, totalLimit)
}

func (m *Module) SuggestProductNames(ctx context.Context, at time.Time, query string, limit int32) ([]string, error) {
	return m.product.SuggestNames(ctx, at, query, limit)
}

func (m *Module) SuggestHashtags(ctx context.Context, at time.Time, query string, contains bool, limit int32) ([]HashtagCount, error) {
	return m.product.SuggestHashtags(ctx, at, query, contains, limit)
}

func (m *Module) TrendingHashtags(ctx context.Context, at time.Time, limit int32) ([]HashtagCount, error) {
	return m.product.TrendingHashtags(ctx, at, limit)
}

func (m *Module) AdminCreateCollection(ctx context.Context, actor adminaudit.Actor, in CollectionInput) (Collection, error) {
	return m.collection.Create(ctx, actor, in)
}

func (m *Module) AdminUpdateCollection(ctx context.Context, actor adminaudit.Actor, id ids.CollectionID, version int64, in CollectionInput) (Collection, error) {
	return m.collection.Update(ctx, actor, id, version, in)
}

func (m *Module) AdminDeleteCollection(ctx context.Context, actor adminaudit.Actor, id ids.CollectionID, version int64) error {
	return m.collection.Delete(ctx, actor, id, version)
}

func (m *Module) AdminGetCollection(ctx context.Context, id ids.CollectionID) (Collection, error) {
	return m.collection.Get(ctx, id)
}

func (m *Module) AdminListCollections(ctx context.Context, after *ListCursor, size int32) (CollectionPage, error) {
	return m.collection.List(ctx, after, size)
}

func (m *Module) ListCollectionProducts(ctx context.Context, at time.Time, id ids.CollectionID, after *CollectionCursor, size int32) (ProductPage, int64, error) {
	return m.collection.ListProducts(ctx, at, id, after, size)
}

func (m *Module) ListCollectionProductsWithTotal(ctx context.Context, at time.Time, id ids.CollectionID, after *CollectionCursor, size, totalLimit int32) (ProductPage, int64, CappedCount, error) {
	return m.collection.ListProductsWithTotal(ctx, at, id, after, size, totalLimit)
}

const ContentSubscriber = model.ContentSubscriber
