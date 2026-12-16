package router

const (
	APIV1Path = "/api/v1"

	PublicPath = "/public"
	AppPath    = "/app"
	AdminPath  = "/admin"
)

const (
	OrdersPath               = "/orders"
	OrderStatusCounts        = "/status_counts"
	OrderNo                  = "/:order_no"
	OrderCancellations       = "/:order_no/cancellations"
	OrderConfirmReceipt      = "/:order_no/confirm_receipt"
	OrderSellerCancellations = "/:order_no/seller_cancellations"
	OrderRetryGrant          = "/:order_no/retry_grant"
)

const (
	CheckoutPath     = "/checkout"
	CheckoutValidate = "/validate"
	CheckoutPreview  = "/preview"
	CheckoutConfirm  = "/confirm"
)

const (
	SellersIDPath = "/sellers/:id"
	SellersStats  = "/sellers/:id/stats"
)

const (
	BuyersPath = "/buyers/me"
)

const (
	AfterSalesPath                     = "/after_sales"
	AfterSalesCaseNo                   = "/:case_no"
	AfterSalesSupplement               = "/:case_no/supplement"
	AfterSalesCancel                   = "/:case_no/cancel"
	AfterSalesAppeal                   = "/:case_no/appeal"
	AfterSalesArbitration              = "/:case_no/arbitration"
	SellerAfterSalesPath               = "/seller/after_sales"
	SellerAfterSalesResolve            = "/:case_no/resolve"
	SellerAfterSalesConfirm            = "/:case_no/confirm_receipt"
	AdminAfterSalesPath                = "/after_sales"
	AdminAfterSalesAppeals             = "/appeals"
	AdminAfterSalesDecide              = "/:case_no/decide"
	AdminAfterSalesDetail              = "/:case_no"
	AdminAfterSalesForceConfirmReceipt = "/:case_no/force_confirm_receipt"
)

const (
	CachesPath         = "/caches"
	CachesFlush        = "/flush"
	CachesFlushService = "/flush/:service"
)

const (
	ServiceOrder      = "order"
	ServiceAftersales = "aftersales"
)
