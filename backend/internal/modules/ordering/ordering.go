package ordering

import (
	"context"
	"embed"
	"io"
	"io/fs"
	"log/slog"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	platformretention "github.com/Will413028/hawkr/backend/internal/platform/retention"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/cart"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/aftersales"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/calendar"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/checkout"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/fulfillment"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/lifecycle"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/purge"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/read"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/shipping"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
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
	RefundStateInProgress   = model.RefundStateInProgress
	RefundStateRefunded     = model.RefundStateRefunded
	RefundStateNotCompleted = model.RefundStateNotCompleted
	RefundStateRevoked      = model.RefundStateRevoked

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
	CancelReasonStoreTerminated        = model.CancelReasonStoreTerminated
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

	OrderPersonalDataCleared = model.OrderPersonalDataCleared
	SellerOrdersChanged      = model.SellerOrdersChanged
	ShipOrderInput           = fulfillment.ShipInput
	CancelOrderResult        = fulfillment.CancelResult
	CancelSellerOrderInput   = fulfillment.SellerCancelInput
	OrderRefund              = model.OrderRefund
	RefundState              = model.RefundState
	Carrier                  = model.Carrier
	ShipOrderResult          = fulfillment.ShipResult
	ConfirmReceiptResult     = fulfillment.ConfirmReceiptResult
)

const SellerOrdersChangedSubscriber = model.SellerOrdersChangedSubscriber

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
	AfterSaleCursor   = model.AfterSaleCursor
	OrderFilter       = model.OrderFilter
	SellerOrderFilter = model.SellerOrderFilter
	SearchOrderFilter = model.SearchOrderFilter
	OrderPage         = model.OrderPage
	Recipient         = model.Recipient
	RevealReason      = model.RevealReason
	RevealGrounds     = model.RevealGrounds
	RevealedContact   = model.RevealedContact
	RevealedReturn    = model.RevealedReturn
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

var ErrPersonalDataCleared = model.ErrPersonalDataCleared

type (
	CreateReturnRequestInput  = aftersales.CreateReturnInput
	ReportNotReceivedInput    = aftersales.ReportNotReceivedInput
	ShipReturnInput           = aftersales.ShipReturnInput
	ApproveReturnRequestInput = aftersales.ApproveReturnInput
	ReturnLabelInput          = aftersales.ReturnLabelInput
	ConfirmReturnReceiptInput = aftersales.ConfirmReturnInput
	RefundSellerOrderInput    = aftersales.SellerRefundInput
	AfterSale                 = model.AfterSale
	AfterSaleType             = model.AfterSaleType
	AfterSaleView             = model.AfterSaleView
	AfterSalePage             = model.AfterSalePage
	AfterSaleEvidence         = model.AfterSaleEvidence
	EvidenceRole              = model.EvidenceRole
	ReturnShippingPayer       = model.ReturnShippingPayer
	ReturnReceivedBy          = model.ReturnReceivedBy
	SellerRefund              = model.SellerRefund
	AfterSaleFacts            = model.AfterSaleFacts
	ReturnRequestOpened       = model.ReturnRequestOpened
	ReturnRequestApproved     = model.ReturnRequestApproved
	ReturnRequestRejected     = model.ReturnRequestRejected
	ReturnShipped             = model.ReturnShipped
	ReturnReceiptConfirmed    = model.ReturnReceiptConfirmed
	ReturnRequestLapsed       = model.ReturnRequestLapsed
	ReturnConfirmationDelayed = model.ReturnConfirmationDelayed
	NotReceivedOpened         = model.NotReceivedOpened
	NotReceivedReportApproved = model.NotReceivedReportApproved
	NotReceivedReportRejected = model.NotReceivedReportRejected
	AfterSaleWithdrawn        = model.AfterSaleWithdrawn
	SellerRefundIssued        = model.SellerRefundIssued
)

const (
	AfterSaleReturn          = model.AfterSaleReturn
	AfterSaleNotReceived     = model.AfterSaleNotReceived
	ShippingPaidByBuyer      = model.ShippingPaidByBuyer
	ShippingPaidBySeller     = model.ShippingPaidBySeller
	EvidenceBuyerClaim       = model.EvidenceBuyerClaim
	EvidenceSellerInspection = model.EvidenceSellerInspection
	EvidenceReturnLabel      = model.EvidenceReturnLabel

	DefaultAfterSalePageSize = model.DefaultAfterSalePageSize
	MaxAfterSalePageSize     = model.MaxAfterSalePageSize
	MaxAfterSaleEvidence     = model.MaxAfterSaleEvidence
)

