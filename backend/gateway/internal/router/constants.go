package router

const (
	APIV1Path = "/api/v1"

	PublicPath = "/public"
	AppPath    = "/app"
	AdminPath  = "/admin"
)

const (
	ProductsPath            = "/products"
	HashtagsPath            = "/hashtags"
	OriginsSummaryPath      = "/origins/summary"
	SellerCitiesSummaryPath = "/seller-cities/summary"
	ProductID               = "/:id"
	ProductBrief            = "/:id/brief"
	ProductSkus             = "/:id/skus"
	ProductRelated          = "/:id/related"

	ProductsIDPath  = "/:id"
	ProductsBrief   = "/:id/brief"
	ProductsRating  = "/:id/rating"
	ProductsRelated = "/:id/related"

	ProductStatus = "/:id/status"

	CertificationVerify = "/certifications/verify"

	ProductCertificationApplications        = "/:id/certification_applications"
	ProductCertificationApplicationWithdraw = "/:id/certification_applications/:application_id/withdraw"
)

const (
	CategoriesPath         = "/categories"
	CategoriesTree         = "/tree"
	CategoryID             = "/:id"
	CategoryPathSeg        = "/:id/path"
	CategoryChildren       = "/:id/children"
	CategoryProducts       = "/:id/products"
	CategoryRestore        = "/:id/restore"
	ProductsBatchChangeCat = "/products/batch-change-category"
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
	CartsPath        = "/carts"
	CartsItems       = "/items"
	CartsItemQty     = "/items/:sku_id/quantity"
	CartsItemBySkuID = "/items/:sku_id"
	CartsMerge       = "/merge"
)

const (
	CheckoutPath     = "/checkout"
	CheckoutValidate = "/validate"
	CheckoutPreview  = "/preview"
	CheckoutConfirm  = "/confirm"
)

const (
	AdminProductsPath  = "/products"
	AdminProducts      = "/products"
	AdminProductDetail = "/products/:id"
	AdminProductStatus = "/products/:id/status"
	AdminProductCache  = "/products/cache"
)

const (
	AdminProductCertificationApplications      = "/product_certification_applications"
	AdminProductCertificationApplicationDetail = "/product_certification_applications/:id"
	AdminProductCertificationAuditLogs         = "/product_certification_applications/:id/audit_logs"
	AdminProductCertificationApprove           = "/product_certification_applications/:id/approve"
	AdminProductCertificationReject            = "/product_certification_applications/:id/reject"
	AdminProductCertificationRevoke            = "/product_certification_applications/:id/revoke"

	AdminProductCertificationReverify = "/product_certification_applications/:id/reverify"
)

const (
	SearchPath     = "/search"
	SearchProducts = "/products"
	SearchSuggest  = "/suggest"
)

