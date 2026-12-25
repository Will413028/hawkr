package ordering

import (
	"context"
	"embed"
	"io"
	"io/fs"
	"log/slog"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/aftersales"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/calendar"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/checkout"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/fulfillment"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/lifecycle"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/purge"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/read"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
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
	SellerWorkspace          = model.SellerWorkspace
	ShipOrderInput           = fulfillment.ShipInput
	CancelOrderResult        = fulfillment.CancelResult
	CancelSellerOrderInput   = fulfillment.SellerCancelInput
	OrderRefund              = model.OrderRefund
	RefundState              = model.RefundState
	Carrier                  = model.Carrier
	ShipOrderResult          = fulfillment.ShipResult
	ConfirmReceiptResult     = fulfillment.ConfirmReceiptResult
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

var RevealReasons = model.RevealReasons

type Reader = read.Service

func NewReader(d *db.DB, now func() time.Time) *Reader {
	return read.New(read.Deps{DB: d, Now: now})
}

type (
	CalendarLoader = calendar.Loader
	Cart           = checkout.Cart
	Media          = aftersales.Media
)

type Buyers interface {
	checkout.Buyers
	purge.Buyers
}

type Stores interface {
	checkout.Stores
	aftersales.Stores
}

type Payments interface {
	lifecycle.Payments
	fulfillment.Payments
	purge.Payments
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
	Media     Media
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
	afterSale *aftersales.Service
	purge     *purge.Service
	media     Media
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
	if d.Media == nil {
		panic("ordering: missing dependency Media")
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
	m := &Module{
		media: d.Media,
		afterSale: aftersales.New(aftersales.Deps{
			DB:        d.DB,
			Calendar:  d.Calendar,
			Events:    d.Events,
			Jobs:      d.Jobs,
			Media:     d.Media,
			Stores:    d.Stores,
			Workspace: d.Workspace,
			Normalize: NormalizeRecipient,
			NewID:     d.NewID,
			Now:       d.Now,
			Logger:    d.Logger,
		}),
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
	m.purge = purge.New(purge.Deps{
		DB:       d.DB,
		Events:   d.Events,
		Jobs:     d.Jobs,
		Payments: d.Payments,
		Refunds:  m.fulfill,
		Evidence: m.afterSale,
		Buyers:   d.Buyers,
		Stores:   d.Stores,
		Now:      d.Now,
		Logger:   d.Logger,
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

func (m *Module) CreatePayment(ctx context.Context, buyerID int64, orderNos []string) (payment.Payment, error) {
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

func (m *Module) CancelStorePendingOrders(ctx context.Context, storeID int64, suspensionEventID uuid.UUID) error {
	return m.lifecycle.CancelStorePendingOrders(ctx, storeID, suspensionEventID)
}

func (m *Module) ListPaidStoreOrderIDs(ctx context.Context, storeID int64, after uuid.UUID, limit int) ([]uuid.UUID, error) {
	return m.fulfill.ListPaidStoreOrderIDs(ctx, storeID, after, limit)
}

func (m *Module) CancelTerminatedStoreOrder(ctx context.Context, storeID int64, orderID uuid.UUID) error {
	return m.fulfill.CancelTerminatedStoreOrder(ctx, storeID, orderID)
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

func (m *Module) CreateReturnRequest(ctx context.Context, in CreateReturnRequestInput) (uuid.UUID, error) {
	return m.afterSale.CreateReturnRequest(ctx, in)
}

func (m *Module) ReportNotReceived(ctx context.Context, in ReportNotReceivedInput) (uuid.UUID, error) {
	return m.afterSale.ReportNotReceived(ctx, in)
}

func (m *Module) WithdrawAfterSale(ctx context.Context, buyerID int64, id uuid.UUID) error {
	return m.afterSale.WithdrawAfterSale(ctx, buyerID, id)
}

func (m *Module) ShipReturn(ctx context.Context, in ShipReturnInput) error {
	return m.afterSale.ShipReturn(ctx, in)
}

func (m *Module) ApproveReturnRequest(ctx context.Context, in ApproveReturnRequestInput) error {
	return m.afterSale.ApproveReturnRequest(ctx, in)
}

func (m *Module) RejectReturnRequest(ctx context.Context, storeID int64, id uuid.UUID, reason string) error {
	return m.afterSale.RejectReturnRequest(ctx, storeID, id, reason)
}

func (m *Module) RefundReturnWithoutShipping(ctx context.Context, storeID int64, id uuid.UUID) error {
	return m.afterSale.RefundReturnWithoutShipping(ctx, storeID, id)
}

func (m *Module) ConfirmReturnReceipt(ctx context.Context, in ConfirmReturnReceiptInput) error {
	return m.afterSale.ConfirmReturnReceipt(ctx, in)
}

func (m *Module) ExtendReturnConfirmation(ctx context.Context, storeID int64, id uuid.UUID) error {
	return m.afterSale.ExtendReturnConfirmation(ctx, storeID, id)
}

func (m *Module) ApproveNotReceivedReport(ctx context.Context, storeID int64, id uuid.UUID) error {
	return m.afterSale.ApproveNotReceivedReport(ctx, storeID, id)
}

func (m *Module) RejectNotReceivedReport(ctx context.Context, storeID int64, id uuid.UUID, reason string) error {
	return m.afterSale.RejectNotReceivedReport(ctx, storeID, id, reason)
}

func (m *Module) RefundSellerOrder(ctx context.Context, in RefundSellerOrderInput) (SellerRefund, error) {
	return m.afterSale.RefundSellerOrder(ctx, in)
}

func (m *Module) ReleaseOrderEvidence(ctx context.Context, orderID uuid.UUID) error {
	return m.afterSale.ReleaseOrderEvidence(ctx, orderID)
}

func (m *Module) WaiveRefund(ctx context.Context, actor adminaudit.Actor, refundID uuid.UUID, reason string) error {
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

func (m *Module) ListSellerOrders(ctx context.Context, storeID int64, f SellerOrderFilter, after *OrderCursor, size int32) (OrderPage, error) {
	page, err := m.Reader.ListSellerOrders(ctx, storeID, f, after, size)
	if err != nil {
		return OrderPage{}, err
	}
	orders := make([]*Order, len(page.Orders))
	for i := range page.Orders {
		orders[i] = &page.Orders[i]
	}
	if _, err := m.purge.HideDeletedBuyers(ctx, orders...); err != nil {
		return OrderPage{}, err
	}
	return page, nil
}

func (m *Module) SellerOrderView(ctx context.Context, storeID int64, orderNo string) (OrderDetail, error) {
	d, err := m.Reader.SellerOrderView(ctx, storeID, orderNo)
	if err != nil {
		return OrderDetail{}, err
	}
	if _, err := m.purge.HideDeletedBuyers(ctx, &d.Order); err != nil {
		return OrderDetail{}, err
	}
	return d, nil
}

func (m *Module) StoreOrder(ctx context.Context, storeID int64, orderNo string) (Order, error) {
	o, err := m.Reader.StoreOrder(ctx, storeID, orderNo)
	if err != nil {
		return Order{}, err
	}
	if _, err := m.purge.HideDeletedBuyers(ctx, &o); err != nil {
		return Order{}, err
	}
	return o, nil
}

func (m *Module) StoreAfterSales(ctx context.Context, storeID int64, openOnly bool, after *OrderCursor, size int32) (AfterSalePage, error) {
	page, err := m.Reader.StoreAfterSales(ctx, storeID, openOnly, after, size)
	if err != nil {
		return AfterSalePage{}, err
	}
	orders := make([]*Order, len(page.Items))
	for i := range page.Items {
		orders[i] = &page.Items[i].Order
	}
	if _, err := m.purge.HideDeletedBuyers(ctx, orders...); err != nil {
		return AfterSalePage{}, err
	}
	return page, nil
}

func (m *Module) StoreAfterSale(ctx context.Context, storeID int64, id uuid.UUID) (AfterSaleView, error) {
	v, err := m.Reader.StoreAfterSale(ctx, storeID, id)
	if err != nil {
		return AfterSaleView{}, err
	}
	if _, err := m.purge.HideDeletedBuyers(ctx, &v.Order); err != nil {
		return AfterSaleView{}, err
	}
	return v, nil
}

func (m *Module) StoreEvidenceHidden(ctx context.Context, evidenceID uuid.UUID) (bool, error) {
	orderID, err := m.EvidenceOrder(ctx, evidenceID)
	if err != nil {
		return false, err
	}
	hidden, err := m.purge.HideDeletedBuyers(ctx, &Order{ID: orderID})
	return hidden[orderID], err
}

func (m *Module) PurgePersonalData(ctx context.Context, after uuid.UUID) (*uuid.UUID, error) {
	return m.purge.PurgePage(ctx, 0, after)
}

func (m *Module) ClearedQuoteAcceptances(ctx context.Context, acceptanceIDs []uuid.UUID) ([]uuid.UUID, error) {
	return m.purge.ClearedQuoteAcceptances(ctx, acceptanceIDs)
}

func (m *Module) ReadEvidence(ctx context.Context, assetID uuid.UUID) (io.ReadCloser, string, error) {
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

func (m *Module) OrderRefunds(ctx context.Context, orders []Order) (map[uuid.UUID][]OrderRefund, error) {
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
