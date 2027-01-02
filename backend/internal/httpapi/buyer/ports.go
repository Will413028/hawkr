package buyer

import (
	"context"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type ProductInfo struct {
	ID           ids.ProductID
	StoreID      ids.StoreID
	Name         string
	ImageKey     string
	MinPrice     int64
	MaxPrice     int64
	Currency     string
	Rating       *float32
	Availability catalog.Availability
	Visible      bool
}

type MerchantSummary struct {
	StoreID  ids.StoreID
	Spent    int64
	Refunded int64
}

type SpendingRecord struct {
	OrderNo       string
	OrderTime     time.Time
	Amount        int64
	Refunded      int64
	CouponApplied bool
}

type SpendingPosition struct {
	PlacedAt time.Time
	ID       uuid.UUID
}

type SpendingPage struct {
	Records []SpendingRecord
	Next    *SpendingPosition
}

type Products interface {
	Cards(context.Context, []ids.ProductID, bool) (map[ids.ProductID]ProductInfo, error)
}

type RestockSku struct {
	ProductID    ids.ProductID
	Availability catalog.Availability
}

type Restocks interface {
	ListRestock(context.Context, catalog.RestockListInput) (catalog.RestockPage, error)
	SubscribeRestock(context.Context, ids.BuyerID, ids.ProductID, ids.SkuID) error
	UnsubscribeRestock(context.Context, ids.BuyerID, ids.SkuID) error
	BatchCheckRestock(context.Context, ids.BuyerID, []ids.ProductID) (map[ids.ProductID]bool, error)
}

type Skus interface {
	RestockSku(ctx context.Context, skuID ids.SkuID) (sku RestockSku, found bool, err error)
}

type Stores interface {
	StoreCards(ctx context.Context, storeIDs []ids.StoreID) ([]seller.StoreCard, error)
	PublicStores(ctx context.Context, storeIDs []ids.StoreID) ([]seller.Store, error)
	StoreCurrency(ctx context.Context, storeID ids.StoreID) (string, error)
}

type Orders interface {
	MerchantSummary(context.Context, ids.BuyerID) ([]MerchantSummary, error)
	SpendingRecords(context.Context, ids.BuyerID, ids.StoreID, *SpendingPosition, int) (SpendingPage, error)
}

type CRM interface {
	VIPStatuses(context.Context, ids.BuyerID, []ids.StoreID) (map[ids.StoreID]bool, error)
}