const (
	SellersPath     = "/sellers"
	SellersIDPath   = "/sellers/:id"
	SellersStats    = "/sellers/:id/stats"
	SellersProducts = "/sellers/:id/products"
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
	BuyerInvoiceProfilesPath = "/buyers/me/invoice_profiles"
	BuyerInvoicesPath        = "/invoices"
	SellerInvoicesPath       = "/seller/invoices"
	AdminInvoicesPath        = "/invoices"

	InvoiceProfileID                 = "/:profile_id"
	InvoiceProfileDefault            = "/:profile_id/default"
	OrderInvoice                     = "/:order_no/invoice"
	OrderInvoiceComplaints           = "/:order_no/invoice_complaints"
	OrderInvoiceComplaintID          = "/:order_no/invoice_complaints/:complaint_id"
	OrderInvoiceComplaintRejections  = "/:order_no/invoice_complaints/:complaint_id/rejections"
	OrderInvoiceComplaintReopenings  = "/:order_no/invoice_complaints/:complaint_id/reopenings"
	OrderInvoiceComplaintWithdrawals = "/:order_no/invoice_complaints/:complaint_id/withdrawals"
	OrderInvoiceCorrections          = "/:order_no/invoice_corrections"
	OrderInvoiceCorrectionID         = "/:order_no/invoice_corrections/:correction_id"
	OrderInvoiceDocument             = "/:order_no/invoice_documents/:document_id"
	OrderInvoiceDocumentFile         = "/:order_no/invoice_documents/:document_id/file"
	BuyerInvoiceDocuments            = "/documents"
	BuyerInvoiceDocumentID           = "/documents/:document_id"
	BuyerInvoiceDocumentFile         = "/documents/:document_id/file"
	BuyerInvoiceDocumentResend       = "/documents/:document_id/notification_resends"
	SellerInvoiceComplaints          = "/complaints"
	SellerInvoiceComplaintID         = "/complaints/:complaint_id"
	SellerInvoiceComplaintResponses  = "/complaints/:complaint_id/responses"
	SellerInvoiceDocuments           = "/documents"
	SellerInvoiceDocumentID          = "/documents/:document_id"
	SellerInvoiceDocumentResend      = "/documents/:document_id/notification_resends"
	SellerInvoiceJobID               = "/jobs/:job_id"
	SellerInvoiceJobExternalIssues   = "/jobs/:job_id/external_issuances"
	SellerInvoiceOrderExternalIssues = "/orders/:order_no/external_issuances"
	SellerInvoiceOverview            = "/overview"
	SellerInvoiceProviderAccount     = "/provider_account"
	SellerInvoiceProviderActivate    = "/provider_account/activations"
	SellerInvoiceProviderCreds       = "/provider_account/credentials"
	SellerInvoiceProviderRotate      = "/provider_account/rotations"
	SellerInvoiceProviderVerify      = "/provider_account/verifications"
	SellerInvoiceReceiptAuth         = "/receipt_authorization"
	SellerInvoiceReceiptAuthConfirm  = "/receipt_authorization/confirmations"
	SellerReceivedInvoiceDocuments   = "/received_documents"
	SellerInvoiceAttestations        = "/self_issue_attestations"
	SellerInvoiceTaxProfile          = "/tax_profile"
	SellerInvoiceTaxProfileDraft     = "/tax_profile/draft"
	SellerInvoiceTaxExtensions       = "/tax_profile/extension_requests"
	SellerInvoiceTaxSubmissions      = "/tax_profile/submissions"
	AdminInvoiceAuditLogs            = "/audit_logs"
	AdminInvoiceComplaints           = "/complaints"
	AdminInvoiceComplaintID          = "/complaints/:complaint_id"
	AdminInvoiceComplaintActions     = "/complaints/:complaint_id/actions"
	AdminInvoiceDocuments            = "/documents"
	AdminInvoiceDocumentID           = "/documents/:document_id"
	AdminInvoiceDocumentResend       = "/documents/:document_id/notification_resends"

	AdminInvoiceDocumentResume    = "/documents/:document_id/manual_resolutions"
	AdminInvoiceIssuances         = "/issuances"
	AdminInvoiceJobs              = "/jobs"
	AdminInvoiceJobID             = "/jobs/:job_id"
	AdminInvoiceJobCancellations  = "/jobs/:job_id/cancellations"
	AdminInvoiceJobManualResults  = "/jobs/:job_id/manual_results"
	AdminInvoiceJobManualUnlocks  = "/jobs/:job_id/manual_unlocks"
	AdminInvoiceJobUnlockApproval = "/jobs/:job_id/manual_unlocks/:unlock_id/approvals"

	AdminInvoiceUnlockEvidenceContent = "/jobs/:job_id/manual_unlocks/:unlock_id/evidence/content"
	AdminInvoiceJobRetries            = "/jobs/:job_id/retries"
	AdminInvoiceOverview              = "/overview"
	AdminInvoiceProviderAccounts      = "/provider_accounts"
	AdminInvoiceProviderAccountID     = "/provider_accounts/:store_id"
	AdminInvoiceProviderCutovers      = "/provider_accounts/:store_id/cutovers"
	AdminInvoiceProviderDeactivate    = "/provider_accounts/:store_id/deactivations"
	AdminInvoiceProviderHealth        = "/provider_accounts/:store_id/health_checks"
	AdminInvoiceProviderReactivations = "/provider_accounts/:store_id/reactivations"
	AdminInvoiceProviderRevocations   = "/provider_accounts/:store_id/revocations"
	AdminInvoiceTaxReviews            = "/tax_reviews"
	AdminInvoiceTaxReviewID           = "/tax_reviews/:store_id"
	AdminInvoiceTaxDecisions          = "/tax_reviews/:store_id/decisions"
	AdminInvoiceTaxExtensions         = "/tax_reviews/:store_id/extensions"

	OrderInvoiceDocumentContent      = "/:order_no/invoice_documents/:document_id/file/content"
	SellerInvoiceDocumentFileContent = "/documents/:document_id/file/content"
	AdminInvoiceDocumentContent      = "/documents/:document_id/file/content"
	AdminInvoiceTaxDocumentContent   = "/tax_reviews/:store_id/documents/:document_id/content"
)

const (
	ShareURLPath = "/share_url"
)

const (
	CachesPath         = "/caches"
	CachesFlush        = "/flush"
	CachesFlushService = "/flush/:service"
)

const (
	ServiceProduct    = "product"
	ServiceOrder      = "order"
	ServiceAftersales = "aftersales"
	ServiceCart       = "cart"

	ServiceInvoice = "invoice"
)
