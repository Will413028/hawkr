package adminperm

import "slices"

type Permission string

type Role string

const RoleOwner Role = "OWNER"

func Roles() []Role { return []Role{RoleOwner} }

const (
	BizcalendarHolidayCalendarsImport      Permission = "bizcalendar.holiday_calendars.import"
	BizcalendarHolidayCalendarsPreview     Permission = "bizcalendar.holiday_calendars.preview"
	BizcalendarHolidayCalendarCoveragesGet Permission = "bizcalendar.holiday_calendar_coverages.get"
	BuyerBuyerStatsGet                     Permission = "buyer.buyer_stats.get"
	CatalogProductsList                    Permission = "catalog.products.list"
	CatalogProductsGet                     Permission = "catalog.products.get"
	CatalogProductStatsGet                 Permission = "catalog.product_stats.get"
	CatalogEvidenceSnapshotsGet            Permission = "catalog.evidence_snapshots.get"
	CatalogCollectionsList                 Permission = "catalog.collections.list"
	CatalogCollectionsGet                  Permission = "catalog.collections.get"
	CatalogCollectionsCreate               Permission = "catalog.collections.create"
	CatalogCollectionsUpdate               Permission = "catalog.collections.update"
	CatalogCollectionsDelete               Permission = "catalog.collections.delete"
	DiscoveryHomeLayoutGet                 Permission = "discovery.home_layout.get"
	DiscoveryHomeLayoutReplace             Permission = "discovery.home_layout.replace"
	ContentBannersList                     Permission = "content.banners.list"
	ContentBannersGet                      Permission = "content.banners.get"
	ContentBannersCreate                   Permission = "content.banners.create"
	ContentBannersUpdate                   Permission = "content.banners.update"
	ContentBannersDelete                   Permission = "content.banners.delete"
	ContentAppVersionGatesList             Permission = "content.app_version_gates.list"
	ContentAppVersionGatesCreate           Permission = "content.app_version_gates.create"
	ContentAppVersionGatesUpdate           Permission = "content.app_version_gates.update"
	CouponCampaignsList                    Permission = "coupon.campaigns.list"
	CouponCampaignsGet                     Permission = "coupon.campaigns.get"
	CouponCampaignsCreate                  Permission = "coupon.campaigns.create"
	CouponCampaignsPublish                 Permission = "coupon.campaigns.publish"
	CouponCampaignsEnd                     Permission = "coupon.campaigns.end"
	CouponVouchersList                     Permission = "coupon.vouchers.list"
	CouponVouchersGrant                    Permission = "coupon.vouchers.grant"
	CouponVouchersVoid                     Permission = "coupon.vouchers.void"
	CouponSellerQuotasGet                  Permission = "coupon.seller_quotas.get"
	CouponSellerQuotasUpdate               Permission = "coupon.seller_quotas.update"
	DelegationSessionsCreate               Permission = "delegation.sessions.create"
	DelegationSessionsPreflight            Permission = "delegation.sessions.preflight"
	DelegationSessionsList                 Permission = "delegation.sessions.list"
	DelegationSessionsGet                  Permission = "delegation.sessions.get"
	DelegationSessionsRevoke               Permission = "delegation.sessions.revoke"
	DelegationAuditLogsList                Permission = "delegation.audit_logs.list"
	DelegationCapabilitiesList             Permission = "delegation.capabilities.list"
	DelegationAuthorizationsList           Permission = "delegation.authorizations.list"
	DelegationAuthorizationsGet            Permission = "delegation.authorizations.get"
	DelegationAuthorizationsCreate         Permission = "delegation.authorizations.create"
	DelegationAuthorizationsUpdate         Permission = "delegation.authorizations.update"
	DelegationAuthorizationsRevoke         Permission = "delegation.authorizations.revoke"
	DelegationAuthorizationHistoryList     Permission = "delegation.authorization_history.list"
	DelegationOrdersFulfill                Permission = "delegation.orders.fulfill"
	DelegationOrdersRefund                 Permission = "delegation.orders.refund"
	IdentityAccountsList                   Permission = "identity.accounts.list"
	IdentityAccountsGet                    Permission = "identity.accounts.get"
	IdentityAccountsDelete                 Permission = "identity.accounts.delete"
	IdentityAccountReferencesBatchGet      Permission = "identity.account_references.batch_get"
	IdentityAdminsBatchGet                 Permission = "identity.admins.batch_get"
	IdentityAccountEmailsReveal            Permission = "identity.account_emails.reveal"
	ImageaiAiStylesList                    Permission = "imageai.ai_styles.list"
	ImageaiAiStylesCreate                  Permission = "imageai.ai_styles.create"
	ImageaiAiStylesUpdate                  Permission = "imageai.ai_styles.update"
	ImageaiAiStylesDelete                  Permission = "imageai.ai_styles.delete"
	ImageaiAiStylesSetDefault              Permission = "imageai.ai_styles.set_default"
	ImageaiAiQuotasGet                     Permission = "imageai.ai_quotas.get"
	ImageaiAiQuotasUpdate                  Permission = "imageai.ai_quotas.update"
	ImageaiAiQuotasDelete                  Permission = "imageai.ai_quotas.delete"
	ModerationCasesList                    Permission = "moderation.cases.list"
	ModerationCasesGet                     Permission = "moderation.cases.get"
	ModerationCaseReportsList              Permission = "moderation.case_reports.list"
	ModerationCasesDecide                  Permission = "moderation.cases.decide"
	ModerationCasesChangeSeverity          Permission = "moderation.cases.change_severity"
	ModerationReportsMark                  Permission = "moderation.reports.mark"
	ModerationReportsList                  Permission = "moderation.reports.list"
	ModerationEnforcedBuyersList           Permission = "moderation.enforced_buyers.list"
	ModerationReportEvidenceGet            Permission = "moderation.report_evidence.get"
	ModerationEvidenceSnapshotImagesGet    Permission = "moderation.evidence_snapshot_images.get"
	ModerationCaseNotesCreate              Permission = "moderation.case_notes.create"
	ModerationCaseNotesList                Permission = "moderation.case_notes.list"
	ModerationCaseInquiriesCreate          Permission = "moderation.case_inquiries.create"
	ModerationCaseInquiriesList            Permission = "moderation.case_inquiries.list"
	ModerationCaseInquiriesRecordReply     Permission = "moderation.case_inquiries.record_reply"
	ModerationCaseInquiriesWithdraw        Permission = "moderation.case_inquiries.withdraw"
	ModerationCaseInquiryEvidenceGet       Permission = "moderation.case_inquiry_evidence.get"
	NotificationAnnouncementsList          Permission = "notification.announcements.list"
	NotificationAnnouncementsCreate        Permission = "notification.announcements.create"
	NotificationDeliveriesResend           Permission = "notification.deliveries.resend"
	NotificationUnreachedNotificationsList Permission = "notification.unreached_notifications.list"
	OrderingOrdersList                     Permission = "ordering.orders.list"
	OrderingOrdersGet                      Permission = "ordering.orders.get"
	OrderingRecipientContactsReveal        Permission = "ordering.recipient_contacts.reveal"
	OrderingReturnDetailsReveal            Permission = "ordering.return_details.reveal"
	OrderingRefundsWaive                   Permission = "ordering.refunds.waive"
	PaymentAccountsGet                     Permission = "payment.accounts.get"
	PaymentAccountsRefresh                 Permission = "payment.accounts.refresh"
	PaymentAccountsRetryCreate             Permission = "payment.accounts.retry_create"
	PaymentAccountsRetryPurge              Permission = "payment.accounts.retry_purge"
	PaymentAccountsDeleteMapping           Permission = "payment.accounts.delete_mapping"
	PaymentPaymentsList                    Permission = "payment.payments.list"
	PaymentMovementsList                   Permission = "payment.movements.list"
	PaymentSettlementsList                 Permission = "payment.settlements.list"
	PaymentSettlementsRetry                Permission = "payment.settlements.retry"
	PaymentSettlementsRecordExternal       Permission = "payment.settlements.record_external"
	PaymentRefundsList                     Permission = "payment.refunds.list"
	PaymentAnomaliesResolve                Permission = "payment.anomalies.resolve"
	PaymentRefundsRetry                    Permission = "payment.refunds.retry"
	PaymentRefundsRecordExternal           Permission = "payment.refunds.record_external"
	PaymentRefundsRecordRecovery           Permission = "payment.refunds.record_recovery"
	PaymentRefundDuplicatesList            Permission = "payment.refund_duplicates.list"
	PaymentRefundDuplicatesResolve         Permission = "payment.refund_duplicates.resolve"
	PaymentDisputesList                    Permission = "payment.disputes.list"
	PaymentDisputesAssign                  Permission = "payment.disputes.assign"
	PaymentDisputesSetAbsorbed             Permission = "payment.disputes.set_absorbed"
	ReviewQueueItemsList                   Permission = "reviewqueue.items.list"
	SellerStoresList                       Permission = "seller.stores.list"
	SellerStoresGet                        Permission = "seller.stores.get"
	SellerStoresBatchGet                   Permission = "seller.stores.batch_get"
	SellerStoreContactsReveal              Permission = "seller.store_contacts.reveal"
	SellerStoreStatsGet                    Permission = "seller.store_stats.get"
	SellerStoreOnboardingGet               Permission = "seller.store_onboarding.get"
	SellerKYCApplicationsList              Permission = "seller.kyc_applications.list"
	SellerKYCApplicationsGet               Permission = "seller.kyc_applications.get"
	SellerKYCApplicationsApprove           Permission = "seller.kyc_applications.approve"
	SellerKYCApplicationsReject            Permission = "seller.kyc_applications.reject"
	SellerKYCApplicationsRequery           Permission = "seller.kyc_applications.requery_registration"
	SellerKYCDocumentAccessesList          Permission = "seller.kyc_document_accesses.list"
	SellerKYCDocumentsGet                  Permission = "seller.kyc_documents.get"
	ModerationAuthorityOrdersCreate        Permission = "moderation.authority_orders.create"
	ModerationAuthorityOrdersList          Permission = "moderation.authority_orders.list"
	ModerationAuthorityOrdersGet           Permission = "moderation.authority_orders.get"
	ModerationAuthorityOrdersComplete      Permission = "moderation.authority_orders.complete"
	ModerationAuthorityOrdersExtendHold    Permission = "moderation.authority_orders.extend_hold"
	ModerationAuthorityOrdersRecordNotice  Permission = "moderation.authority_orders.record_target_notice"
	ModerationAuthorityOrdersRevoke        Permission = "moderation.authority_orders.revoke"
	ModerationViolationsList               Permission = "moderation.violations.list"
	ModerationViolationsGet                Permission = "moderation.violations.get"
	ModerationMeasuresList                 Permission = "moderation.measures.list"
	ModerationMeasuresGet                  Permission = "moderation.measures.get"
	ModerationMeasuresCreate               Permission = "moderation.measures.create"
	ModerationMeasuresUpdate               Permission = "moderation.measures.update"
	ModerationMeasuresEnd                  Permission = "moderation.measures.end"
	ModerationMeasuresRevoke               Permission = "moderation.measures.revoke"
	ModerationMeasuresScheduleReview       Permission = "moderation.measures.schedule_review"
	ModerationMeasuresReviewLinkedAccount  Permission = "moderation.measures.review_linked_account"
	ModerationMeasuresDecideAppeal         Permission = "moderation.measures.decide_appeal"
	ModerationMeasuresDecideRemediation    Permission = "moderation.measures.decide_remediation"
	ModerationMatchReviewsGet              Permission = "moderation.match_reviews.get"
	ModerationMatchReviewsResolve          Permission = "moderation.match_reviews.resolve"
	ModerationMeasureNotesCreate           Permission = "moderation.measure_notes.create"
	ModerationMeasureNotesList             Permission = "moderation.measure_notes.list"
	ModerationMeasureRequestEvidenceGet    Permission = "moderation.measure_request_evidence.get"
	SellerProspectsList                    Permission = "seller.prospects.list"
	SellerProspectsGet                     Permission = "seller.prospects.get"
	SellerProspectsCreate                  Permission = "seller.prospects.create"
	SellerProspectsPreview                 Permission = "seller.prospects.preview"
	SellerProspectsUpdate                  Permission = "seller.prospects.update"
	SellerProspectsArchive                 Permission = "seller.prospects.archive"
	SellerProspectsRestore                 Permission = "seller.prospects.restore"
	SellerProspectsMerge                   Permission = "seller.prospects.merge"
	SellerProspectsConvert                 Permission = "seller.prospects.convert"
	SellerProspectDuplicatesList           Permission = "seller.prospect_duplicates.list"
	SellerProspectTaxIDMatchesList         Permission = "seller.prospect_tax_id_matches.list"
	SellerProspectDistinctPairsCreate      Permission = "seller.prospect_distinct_pairs.create"
	SocialPostsList                        Permission = "social.posts.list"
)

