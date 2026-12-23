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
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/fulfillment"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/lifecycle"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/read"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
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
	RefundStateInProgress   = model.RefundStateInProgress
	RefundStateRefunded     = model.RefundStateRefunded
	RefundStateNotCompleted = model.RefundStateNotCompleted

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

	CarrierBlackCat         = model.CarrierBlackCat
	CarrierHsinchuLogistics = model.CarrierHsinchuLogistics
	CarrierChunghwaPost     = model.CarrierChunghwaPost
	CarrierKerryTJLogistics = model.CarrierKerryTJLogistics
	CarrierEcan             = model.CarrierEcan
	CarrierSevenEleven      = model.CarrierSevenEleven
	CarrierFamilyMart       = model.CarrierFamilyMart
	CarrierHiLife           = model.CarrierHiLife
	CarrierOKMart           = model.CarrierOKMart
	CarrierOther            = model.CarrierOther

	RoleBuyer  = model.RoleBuyer
	RoleSeller = model.RoleSeller
	RoleSystem = model.RoleSystem

	CancelReasonPaymentTimeout         = model.CancelReasonPaymentTimeout
	CancelReasonStoreSuspended         = model.CancelReasonStoreSuspended
	CancelReasonCheckoutGroupCancelled = model.CancelReasonCheckoutGroupCancelled
	CancelReasonSellerCancelled        = model.CancelReasonSellerCancelled
	CancelReasonBuyerRequested         = model.CancelReasonBuyerRequested
	CancelReasonHandlingOverdue        = model.CancelReasonHandlingOverdue

	ReturnRequested   = model.ReturnRequested
	ReturnApproved    = model.ReturnApproved
	ReturnShippedBack = model.ReturnShippedBack
	ReturnReceived    = model.ReturnReceived
	ReturnRejected    = model.ReturnRejected
	ReturnWithdrawn   = model.ReturnWithdrawn
	ReturnLapsed      = model.ReturnLapsed

	ReturnReasonDefective      = model.ReturnReasonDefective
	ReturnReasonWrongItem      = model.ReturnReasonWrongItem
	ReturnReasonNotAsDescribed = model.ReturnReasonNotAsDescribed
	ReturnReasonChangeOfMind   = model.ReturnReasonChangeOfMind
	ReturnReasonOther          = model.ReturnReasonOther

	NotReceivedReported  = model.NotReceivedReported
	NotReceivedApproved  = model.NotReceivedApproved
	NotReceivedRejected  = model.NotReceivedRejected
	NotReceivedWithdrawn = model.NotReceivedWithdrawn

	DefaultOrderPageSize = model.DefaultOrderPageSize
	MaxOrderPageSize     = model.MaxOrderPageSize
	MaxOrderKeywordRunes = model.MaxOrderKeywordRunes
	MaxOrderNoRunes      = model.MaxOrderNoRunes
)

var Carriers = model.Carriers

type (
	Status                 = model.Status
	SourceKind             = model.SourceKind
	CancellationRole       = model.CancellationRole
	CancellationReason     = model.CancellationReason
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
	ShippingRecipient      = model.ShippingRecipient
	AcceptanceOrderInput   = model.AcceptanceOrderInput
	AcceptanceOrderResult  = model.AcceptanceOrderResult
	ConfirmCheckoutResult  = model.ConfirmCheckoutResult
	OrderPlaced            = model.OrderPlaced
	OrderPaid              = model.OrderPaid
	OrderCancelled         = model.OrderCancelled
	OrderShipped           = model.OrderShipped
	OrderReceiptConfirmed  = model.OrderReceiptConfirmed
	OrderCompleted         = model.OrderCompleted
	CheckoutPaid           = model.CheckoutPaid
	OrderHandlingDueSoon   = model.OrderHandlingDueSoon
	SellerWorkspace        = model.SellerWorkspace
	ShipOrderInput         = fulfillment.ShipInput
	CancelOrderResult      = fulfillment.CancelResult
	CancelSellerOrderInput = fulfillment.SellerCancelInput
	OrderRefund            = model.OrderRefund
	RefundState            = model.RefundState
	Carrier                = model.Carrier
	ShipOrderResult        = fulfillment.ShipResult
	ConfirmReceiptResult   = fulfillment.ConfirmReceiptResult
)

