package adminauth

import (
	"context"
	"log/slog"
	"maps"
	"slices"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/bizcalendar/v1/bizcalendarv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/buyer/v1/buyerv1connect"
	catalogv1connect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/catalog/v1/catalogv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/content/v1/contentv1connect"
	couponv1connect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/coupon/v1/couponv1connect"
	delegationv1connect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/delegation/v1/delegationv1connect"
	discoveryv1connect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/discovery/v1/discoveryv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/identity/v1/identityv1connect"
	imageaiv1connect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/imageai/v1/imageaiv1connect"
	moderationv1connect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/moderation/v1/moderationv1connect"
	notificationv1connect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/notification/v1/notificationv1connect"
	orderingv1connect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/ordering/v1/orderingv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/payment/v1/paymentv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/reviewqueue/v1/reviewqueuev1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/seller/v1/sellerv1connect"
	socialv1connect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/social/v1/socialv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/platform/adminperm"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/required"
)

type auditMode string

const (
	auditAudited  auditMode = "audited"
	auditReadOnly auditMode = "readOnly"
	auditPending  auditMode = "auditPending"
)

type declaration struct {
	permission   adminperm.Permission
	exemptReason string
	audit        auditMode
}

func requires(p adminperm.Permission, audit auditMode) declaration {
	return declaration{permission: p, audit: audit}
}

func exempt(reason string, audit auditMode) declaration {
	return declaration{exemptReason: reason, audit: audit}
}

const sessionReason = "回答「我是誰」與登出，對任何已通過驗證的管理員都允許，不屬於任何權限"

