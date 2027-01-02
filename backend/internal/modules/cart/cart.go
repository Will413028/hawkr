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
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/shipping"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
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
	DB           *db.DB
	Catalog      *catalog.Module
	Stores       *seller.Module
	Shipping     *shipping.Module
	Buyers       *buyer.Module
	Jobs         *jobs.Client
	Now          func() time.Time
	Preservation *preservation.Module
}

type ports struct {
	DB            *db.DB
	Catalog       line.Catalog
	Stores        line.Stores
	Shipping      line.Shipping
	Buyers        line.Buyers
	BuyerAccounts func(context.Context, []ids.BuyerID) (map[ids.BuyerID]ids.AccountID, error)
	Jobs          jobs.Enqueuer
	Now           func() time.Time
	Preservation  *preservation.Module
}

type Module struct {
	line *line.Service
}

func New(d Deps) *Module {
	required.Deps("cart.New", map[string]bool{"DB": d.DB == nil, "Catalog": d.Catalog == nil, "Stores": d.Stores == nil, "Shipping": d.Shipping == nil, "Buyers": d.Buyers == nil, "Jobs": d.Jobs == nil, "Now": d.Now == nil, "Preservation": d.Preservation == nil})
	return newModule(portsOf(d))
}

func portsOf(d Deps) ports {
	return ports{Preservation: d.Preservation, DB: d.DB, Catalog: d.Catalog, Stores: d.Stores, Shipping: d.Shipping, Buyers: d.Buyers, BuyerAccounts: buyer.AccountLookup(d.DB), Jobs: d.Jobs, Now: d.Now}
}

func newModule(d ports) *Module {
	return &Module{line: line.New(line.Deps{Preservation: d.Preservation, DB: d.DB, Catalog: d.Catalog, Stores: d.Stores, Shipping: d.Shipping, Buyers: d.Buyers, BuyerAccounts: d.BuyerAccounts, Jobs: d.Jobs, Now: d.Now})}
}

func (m *Module) Cart(ctx context.Context, buyerID ids.BuyerID, selected []ids.SkuID) (Cart, error) {
	return m.line.Get(ctx, buyerID, selected)
}

func (m *Module) AddItem(ctx context.Context, owner Owner, skuID ids.SkuID, quantity int32) (Cart, error) {
	if err := m.line.Add(ctx, owner, skuID, quantity); err != nil {
		return Cart{}, err
	}
	return m.line.Get(ctx, owner.BuyerID, nil)
}

func (m *Module) SetItemQuantity(ctx context.Context, owner Owner, skuID ids.SkuID, quantity int32) (Cart, error) {
	if err := m.line.SetQuantity(ctx, owner, skuID, quantity); err != nil {
		return Cart{}, err
	}
	return m.line.Get(ctx, owner.BuyerID, nil)
}

func (m *Module) RemoveItems(ctx context.Context, buyerID ids.BuyerID, skuIDs []ids.SkuID) (Cart, error) {
	if err := m.line.Remove(ctx, buyerID, skuIDs); err != nil {
		return Cart{}, err
	}
	return m.line.Get(ctx, buyerID, nil)
}

func (m *Module) SetShippingSelection(ctx context.Context, buyerID ids.BuyerID, storeID uuid.UUID, handle string, selected []ids.SkuID) (Cart, error) {
	if err := m.line.SetShippingSelection(ctx, buyerID, storeID, handle, selected); err != nil {
		return Cart{}, err
	}
	return m.line.Get(ctx, buyerID, selected)
}

func (m *Module) RemovePurchased(ctx context.Context, buyerID ids.BuyerID, purchased []Purchased) error {
	return m.line.RemovePurchased(ctx, buyerID, purchased)
}

func (m *Module) Expire(ctx context.Context) (int, error) { return m.line.Expire(ctx) }

func (m *Module) AddWorkers(workers *river.Workers) { line.AddWorkers(workers, m.line) }

func (m *Module) PeriodicJobs() []*river.PeriodicJob { return line.PeriodicJobs() }

func (m *Module) OnBuyerErasable(ctx context.Context, e buyer.BuyerErasable) error {
	return m.line.EnqueuePurge(ctx, e.BuyerID)
}

func (m *Module) Purge(ctx context.Context, buyerID ids.BuyerID) error {
	return m.line.Purge(ctx, buyerID)
}

func (m *Module) SweepPurge(ctx context.Context) (int, error) { return m.line.SweepPurge(ctx) }

func TextNotPurchasable(l uitext.Locale) uitext.Message { return text.CartNotPurchasable(l) }

func TextOutOfStock(l uitext.Locale) uitext.Message { return text.CartOutOfStock(l) }

func TextInsufficientStock(l uitext.Locale, available int32) uitext.Message {
	return text.CartInsufficientStock(l, text.CartInsufficientStockArgs{Available: int(available)})
}
