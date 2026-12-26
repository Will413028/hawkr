package buyer

import (
	"context"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
)

type ProductInfo struct {
	ID           uuid.UUID
	StoreID      int64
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
	StoreID  int64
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
	Cards(context.Context, []uuid.UUID, bool) (map[uuid.UUID]ProductInfo, error)
}

type RestockSku struct {
	ProductID    uuid.UUID
	Availability catalog.Availability
}

type Restocks interface {
	ListRestock(context.Context, catalog.RestockListInput) (catalog.RestockPage, error)
	SubscribeRestock(context.Context, int64, uuid.UUID, uuid.UUID) error
	UnsubscribeRestock(context.Context, int64, uuid.UUID) error
	BatchCheckRestock(context.Context, int64, []uuid.UUID) (map[uuid.UUID]bool, error)
}

type Skus interface {
	RestockSku(ctx context.Context, skuID uuid.UUID) (sku RestockSku, found bool, err error)
}

type Stores interface {
	StoreCards(ctx context.Context, storeIDs []int64) ([]seller.StoreCard, error)
	PublicStores(ctx context.Context, storeIDs []int64) ([]seller.Store, error)
	StoreCurrency(ctx context.Context, storeID int64) (string, error)
}

type Orders interface {
	MerchantSummary(context.Context, int64) ([]MerchantSummary, error)
	SpendingRecords(context.Context, int64, int64, *SpendingPosition, int) (SpendingPage, error)
}

type CRM interface {
	VIPStatuses(context.Context, int64, []int64) (map[int64]bool, error)
}
