package ordering

import (
	"context"
	"embed"
	"io/fs"
	"log/slog"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/calendar"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/checkout"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/read"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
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
	PaymentWindow                            = model.PaymentWindow
	MaxItemQuantity                          = model.MaxItemQuantity
	MaxIdempotencyKeyRunes                   = model.MaxIdempotencyKeyRunes
	MaxReceiverNameRunes                     = model.MaxReceiverNameRunes
	MaxBuyerNoteRunes                        = model.MaxBuyerNoteRunes
	MaxPreviewCheckoutRequestItems           = model.MaxPreviewCheckoutRequestItems
	MaxPreviewCheckoutRequestStoreSelections = model.MaxPreviewCheckoutRequestStoreSelections
	MaxConfirmCheckoutRequestItems           = model.MaxConfirmCheckoutRequestItems
	MaxConfirmCheckoutRequestStoreSelections = model.MaxConfirmCheckoutRequestStoreSelections

	StatusPendingPayment = model.StatusPendingPayment
	StatusPaid           = model.StatusPaid
	StatusShipped        = model.StatusShipped
	StatusCompleted      = model.StatusCompleted
	StatusCancelled      = model.StatusCancelled

	SourceCatalog = model.SourceCatalog
	SourceQuote   = model.SourceQuote
)

type (
	Status                 = model.Status
	SourceKind             = model.SourceKind
	Owner                  = model.Owner
	CheckoutItemInput      = model.CheckoutItemInput
	PreviewStoreSelection  = model.PreviewStoreSelection
	ConfirmStoreSelection  = model.ConfirmStoreSelection
	PreviewCheckoutInput   = model.PreviewCheckoutInput
	CheckoutItemPreview    = model.CheckoutItemPreview
	CheckoutShippingOption = model.CheckoutShippingOption
	CheckoutStorePreview   = model.CheckoutStorePreview
	PreviewCheckoutResult  = model.PreviewCheckoutResult
	ConfirmCheckoutInput   = model.ConfirmCheckoutInput
	CreatedOrder           = model.CreatedOrder
	ConfirmCheckoutResult  = model.ConfirmCheckoutResult
	OrderPlaced            = model.OrderPlaced
)

type (
	CalendarLoader = calendar.Loader
	Buyers         = checkout.Buyers
	Stores         = checkout.Stores
	Catalog        = checkout.Catalog
	Cart           = checkout.Cart
	Coupon         = checkout.Coupon
)

type Deps struct {
	DB       *db.DB
	Events   *events.Bus
	Calendar CalendarLoader
	Buyers   Buyers
	Stores   Stores
	Catalog  Catalog
	Cart     Cart
	Coupon   Coupon
	NewID    func() uuid.UUID
	Now      func() time.Time
	Logger   *slog.Logger
}

type Module struct {
	calendar *calendar.Service
	read     *read.Service
	checkout *checkout.Service
}

func New(d Deps) *Module {
	if d.DB == nil {
		panic("ordering: missing dependency DB")
	}
	if d.Calendar == nil {
		panic("ordering: missing dependency Calendar")
	}
	if d.Buyers == nil {
		panic("ordering: missing dependency Buyers")
	}
	if d.Stores == nil {
		panic("ordering: missing dependency Stores")
	}
	if d.Catalog == nil {
		panic("ordering: missing dependency Catalog")
	}
	if d.Cart == nil {
		panic("ordering: missing dependency Cart")
	}
	if d.Coupon == nil {
		panic("ordering: missing dependency Coupon")
	}
	if d.NewID == nil {
		panic("ordering: missing dependency NewID")
	}
	if d.Now == nil {
		panic("ordering: missing dependency Now")
	}
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	return &Module{
		calendar: calendar.New(calendar.Deps{Calendar: d.Calendar, Now: d.Now, Logger: d.Logger}),
		read:     read.New(read.Deps{DB: d.DB}),
		checkout: checkout.New(checkout.Deps{
			DB:       d.DB,
			Events:   d.Events,
			Calendar: d.Calendar,
			Buyers:   d.Buyers,
			Stores:   d.Stores,
			Catalog:  d.Catalog,
			Cart:     d.Cart,
			Coupon:   d.Coupon,
			NewID:    d.NewID,
			Now:      d.Now,
		}),
	}
}

func (m *Module) PreviewCheckout(ctx context.Context, in PreviewCheckoutInput) (PreviewCheckoutResult, error) {
	return m.checkout.Preview(ctx, in)
}

func (m *Module) ConfirmCheckout(ctx context.Context, in ConfirmCheckoutInput) (ConfirmCheckoutResult, error) {
	return m.checkout.Confirm(ctx, in)
}

func (m *Module) OwnsOrder(ctx context.Context, orderNo string) (bool, error) {
	return m.read.OwnsOrder(ctx, orderNo)
}

func (m *Module) CheckCalendarCoverage(ctx context.Context) error {
	return m.calendar.CheckCoverage(ctx)
}

func (m *Module) AddWorkers(workers *river.Workers) {
	calendar.AddWorkers(workers, m.calendar)
}

func (m *Module) PeriodicJobs() []*river.PeriodicJob {
	return calendar.PeriodicJobs()
}