func Catalog() []Permission {
	return []Permission{
		BizcalendarHolidayCalendarsImport, BizcalendarHolidayCalendarsPreview, BizcalendarHolidayCalendarCoveragesGet,
		BuyerBuyerStatsGet,
		CatalogProductsList, CatalogProductsGet, CatalogProductStatsGet, CatalogEvidenceSnapshotsGet,
		CatalogCollectionsList, CatalogCollectionsGet, CatalogCollectionsCreate, CatalogCollectionsUpdate, CatalogCollectionsDelete,
		DiscoveryHomeLayoutGet, DiscoveryHomeLayoutReplace,
		ContentBannersList, ContentBannersGet, ContentBannersCreate, ContentBannersUpdate, ContentBannersDelete,
		ContentAppVersionGatesList, ContentAppVersionGatesCreate, ContentAppVersionGatesUpdate,
		CouponCampaignsList, CouponCampaignsGet, CouponCampaignsCreate, CouponCampaignsPublish, CouponCampaignsEnd,
		CouponVouchersList, CouponVouchersGrant, CouponVouchersVoid, CouponSellerQuotasGet, CouponSellerQuotasUpdate,
		DelegationSessionsCreate, DelegationSessionsPreflight, DelegationSessionsList, DelegationSessionsGet, DelegationSessionsRevoke, DelegationAuditLogsList, DelegationCapabilitiesList, DelegationAuthorizationsList, DelegationAuthorizationsGet, DelegationAuthorizationsCreate, DelegationAuthorizationsUpdate, DelegationAuthorizationsRevoke, DelegationAuthorizationHistoryList, DelegationOrdersFulfill, DelegationOrdersRefund,
		IdentityAccountsList, IdentityAccountsGet, IdentityAccountsDelete, IdentityAccountEmailsReveal, IdentityAdminsBatchGet, IdentityAccountReferencesBatchGet,
		ImageaiAiStylesList, ImageaiAiStylesCreate, ImageaiAiStylesUpdate, ImageaiAiStylesDelete, ImageaiAiStylesSetDefault,
		ImageaiAiQuotasGet, ImageaiAiQuotasUpdate, ImageaiAiQuotasDelete,
		ModerationCasesList, ModerationCasesGet, ModerationCasesDecide,
		ModerationCasesChangeSeverity, ModerationCaseReportsList, ModerationReportsMark, ModerationReportsList, ModerationEnforcedBuyersList, ModerationReportEvidenceGet, ModerationEvidenceSnapshotImagesGet, ModerationCaseNotesCreate, ModerationCaseNotesList,
		ModerationCaseInquiriesCreate, ModerationCaseInquiriesList, ModerationCaseInquiriesRecordReply, ModerationCaseInquiriesWithdraw, ModerationCaseInquiryEvidenceGet,
		NotificationAnnouncementsList, NotificationAnnouncementsCreate, NotificationDeliveriesResend, NotificationUnreachedNotificationsList,
		OrderingOrdersList, OrderingOrdersGet, OrderingRecipientContactsReveal, OrderingReturnDetailsReveal, OrderingRefundsWaive,
		PaymentAccountsGet, PaymentAccountsRefresh, PaymentAccountsRetryCreate, PaymentAccountsRetryPurge, PaymentAccountsDeleteMapping,
		PaymentPaymentsList, PaymentMovementsList, PaymentSettlementsList, PaymentSettlementsRetry, PaymentSettlementsRecordExternal, PaymentRefundsList, PaymentAnomaliesResolve, PaymentRefundsRetry, PaymentRefundsRecordExternal, PaymentRefundsRecordRecovery, PaymentRefundDuplicatesList, PaymentRefundDuplicatesResolve, PaymentDisputesList, PaymentDisputesAssign, PaymentDisputesSetAbsorbed,
		ReviewQueueItemsList,
		SellerStoresList, SellerStoresGet, SellerStoresBatchGet, SellerStoreContactsReveal,
		SellerStoreStatsGet, SellerStoreOnboardingGet,
		SellerKYCApplicationsList, SellerKYCApplicationsGet, SellerKYCApplicationsApprove, SellerKYCApplicationsReject,
		SellerKYCApplicationsRequery,
		SellerKYCDocumentAccessesList, SellerKYCDocumentsGet,

		ModerationAuthorityOrdersCreate, ModerationAuthorityOrdersList, ModerationAuthorityOrdersGet, ModerationAuthorityOrdersComplete, ModerationAuthorityOrdersExtendHold,
		ModerationAuthorityOrdersRecordNotice, ModerationAuthorityOrdersRevoke,
		ModerationViolationsList, ModerationViolationsGet,
		ModerationMeasuresList, ModerationMeasuresGet, ModerationMeasuresCreate, ModerationMeasuresUpdate, ModerationMeasuresEnd, ModerationMeasuresRevoke,
		ModerationMeasuresScheduleReview, ModerationMeasuresReviewLinkedAccount, ModerationMeasuresDecideAppeal, ModerationMeasuresDecideRemediation, ModerationMeasureNotesCreate, ModerationMeasureNotesList,
		ModerationMatchReviewsGet, ModerationMatchReviewsResolve,
		ModerationMeasureRequestEvidenceGet,
		SellerProspectsList, SellerProspectsGet, SellerProspectsCreate, SellerProspectsPreview, SellerProspectsUpdate,
		SellerProspectsArchive, SellerProspectsRestore, SellerProspectsMerge, SellerProspectsConvert,
		SellerProspectDuplicatesList, SellerProspectTaxIDMatchesList, SellerProspectDistinctPairsCreate,
		SocialPostsList,
	}
}

func InCatalog(p Permission) bool { return slices.Contains(Catalog(), p) }

func Allows(roles []Role, p Permission) bool {
	if !InCatalog(p) {
		return false
	}
	for _, r := range roles {
		if r == RoleOwner {
			return true
		}
	}
	return false
}