var declarations = map[string]declaration{
	bizcalendarv1connect.BizCalendarAdminServiceImportHolidayCalendarProcedure:      requires(adminperm.BizcalendarHolidayCalendarsImport, auditAudited),
	bizcalendarv1connect.BizCalendarAdminServicePreviewHolidayCalendarProcedure:     requires(adminperm.BizcalendarHolidayCalendarsPreview, auditReadOnly),
	bizcalendarv1connect.BizCalendarAdminServiceGetHolidayCalendarCoverageProcedure: requires(adminperm.BizcalendarHolidayCalendarCoveragesGet, auditReadOnly),

	buyerv1connect.BuyerAdminServiceGetBuyerStatsProcedure: requires(adminperm.BuyerBuyerStatsGet, auditReadOnly),

	catalogv1connect.CatalogAdminServiceListProductsProcedure:          requires(adminperm.CatalogProductsList, auditReadOnly),
	catalogv1connect.CatalogAdminServiceGetProductProcedure:            requires(adminperm.CatalogProductsGet, auditReadOnly),
	catalogv1connect.CatalogAdminServiceGetProductStatsProcedure:       requires(adminperm.CatalogProductStatsGet, auditReadOnly),
	catalogv1connect.CatalogAdminServiceGetEvidenceSnapshotProcedure:   requires(adminperm.CatalogEvidenceSnapshotsGet, auditReadOnly),
	catalogv1connect.CatalogAdminServiceListCollectionsProcedure:       requires(adminperm.CatalogCollectionsList, auditReadOnly),
	catalogv1connect.CatalogAdminServiceGetCollectionProcedure:         requires(adminperm.CatalogCollectionsGet, auditReadOnly),
	catalogv1connect.CatalogAdminServiceCreateCollectionProcedure:      requires(adminperm.CatalogCollectionsCreate, auditAudited),
	catalogv1connect.CatalogAdminServiceUpdateCollectionProcedure:      requires(adminperm.CatalogCollectionsUpdate, auditAudited),
	catalogv1connect.CatalogAdminServiceDeleteCollectionProcedure:      requires(adminperm.CatalogCollectionsDelete, auditAudited),
	discoveryv1connect.DiscoveryAdminServiceGetHomeLayoutProcedure:     requires(adminperm.DiscoveryHomeLayoutGet, auditReadOnly),
	discoveryv1connect.DiscoveryAdminServiceReplaceHomeLayoutProcedure: requires(adminperm.DiscoveryHomeLayoutReplace, auditAudited),

	contentv1connect.ContentAdminServiceListBannersProcedure:          requires(adminperm.ContentBannersList, auditReadOnly),
	contentv1connect.ContentAdminServiceGetBannerProcedure:            requires(adminperm.ContentBannersGet, auditReadOnly),
	contentv1connect.ContentAdminServiceCreateBannerProcedure:         requires(adminperm.ContentBannersCreate, auditPending),
	contentv1connect.ContentAdminServiceUpdateBannerProcedure:         requires(adminperm.ContentBannersUpdate, auditPending),
	contentv1connect.ContentAdminServiceDeleteBannerProcedure:         requires(adminperm.ContentBannersDelete, auditPending),
	contentv1connect.ContentAdminServiceListAppVersionGatesProcedure:  requires(adminperm.ContentAppVersionGatesList, auditReadOnly),
	contentv1connect.ContentAdminServiceCreateAppVersionGateProcedure: requires(adminperm.ContentAppVersionGatesCreate, auditPending),
	contentv1connect.ContentAdminServiceUpdateAppVersionGateProcedure: requires(adminperm.ContentAppVersionGatesUpdate, auditPending),

	couponv1connect.CouponAdminServiceCreateCampaignProcedure:    requires(adminperm.CouponCampaignsCreate, auditAudited),
	couponv1connect.CouponAdminServicePublishCampaignProcedure:   requires(adminperm.CouponCampaignsPublish, auditAudited),
	couponv1connect.CouponAdminServiceEndCampaignProcedure:       requires(adminperm.CouponCampaignsEnd, auditAudited),
	couponv1connect.CouponAdminServiceGrantVouchersProcedure:     requires(adminperm.CouponVouchersGrant, auditAudited),
	couponv1connect.CouponAdminServiceVoidVoucherProcedure:       requires(adminperm.CouponVouchersVoid, auditAudited),
	couponv1connect.CouponAdminServiceSetSellerQuotaProcedure:    requires(adminperm.CouponSellerQuotasUpdate, auditAudited),
	couponv1connect.CouponAdminServiceGetSellerQuotaProcedure:    requires(adminperm.CouponSellerQuotasGet, auditReadOnly),
	couponv1connect.CouponAdminServiceListCampaignsProcedure:     requires(adminperm.CouponCampaignsList, auditReadOnly),
	couponv1connect.CouponAdminServiceGetCampaignProcedure:       requires(adminperm.CouponCampaignsGet, auditReadOnly),
	couponv1connect.CouponAdminServiceListBuyerVouchersProcedure: requires(adminperm.CouponVouchersList, auditReadOnly),

	imageaiv1connect.ImageAiAdminServiceListAiStylesForAdminProcedure: requires(adminperm.ImageaiAiStylesList, auditReadOnly),
	imageaiv1connect.ImageAiAdminServiceCreateAiStyleProcedure:        requires(adminperm.ImageaiAiStylesCreate, auditAudited),
	imageaiv1connect.ImageAiAdminServiceUpdateAiStyleProcedure:        requires(adminperm.ImageaiAiStylesUpdate, auditAudited),
	imageaiv1connect.ImageAiAdminServiceSetDefaultAiStyleProcedure:    requires(adminperm.ImageaiAiStylesSetDefault, auditAudited),
	imageaiv1connect.ImageAiAdminServiceDeleteAiStyleProcedure:        requires(adminperm.ImageaiAiStylesDelete, auditAudited),
	imageaiv1connect.ImageAiAdminServiceGetAiQuotaProcedure:           requires(adminperm.ImageaiAiQuotasGet, auditReadOnly),
	imageaiv1connect.ImageAiAdminServiceUpdateAiQuotaProcedure:        requires(adminperm.ImageaiAiQuotasUpdate, auditAudited),
	imageaiv1connect.ImageAiAdminServiceDeleteAiQuotaProcedure:        requires(adminperm.ImageaiAiQuotasDelete, auditAudited),

	moderationv1connect.ModerationAdminServiceListCasesProcedure:              requires(adminperm.ModerationCasesList, auditReadOnly),
	moderationv1connect.ModerationAdminServiceGetCaseProcedure:                requires(adminperm.ModerationCasesGet, auditReadOnly),
	moderationv1connect.ModerationAdminServiceListCaseReportsProcedure:        requires(adminperm.ModerationCaseReportsList, auditReadOnly),
	moderationv1connect.ModerationAdminServiceListReportsProcedure:            requires(adminperm.ModerationReportsList, auditReadOnly),
	moderationv1connect.ModerationAdminServiceListEnforcedBuyersProcedure:     requires(adminperm.ModerationEnforcedBuyersList, auditReadOnly),
	moderationv1connect.ModerationAdminServiceDecideCaseProcedure:             requires(adminperm.ModerationCasesDecide, auditAudited),
	moderationv1connect.ModerationAdminServiceMarkReportProcedure:             requires(adminperm.ModerationReportsMark, auditAudited),
	moderationv1connect.ModerationAdminServiceChangeCaseSeverityProcedure:     requires(adminperm.ModerationCasesChangeSeverity, auditAudited),
	moderationv1connect.ModerationAdminServiceCreateCaseNoteProcedure:         requires(adminperm.ModerationCaseNotesCreate, auditAudited),
	moderationv1connect.ModerationAdminServiceListCaseNotesProcedure:          requires(adminperm.ModerationCaseNotesList, auditReadOnly),
	moderationv1connect.ModerationAdminServiceCreateCaseInquiryProcedure:      requires(adminperm.ModerationCaseInquiriesCreate, auditAudited),
	moderationv1connect.ModerationAdminServiceListCaseInquiriesProcedure:      requires(adminperm.ModerationCaseInquiriesList, auditReadOnly),
	moderationv1connect.ModerationAdminServiceRecordCaseInquiryReplyProcedure: requires(adminperm.ModerationCaseInquiriesRecordReply, auditAudited),
	moderationv1connect.ModerationAdminServiceWithdrawCaseInquiryProcedure:    requires(adminperm.ModerationCaseInquiriesWithdraw, auditAudited),

	notificationv1connect.NotificationAdminServiceCreateAnnouncementProcedure:         requires(adminperm.NotificationAnnouncementsCreate, auditAudited),
	notificationv1connect.NotificationAdminServiceListAnnouncementsProcedure:          requires(adminperm.NotificationAnnouncementsList, auditReadOnly),
	notificationv1connect.NotificationAdminServiceResendDeliveriesProcedure:           requires(adminperm.NotificationDeliveriesResend, auditAudited),
	notificationv1connect.NotificationAdminServiceListUnreachedNotificationsProcedure: requires(adminperm.NotificationUnreachedNotificationsList, auditReadOnly),

	socialv1connect.SocialAdminServiceListPostsProcedure: requires(adminperm.SocialPostsList, auditReadOnly),

	paymentv1connect.PaymentAdminServiceGetPaymentAccountProcedure:                  requires(adminperm.PaymentAccountsGet, auditReadOnly),
	paymentv1connect.PaymentAdminServiceRefreshPaymentAccountProcedure:              requires(adminperm.PaymentAccountsRefresh, auditReadOnly),
	paymentv1connect.PaymentAdminServiceRetryPaymentAccountCreateProcedure:          requires(adminperm.PaymentAccountsRetryCreate, auditAudited),
	paymentv1connect.PaymentAdminServiceRetryPaymentAccountPurgeProcedure:           requires(adminperm.PaymentAccountsRetryPurge, auditAudited),
	paymentv1connect.PaymentAdminServiceDeletePaymentAccountMappingProcedure:        requires(adminperm.PaymentAccountsDeleteMapping, auditAudited),
	paymentv1connect.PaymentAdminServiceListPaymentsProcedure:                       requires(adminperm.PaymentPaymentsList, auditReadOnly),
	paymentv1connect.PaymentAdminServiceListPaymentMovementsProcedure:               requires(adminperm.PaymentMovementsList, auditReadOnly),
	paymentv1connect.PaymentAdminServiceListBlockedSettlementsProcedure:             requires(adminperm.PaymentSettlementsList, auditReadOnly),
	paymentv1connect.PaymentAdminServiceRetryOrderSettlementProcedure:               requires(adminperm.PaymentSettlementsRetry, auditAudited),
	paymentv1connect.PaymentAdminServiceRecordExternalSettlementPayoutProcedure:     requires(adminperm.PaymentSettlementsRecordExternal, auditAudited),
	orderingv1connect.OrderingAdminServiceSearchOrdersProcedure:                     requires(adminperm.OrderingOrdersList, auditReadOnly),
	orderingv1connect.OrderingAdminServiceGetOrderProcedure:                         requires(adminperm.OrderingOrdersGet, auditReadOnly),
	orderingv1connect.OrderingAdminServiceRevealRecipientContactProcedure:           requires(adminperm.OrderingRecipientContactsReveal, auditAudited),
	orderingv1connect.OrderingAdminServiceRevealReturnDetailsProcedure:              requires(adminperm.OrderingReturnDetailsReveal, auditAudited),
	orderingv1connect.OrderingAdminServiceWaiveOrderRefundProcedure:                 requires(adminperm.OrderingRefundsWaive, auditAudited),
	paymentv1connect.PaymentAdminServiceListPaymentRefundsProcedure:                 requires(adminperm.PaymentRefundsList, auditReadOnly),
	paymentv1connect.PaymentAdminServiceResolvePaymentAnomalyProcedure:              requires(adminperm.PaymentAnomaliesResolve, auditAudited),
	paymentv1connect.PaymentAdminServiceRetryPaymentRefundProcedure:                 requires(adminperm.PaymentRefundsRetry, auditAudited),
	paymentv1connect.PaymentAdminServiceRecordExternalPaymentRefundProcedure:        requires(adminperm.PaymentRefundsRecordExternal, auditAudited),
	paymentv1connect.PaymentAdminServiceRecordPaymentRefundDisputeRecoveryProcedure: requires(adminperm.PaymentRefundsRecordRecovery, auditAudited),
	paymentv1connect.PaymentAdminServiceResolvePaymentRefundDuplicateProcedure:      requires(adminperm.PaymentRefundDuplicatesResolve, auditAudited),
	paymentv1connect.PaymentAdminServiceListPaymentRefundDuplicatesProcedure:        requires(adminperm.PaymentRefundDuplicatesList, auditReadOnly),
	paymentv1connect.PaymentAdminServiceListPaymentDisputesProcedure:                requires(adminperm.PaymentDisputesList, auditReadOnly),
	paymentv1connect.PaymentAdminServiceAssignPaymentDisputeProcedure:               requires(adminperm.PaymentDisputesAssign, auditAudited),
	paymentv1connect.PaymentAdminServiceSetPaymentDisputeAbsorbedProcedure:          requires(adminperm.PaymentDisputesSetAbsorbed, auditAudited),
	identityv1connect.IdentityAdminServiceGetSessionProcedure:                       exempt(sessionReason, auditReadOnly),
	identityv1connect.IdentityAdminServiceListAccountsProcedure:                     requires(adminperm.IdentityAccountsList, auditReadOnly),
	identityv1connect.IdentityAdminServiceListAdminsProcedure:                       requires(adminperm.DelegationAuditLogsList, auditReadOnly),
	identityv1connect.IdentityAdminServiceBatchGetAdminsProcedure:                   requires(adminperm.IdentityAdminsBatchGet, auditReadOnly),
	identityv1connect.IdentityAdminServiceBatchGetAccountReferencesProcedure:        requires(adminperm.IdentityAccountReferencesBatchGet, auditReadOnly),
	identityv1connect.IdentityAdminServiceGetAccountProcedure:                       requires(adminperm.IdentityAccountsGet, auditReadOnly),
	identityv1connect.IdentityAdminServiceRevealAccountEmailProcedure:               requires(adminperm.IdentityAccountEmailsReveal, auditAudited),
	identityv1connect.IdentityAdminServiceDeleteAccountProcedure:                    requires(adminperm.IdentityAccountsDelete, auditPending),
	identityv1connect.IdentityAdminServiceSignOutProcedure:                          exempt(sessionReason, auditReadOnly),

	sellerv1connect.SellerAdminServiceListStoresProcedure:              requires(adminperm.SellerStoresList, auditReadOnly),
	sellerv1connect.SellerAdminServiceGetStoreStatsProcedure:           requires(adminperm.SellerStoreStatsGet, auditReadOnly),
	sellerv1connect.SellerAdminServiceBatchGetStoresProcedure:          requires(adminperm.SellerStoresBatchGet, auditReadOnly),
	sellerv1connect.SellerAdminServiceGetStoreProcedure:                requires(adminperm.SellerStoresGet, auditReadOnly),
	sellerv1connect.SellerAdminServiceRevealStoreContactProcedure:      requires(adminperm.SellerStoreContactsReveal, auditAudited),
	sellerv1connect.SellerAdminServiceGetStoreOnboardingProcedure:      requires(adminperm.SellerStoreOnboardingGet, auditReadOnly),
	sellerv1connect.SellerAdminServiceListKYCApplicationsProcedure:     requires(adminperm.SellerKYCApplicationsList, auditReadOnly),
	sellerv1connect.SellerAdminServiceGetKYCApplicationProcedure:       requires(adminperm.SellerKYCApplicationsGet, auditReadOnly),
	sellerv1connect.SellerAdminServiceListKYCDocumentAccessesProcedure: requires(adminperm.SellerKYCDocumentAccessesList, auditReadOnly),
	sellerv1connect.SellerAdminServiceApproveKYCProcedure:              requires(adminperm.SellerKYCApplicationsApprove, auditPending),
	sellerv1connect.SellerAdminServiceRejectKYCProcedure:               requires(adminperm.SellerKYCApplicationsReject, auditPending),
	sellerv1connect.SellerAdminServiceRequeryKYCRegistrationProcedure:  requires(adminperm.SellerKYCApplicationsRequery, auditPending),

	moderationv1connect.ModerationAdminServiceCreateAuthorityOrderProcedure:        requires(adminperm.ModerationAuthorityOrdersCreate, auditAudited),
	moderationv1connect.ModerationAdminServiceListAuthorityOrdersProcedure:         requires(adminperm.ModerationAuthorityOrdersList, auditReadOnly),
	moderationv1connect.ModerationAdminServiceGetAuthorityOrderProcedure:           requires(adminperm.ModerationAuthorityOrdersGet, auditReadOnly),
	moderationv1connect.ModerationAdminServiceCompleteAuthorityOrderProcedure:      requires(adminperm.ModerationAuthorityOrdersComplete, auditAudited),
	moderationv1connect.ModerationAdminServiceExtendAuthorityOrderHoldProcedure:    requires(adminperm.ModerationAuthorityOrdersExtendHold, auditAudited),
	moderationv1connect.ModerationAdminServiceRecordAuthorityTargetNoticeProcedure: requires(adminperm.ModerationAuthorityOrdersRecordNotice, auditAudited),
	moderationv1connect.ModerationAdminServiceRevokeAuthorityOrderProcedure:        requires(adminperm.ModerationAuthorityOrdersRevoke, auditAudited),
	moderationv1connect.ModerationAdminServiceGetViolationProcedure:                requires(adminperm.ModerationViolationsGet, auditReadOnly),
	moderationv1connect.ModerationAdminServiceListViolationsProcedure:              requires(adminperm.ModerationViolationsList, auditReadOnly),
	moderationv1connect.ModerationAdminServiceCreateMeasureProcedure:               requires(adminperm.ModerationMeasuresCreate, auditAudited),
	moderationv1connect.ModerationAdminServiceGetMeasureProcedure:                  requires(adminperm.ModerationMeasuresGet, auditReadOnly),
	moderationv1connect.ModerationAdminServiceGetMatchReviewProcedure:              requires(adminperm.ModerationMatchReviewsGet, auditReadOnly),
	moderationv1connect.ModerationAdminServiceGetTakedownImagesProcedure:           requires(adminperm.ModerationMeasuresCreate, auditReadOnly),
	moderationv1connect.ModerationAdminServiceListSameImageSamplesProcedure:        requires(adminperm.ModerationMeasuresRevoke, auditReadOnly),
	moderationv1connect.ModerationAdminServiceReactivateSamplesProcedure:           requires(adminperm.ModerationMeasuresRevoke, auditAudited),
	moderationv1connect.ModerationAdminServiceGetSampleCorrectionStatsProcedure:    requires(adminperm.ModerationMeasuresGet, auditReadOnly),
	moderationv1connect.ModerationAdminServiceResolveMatchReviewProcedure:          requires(adminperm.ModerationMatchReviewsResolve, auditAudited),
	moderationv1connect.ModerationAdminServiceListMeasuresProcedure:                requires(adminperm.ModerationMeasuresList, auditReadOnly),
	moderationv1connect.ModerationAdminServiceUpdateMeasureProcedure:               requires(adminperm.ModerationMeasuresUpdate, auditAudited),
	moderationv1connect.ModerationAdminServiceEndMeasureProcedure:                  requires(adminperm.ModerationMeasuresEnd, auditAudited),
	moderationv1connect.ModerationAdminServiceRevokeMeasureProcedure:               requires(adminperm.ModerationMeasuresRevoke, auditAudited),
	moderationv1connect.ModerationAdminServiceScheduleMeasureReviewProcedure:       requires(adminperm.ModerationMeasuresScheduleReview, auditAudited),
	moderationv1connect.ModerationAdminServiceMarkLinkedAccountReviewedProcedure:   requires(adminperm.ModerationMeasuresReviewLinkedAccount, auditAudited),
	moderationv1connect.ModerationAdminServiceDecideAppealProcedure:                requires(adminperm.ModerationMeasuresDecideAppeal, auditAudited),
	moderationv1connect.ModerationAdminServiceDecideRemediationProcedure:           requires(adminperm.ModerationMeasuresDecideRemediation, auditAudited),
	moderationv1connect.ModerationAdminServiceCreateMeasureNoteProcedure:           requires(adminperm.ModerationMeasureNotesCreate, auditAudited),
	moderationv1connect.ModerationAdminServiceListMeasureNotesProcedure:            requires(adminperm.ModerationMeasureNotesList, auditReadOnly),

	delegationv1connect.DelegationAdminServicePreflightDelegationProcedure:      requires(adminperm.DelegationSessionsPreflight, auditReadOnly),
	delegationv1connect.DelegationAdminServiceStartDelegationProcedure:          requires(adminperm.DelegationSessionsCreate, auditAudited),
	delegationv1connect.DelegationAdminServiceListSessionsProcedure:             requires(adminperm.DelegationSessionsList, auditReadOnly),
	delegationv1connect.DelegationAdminServiceRevokeSessionProcedure:            requires(adminperm.DelegationSessionsRevoke, auditAudited),
	delegationv1connect.DelegationAdminServiceGetSessionProcedure:               requires(adminperm.DelegationSessionsCreate, auditReadOnly),
	delegationv1connect.DelegationAdminServiceEndSessionProcedure:               requires(adminperm.DelegationSessionsCreate, auditAudited),
	delegationv1connect.DelegationAdminServiceGetSessionSummaryProcedure:        requires(adminperm.DelegationSessionsGet, auditReadOnly),
	delegationv1connect.DelegationAdminServiceListAuditLogsProcedure:            requires(adminperm.DelegationAuditLogsList, auditReadOnly),
	delegationv1connect.DelegationAdminServiceListCapabilitiesProcedure:         requires(adminperm.DelegationCapabilitiesList, auditReadOnly),
	delegationv1connect.DelegationAdminServiceListAuthorizationsProcedure:       requires(adminperm.DelegationAuthorizationsList, auditReadOnly),
	delegationv1connect.DelegationAdminServiceGetAuthorizationProcedure:         requires(adminperm.DelegationAuthorizationsGet, auditReadOnly),
	delegationv1connect.DelegationAdminServiceGrantAuthorizationProcedure:       requires(adminperm.DelegationAuthorizationsCreate, auditAudited),
	delegationv1connect.DelegationAdminServiceUpdateAuthorizationProcedure:      requires(adminperm.DelegationAuthorizationsUpdate, auditAudited),
	delegationv1connect.DelegationAdminServiceRevokeAuthorizationProcedure:      requires(adminperm.DelegationAuthorizationsRevoke, auditAudited),
	delegationv1connect.DelegationAdminServiceListAuthorizationHistoryProcedure: requires(adminperm.DelegationAuthorizationHistoryList, auditReadOnly),

	reviewqueuev1connect.ReviewQueueAdminServiceListReviewQueueProcedure: requires(adminperm.ReviewQueueItemsList, auditReadOnly),

	sellerv1connect.SellerProspectAdminServiceListProspectsProcedure:            requires(adminperm.SellerProspectsList, auditReadOnly),
	sellerv1connect.SellerProspectAdminServiceCreateProspectProcedure:           requires(adminperm.SellerProspectsCreate, auditPending),
	sellerv1connect.SellerProspectAdminServicePreviewProspectProcedure:          requires(adminperm.SellerProspectsPreview, auditReadOnly),
	sellerv1connect.SellerProspectAdminServiceGetProspectProcedure:              requires(adminperm.SellerProspectsGet, auditReadOnly),
	sellerv1connect.SellerProspectAdminServiceUpdateProspectProcedure:           requires(adminperm.SellerProspectsUpdate, auditPending),
	sellerv1connect.SellerProspectAdminServiceArchiveProspectProcedure:          requires(adminperm.SellerProspectsArchive, auditPending),
	sellerv1connect.SellerProspectAdminServiceRestoreProspectProcedure:          requires(adminperm.SellerProspectsRestore, auditPending),
	sellerv1connect.SellerProspectAdminServiceMergeProspectsProcedure:           requires(adminperm.SellerProspectsMerge, auditPending),
	sellerv1connect.SellerProspectAdminServiceConvertProspectProcedure:          requires(adminperm.SellerProspectsConvert, auditPending),
	sellerv1connect.SellerProspectAdminServiceListProspectDuplicatesProcedure:   requires(adminperm.SellerProspectDuplicatesList, auditReadOnly),
	sellerv1connect.SellerProspectAdminServiceListProspectTaxIDMatchesProcedure: requires(adminperm.SellerProspectTaxIDMatchesList, auditReadOnly),
	sellerv1connect.SellerProspectAdminServiceMarkProspectsDistinctProcedure:    requires(adminperm.SellerProspectDistinctPairsCreate, auditPending),
}