var ErrAfterSaleNotFound = model.ErrAfterSaleNotFound

const (
	RevealReasonBuyerComplaint    = model.RevealReasonBuyerComplaint
	RevealReasonDeliveryDispute   = model.RevealReasonDeliveryDispute
	RevealReasonLegalRequest      = model.RevealReasonLegalRequest
	RevealReasonRiskInvestigation = model.RevealReasonRiskInvestigation
)

func RevealReasons() []RevealReason { return model.RevealReasons() }

type Reader = read.Service

func NewReader(d *db.DB, now func() time.Time) *Reader {
	return read.New(read.Deps{DB: d, Now: now})
}

type buyers interface {
	checkout.Buyers
}

type stores interface {
	checkout.Stores
	aftersales.Stores
}

type payments interface {
	lifecycle.Payments
	fulfillment.Payments
	purge.Payments
}

type products interface {
	checkout.Catalog
	lifecycle.Catalog
	fulfillment.Catalog
}

type coupons interface {
	checkout.Coupon
	lifecycle.Coupon
	fulfillment.Coupon
}

type Deps struct {
	DB           *db.DB
	Events       *events.Bus
	Jobs         *jobs.Client
	Calendar     *bizcalendar.Store
	Buyers       *buyer.Module
	Stores       *seller.Module
	Shipping     *shipping.Module
	Catalog      *catalog.Module
	Cart         *cart.Module
	Coupon       *coupon.Module
	Payments     *payment.Module
	Media        *media.Module
	NewID        func() uuid.UUID
	Now          func() time.Time
	Logger       *slog.Logger
	Preservation *preservation.Module
}

type ports struct {
	DB           *db.DB
	Events       *events.Bus
	Jobs         jobs.Enqueuer
	Calendar     calendar.Loader
	Buyers       buyers
	Stores       stores
	Shipping     checkout.Shipping
	Parties      platformretention.PartyAccounts
	Catalog      products
	Cart         checkout.Cart
	Coupon       coupons
	Payments     payments
	Media        aftersales.Media
	NewID        func() uuid.UUID
	Now          func() time.Time
	Logger       *slog.Logger
	Preservation *preservation.Module
}

type Module struct {
	*Reader
	calendar  *calendar.Service
	checkout  *checkout.Service
	lifecycle *lifecycle.Service
	fulfill   *fulfillment.Service
	afterSale *aftersales.Service
	purge     *purge.Service
	media     aftersales.Media
}

func New(d Deps) *Module {
	required.Deps("ordering.New", map[string]bool{"DB": d.DB == nil, "Events": d.Events == nil, "Jobs": d.Jobs == nil, "Calendar": d.Calendar == nil, "Buyers": d.Buyers == nil, "Stores": d.Stores == nil, "Shipping": d.Shipping == nil, "Catalog": d.Catalog == nil, "Cart": d.Cart == nil, "Coupon": d.Coupon == nil, "Payments": d.Payments == nil, "Media": d.Media == nil, "NewID": d.NewID == nil, "Now": d.Now == nil, "Preservation": d.Preservation == nil})
	return newModule(portsOf(d))
}

func portsOf(d Deps) ports {
	return ports{
		Preservation: d.Preservation,
		DB:           d.DB, Events: d.Events, Jobs: d.Jobs, Calendar: d.Calendar, Buyers: d.Buyers, Stores: d.Stores, Shipping: d.Shipping, Catalog: d.Catalog,
		Cart: d.Cart, Coupon: d.Coupon, Payments: d.Payments, Media: d.Media, NewID: d.NewID, Now: d.Now, Logger: d.Logger,
		Parties: platformretention.PartyAccounts{Buyers: buyer.AccountLookup(d.DB), Stores: seller.AccountLookup(d.DB)},
	}
}

