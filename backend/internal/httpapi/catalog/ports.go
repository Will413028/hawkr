package catalog

import (
	"context"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type PublicModule interface {
	PublicProduct(ctx context.Context, productID ids.ProductID, at time.Time) (catalog.Product, error)
	ListPublicProducts(ctx context.Context, at time.Time, f catalog.PublicFilter, sort catalog.ProductSort, after *catalog.ListCursor, size int32) (catalog.ProductPage, error)
	CountPublicProducts(ctx context.Context, at time.Time, f catalog.PublicFilter, limit int32) (catalog.CappedCount, error)
	PublicFilterOptions(ctx context.Context, at time.Time, f catalog.PublicFilter, buyerCurrency string, totalLimit int32) (catalog.FilterOptions, error)
	ListCollectionProductsWithTotal(ctx context.Context, at time.Time, id ids.CollectionID, after *catalog.CollectionCursor, size, totalLimit int32) (catalog.ProductPage, int64, catalog.CappedCount, error)
	SuggestProductNames(ctx context.Context, at time.Time, query string, limit int32) ([]string, error)
	SuggestHashtags(ctx context.Context, at time.Time, query string, contains bool, limit int32) ([]catalog.HashtagCount, error)
	TrendingHashtags(ctx context.Context, at time.Time, limit int32) ([]catalog.HashtagCount, error)
	Categories(ctx context.Context) ([]catalog.Category, error)
	ListCollectionProducts(ctx context.Context, at time.Time, id ids.CollectionID, after *catalog.CollectionCursor, size int32) (catalog.ProductPage, int64, error)
}

type SellerModule interface {
	ListSellerProducts(ctx context.Context, storeID ids.StoreID, f catalog.SellerFilter, after *catalog.ListCursor, size int32) (catalog.ProductPage, error)
	CountSellerProducts(ctx context.Context, storeID ids.StoreID, f catalog.SellerFilter) (int32, error)
	Product(ctx context.Context, storeID ids.StoreID, productID ids.ProductID) (catalog.Product, error)
	OwnSku(ctx context.Context, storeID ids.StoreID, skuID ids.SkuID) (catalog.SkuState, error)
	CreateProduct(ctx context.Context, storeID ids.StoreID, uploader media.Uploader, in catalog.ProductInput, actor *delegatedactor.Actor) (catalog.Product, error)
	UpdateProduct(ctx context.Context, storeID ids.StoreID, uploader media.Uploader, productID ids.ProductID, version int64, in catalog.ProductInput, actor *delegatedactor.Actor) (catalog.Product, error)
	SetProductStatus(ctx context.Context, storeID ids.StoreID, productID ids.ProductID, version int64, to catalog.ProductStatus, actor *delegatedactor.Actor) (catalog.Product, error)
	DeleteProduct(ctx context.Context, storeID ids.StoreID, productID ids.ProductID, version int64, actor *delegatedactor.Actor) error
	UnpublishProducts(ctx context.Context, storeID ids.StoreID, items []catalog.VersionedProduct, actor *delegatedactor.Actor) ([]catalog.UnpublishedItem, error)
	AdjustStock(ctx context.Context, storeID ids.StoreID, skuID ids.SkuID, delta int32, actor *delegatedactor.Actor) error
	SetStock(ctx context.Context, storeID ids.StoreID, skuID ids.SkuID, quantity, expected int32, actor *delegatedactor.Actor) error
}

type AdminModule interface {
	AdminProduct(ctx context.Context, productID ids.ProductID) (catalog.Product, error)
	ListAdminProducts(ctx context.Context, f catalog.AdminFilter, after *catalog.ListCursor, size int32) (catalog.ProductPage, int32, error)
	AdminProductStats(ctx context.Context, storeID *ids.StoreID) (catalog.AdminProductStats, error)
	GetEvidenceSnapshot(ctx context.Context, snapshotID uuid.UUID) (catalog.EvidenceSnapshot, error)
	AdminCreateCollection(ctx context.Context, actor adminaudit.Actor, in catalog.CollectionInput) (catalog.Collection, error)
	AdminUpdateCollection(ctx context.Context, actor adminaudit.Actor, id ids.CollectionID, version int64, in catalog.CollectionInput) (catalog.Collection, error)
	AdminDeleteCollection(ctx context.Context, actor adminaudit.Actor, id ids.CollectionID, version int64) error
	AdminGetCollection(ctx context.Context, id ids.CollectionID) (catalog.Collection, error)
	AdminListCollections(ctx context.Context, after *catalog.ListCursor, size int32) (catalog.CollectionPage, error)
}

type StoreSource interface {
	StoreCards(ctx context.Context, storeIDs []ids.StoreID) ([]seller.StoreCard, error)
}