func checkDeclarations(table map[string]declaration, svcs []protoreflect.ServiceDescriptor) error {
	return rpc.CheckDeclarations("httpapi/adminauth", table, svcs, func(d declaration) string {
		switch {
		case (d.permission == "") == (d.exemptReason == ""):
			return "的宣告必須是一個權限或一個有理由的豁免"
		case d.permission != "" && !adminperm.InCatalog(d.permission):
			return "宣告了不在目錄裡的權限 " + string(d.permission)
		case d.audit != auditAudited && d.audit != auditReadOnly && d.audit != auditPending:
			return "沒有宣告後台動作紀錄的模式（audited、readOnly 或 auditPending，D62）"
		}
		return ""
	})
}

func Check(mounted []protoreflect.ServiceDescriptor) error {
	return checkDeclarations(declarations, mounted)
}

func Procedures() []string {
	return slices.Sorted(maps.Keys(declarations))
}

func AuditedProcedures() []string {
	return proceduresWith(auditAudited)
}

func AuditPendingProcedures() []string {
	return proceduresWith(auditPending)
}

func proceduresWith(mode auditMode) []string {
	var out []string
	for p, d := range declarations {
		if d.audit == mode {
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return out
}

func NewInterceptor(log *slog.Logger) connect.Interceptor {
	return newInterceptor(declarations, log)
}

func newInterceptor(table map[string]declaration, log *slog.Logger) connect.Interceptor {
	required.Deps("adminauth.newInterceptor", map[string]bool{"Logger": log == nil})
	return &interceptor{table: table, log: log}
}

type interceptor struct {
	table map[string]declaration
	log   *slog.Logger
}

func errDenied(ctx context.Context) error {
	return apperr.ForUser(apperr.KindPermissionDenied, rpc.CommonText(ctx, connect.CodePermissionDenied))
}

func (i *interceptor) enter(ctx context.Context, procedure string) error {
	if audience, _ := rpc.AudienceOf(procedure); audience != rpc.AudienceAdmin {
		return nil
	}
	p, ok := rpc.PrincipalFrom(ctx)
	if !ok || p.Kind != identity.PrincipalAdmin {
		return errDenied(ctx)
	}
	d, ok := i.table[procedure]
	if !ok {
		i.deny(ctx, p, procedure, "沒有授權宣告")
		return errDenied(ctx)
	}
	if d.exemptReason != "" {
		return nil
	}
	if !p.AdminAllows(d.permission) {
		i.deny(ctx, p, procedure, string(d.permission))
		return errDenied(ctx)
	}
	return nil
}

func (i *interceptor) deny(ctx context.Context, p identity.Principal, procedure, need string) {
	i.log.InfoContext(ctx, "adminauth.denied", "admin_id", p.AdminID.String(), "route", procedure, "need", need)
}

func (i *interceptor) WrapUnary(next connect.UnaryFunc) connect.UnaryFunc {
	return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
		if err := i.enter(ctx, req.Spec().Procedure); err != nil {
			return nil, err
		}
		return next(ctx, req)
	}
}

func (i *interceptor) WrapStreamingClient(next connect.StreamingClientFunc) connect.StreamingClientFunc {
	return next
}

func (i *interceptor) WrapStreamingHandler(next connect.StreamingHandlerFunc) connect.StreamingHandlerFunc {
	return func(ctx context.Context, conn connect.StreamingHandlerConn) error {
		if err := i.enter(ctx, conn.Spec().Procedure); err != nil {
			return err
		}
		return next(ctx, conn)
	}
}