type (
	ReviewOrder             = model.ReviewOrder
	ReviewOrderItem         = model.ReviewOrderItem
	MerchantSummary         = model.MerchantSummary
	SpendingRecord          = model.SpendingRecord
	SpendingPage            = model.SpendingPage
	SellerOrderStatusCounts = model.SellerOrderStatusCounts
	StoreOrderStats         = model.StoreOrderStats
	StatsWindow             = model.StatsWindow
	PeriodOrderStats        = model.PeriodOrderStats
)

type (
	Order             = model.Order
	OrderLine         = model.OrderLine
	OrderCursor       = model.OrderCursor
	OrderFilter       = model.OrderFilter
	SellerOrderFilter = model.SellerOrderFilter
	SearchOrderFilter = model.SearchOrderFilter
	OrderPage         = model.OrderPage
	Recipient         = model.Recipient
	RevealReason      = model.RevealReason
	RevealGrounds     = model.RevealGrounds
	RevealedContact   = model.RevealedContact
	OrderShipment     = model.OrderShipment
	OrderCancellation = model.OrderCancellation
	OrderDetail       = model.OrderDetail
	AdminOrderDetail  = model.AdminOrderDetail
	AfterSales        = model.AfterSales
	ReturnRequest     = model.ReturnRequest
	ReturnStatus      = model.ReturnStatus
	ReturnReasonCode  = model.ReturnReasonCode
	NotReceivedReport = model.NotReceivedReport
	NotReceivedStatus = model.NotReceivedStatus
)

var ErrOrderNotFound = model.ErrOrderNotFound

const (
	RevealReasonBuyerComplaint    = model.RevealReasonBuyerComplaint
	RevealReasonDeliveryDispute   = model.RevealReasonDeliveryDispute
	RevealReasonLegalRequest      = model.RevealReasonLegalRequest
	RevealReasonRiskInvestigation = model.RevealReasonRiskInvestigation
)

var RevealReasons = model.RevealReasons

type Reader = read.Service

func NewReader(d *db.DB, now func() time.Time) *Reader {
	return read.New(read.Deps{DB: d, Now: now})
}

type (
	CalendarLoader = calendar.Loader
	Buyers         = checkout.Buyers
	Stores         = checkout.Stores
	Cart           = checkout.Cart
)

type Payments interface {
	lifecycle.Payments
	fulfillment.Payments
}

type Catalog interface {
	checkout.Catalog
	lifecycle.Catalog
	fulfillment.Catalog
}

type Coupon interface {
	checkout.Coupon
	lifecycle.Coupon
	fulfillment.Coupon
}

type Deps struct {
	DB        *db.DB
	Events    *events.Bus
	Jobs      jobs.Enqueuer
	Calendar  CalendarLoader
	Buyers    Buyers
	Stores    Stores
	Catalog   Catalog
	Cart      Cart
	Coupon    Coupon
	Payments  Payments
	Workspace SellerWorkspace
	NewID     func() uuid.UUID
	Now       func() time.Time
	Logger    *slog.Logger
}

type Module struct {
	*Reader
	calendar  *calendar.Service
	checkout  *checkout.Service
	lifecycle *lifecycle.Service
	fulfill   *fulfillment.Service
}

