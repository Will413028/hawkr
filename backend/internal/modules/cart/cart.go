package cart

import (
	"context"
	"embed"
	"io/fs"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/cart/internal/line"
	"github.com/Will413028/hawkr/backend/internal/modules/cart/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/cart/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/required"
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

const (
	ShippingFeeNotConfigured   = model.ShippingFeeNotConfigured
	ShippingFeeAmount          = model.ShippingFeeAmount
	ShippingFeeAddressRequired = model.ShippingFeeAddressRequired
	ShippingFeeNotServed       = model.ShippingFeeNotServed
)

const (
	MaxLines        = model.MaxLines
	MaxLineQuantity = model.MaxLineQuantity
	ExpireAfter     = model.ExpireAfter
)

type (
	Owner               = model.Owner
	Line                = model.Line
	Purchased           = model.Purchased
	LineView            = model.LineView
	ShippingFeePreview  = model.ShippingFeePreview
	ShippingOption      = model.ShippingOption
	ShippingFeeState    = model.ShippingFeeState
	ShippingDestination = model.ShippingDestination
	StoreGroup          = model.StoreGroup
	Cart                = model.Cart
)

type Deps struct {
	DB      *db.DB
	Catalog *catalog.Module
	Stores  *seller.Module
	Buyers  *buyer.Module
	Jobs    *jobs.Client
	Now     func() time.Time
}

type ports struct {
	DB            *db.DB
	Catalog       line.Catalog
	Stores        line.Stores
	Buyers        line.Buyers
	BuyerAccounts func(context.Context, []int64) (map[int64]int64, error)
	Jobs          jobs.Enqueuer
	Now           func() time.Time
}

type Module struct {
	line *line.Service
}

func New(d Deps) *Module {
	required.Deps("cart.New", map[string]bool{"DB": d.DB == nil, "Catalog": d.Catalog == nil, "Stores": d.Stores == nil, "Buyers": d.Buyers == nil, "Jobs": d.Jobs == nil, "Now": d.Now == nil})
	return newModule(portsOf(d))
}

func portsOf(d Deps) ports {
	return ports{DB: d.DB, Catalog: d.Catalog, Stores: d.Stores, Buyers: d.Buyers, BuyerAccounts: buyer.AccountLookup(d.DB), Jobs: d.Jobs, Now: d.Now}
}

func newModule(d ports) *Module {
	switch {
	case d.DB == nil:
		panic("cart: missing dependency DB")
	case d.Catalog == nil:
		panic("cart: missing dependency Catalog")
	case d.Stores == nil:
		panic("cart: missing dependency Stores")
	case d.Buyers == nil:
		panic("cart: missing dependency Buyers")
	case d.Jobs == nil:
		panic("cart: missing dependency Jobs")
	case d.Now == nil:
		panic("cart: missing dependency Now")
	}
	return &Module{line: line.New(line.Deps{DB: d.DB, Catalog: d.Catalog, Stores: d.Stores, Buyers: d.Buyers, BuyerAccounts: d.BuyerAccounts, Jobs: d.Jobs, Now: d.Now})}
}

func (m *Module) Cart(ctx context.Context, buyerID int64, selected []uuid.UUID) (Cart, error) {
	return m.line.Get(ctx, buyerID, selected)
}

func (m *Module) AddItem(ctx context.Context, owner Owner, skuID uuid.UUID, quantity int32) (Cart, error) {
	if err := m.line.Add(ctx, owner, skuID, quantity); err != nil {
		return Cart{}, err
	}
	return m.line.Get(ctx, owner.BuyerID, nil)
}

func (m *Module) SetItemQuantity(ctx context.Context, owner Owner, skuID uuid.UUID, quantity int32) (Cart, error) {
	if err := m.line.SetQuantity(ctx, owner, skuID, quantity); err != nil {
		return Cart{}, err
	}
	return m.line.Get(ctx, owner.BuyerID, nil)
}

func (m *Module) RemoveItems(ctx context.Context, buyerID int64, skuIDs []uuid.UUID) (Cart, error) {
	if err := m.line.Remove(ctx, buyerID, skuIDs); err != nil {
		return Cart{}, err
	}
	return m.line.Get(ctx, buyerID, nil)
}

func (m *Module) SetShippingSelection(ctx context.Context, buyerID, storeID int64, handle string, selected []uuid.UUID) (Cart, error) {
	if err := m.line.SetShippingSelection(ctx, buyerID, storeID, handle, selected); err != nil {
		return Cart{}, err
	}
	return m.line.Get(ctx, buyerID, selected)
}

func (m *Module) RemovePurchased(ctx context.Context, buyerID int64, purchased []Purchased) error {
	return m.line.RemovePurchased(ctx, buyerID, purchased)
}

func (m *Module) Expire(ctx context.Context) (int, error) { return m.line.Expire(ctx) }

func (m *Module) AddWorkers(workers *river.Workers) { line.AddWorkers(workers, m.line) }

func (m *Module) PeriodicJobs() []*river.PeriodicJob { return line.PeriodicJobs() }

func (m *Module) OnBuyerErasable(ctx context.Context, e buyer.BuyerErasable) error {
	return m.line.EnqueuePurge(ctx, e.BuyerID)
}

func (m *Module) Purge(ctx context.Context, buyerID int64) error { return m.line.Purge(ctx, buyerID) }

func (m *Module) SweepPurge(ctx context.Context) (int, error) { return m.line.SweepPurge(ctx) }

func TextNotPurchasable(l uitext.Locale) uitext.Message { return text.CartNotPurchasable(l) }

func TextOutOfStock(l uitext.Locale) uitext.Message { return text.CartOutOfStock(l) }

func TextInsufficientStock(l uitext.Locale, available int32) uitext.Message {
	return text.CartInsufficientStock(l, text.CartInsufficientStockArgs{Available: int(available)})
}