func newModule(d ports) *Module {
	required.Deps("ordering.newModule", map[string]bool{"Logger": d.Logger == nil})
	lifecycleService := lifecycle.New(lifecycle.Deps{
		DB:       d.DB,
		Events:   d.Events,
		Jobs:     d.Jobs,
		Calendar: d.Calendar,
		Catalog:  d.Catalog,
		Coupon:   d.Coupon,
		Payments: d.Payments,
		NewID:    d.NewID,
		Now:      d.Now,
		Logger:   d.Logger,
	})
	reads := NewReader(d.DB, d.Now)
	m := &Module{
		media: d.Media,
		afterSale: aftersales.New(aftersales.Deps{
			DB:        d.DB,
			Calendar:  d.Calendar,
			Events:    d.Events,
			Jobs:      d.Jobs,
			Media:     d.Media,
			Stores:    d.Stores,
			Normalize: NormalizeRecipient,
			NewID:     d.NewID,
			Now:       d.Now,
			Logger:    d.Logger,
		}),
		calendar: calendar.New(calendar.Deps{Calendar: d.Calendar, Now: d.Now, Logger: d.Logger}),
		Reader:   reads,
		checkout: checkout.New(checkout.Deps{
			Spending: reads,
			Shipping: d.Shipping,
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
		lifecycle: lifecycleService,
		fulfill: fulfillment.New(fulfillment.Deps{
			DB:       d.DB,
			Calendar: d.Calendar,
			Events:   d.Events,
			Jobs:     d.Jobs,
			Catalog:  d.Catalog,
			Coupon:   d.Coupon,
			Payments: d.Payments,
			Pending:  lifecycleService,
			NewID:    d.NewID,
			Now:      d.Now,
			Logger:   d.Logger,
		}),
	}
	m.purge = purge.New(purge.Deps{
		Preservation: d.Preservation,
		DB:           d.DB,
		Events:       d.Events,
		Jobs:         d.Jobs,
		Payments:     d.Payments,
		Refunds:      m.fulfill,
		Evidence:     m.afterSale,
		Parties:      d.Parties,
		Now:          d.Now,
		Logger:       d.Logger,
	})
	return m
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

func (m *Module) CreatePayment(ctx context.Context, buyerID ids.BuyerID, orderNos []string) (payment.Payment, error) {
	return m.lifecycle.CreatePayment(ctx, buyerID, orderNos)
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

func (m *Module) CancelStorePendingOrders(ctx context.Context, storeID ids.StoreID, suspensionEventID uuid.UUID) error {
	return m.lifecycle.CancelStorePendingOrders(ctx, storeID, suspensionEventID)
}

func (m *Module) ListPaidStoreOrderIDs(ctx context.Context, storeID ids.StoreID, after ids.OrderID, limit int) ([]ids.OrderID, error) {
	return m.fulfill.ListPaidStoreOrderIDs(ctx, storeID, after, limit)
}

func (m *Module) CancelTerminatedStoreOrder(ctx context.Context, storeID ids.StoreID, orderID ids.OrderID) error {
	return m.fulfill.CancelTerminatedStoreOrder(ctx, storeID, orderID)
}

func (m *Module) CheckCalendarCoverage(ctx context.Context) error {
	return m.calendar.CheckCoverage(ctx)
}

func (m *Module) ShipOrder(ctx context.Context, in ShipOrderInput) (ShipOrderResult, error) {
	return m.fulfill.ShipOrder(ctx, in)
}

func (m *Module) ConfirmReceipt(ctx context.Context, buyerID ids.BuyerID, orderNo string) (ConfirmReceiptResult, error) {
	return m.fulfill.ConfirmReceipt(ctx, buyerID, orderNo)
}

func (m *Module) CancelOrder(ctx context.Context, buyerID ids.BuyerID, orderNo string) (CancelOrderResult, error) {
	return m.fulfill.CancelOrder(ctx, buyerID, orderNo)
}

func (m *Module) CancelSellerOrder(ctx context.Context, in CancelSellerOrderInput) (CancelOrderResult, error) {
	return m.fulfill.CancelSellerOrder(ctx, in)
}

func (m *Module) CreateReturnRequest(ctx context.Context, in CreateReturnRequestInput) (ids.ReturnRequestID, error) {
	return m.afterSale.CreateReturnRequest(ctx, in)
}

func (m *Module) ReportNotReceived(ctx context.Context, in ReportNotReceivedInput) (ids.NotReceivedReportID, error) {
	return m.afterSale.ReportNotReceived(ctx, in)
}

func (m *Module) WithdrawAfterSale(ctx context.Context, buyerID ids.BuyerID, id ids.AfterSaleCaseID) error {
	return m.afterSale.WithdrawAfterSale(ctx, buyerID, id)
}

func (m *Module) ShipReturn(ctx context.Context, in ShipReturnInput) error {
	return m.afterSale.ShipReturn(ctx, in)
}

func (m *Module) ApproveReturnRequest(ctx context.Context, in ApproveReturnRequestInput) error {
	return m.afterSale.ApproveReturnRequest(ctx, in)
}

func (m *Module) RejectReturnRequest(ctx context.Context, storeID ids.StoreID, id ids.ReturnRequestID, reason string) error {
	return m.afterSale.RejectReturnRequest(ctx, storeID, id, reason)
}

func (m *Module) RefundReturnWithoutShipping(ctx context.Context, storeID ids.StoreID, id ids.ReturnRequestID) error {
	return m.afterSale.RefundReturnWithoutShipping(ctx, storeID, id)
}

func (m *Module) ConfirmReturnReceipt(ctx context.Context, in ConfirmReturnReceiptInput) error {
	return m.afterSale.ConfirmReturnReceipt(ctx, in)
}

func (m *Module) ExtendReturnConfirmation(ctx context.Context, storeID ids.StoreID, id ids.ReturnRequestID) error {
	return m.afterSale.ExtendReturnConfirmation(ctx, storeID, id)
}

func (m *Module) ApproveNotReceivedReport(ctx context.Context, storeID ids.StoreID, id ids.NotReceivedReportID) error {
	return m.afterSale.ApproveNotReceivedReport(ctx, storeID, id)
}

func (m *Module) RejectNotReceivedReport(ctx context.Context, storeID ids.StoreID, id ids.NotReceivedReportID, reason string) error {
	return m.afterSale.RejectNotReceivedReport(ctx, storeID, id, reason)
}

func (m *Module) RefundSellerOrder(ctx context.Context, in RefundSellerOrderInput) (SellerRefund, error) {
	return m.afterSale.RefundSellerOrder(ctx, in)
}

func (m *Module) ReleaseOrderEvidence(ctx context.Context, orderID ids.OrderID) error {
	return m.afterSale.ReleaseOrderEvidence(ctx, orderID)
}

func (m *Module) WaiveRefund(ctx context.Context, actor adminaudit.Actor, refundID ids.RefundID, reason string) error {
	return m.fulfill.WaiveRefund(ctx, actor, refundID, reason)
}

func (m *Module) OnRefundWaiverVoided(ctx context.Context, e payment.RefundWaiverVoided) error {
	return m.fulfill.RestoreRefundBasis(ctx, e.RequestKey)
}

func RefundWaivable(requestKey string) bool {
	_, _, ok := model.ParseRefundBasis(requestKey)
	return ok
}

func (m *Module) OnBuyerDeleted(ctx context.Context, e buyer.BuyerDeleted) error {
	return m.purge.MarkBuyerDeleted(ctx, e.BuyerID, e.OccurredAt)
}

func (m *Module) OnBuyerErasable(ctx context.Context, e buyer.BuyerErasable) error {
	return m.purge.EnqueueErase(ctx, e.BuyerID)
}

func (m *Module) PurgePersonalData(ctx context.Context, after uuid.UUID) (*uuid.UUID, error) {
	return m.purge.PurgePage(ctx, ids.BuyerID{}, after)
}

func (m *Module) ClearedQuoteAcceptances(ctx context.Context, acceptanceIDs []ids.QuoteAcceptanceID) ([]ids.QuoteAcceptanceID, error) {
	return m.purge.ClearedQuoteAcceptances(ctx, acceptanceIDs)
}

func (m *Module) ReadEvidence(ctx context.Context, assetID ids.AssetID) (io.ReadCloser, string, error) {
	return m.media.ReadSecure(ctx, assetID)
}

func (m *Module) RespondOverdueAfterSales(ctx context.Context) error {
	return m.afterSale.RespondOverdue(ctx)
}

func (m *Module) LapseUnshippedReturns(ctx context.Context) error {
	return m.afterSale.LapseUnshippedReturns(ctx)
}

func (m *Module) ConfirmOverdueReturns(ctx context.Context) error {
	return m.afterSale.ConfirmOverdueReturns(ctx)
}

func (m *Module) OrderRefunds(ctx context.Context, orders []Order) (map[ids.OrderID][]OrderRefund, error) {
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

func (m *Module) AddWorkers(workers *river.Workers) {
	calendar.AddWorkers(workers, m.calendar)
	lifecycle.AddWorkers(workers, m.lifecycle)
	fulfillment.AddWorkers(workers, m.fulfill)
	aftersales.AddWorkers(workers, m.afterSale)
	purge.AddWorkers(workers, m.purge)
}

func (m *Module) PeriodicJobs() []*river.PeriodicJob {
	var jobs []*river.PeriodicJob
	jobs = append(jobs, calendar.PeriodicJobs()...)
	jobs = append(jobs, lifecycle.PeriodicJobs()...)
	jobs = append(jobs, m.fulfill.PeriodicJobs()...)
	jobs = append(jobs, aftersales.PeriodicJobs()...)
	jobs = append(jobs, purge.PeriodicJobs()...)
	return jobs
}