func New(d Deps) *Module {
	if d.DB == nil {
		panic("ordering: missing dependency DB")
	}
	if d.Jobs == nil {
		panic("ordering: missing dependency Jobs")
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
	if d.Payments == nil {
		panic("ordering: missing dependency Payments")
	}
	if d.Events == nil {
		panic("ordering: missing dependency Events")
	}
	if d.Workspace == nil {
		panic("ordering: missing dependency Workspace")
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
	lifecycleService := lifecycle.New(lifecycle.Deps{
		DB:        d.DB,
		Events:    d.Events,
		Jobs:      d.Jobs,
		Calendar:  d.Calendar,
		Catalog:   d.Catalog,
		Coupon:    d.Coupon,
		Payments:  d.Payments,
		Workspace: d.Workspace,
		NewID:     d.NewID,
		Now:       d.Now,
		Logger:    d.Logger,
	})
	return &Module{
		calendar: calendar.New(calendar.Deps{Calendar: d.Calendar, Now: d.Now, Logger: d.Logger}),
		Reader:   NewReader(d.DB, d.Now),
		checkout: checkout.New(checkout.Deps{
			DB:        d.DB,
			Events:    d.Events,
			Calendar:  d.Calendar,
			Buyers:    d.Buyers,
			Stores:    d.Stores,
			Catalog:   d.Catalog,
			Cart:      d.Cart,
			Coupon:    d.Coupon,
			Workspace: d.Workspace,
			NewID:     d.NewID,
			Now:       d.Now,
		}),
		lifecycle: lifecycleService,
		fulfill: fulfillment.New(fulfillment.Deps{
			DB:        d.DB,
			Calendar:  d.Calendar,
			Events:    d.Events,
			Jobs:      d.Jobs,
			Catalog:   d.Catalog,
			Coupon:    d.Coupon,
			Payments:  d.Payments,
			Pending:   lifecycleService,
			Workspace: d.Workspace,
			NewID:     d.NewID,
			Now:       d.Now,
			Logger:    d.Logger,
		}),
	}
}

func (m *Module) PreviewCheckout(ctx context.Context, in PreviewCheckoutInput) (PreviewCheckoutResult, error) {
	return m.checkout.Preview(ctx, in)
}

func (m *Module) ConfirmCheckout(ctx context.Context, in ConfirmCheckoutInput) (ConfirmCheckoutResult, error) {
	return m.checkout.Confirm(ctx, in)
}

func NormalizeRecipient(l uitext.Locale, r ShippingRecipient) (ShippingRecipient, error) {
	return checkout.NormalizeRecipient(l, r)
}

func (m *Module) CreateFromAcceptance(ctx context.Context, in AcceptanceOrderInput) (AcceptanceOrderResult, error) {
	return m.checkout.CreateFromAcceptance(ctx, in)
}

func (m *Module) OrderForPayment(ctx context.Context, orderNo string) (payment.PaymentOrder, error) {
	return m.lifecycle.OrderForPayment(ctx, orderNo)
}

func (m *Module) OnPaymentChanged(ctx context.Context, evt payment.PaymentChanged) error {
	return m.lifecycle.OnPaymentChanged(ctx, evt)
}

func (m *Module) OnStoreSuspended(ctx context.Context, evt seller.StoreSuspended) error {
	return m.lifecycle.OnStoreSuspended(ctx, evt)
}

func (m *Module) CancelExpiredPayments(ctx context.Context) error {
	return m.lifecycle.CancelExpiredPayments(ctx)
}

func (m *Module) CancelStorePendingOrders(ctx context.Context, storeID int64, suspensionEventID uuid.UUID) error {
	return m.lifecycle.CancelStorePendingOrders(ctx, storeID, suspensionEventID)
}

func (m *Module) CheckCalendarCoverage(ctx context.Context) error {
	return m.calendar.CheckCoverage(ctx)
}

func (m *Module) ShipOrder(ctx context.Context, in ShipOrderInput) (ShipOrderResult, error) {
	return m.fulfill.ShipOrder(ctx, in)
}

func (m *Module) ConfirmReceipt(ctx context.Context, buyerID int64, orderNo string) (ConfirmReceiptResult, error) {
	return m.fulfill.ConfirmReceipt(ctx, buyerID, orderNo)
}

func (m *Module) CancelOrder(ctx context.Context, buyerID int64, orderNo string) (CancelOrderResult, error) {
	return m.fulfill.CancelOrder(ctx, buyerID, orderNo)
}

func (m *Module) CancelSellerOrder(ctx context.Context, in CancelSellerOrderInput) (CancelOrderResult, error) {
	return m.fulfill.CancelSellerOrder(ctx, in)
}

func (m *Module) OrderRefunds(ctx context.Context, orders []Order) (map[uuid.UUID]OrderRefund, error) {
	return m.fulfill.OrderRefunds(ctx, orders)
}

func (m *Module) CancelOverdueUnshipped(ctx context.Context) error {
	return m.fulfill.CancelOverdueUnshipped(ctx)
}

func (m *Module) WarnHandlingDue(ctx context.Context) error {
	return m.fulfill.WarnHandlingDue(ctx)
}

func (m *Module) CompleteDueOrders(ctx context.Context) error {
	return m.fulfill.CompleteDueOrders(ctx)
}

func (m *Module) ResubmitUnreleasedTransfers(ctx context.Context) error {
	return m.fulfill.ResubmitUnreleasedTransfers(ctx)
}

func (m *Module) AddWorkers(workers *river.Workers) {
	calendar.AddWorkers(workers, m.calendar)
	lifecycle.AddWorkers(workers, m.lifecycle)
	fulfillment.AddWorkers(workers, m.fulfill)
}

func (m *Module) PeriodicJobs() []*river.PeriodicJob {
	var jobs []*river.PeriodicJob
	jobs = append(jobs, calendar.PeriodicJobs()...)
	jobs = append(jobs, lifecycle.PeriodicJobs()...)
	jobs = append(jobs, fulfillment.PeriodicJobs()...)
	return jobs
}
