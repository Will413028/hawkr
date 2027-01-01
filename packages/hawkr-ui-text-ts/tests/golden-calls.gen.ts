// 由 backend/cmd/uitext-gen 生成，不得手改；重新生成：在 backend 目錄執行 make uitext。
import { Code } from "@connectrpc/connect";
import { adminCatalogCollectionKind, adminCommonContactRevealReason, adminDelegationAuditOrigin, adminDelegationAuthorizationAction, adminDelegationAuthorizationSource, adminDelegationAuthorizationSourceReferenceHint, adminDelegationAuthorizationStatusFilter, adminDelegationGrantOutcome, adminDelegationGrantOutcomeSavedNotice, adminDelegationPreflightDenial, adminModerationCaseReportOutcomeUnset, adminModerationCorrectionEntry, adminModerationLiftReason, adminModerationLiftReasonHint, adminModerationMeasureKindLabel, adminModerationReportMark, adminOrderingRecipientRevealReason, adminOrderingReturnRequestRefundNeedsHandling, assistantAssistantTool, buyerGender, buyerProfileDeletedName, buyerProfileGenderUnset, catalogHashtagMatch, catalogProductAvailability, catalogProductDiscontinuedNotice, catalogProductSort, catalogProductStatus, chatMessageUnsupportedKind, chatPreviewErased, chatPreviewHidden, chatPreviewImage, commonError, commonPolicyCategory, commonStoreCardClosedStore, commonStoreCardStatus, commonSubjectKind, commonUnit, commonUnknown, couponCampaignStatus, couponDiscountType, couponTargetType, couponVoucherOrigin, couponVoucherStatus, crmCustomerSort, crmCustomerType, delegationAuditAction, delegationAuditResourceType, delegationAuditResult, delegationAuditResultDiffSummaryEmpty, delegationAuditResultNoDiffNotice, delegationCapability, delegationDelegationReason, delegationDelegationReasonSellerView, delegationDelegationStatus, delegationDelegationStatusDurationUnknown, delegationDelegationStatusOpenEndText, delegationRiskLevel, delegationRiskLevelOperationBadge, delegationSellerDelegationState, discoveryHomeBlockKind, identityRole, mediaRejectReason, moderationEnforcementAppealBlockedAppealed, moderationEnforcementAppealBlockedExpired, moderationEnforcementAppealBlockedRevoked, moderationEnforcementKind, moderationEnforcementKindEffect, moderationEnforcementOpenEnded, moderationEnforcementState, moderationMeasureBasis, moderationMeasureRequestKind, moderationMeasureRequestKindSubmittedNote, moderationMeasureRequestState, moderationMeasureRequestStateWithKind, moderationMeasureState, moderationMyReportItemOutcomeUnset, moderationReportOutcome, moderationRevokeReason, moderationRiskGround, moderationTerminationGround, moderationViolationSeverity, notificationNotificationCategory, notificationNotificationChannel, orderingAfterSaleAlreadyOpen, orderingAfterSaleHelpAction, orderingAfterSaleNotAllowed, orderingAfterSaleOpenBadge, orderingAfterSaleOpenBanner, orderingAfterSalePersonalDataRemovedNotice, orderingAfterSaleRejectedNotice, orderingAfterSaleReplyDeadlineNotice, orderingAfterSaleSellerDeadlinePassed, orderingAfterSaleSellerEmpty, orderingAfterSaleSellerHandleAction, orderingAfterSaleSellerReplyBadge, orderingAfterSaleSellerSuspended, orderingAfterSaleSellerTab, orderingAfterSaleType, orderingAfterSaleWindowClosed, orderingAfterSaleWithdrawAction, orderingAfterSaleWithdrawConfirm, orderingAfterSaleWithdrawnNotice, orderingBuyerOrderCancelAction, orderingBuyerOrderCancelAfterShipment, orderingBuyerOrderCancelAlreadyCancelled, orderingBuyerOrderCancelPaidBody, orderingBuyerOrderCancelPendingNote, orderingBuyerOrderCancelQuoteNotice, orderingBuyerOrderConfirmReceiptAction, orderingBuyerOrderPaidBanner, orderingBuyerOrderPayAction, orderingBuyerOrderPendingPaymentBanner, orderingBuyerOrderReceiptConfirmedBanner, orderingBuyerOrderShippedBanner, orderingCarrier, orderingNotReceivedReportApproveAction, orderingNotReceivedReportRejectHint, orderingNotReceivedReportSellerTitle, orderingNotReceivedReportStatus, orderingNotReceivedReportStatusSellerLabel, orderingNotReceivedReportTooEarly, orderingOrderCancellationReason, orderingOrderCancellationRole, orderingOrderCancellationStatusChangedNotice, orderingOrderRecipientRemovedNotice, orderingOrderRefundNotCompletedNotice, orderingOrderRefundPartiallyRefunded, orderingOrderRefundRefundedAmount, orderingOrderRefundSellerNote, orderingOrderRefundState, orderingOrderSource, orderingOrderStatus, orderingReturnReason, orderingReturnReasonBuyerReplyNotice, orderingReturnReasonBuyerRequestNotice, orderingReturnReasonSellerDeadlinePassed, orderingReturnReasonSellerReplyNotice, orderingReturnRequestApproveAction, orderingReturnRequestConfirmDeadlineNotice, orderingReturnRequestConfirmDeadlinePassed, orderingReturnRequestConfirmReceiptAction, orderingReturnRequestConfirmSubmitAction, orderingReturnRequestConfirmWarning, orderingReturnRequestExtendAction, orderingReturnRequestLapsedNotice, orderingReturnRequestRefundWithoutReturnAction, orderingReturnRequestRejectAction, orderingReturnRequestRequestNote, orderingReturnRequestSellerConfirmDeadline, orderingReturnRequestSellerTitle, orderingReturnRequestShipBackAction, orderingReturnRequestShipByBanner, orderingReturnRequestShippedBackTitle, orderingReturnRequestStatus, orderingReturnRequestStatusSellerLabel, orderingReturnShippingPayer, orderingReturnShippingPayerSellerLabel, orderingSellerOrderCancelAction, orderingSellerOrderCancelRefundNote, orderingSellerOrderCarrierNameLabel, orderingSellerOrderOpenShipFormAction, orderingSellerOrderShipAction, orderingSellerOrderShipByBanner, orderingSellerOrderShippingTitle, orderingSellerRefundAction, orderingSellerRefundConfirmAction, orderingSellerRefundNote, paymentEarningsHoldReason, paymentPaymentAccountStatus, paymentPaymentAnomalyKind, paymentPaymentAnomalyOutcome, paymentPaymentAnomalyResolutionReason, paymentPaymentDisputeStatus, paymentPaymentMovementKind, paymentPaymentMovementStatus, paymentPaymentRefundStatus, paymentPaymentStatus, paymentRequirementCollection, paymentSettlementBlockedReason, procurementActivitySellerCount, procurementCancelDisposition, procurementQuoteAcceptability, procurementRejectionReason, procurementRunFailureReason, procurementSellerResponseStatus, procurementSellerResponseStatusSellerBanner, procurementStepStatus, procurementWriteClosedReasonSellerBanner, procurementWriteClosedReasonSellerBannerOpenQuote, procurementWriteClosedReasonSellerLabel, reviewReviewAuthorAnonymousName, reviewReviewRatingLabel1, reviewReviewRatingLabel2, reviewReviewRatingLabel3, reviewReviewRatingLabel4, reviewReviewRatingLabel5, sellerInquiryKind, sellerInquiryReplyChannel, sellerInquiryState, sellerKYCApplicationDecideTime, sellerKYCApplicationSubmitTime, sellerKYCField, sellerKYCStatus, sellerMeasureAppealDeadline, sellerMeasureKind, sellerMeasureMetaKind, sellerMeasureMetaSeverity, sellerMeasureMetaTerminationGround, sellerMeasureRejectionCooldownWarning, sellerMeasureRemovedContentsCleared, sellerMeasureRemovedContentsHeading, sellerMeasureRequestReplyNote, sellerMeasureSuspensionActiveOpen, sellerMeasureSuspensionActiveUntil, sellerMeasureSuspensionEnded, sellerMeasureTerminationEffective, sellerMeasureTerminationEffectiveEnded, sellerMeasureTerminationNotice, sellerMeasureTitleFallback, sellerMeasureTitleRisk, sellerMeasureTitleRiskFallback, sellerMeasureViewContentLink, sellerOnboardingActionButton, sellerOnboardingTaskIdDescription, sellerOnboardingTaskIdPanelDescription, sellerOnboardingTaskIdPanelTitle, sellerPaymentAccountPayoutsInactiveNote, sellerSellerRequirement, sellerShippingRateKind, sellerStoreField, socialCommentStatePlaceholder } from "../src/keys.gen";
import { moderationMeasureRequestStateWithKindStaff } from "../src/zh-tw.gen";
import type { UiMessage } from "../src/message";

export interface GoldenCase {
	key: string;
	fn: string;
	value?: string;
	audience: "default" | "staff";
	locale: string;
	params?: Record<string, string | number>;
	want: string | null;
}

const ENUM_NUMBER: Readonly<Record<string, number>> = {
	"hawkr.admin.catalog.v1alpha1.CollectionKind.COLLECTION_KIND_MANUAL": 2,
	"hawkr.admin.catalog.v1alpha1.CollectionKind.COLLECTION_KIND_RULE": 1,
	"hawkr.admin.catalog.v1alpha1.CollectionKind.COLLECTION_KIND_UNSPECIFIED": 0,
	"hawkr.admin.common.v1alpha1.ContactRevealReason.CONTACT_REVEAL_REASON_BUYER_COMPLAINT": 3,
	"hawkr.admin.common.v1alpha1.ContactRevealReason.CONTACT_REVEAL_REASON_LEGAL_REQUEST": 4,
	"hawkr.admin.common.v1alpha1.ContactRevealReason.CONTACT_REVEAL_REASON_REVIEW_FOLLOW_UP": 2,
	"hawkr.admin.common.v1alpha1.ContactRevealReason.CONTACT_REVEAL_REASON_RISK_INVESTIGATION": 5,
	"hawkr.admin.common.v1alpha1.ContactRevealReason.CONTACT_REVEAL_REASON_UNSPECIFIED": 0,
	"hawkr.admin.common.v1alpha1.ContactRevealReason.CONTACT_REVEAL_REASON_USER_SUPPORT": 1,
	"hawkr.admin.delegation.v1alpha1.AuditOrigin.AUDIT_ORIGIN_INTERACTIVE": 1,
	"hawkr.admin.delegation.v1alpha1.AuditOrigin.AUDIT_ORIGIN_SCHEDULED": 2,
	"hawkr.admin.delegation.v1alpha1.AuditOrigin.AUDIT_ORIGIN_UNSPECIFIED": 0,
	"hawkr.admin.delegation.v1alpha1.AuthorizationAction.AUTHORIZATION_ACTION_GRANT": 1,
	"hawkr.admin.delegation.v1alpha1.AuthorizationAction.AUTHORIZATION_ACTION_REINSTATE": 2,
	"hawkr.admin.delegation.v1alpha1.AuthorizationAction.AUTHORIZATION_ACTION_REVOKE": 4,
	"hawkr.admin.delegation.v1alpha1.AuthorizationAction.AUTHORIZATION_ACTION_UNSPECIFIED": 0,
	"hawkr.admin.delegation.v1alpha1.AuthorizationAction.AUTHORIZATION_ACTION_UPDATE": 3,
	"hawkr.admin.delegation.v1alpha1.AuthorizationSource.AUTHORIZATION_SOURCE_CONTRACT": 1,
	"hawkr.admin.delegation.v1alpha1.AuthorizationSource.AUTHORIZATION_SOURCE_PLATFORM_POLICY": 3,
	"hawkr.admin.delegation.v1alpha1.AuthorizationSource.AUTHORIZATION_SOURCE_TICKET": 2,
	"hawkr.admin.delegation.v1alpha1.AuthorizationSource.AUTHORIZATION_SOURCE_UNSPECIFIED": 0,
	"hawkr.admin.delegation.v1alpha1.AuthorizationStatusFilter.AUTHORIZATION_STATUS_FILTER_EFFECTIVE": 1,
	"hawkr.admin.delegation.v1alpha1.AuthorizationStatusFilter.AUTHORIZATION_STATUS_FILTER_INEFFECTIVE": 2,
	"hawkr.admin.delegation.v1alpha1.AuthorizationStatusFilter.AUTHORIZATION_STATUS_FILTER_UNSPECIFIED": 0,
	"hawkr.admin.delegation.v1alpha1.GrantOutcome.GRANT_OUTCOME_CREATED": 1,
	"hawkr.admin.delegation.v1alpha1.GrantOutcome.GRANT_OUTCOME_REINSTATED": 2,
	"hawkr.admin.delegation.v1alpha1.GrantOutcome.GRANT_OUTCOME_UNSPECIFIED": 0,
	"hawkr.admin.delegation.v1alpha1.PreflightDenial.PREFLIGHT_DENIAL_ACTOR_BUSY": 8,
	"hawkr.admin.delegation.v1alpha1.PreflightDenial.PREFLIGHT_DENIAL_ADMIN_NOT_ALLOWLISTED": 1,
	"hawkr.admin.delegation.v1alpha1.PreflightDenial.PREFLIGHT_DENIAL_AUTHORIZATION_NOT_FOUND": 3,
	"hawkr.admin.delegation.v1alpha1.PreflightDenial.PREFLIGHT_DENIAL_AUTHORIZATION_REVOKED": 4,
	"hawkr.admin.delegation.v1alpha1.PreflightDenial.PREFLIGHT_DENIAL_CAPABILITY_DENIED": 5,
	"hawkr.admin.delegation.v1alpha1.PreflightDenial.PREFLIGHT_DENIAL_STORE_BUSY": 9,
	"hawkr.admin.delegation.v1alpha1.PreflightDenial.PREFLIGHT_DENIAL_STORE_CLOSED": 7,
	"hawkr.admin.delegation.v1alpha1.PreflightDenial.PREFLIGHT_DENIAL_STORE_NOT_DELEGABLE": 2,
	"hawkr.admin.delegation.v1alpha1.PreflightDenial.PREFLIGHT_DENIAL_STORE_NOT_OPERABLE": 6,
	"hawkr.admin.delegation.v1alpha1.PreflightDenial.PREFLIGHT_DENIAL_UNSPECIFIED": 0,
	"hawkr.admin.moderation.v1alpha1.CorrectionEntry.CORRECTION_ENTRY_APPEAL_ACCEPTED": 2,
	"hawkr.admin.moderation.v1alpha1.CorrectionEntry.CORRECTION_ENTRY_REVIEW_RELEASE": 1,
	"hawkr.admin.moderation.v1alpha1.CorrectionEntry.CORRECTION_ENTRY_REVOKE": 3,
	"hawkr.admin.moderation.v1alpha1.CorrectionEntry.CORRECTION_ENTRY_UNSPECIFIED": 0,
	"hawkr.admin.moderation.v1alpha1.LiftReason.LIFT_REASON_NO_VIOLATION": 1,
	"hawkr.admin.moderation.v1alpha1.LiftReason.LIFT_REASON_UNSPECIFIED": 0,
	"hawkr.admin.moderation.v1alpha1.LiftReason.LIFT_REASON_WRONG_SAMPLE": 2,
	"hawkr.admin.moderation.v1alpha1.MeasureKind.MEASURE_KIND_ACCOUNT_SUSPENSION": 6,
	"hawkr.admin.moderation.v1alpha1.MeasureKind.MEASURE_KIND_BUYER_RESTRICTION": 5,
	"hawkr.admin.moderation.v1alpha1.MeasureKind.MEASURE_KIND_CONTENT_TAKEDOWN": 4,
	"hawkr.admin.moderation.v1alpha1.MeasureKind.MEASURE_KIND_SUSPENSION": 2,
	"hawkr.admin.moderation.v1alpha1.MeasureKind.MEASURE_KIND_TERMINATION": 3,
	"hawkr.admin.moderation.v1alpha1.MeasureKind.MEASURE_KIND_UNSPECIFIED": 0,
	"hawkr.admin.moderation.v1alpha1.MeasureKind.MEASURE_KIND_WARNING": 1,
	"hawkr.admin.moderation.v1alpha1.ReportMark.REPORT_MARK_ABUSIVE": 3,
	"hawkr.admin.moderation.v1alpha1.ReportMark.REPORT_MARK_DUPLICATE": 2,
	"hawkr.admin.moderation.v1alpha1.ReportMark.REPORT_MARK_INSUFFICIENT": 1,
	"hawkr.admin.moderation.v1alpha1.ReportMark.REPORT_MARK_UNSPECIFIED": 0,
	"hawkr.admin.ordering.v1alpha1.RecipientRevealReason.RECIPIENT_REVEAL_REASON_BUYER_COMPLAINT": 1,
	"hawkr.admin.ordering.v1alpha1.RecipientRevealReason.RECIPIENT_REVEAL_REASON_DELIVERY_DISPUTE": 2,
	"hawkr.admin.ordering.v1alpha1.RecipientRevealReason.RECIPIENT_REVEAL_REASON_LEGAL_REQUEST": 3,
	"hawkr.admin.ordering.v1alpha1.RecipientRevealReason.RECIPIENT_REVEAL_REASON_RISK_INVESTIGATION": 4,
	"hawkr.admin.ordering.v1alpha1.RecipientRevealReason.RECIPIENT_REVEAL_REASON_UNSPECIFIED": 0,
	"hawkr.assistant.v1alpha1.AssistantTool.ASSISTANT_TOOL_GET_BUYER_ORDER_DETAIL": 2,
	"hawkr.assistant.v1alpha1.AssistantTool.ASSISTANT_TOOL_GET_MY_ORDERS": 1,
	"hawkr.assistant.v1alpha1.AssistantTool.ASSISTANT_TOOL_TRACK_MY_PACKAGE": 3,
	"hawkr.assistant.v1alpha1.AssistantTool.ASSISTANT_TOOL_UNSPECIFIED": 0,
	"hawkr.buyer.v1alpha1.Gender.GENDER_FEMALE": 2,
	"hawkr.buyer.v1alpha1.Gender.GENDER_MALE": 1,
	"hawkr.buyer.v1alpha1.Gender.GENDER_OTHER": 3,
	"hawkr.buyer.v1alpha1.Gender.GENDER_UNSPECIFIED": 0,
	"hawkr.catalog.v1alpha1.HashtagMatch.HASHTAG_MATCH_ALL": 2,
	"hawkr.catalog.v1alpha1.HashtagMatch.HASHTAG_MATCH_ANY": 1,
	"hawkr.catalog.v1alpha1.HashtagMatch.HASHTAG_MATCH_UNSPECIFIED": 0,
	"hawkr.catalog.v1alpha1.ProductAvailability.PRODUCT_AVAILABILITY_DISCONTINUED": 3,
	"hawkr.catalog.v1alpha1.ProductAvailability.PRODUCT_AVAILABILITY_IN_STOCK": 1,
	"hawkr.catalog.v1alpha1.ProductAvailability.PRODUCT_AVAILABILITY_OUT_OF_STOCK": 2,
	"hawkr.catalog.v1alpha1.ProductAvailability.PRODUCT_AVAILABILITY_UNSPECIFIED": 0,
	"hawkr.catalog.v1alpha1.ProductSort.PRODUCT_SORT_LATEST": 1,
	"hawkr.catalog.v1alpha1.ProductSort.PRODUCT_SORT_PRICE_ASC": 2,
	"hawkr.catalog.v1alpha1.ProductSort.PRODUCT_SORT_PRICE_DESC": 3,
	"hawkr.catalog.v1alpha1.ProductSort.PRODUCT_SORT_RATING": 5,
	"hawkr.catalog.v1alpha1.ProductSort.PRODUCT_SORT_RELEVANCE": 6,
	"hawkr.catalog.v1alpha1.ProductSort.PRODUCT_SORT_SALES": 4,
	"hawkr.catalog.v1alpha1.ProductSort.PRODUCT_SORT_UNSPECIFIED": 0,
	"hawkr.catalog.v1alpha1.ProductStatus.PRODUCT_STATUS_ACTIVE": 2,
	"hawkr.catalog.v1alpha1.ProductStatus.PRODUCT_STATUS_ARCHIVED": 3,
	"hawkr.catalog.v1alpha1.ProductStatus.PRODUCT_STATUS_DRAFT": 1,
	"hawkr.catalog.v1alpha1.ProductStatus.PRODUCT_STATUS_UNSPECIFIED": 0,
	"hawkr.common.v1alpha1.PolicyCategory.POLICY_CATEGORY_COUNTERFEIT": 6,
	"hawkr.common.v1alpha1.PolicyCategory.POLICY_CATEGORY_FAKE_CERTIFICATION": 5,
	"hawkr.common.v1alpha1.PolicyCategory.POLICY_CATEGORY_FOOD_SAFETY": 1,
	"hawkr.common.v1alpha1.PolicyCategory.POLICY_CATEGORY_FRAUD": 8,
	"hawkr.common.v1alpha1.PolicyCategory.POLICY_CATEGORY_HARASSMENT": 15,
	"hawkr.common.v1alpha1.PolicyCategory.POLICY_CATEGORY_HATE": 16,
	"hawkr.common.v1alpha1.PolicyCategory.POLICY_CATEGORY_IMPERSONATION": 11,
	"hawkr.common.v1alpha1.PolicyCategory.POLICY_CATEGORY_IP_INFRINGEMENT": 7,
	"hawkr.common.v1alpha1.PolicyCategory.POLICY_CATEGORY_MISLEADING_INFO": 4,
	"hawkr.common.v1alpha1.PolicyCategory.POLICY_CATEGORY_OFF_PLATFORM_TRADE": 9,
	"hawkr.common.v1alpha1.PolicyCategory.POLICY_CATEGORY_OTHER": 13,
	"hawkr.common.v1alpha1.PolicyCategory.POLICY_CATEGORY_PLATFORM_ABUSE": 12,
	"hawkr.common.v1alpha1.PolicyCategory.POLICY_CATEGORY_PRIVACY": 10,
	"hawkr.common.v1alpha1.PolicyCategory.POLICY_CATEGORY_PROHIBITED_GOODS": 2,
	"hawkr.common.v1alpha1.PolicyCategory.POLICY_CATEGORY_SEXUAL_CONTENT": 17,
	"hawkr.common.v1alpha1.PolicyCategory.POLICY_CATEGORY_SPAM": 14,
	"hawkr.common.v1alpha1.PolicyCategory.POLICY_CATEGORY_UNLICENSED_SALE": 3,
	"hawkr.common.v1alpha1.PolicyCategory.POLICY_CATEGORY_UNSPECIFIED": 0,
	"hawkr.common.v1alpha1.StoreCardStatus.STORE_CARD_STATUS_CLOSED": 3,
	"hawkr.common.v1alpha1.StoreCardStatus.STORE_CARD_STATUS_OPEN": 1,
	"hawkr.common.v1alpha1.StoreCardStatus.STORE_CARD_STATUS_PAUSED": 2,
	"hawkr.common.v1alpha1.StoreCardStatus.STORE_CARD_STATUS_UNSPECIFIED": 0,
	"hawkr.common.v1alpha1.SubjectKind.SUBJECT_KIND_BUYER": 8,
	"hawkr.common.v1alpha1.SubjectKind.SUBJECT_KIND_CHAT_MESSAGE": 4,
	"hawkr.common.v1alpha1.SubjectKind.SUBJECT_KIND_COMMENT": 2,
	"hawkr.common.v1alpha1.SubjectKind.SUBJECT_KIND_FORUM_ENTRY": 3,
	"hawkr.common.v1alpha1.SubjectKind.SUBJECT_KIND_POST": 1,
	"hawkr.common.v1alpha1.SubjectKind.SUBJECT_KIND_PRODUCT": 6,
	"hawkr.common.v1alpha1.SubjectKind.SUBJECT_KIND_REVIEW": 7,
	"hawkr.common.v1alpha1.SubjectKind.SUBJECT_KIND_REVIEW_REPLY": 5,
	"hawkr.common.v1alpha1.SubjectKind.SUBJECT_KIND_STORE": 9,
	"hawkr.common.v1alpha1.SubjectKind.SUBJECT_KIND_UNSPECIFIED": 0,
	"hawkr.common.v1alpha1.Unit.UNIT_BOX": 3,
	"hawkr.common.v1alpha1.Unit.UNIT_KILOGRAM": 6,
	"hawkr.common.v1alpha1.Unit.UNIT_METER": 7,
	"hawkr.common.v1alpha1.Unit.UNIT_PACK": 4,
	"hawkr.common.v1alpha1.Unit.UNIT_PAIR": 5,
	"hawkr.common.v1alpha1.Unit.UNIT_PIECE": 1,
	"hawkr.common.v1alpha1.Unit.UNIT_SET": 2,
	"hawkr.common.v1alpha1.Unit.UNIT_UNSPECIFIED": 0,
	"hawkr.coupon.v1alpha1.CampaignStatus.CAMPAIGN_STATUS_ACTIVE": 2,
	"hawkr.coupon.v1alpha1.CampaignStatus.CAMPAIGN_STATUS_DRAFT": 1,
	"hawkr.coupon.v1alpha1.CampaignStatus.CAMPAIGN_STATUS_ENDED": 3,
	"hawkr.coupon.v1alpha1.CampaignStatus.CAMPAIGN_STATUS_UNSPECIFIED": 0,
	"hawkr.coupon.v1alpha1.DiscountType.DISCOUNT_TYPE_CASH": 1,
	"hawkr.coupon.v1alpha1.DiscountType.DISCOUNT_TYPE_PERCENT": 2,
	"hawkr.coupon.v1alpha1.DiscountType.DISCOUNT_TYPE_UNSPECIFIED": 0,
	"hawkr.coupon.v1alpha1.TargetType.TARGET_TYPE_ALL": 1,
	"hawkr.coupon.v1alpha1.TargetType.TARGET_TYPE_DESIGNATED": 3,
	"hawkr.coupon.v1alpha1.TargetType.TARGET_TYPE_MEMBER": 2,
	"hawkr.coupon.v1alpha1.TargetType.TARGET_TYPE_UNSPECIFIED": 0,
	"hawkr.coupon.v1alpha1.VoucherOrigin.VOUCHER_ORIGIN_CLAIM": 1,
	"hawkr.coupon.v1alpha1.VoucherOrigin.VOUCHER_ORIGIN_GRANT": 2,
	"hawkr.coupon.v1alpha1.VoucherOrigin.VOUCHER_ORIGIN_UNSPECIFIED": 0,
	"hawkr.coupon.v1alpha1.VoucherStatus.VOUCHER_STATUS_AVAILABLE": 1,
	"hawkr.coupon.v1alpha1.VoucherStatus.VOUCHER_STATUS_LOCKED": 2,
	"hawkr.coupon.v1alpha1.VoucherStatus.VOUCHER_STATUS_REDEEMED": 3,
	"hawkr.coupon.v1alpha1.VoucherStatus.VOUCHER_STATUS_UNSPECIFIED": 0,
	"hawkr.coupon.v1alpha1.VoucherStatus.VOUCHER_STATUS_VOIDED": 4,
	"hawkr.crm.v1alpha1.CustomerSort.CUSTOMER_SORT_FIRST_ORDER_TIME": 1,
	"hawkr.crm.v1alpha1.CustomerSort.CUSTOMER_SORT_ORDER_COUNT": 3,
	"hawkr.crm.v1alpha1.CustomerSort.CUSTOMER_SORT_TOTAL_SPENT": 2,
	"hawkr.crm.v1alpha1.CustomerSort.CUSTOMER_SORT_UNSPECIFIED": 0,
	"hawkr.crm.v1alpha1.CustomerType.CUSTOMER_TYPE_NORMAL": 1,
	"hawkr.crm.v1alpha1.CustomerType.CUSTOMER_TYPE_UNSPECIFIED": 0,
	"hawkr.crm.v1alpha1.CustomerType.CUSTOMER_TYPE_VIP": 2,
	"hawkr.delegation.v1alpha1.AuditAction.AUDIT_ACTION_MEDIA_UPLOAD": 21,
	"hawkr.delegation.v1alpha1.AuditAction.AUDIT_ACTION_ORDER_CANCEL": 25,
	"hawkr.delegation.v1alpha1.AuditAction.AUDIT_ACTION_ORDER_PII_REVEAL": 16,
	"hawkr.delegation.v1alpha1.AuditAction.AUDIT_ACTION_ORDER_READ": 20,
	"hawkr.delegation.v1alpha1.AuditAction.AUDIT_ACTION_ORDER_REFUND": 26,
	"hawkr.delegation.v1alpha1.AuditAction.AUDIT_ACTION_ORDER_SHIP": 24,
	"hawkr.delegation.v1alpha1.AuditAction.AUDIT_ACTION_POST_CREATE": 11,
	"hawkr.delegation.v1alpha1.AuditAction.AUDIT_ACTION_POST_DELETE": 22,
	"hawkr.delegation.v1alpha1.AuditAction.AUDIT_ACTION_POST_PUBLISH": 13,
	"hawkr.delegation.v1alpha1.AuditAction.AUDIT_ACTION_POST_READ": 19,
	"hawkr.delegation.v1alpha1.AuditAction.AUDIT_ACTION_POST_SCHEDULE": 15,
	"hawkr.delegation.v1alpha1.AuditAction.AUDIT_ACTION_POST_SCHEDULE_CANCEL": 23,
	"hawkr.delegation.v1alpha1.AuditAction.AUDIT_ACTION_POST_UNPUBLISH": 14,
	"hawkr.delegation.v1alpha1.AuditAction.AUDIT_ACTION_POST_UPDATE": 12,
	"hawkr.delegation.v1alpha1.AuditAction.AUDIT_ACTION_PRODUCT_BATCH_UNPUBLISH": 6,
	"hawkr.delegation.v1alpha1.AuditAction.AUDIT_ACTION_PRODUCT_CREATE": 2,
	"hawkr.delegation.v1alpha1.AuditAction.AUDIT_ACTION_PRODUCT_DELETE": 7,
	"hawkr.delegation.v1alpha1.AuditAction.AUDIT_ACTION_PRODUCT_DRAFT": 10,
	"hawkr.delegation.v1alpha1.AuditAction.AUDIT_ACTION_PRODUCT_PUBLISH": 4,
	"hawkr.delegation.v1alpha1.AuditAction.AUDIT_ACTION_PRODUCT_READ": 18,
	"hawkr.delegation.v1alpha1.AuditAction.AUDIT_ACTION_PRODUCT_STOCK_ADJUST": 8,
	"hawkr.delegation.v1alpha1.AuditAction.AUDIT_ACTION_PRODUCT_STOCK_SET": 9,
	"hawkr.delegation.v1alpha1.AuditAction.AUDIT_ACTION_PRODUCT_UNPUBLISH": 5,
	"hawkr.delegation.v1alpha1.AuditAction.AUDIT_ACTION_PRODUCT_UPDATE": 3,
	"hawkr.delegation.v1alpha1.AuditAction.AUDIT_ACTION_STOREFRONT_READ": 17,
	"hawkr.delegation.v1alpha1.AuditAction.AUDIT_ACTION_STOREFRONT_UPDATE": 1,
	"hawkr.delegation.v1alpha1.AuditAction.AUDIT_ACTION_UNSPECIFIED": 0,
	"hawkr.delegation.v1alpha1.AuditResourceType.AUDIT_RESOURCE_TYPE_MEDIA": 5,
	"hawkr.delegation.v1alpha1.AuditResourceType.AUDIT_RESOURCE_TYPE_ORDER": 4,
	"hawkr.delegation.v1alpha1.AuditResourceType.AUDIT_RESOURCE_TYPE_POST": 3,
	"hawkr.delegation.v1alpha1.AuditResourceType.AUDIT_RESOURCE_TYPE_PRODUCT": 2,
	"hawkr.delegation.v1alpha1.AuditResourceType.AUDIT_RESOURCE_TYPE_STOREFRONT": 1,
	"hawkr.delegation.v1alpha1.AuditResourceType.AUDIT_RESOURCE_TYPE_UNSPECIFIED": 0,
	"hawkr.delegation.v1alpha1.AuditResult.AUDIT_RESULT_FAILED": 3,
	"hawkr.delegation.v1alpha1.AuditResult.AUDIT_RESULT_REPLAYED": 4,
	"hawkr.delegation.v1alpha1.AuditResult.AUDIT_RESULT_SUCCEEDED": 2,
	"hawkr.delegation.v1alpha1.AuditResult.AUDIT_RESULT_UNSPECIFIED": 0,
	"hawkr.delegation.v1alpha1.Capability.CAPABILITY_MEDIA_UPLOAD": 11,
	"hawkr.delegation.v1alpha1.Capability.CAPABILITY_ORDERS_FULFILL": 13,
	"hawkr.delegation.v1alpha1.Capability.CAPABILITY_ORDERS_READ": 10,
	"hawkr.delegation.v1alpha1.Capability.CAPABILITY_ORDERS_REFUND": 14,
	"hawkr.delegation.v1alpha1.Capability.CAPABILITY_POSTS_DELETE": 12,
	"hawkr.delegation.v1alpha1.Capability.CAPABILITY_POSTS_PUBLISH": 9,
	"hawkr.delegation.v1alpha1.Capability.CAPABILITY_POSTS_READ": 7,
	"hawkr.delegation.v1alpha1.Capability.CAPABILITY_POSTS_WRITE": 8,
	"hawkr.delegation.v1alpha1.Capability.CAPABILITY_PRODUCTS_DELETE": 6,
	"hawkr.delegation.v1alpha1.Capability.CAPABILITY_PRODUCTS_PUBLISH": 5,
	"hawkr.delegation.v1alpha1.Capability.CAPABILITY_PRODUCTS_READ": 3,
	"hawkr.delegation.v1alpha1.Capability.CAPABILITY_PRODUCTS_WRITE": 4,
	"hawkr.delegation.v1alpha1.Capability.CAPABILITY_STOREFRONT_READ": 1,
	"hawkr.delegation.v1alpha1.Capability.CAPABILITY_STOREFRONT_WRITE": 2,
	"hawkr.delegation.v1alpha1.Capability.CAPABILITY_UNSPECIFIED": 0,
	"hawkr.delegation.v1alpha1.DelegationReason.DELEGATION_REASON_CONTENT_GOVERNANCE": 3,
	"hawkr.delegation.v1alpha1.DelegationReason.DELEGATION_REASON_PLATFORM_MAINTENANCE": 2,
	"hawkr.delegation.v1alpha1.DelegationReason.DELEGATION_REASON_SELLER_REQUEST": 1,
	"hawkr.delegation.v1alpha1.DelegationReason.DELEGATION_REASON_UNSPECIFIED": 0,
	"hawkr.delegation.v1alpha1.DelegationStatus.DELEGATION_STATUS_ACTIVE": 1,
	"hawkr.delegation.v1alpha1.DelegationStatus.DELEGATION_STATUS_EXPIRED": 2,
	"hawkr.delegation.v1alpha1.DelegationStatus.DELEGATION_STATUS_REVOKED": 3,
	"hawkr.delegation.v1alpha1.DelegationStatus.DELEGATION_STATUS_UNSPECIFIED": 0,
	"hawkr.delegation.v1alpha1.RiskLevel.RISK_LEVEL_HIGH": 3,
	"hawkr.delegation.v1alpha1.RiskLevel.RISK_LEVEL_LOW": 1,
	"hawkr.delegation.v1alpha1.RiskLevel.RISK_LEVEL_MEDIUM": 2,
	"hawkr.delegation.v1alpha1.RiskLevel.RISK_LEVEL_UNSPECIFIED": 0,
	"hawkr.delegation.v1alpha1.SellerDelegationState.SELLER_DELEGATION_STATE_ACTIVE": 1,
	"hawkr.delegation.v1alpha1.SellerDelegationState.SELLER_DELEGATION_STATE_ENDED": 2,
	"hawkr.delegation.v1alpha1.SellerDelegationState.SELLER_DELEGATION_STATE_EXPIRED": 3,
	"hawkr.delegation.v1alpha1.SellerDelegationState.SELLER_DELEGATION_STATE_REVOKED": 4,
	"hawkr.delegation.v1alpha1.SellerDelegationState.SELLER_DELEGATION_STATE_UNSPECIFIED": 0,
	"hawkr.discovery.v1alpha1.HomeBlockKind.HOME_BLOCK_KIND_COLLECTION": 1,
	"hawkr.discovery.v1alpha1.HomeBlockKind.HOME_BLOCK_KIND_POSTS": 3,
	"hawkr.discovery.v1alpha1.HomeBlockKind.HOME_BLOCK_KIND_RECOMMENDED_SELLERS": 2,
	"hawkr.discovery.v1alpha1.HomeBlockKind.HOME_BLOCK_KIND_UNSPECIFIED": 0,
	"hawkr.identity.v1alpha1.Role.ROLE_SELLER": 1,
	"hawkr.identity.v1alpha1.Role.ROLE_UNSPECIFIED": 0,
	"hawkr.media.v1alpha1.RejectReason.REJECT_REASON_CHECKSUM_MISMATCH": 3,
	"hawkr.media.v1alpha1.RejectReason.REJECT_REASON_EXPIRED": 5,
	"hawkr.media.v1alpha1.RejectReason.REJECT_REASON_PROCESSING_FAILED": 4,
	"hawkr.media.v1alpha1.RejectReason.REJECT_REASON_SIZE_MISMATCH": 2,
	"hawkr.media.v1alpha1.RejectReason.REJECT_REASON_UNRECOGNIZED_FORMAT": 1,
	"hawkr.media.v1alpha1.RejectReason.REJECT_REASON_UNSPECIFIED": 0,
	"hawkr.moderation.v1alpha1.EnforcementKind.ENFORCEMENT_KIND_ACCOUNT_SUSPENSION": 3,
	"hawkr.moderation.v1alpha1.EnforcementKind.ENFORCEMENT_KIND_BUYER_RESTRICTION": 2,
	"hawkr.moderation.v1alpha1.EnforcementKind.ENFORCEMENT_KIND_HIDDEN_CONTENT": 4,
	"hawkr.moderation.v1alpha1.EnforcementKind.ENFORCEMENT_KIND_UNSPECIFIED": 0,
	"hawkr.moderation.v1alpha1.EnforcementKind.ENFORCEMENT_KIND_WARNING": 1,
	"hawkr.moderation.v1alpha1.EnforcementState.ENFORCEMENT_STATE_ACTIVE": 1,
	"hawkr.moderation.v1alpha1.EnforcementState.ENFORCEMENT_STATE_ENDED": 2,
	"hawkr.moderation.v1alpha1.EnforcementState.ENFORCEMENT_STATE_REVOKED": 3,
	"hawkr.moderation.v1alpha1.EnforcementState.ENFORCEMENT_STATE_UNSPECIFIED": 0,
	"hawkr.moderation.v1alpha1.MeasureBasis.MEASURE_BASIS_CONTRACT": 3,
	"hawkr.moderation.v1alpha1.MeasureBasis.MEASURE_BASIS_RISK": 2,
	"hawkr.moderation.v1alpha1.MeasureBasis.MEASURE_BASIS_UNSPECIFIED": 0,
	"hawkr.moderation.v1alpha1.MeasureBasis.MEASURE_BASIS_VIOLATION": 1,
	"hawkr.moderation.v1alpha1.MeasureRequestKind.MEASURE_REQUEST_KIND_APPEAL": 1,
	"hawkr.moderation.v1alpha1.MeasureRequestKind.MEASURE_REQUEST_KIND_REMEDIATION": 2,
	"hawkr.moderation.v1alpha1.MeasureRequestKind.MEASURE_REQUEST_KIND_UNSPECIFIED": 0,
	"hawkr.moderation.v1alpha1.MeasureRequestState.MEASURE_REQUEST_STATE_ACCEPTED": 2,
	"hawkr.moderation.v1alpha1.MeasureRequestState.MEASURE_REQUEST_STATE_CLOSED": 4,
	"hawkr.moderation.v1alpha1.MeasureRequestState.MEASURE_REQUEST_STATE_PENDING": 1,
	"hawkr.moderation.v1alpha1.MeasureRequestState.MEASURE_REQUEST_STATE_REJECTED": 3,
	"hawkr.moderation.v1alpha1.MeasureRequestState.MEASURE_REQUEST_STATE_UNSPECIFIED": 0,
	"hawkr.moderation.v1alpha1.MeasureState.MEASURE_STATE_ACTIVE": 2,
	"hawkr.moderation.v1alpha1.MeasureState.MEASURE_STATE_ENDED": 3,
	"hawkr.moderation.v1alpha1.MeasureState.MEASURE_STATE_ISSUED": 1,
	"hawkr.moderation.v1alpha1.MeasureState.MEASURE_STATE_REVOKED": 4,
	"hawkr.moderation.v1alpha1.MeasureState.MEASURE_STATE_SCHEDULED": 5,
	"hawkr.moderation.v1alpha1.MeasureState.MEASURE_STATE_UNSPECIFIED": 0,
	"hawkr.moderation.v1alpha1.ReportOutcome.REPORT_OUTCOME_ABUSIVE": 5,
	"hawkr.moderation.v1alpha1.ReportOutcome.REPORT_OUTCOME_DUPLICATE": 4,
	"hawkr.moderation.v1alpha1.ReportOutcome.REPORT_OUTCOME_INSUFFICIENT": 3,
	"hawkr.moderation.v1alpha1.ReportOutcome.REPORT_OUTCOME_NO_VIOLATION": 2,
	"hawkr.moderation.v1alpha1.ReportOutcome.REPORT_OUTCOME_UNSPECIFIED": 0,
	"hawkr.moderation.v1alpha1.ReportOutcome.REPORT_OUTCOME_VIOLATION": 1,
	"hawkr.moderation.v1alpha1.RevokeReason.REVOKE_REASON_ADMIN_CORRECTION": 2,
	"hawkr.moderation.v1alpha1.RevokeReason.REVOKE_REASON_APPEAL_ACCEPTED": 1,
	"hawkr.moderation.v1alpha1.RevokeReason.REVOKE_REASON_CASCADED": 5,
	"hawkr.moderation.v1alpha1.RevokeReason.REVOKE_REASON_EXTERNAL_DECISION": 3,
	"hawkr.moderation.v1alpha1.RevokeReason.REVOKE_REASON_OTHER": 4,
	"hawkr.moderation.v1alpha1.RevokeReason.REVOKE_REASON_UNSPECIFIED": 0,
	"hawkr.moderation.v1alpha1.RiskGround.RISK_GROUND_EXTERNAL_ORDER": 8,
	"hawkr.moderation.v1alpha1.RiskGround.RISK_GROUND_FOOD_SAFETY": 2,
	"hawkr.moderation.v1alpha1.RiskGround.RISK_GROUND_FRAUD": 3,
	"hawkr.moderation.v1alpha1.RiskGround.RISK_GROUND_FULFILLMENT": 7,
	"hawkr.moderation.v1alpha1.RiskGround.RISK_GROUND_INFRINGEMENT": 5,
	"hawkr.moderation.v1alpha1.RiskGround.RISK_GROUND_PERSONAL_DATA": 4,
	"hawkr.moderation.v1alpha1.RiskGround.RISK_GROUND_SECURITY": 6,
	"hawkr.moderation.v1alpha1.RiskGround.RISK_GROUND_TRANSACTION": 1,
	"hawkr.moderation.v1alpha1.RiskGround.RISK_GROUND_UNSPECIFIED": 0,
	"hawkr.moderation.v1alpha1.TerminationGround.TERMINATION_GROUND_BANKRUPTCY": 5,
	"hawkr.moderation.v1alpha1.TerminationGround.TERMINATION_GROUND_CEASED_BUSINESS": 3,
	"hawkr.moderation.v1alpha1.TerminationGround.TERMINATION_GROUND_DISSOLUTION": 4,
	"hawkr.moderation.v1alpha1.TerminationGround.TERMINATION_GROUND_FOOD_SAFETY_INCIDENT": 7,
	"hawkr.moderation.v1alpha1.TerminationGround.TERMINATION_GROUND_FRAUD": 8,
	"hawkr.moderation.v1alpha1.TerminationGround.TERMINATION_GROUND_LICENSE_REVOKED": 6,
	"hawkr.moderation.v1alpha1.TerminationGround.TERMINATION_GROUND_LINKED_ACCOUNT": 11,
	"hawkr.moderation.v1alpha1.TerminationGround.TERMINATION_GROUND_MATERIAL_BREACH": 2,
	"hawkr.moderation.v1alpha1.TerminationGround.TERMINATION_GROUND_NOTICE": 1,
	"hawkr.moderation.v1alpha1.TerminationGround.TERMINATION_GROUND_OTHER_SERIOUS": 10,
	"hawkr.moderation.v1alpha1.TerminationGround.TERMINATION_GROUND_PLATFORM_SECURITY": 9,
	"hawkr.moderation.v1alpha1.TerminationGround.TERMINATION_GROUND_UNSPECIFIED": 0,
	"hawkr.moderation.v1alpha1.ViolationSeverity.VIOLATION_SEVERITY_CRITICAL": 4,
	"hawkr.moderation.v1alpha1.ViolationSeverity.VIOLATION_SEVERITY_HIGH": 3,
	"hawkr.moderation.v1alpha1.ViolationSeverity.VIOLATION_SEVERITY_LOW": 1,
	"hawkr.moderation.v1alpha1.ViolationSeverity.VIOLATION_SEVERITY_MEDIUM": 2,
	"hawkr.moderation.v1alpha1.ViolationSeverity.VIOLATION_SEVERITY_UNSPECIFIED": 0,
	"hawkr.notification.v1alpha1.NotificationCategory.NOTIFICATION_CATEGORY_ACCOUNT": 6,
	"hawkr.notification.v1alpha1.NotificationCategory.NOTIFICATION_CATEGORY_AFTERSALES": 4,
	"hawkr.notification.v1alpha1.NotificationCategory.NOTIFICATION_CATEGORY_ANNOUNCEMENT": 15,
	"hawkr.notification.v1alpha1.NotificationCategory.NOTIFICATION_CATEGORY_CHAT": 7,
	"hawkr.notification.v1alpha1.NotificationCategory.NOTIFICATION_CATEGORY_COMMENT": 9,
	"hawkr.notification.v1alpha1.NotificationCategory.NOTIFICATION_CATEGORY_COUPON": 13,
	"hawkr.notification.v1alpha1.NotificationCategory.NOTIFICATION_CATEGORY_FOLLOW": 11,
	"hawkr.notification.v1alpha1.NotificationCategory.NOTIFICATION_CATEGORY_FOLLOWED_STORE_POST": 12,
	"hawkr.notification.v1alpha1.NotificationCategory.NOTIFICATION_CATEGORY_LIKE": 10,
	"hawkr.notification.v1alpha1.NotificationCategory.NOTIFICATION_CATEGORY_ORDER": 1,
	"hawkr.notification.v1alpha1.NotificationCategory.NOTIFICATION_CATEGORY_PAYOUT": 5,
	"hawkr.notification.v1alpha1.NotificationCategory.NOTIFICATION_CATEGORY_PROCUREMENT": 16,
	"hawkr.notification.v1alpha1.NotificationCategory.NOTIFICATION_CATEGORY_RESTOCK": 14,
	"hawkr.notification.v1alpha1.NotificationCategory.NOTIFICATION_CATEGORY_REVIEW": 8,
	"hawkr.notification.v1alpha1.NotificationCategory.NOTIFICATION_CATEGORY_UNSPECIFIED": 0,
	"hawkr.notification.v1alpha1.NotificationChannel.NOTIFICATION_CHANNEL_EMAIL": 3,
	"hawkr.notification.v1alpha1.NotificationChannel.NOTIFICATION_CHANNEL_INBOX": 1,
	"hawkr.notification.v1alpha1.NotificationChannel.NOTIFICATION_CHANNEL_PUSH": 2,
	"hawkr.notification.v1alpha1.NotificationChannel.NOTIFICATION_CHANNEL_UNSPECIFIED": 0,
	"hawkr.ordering.v1alpha1.AfterSaleType.AFTER_SALE_TYPE_NOT_RECEIVED": 2,
	"hawkr.ordering.v1alpha1.AfterSaleType.AFTER_SALE_TYPE_RETURN": 1,
	"hawkr.ordering.v1alpha1.AfterSaleType.AFTER_SALE_TYPE_UNSPECIFIED": 0,
	"hawkr.ordering.v1alpha1.Carrier.CARRIER_BLACK_CAT": 1,
	"hawkr.ordering.v1alpha1.Carrier.CARRIER_CHUNGHWA_POST": 3,
	"hawkr.ordering.v1alpha1.Carrier.CARRIER_ECAN": 5,
	"hawkr.ordering.v1alpha1.Carrier.CARRIER_FAMILY_MART": 7,
	"hawkr.ordering.v1alpha1.Carrier.CARRIER_HILIFE": 8,
	"hawkr.ordering.v1alpha1.Carrier.CARRIER_HSINCHU_LOGISTICS": 2,
	"hawkr.ordering.v1alpha1.Carrier.CARRIER_KERRY_TJ_LOGISTICS": 4,
	"hawkr.ordering.v1alpha1.Carrier.CARRIER_OK_MART": 9,
	"hawkr.ordering.v1alpha1.Carrier.CARRIER_OTHER": 10,
	"hawkr.ordering.v1alpha1.Carrier.CARRIER_SEVEN_ELEVEN": 6,
	"hawkr.ordering.v1alpha1.Carrier.CARRIER_UNSPECIFIED": 0,
	"hawkr.ordering.v1alpha1.NotReceivedReportStatus.NOT_RECEIVED_REPORT_STATUS_APPROVED": 2,
	"hawkr.ordering.v1alpha1.NotReceivedReportStatus.NOT_RECEIVED_REPORT_STATUS_REJECTED": 3,
	"hawkr.ordering.v1alpha1.NotReceivedReportStatus.NOT_RECEIVED_REPORT_STATUS_REPORTED": 1,
	"hawkr.ordering.v1alpha1.NotReceivedReportStatus.NOT_RECEIVED_REPORT_STATUS_UNSPECIFIED": 0,
	"hawkr.ordering.v1alpha1.NotReceivedReportStatus.NOT_RECEIVED_REPORT_STATUS_WITHDRAWN": 4,
	"hawkr.ordering.v1alpha1.OrderCancellationReason.ORDER_CANCELLATION_REASON_BUYER_REQUESTED": 6,
	"hawkr.ordering.v1alpha1.OrderCancellationReason.ORDER_CANCELLATION_REASON_CHECKOUT_GROUP_CANCELLED": 3,
	"hawkr.ordering.v1alpha1.OrderCancellationReason.ORDER_CANCELLATION_REASON_HANDLING_OVERDUE": 4,
	"hawkr.ordering.v1alpha1.OrderCancellationReason.ORDER_CANCELLATION_REASON_PAYMENT_TIMEOUT": 1,
	"hawkr.ordering.v1alpha1.OrderCancellationReason.ORDER_CANCELLATION_REASON_SELLER_CANCELLED": 5,
	"hawkr.ordering.v1alpha1.OrderCancellationReason.ORDER_CANCELLATION_REASON_STORE_SUSPENDED": 2,
	"hawkr.ordering.v1alpha1.OrderCancellationReason.ORDER_CANCELLATION_REASON_STORE_TERMINATED": 7,
	"hawkr.ordering.v1alpha1.OrderCancellationReason.ORDER_CANCELLATION_REASON_UNSPECIFIED": 0,
	"hawkr.ordering.v1alpha1.OrderCancellationRole.ORDER_CANCELLATION_ROLE_BUYER": 1,
	"hawkr.ordering.v1alpha1.OrderCancellationRole.ORDER_CANCELLATION_ROLE_SELLER": 2,
	"hawkr.ordering.v1alpha1.OrderCancellationRole.ORDER_CANCELLATION_ROLE_SYSTEM": 3,
	"hawkr.ordering.v1alpha1.OrderCancellationRole.ORDER_CANCELLATION_ROLE_UNSPECIFIED": 0,
	"hawkr.ordering.v1alpha1.OrderRefundState.ORDER_REFUND_STATE_IN_PROGRESS": 1,
	"hawkr.ordering.v1alpha1.OrderRefundState.ORDER_REFUND_STATE_NOT_COMPLETED": 3,
	"hawkr.ordering.v1alpha1.OrderRefundState.ORDER_REFUND_STATE_REFUNDED": 2,
	"hawkr.ordering.v1alpha1.OrderRefundState.ORDER_REFUND_STATE_REVOKED": 4,
	"hawkr.ordering.v1alpha1.OrderRefundState.ORDER_REFUND_STATE_UNSPECIFIED": 0,
	"hawkr.ordering.v1alpha1.OrderSource.ORDER_SOURCE_CATALOG": 1,
	"hawkr.ordering.v1alpha1.OrderSource.ORDER_SOURCE_QUOTE": 2,
	"hawkr.ordering.v1alpha1.OrderSource.ORDER_SOURCE_UNSPECIFIED": 0,
	"hawkr.ordering.v1alpha1.OrderStatus.ORDER_STATUS_CANCELLED": 5,
	"hawkr.ordering.v1alpha1.OrderStatus.ORDER_STATUS_COMPLETED": 4,
	"hawkr.ordering.v1alpha1.OrderStatus.ORDER_STATUS_PAID": 2,
	"hawkr.ordering.v1alpha1.OrderStatus.ORDER_STATUS_PENDING_PAYMENT": 1,
	"hawkr.ordering.v1alpha1.OrderStatus.ORDER_STATUS_SHIPPED": 3,
	"hawkr.ordering.v1alpha1.OrderStatus.ORDER_STATUS_UNSPECIFIED": 0,
	"hawkr.ordering.v1alpha1.ReturnReason.RETURN_REASON_CHANGE_OF_MIND": 4,
	"hawkr.ordering.v1alpha1.ReturnReason.RETURN_REASON_DEFECTIVE": 1,
	"hawkr.ordering.v1alpha1.ReturnReason.RETURN_REASON_NOT_AS_DESCRIBED": 3,
	"hawkr.ordering.v1alpha1.ReturnReason.RETURN_REASON_OTHER": 5,
	"hawkr.ordering.v1alpha1.ReturnReason.RETURN_REASON_UNSPECIFIED": 0,
	"hawkr.ordering.v1alpha1.ReturnReason.RETURN_REASON_WRONG_ITEM": 2,
	"hawkr.ordering.v1alpha1.ReturnRequestStatus.RETURN_REQUEST_STATUS_APPROVED": 2,
	"hawkr.ordering.v1alpha1.ReturnRequestStatus.RETURN_REQUEST_STATUS_LAPSED": 7,
	"hawkr.ordering.v1alpha1.ReturnRequestStatus.RETURN_REQUEST_STATUS_RECEIVED": 4,
	"hawkr.ordering.v1alpha1.ReturnRequestStatus.RETURN_REQUEST_STATUS_REJECTED": 5,
	"hawkr.ordering.v1alpha1.ReturnRequestStatus.RETURN_REQUEST_STATUS_REQUESTED": 1,
	"hawkr.ordering.v1alpha1.ReturnRequestStatus.RETURN_REQUEST_STATUS_SHIPPED_BACK": 3,
	"hawkr.ordering.v1alpha1.ReturnRequestStatus.RETURN_REQUEST_STATUS_UNSPECIFIED": 0,
	"hawkr.ordering.v1alpha1.ReturnRequestStatus.RETURN_REQUEST_STATUS_WITHDRAWN": 6,
	"hawkr.ordering.v1alpha1.ReturnShippingPayer.RETURN_SHIPPING_PAYER_BUYER": 1,
	"hawkr.ordering.v1alpha1.ReturnShippingPayer.RETURN_SHIPPING_PAYER_SELLER": 2,
	"hawkr.ordering.v1alpha1.ReturnShippingPayer.RETURN_SHIPPING_PAYER_UNSPECIFIED": 0,
	"hawkr.payment.v1alpha1.EarningsHoldReason.EARNINGS_HOLD_REASON_ORDER_NOT_COMPLETED": 3,
	"hawkr.payment.v1alpha1.EarningsHoldReason.EARNINGS_HOLD_REASON_PAYOUT_ACCOUNT_INACTIVE": 1,
	"hawkr.payment.v1alpha1.EarningsHoldReason.EARNINGS_HOLD_REASON_PROCESSING": 2,
	"hawkr.payment.v1alpha1.EarningsHoldReason.EARNINGS_HOLD_REASON_UNSPECIFIED": 0,
	"hawkr.payment.v1alpha1.PaymentAccountStatus.PAYMENT_ACCOUNT_STATUS_ACTION_REQUIRED": 3,
	"hawkr.payment.v1alpha1.PaymentAccountStatus.PAYMENT_ACCOUNT_STATUS_DISABLED": 5,
	"hawkr.payment.v1alpha1.PaymentAccountStatus.PAYMENT_ACCOUNT_STATUS_ENABLED": 4,
	"hawkr.payment.v1alpha1.PaymentAccountStatus.PAYMENT_ACCOUNT_STATUS_NOT_CREATED": 1,
	"hawkr.payment.v1alpha1.PaymentAccountStatus.PAYMENT_ACCOUNT_STATUS_UNDER_REVIEW": 2,
	"hawkr.payment.v1alpha1.PaymentAccountStatus.PAYMENT_ACCOUNT_STATUS_UNSPECIFIED": 0,
	"hawkr.payment.v1alpha1.PaymentAnomalyKind.PAYMENT_ANOMALY_KIND_MOVEMENT": 3,
	"hawkr.payment.v1alpha1.PaymentAnomalyKind.PAYMENT_ANOMALY_KIND_PAYMENT": 1,
	"hawkr.payment.v1alpha1.PaymentAnomalyKind.PAYMENT_ANOMALY_KIND_REFUND": 2,
	"hawkr.payment.v1alpha1.PaymentAnomalyKind.PAYMENT_ANOMALY_KIND_UNSPECIFIED": 0,
	"hawkr.payment.v1alpha1.PaymentAnomalyOutcome.PAYMENT_ANOMALY_OUTCOME_FAILED": 2,
	"hawkr.payment.v1alpha1.PaymentAnomalyOutcome.PAYMENT_ANOMALY_OUTCOME_SUCCEEDED": 1,
	"hawkr.payment.v1alpha1.PaymentAnomalyOutcome.PAYMENT_ANOMALY_OUTCOME_UNSPECIFIED": 0,
	"hawkr.payment.v1alpha1.PaymentAnomalyResolutionReason.PAYMENT_ANOMALY_RESOLUTION_REASON_DUPLICATE": 3,
	"hawkr.payment.v1alpha1.PaymentAnomalyResolutionReason.PAYMENT_ANOMALY_RESOLUTION_REASON_OTHER": 4,
	"hawkr.payment.v1alpha1.PaymentAnomalyResolutionReason.PAYMENT_ANOMALY_RESOLUTION_REASON_PROVIDER_EXECUTED_NOT_RECORDED": 1,
	"hawkr.payment.v1alpha1.PaymentAnomalyResolutionReason.PAYMENT_ANOMALY_RESOLUTION_REASON_PROVIDER_NOT_EXECUTED": 2,
	"hawkr.payment.v1alpha1.PaymentAnomalyResolutionReason.PAYMENT_ANOMALY_RESOLUTION_REASON_UNSPECIFIED": 0,
	"hawkr.payment.v1alpha1.PaymentDisputeStatus.PAYMENT_DISPUTE_STATUS_CLOSED": 4,
	"hawkr.payment.v1alpha1.PaymentDisputeStatus.PAYMENT_DISPUTE_STATUS_LOST": 3,
	"hawkr.payment.v1alpha1.PaymentDisputeStatus.PAYMENT_DISPUTE_STATUS_OPEN": 1,
	"hawkr.payment.v1alpha1.PaymentDisputeStatus.PAYMENT_DISPUTE_STATUS_UNSPECIFIED": 0,
	"hawkr.payment.v1alpha1.PaymentDisputeStatus.PAYMENT_DISPUTE_STATUS_WON": 2,
	"hawkr.payment.v1alpha1.PaymentMovementKind.PAYMENT_MOVEMENT_KIND_REVERSAL": 2,
	"hawkr.payment.v1alpha1.PaymentMovementKind.PAYMENT_MOVEMENT_KIND_TRANSFER": 1,
	"hawkr.payment.v1alpha1.PaymentMovementKind.PAYMENT_MOVEMENT_KIND_UNSPECIFIED": 0,
	"hawkr.payment.v1alpha1.PaymentMovementStatus.PAYMENT_MOVEMENT_STATUS_ANOMALY": 4,
	"hawkr.payment.v1alpha1.PaymentMovementStatus.PAYMENT_MOVEMENT_STATUS_CALLING": 1,
	"hawkr.payment.v1alpha1.PaymentMovementStatus.PAYMENT_MOVEMENT_STATUS_FAILED": 3,
	"hawkr.payment.v1alpha1.PaymentMovementStatus.PAYMENT_MOVEMENT_STATUS_SUCCEEDED": 2,
	"hawkr.payment.v1alpha1.PaymentMovementStatus.PAYMENT_MOVEMENT_STATUS_UNSPECIFIED": 0,
	"hawkr.payment.v1alpha1.PaymentRefundStatus.PAYMENT_REFUND_STATUS_ANOMALY": 5,
	"hawkr.payment.v1alpha1.PaymentRefundStatus.PAYMENT_REFUND_STATUS_NEEDS_ACTION": 4,
	"hawkr.payment.v1alpha1.PaymentRefundStatus.PAYMENT_REFUND_STATUS_PENDING": 1,
	"hawkr.payment.v1alpha1.PaymentRefundStatus.PAYMENT_REFUND_STATUS_RECOVERED_BY_DISPUTE": 7,
	"hawkr.payment.v1alpha1.PaymentRefundStatus.PAYMENT_REFUND_STATUS_REFUNDED_EXTERNALLY": 6,
	"hawkr.payment.v1alpha1.PaymentRefundStatus.PAYMENT_REFUND_STATUS_REFUNDING": 2,
	"hawkr.payment.v1alpha1.PaymentRefundStatus.PAYMENT_REFUND_STATUS_SUCCEEDED": 3,
	"hawkr.payment.v1alpha1.PaymentRefundStatus.PAYMENT_REFUND_STATUS_UNSPECIFIED": 0,
	"hawkr.payment.v1alpha1.PaymentRefundStatus.PAYMENT_REFUND_STATUS_WAIVED": 8,
	"hawkr.payment.v1alpha1.PaymentStatus.PAYMENT_STATUS_ANOMALY": 7,
	"hawkr.payment.v1alpha1.PaymentStatus.PAYMENT_STATUS_AWAITING_PAYMENT": 2,
	"hawkr.payment.v1alpha1.PaymentStatus.PAYMENT_STATUS_CANCELED": 5,
	"hawkr.payment.v1alpha1.PaymentStatus.PAYMENT_STATUS_CREATE_FAILED": 6,
	"hawkr.payment.v1alpha1.PaymentStatus.PAYMENT_STATUS_CREATING": 1,
	"hawkr.payment.v1alpha1.PaymentStatus.PAYMENT_STATUS_PROCESSING": 3,
	"hawkr.payment.v1alpha1.PaymentStatus.PAYMENT_STATUS_SUCCEEDED": 4,
	"hawkr.payment.v1alpha1.PaymentStatus.PAYMENT_STATUS_UNSPECIFIED": 0,
	"hawkr.payment.v1alpha1.RequirementCollection.REQUIREMENT_COLLECTION_PLATFORM": 2,
	"hawkr.payment.v1alpha1.RequirementCollection.REQUIREMENT_COLLECTION_PROVIDER": 1,
	"hawkr.payment.v1alpha1.RequirementCollection.REQUIREMENT_COLLECTION_UNSPECIFIED": 0,
	"hawkr.payment.v1alpha1.SettlementBlockedReason.SETTLEMENT_BLOCKED_REASON_ACCOUNT_INACTIVE": 2,
	"hawkr.payment.v1alpha1.SettlementBlockedReason.SETTLEMENT_BLOCKED_REASON_FACTS_PENDING": 1,
	"hawkr.payment.v1alpha1.SettlementBlockedReason.SETTLEMENT_BLOCKED_REASON_PLATFORM_BALANCE": 4,
	"hawkr.payment.v1alpha1.SettlementBlockedReason.SETTLEMENT_BLOCKED_REASON_PROVIDER_REFUSED": 3,
	"hawkr.payment.v1alpha1.SettlementBlockedReason.SETTLEMENT_BLOCKED_REASON_PROVIDER_THROTTLED": 5,
	"hawkr.payment.v1alpha1.SettlementBlockedReason.SETTLEMENT_BLOCKED_REASON_RECONCILE_ERROR": 6,
	"hawkr.payment.v1alpha1.SettlementBlockedReason.SETTLEMENT_BLOCKED_REASON_SOURCE_CAPACITY": 7,
	"hawkr.payment.v1alpha1.SettlementBlockedReason.SETTLEMENT_BLOCKED_REASON_UNSPECIFIED": 0,
	"hawkr.procurement.v1alpha1.CancelDisposition.CANCEL_DISPOSITION_ALREADY_CANCELLED": 2,
	"hawkr.procurement.v1alpha1.CancelDisposition.CANCEL_DISPOSITION_ALREADY_TERMINAL": 3,
	"hawkr.procurement.v1alpha1.CancelDisposition.CANCEL_DISPOSITION_REQUESTED": 1,
	"hawkr.procurement.v1alpha1.CancelDisposition.CANCEL_DISPOSITION_TOO_LATE": 4,
	"hawkr.procurement.v1alpha1.CancelDisposition.CANCEL_DISPOSITION_UNSPECIFIED": 0,
	"hawkr.procurement.v1alpha1.QuoteAcceptability.QUOTE_ACCEPTABILITY_ACCEPTABLE": 1,
	"hawkr.procurement.v1alpha1.QuoteAcceptability.QUOTE_ACCEPTABILITY_EXPIRED": 2,
	"hawkr.procurement.v1alpha1.QuoteAcceptability.QUOTE_ACCEPTABILITY_INELIGIBLE": 5,
	"hawkr.procurement.v1alpha1.QuoteAcceptability.QUOTE_ACCEPTABILITY_REQUEST_CHANGED": 6,
	"hawkr.procurement.v1alpha1.QuoteAcceptability.QUOTE_ACCEPTABILITY_SUPERSEDED": 4,
	"hawkr.procurement.v1alpha1.QuoteAcceptability.QUOTE_ACCEPTABILITY_UNSPECIFIED": 0,
	"hawkr.procurement.v1alpha1.QuoteAcceptability.QUOTE_ACCEPTABILITY_WITHDRAWN": 3,
	"hawkr.procurement.v1alpha1.RejectionReason.REJECTION_REASON_BUDGET_RANGE": 4,
	"hawkr.procurement.v1alpha1.RejectionReason.REJECTION_REASON_DATE_FORMAT": 7,
	"hawkr.procurement.v1alpha1.RejectionReason.REJECTION_REASON_DATE_MISSING_YEAR": 8,
	"hawkr.procurement.v1alpha1.RejectionReason.REJECTION_REASON_DATE_PAST": 9,
	"hawkr.procurement.v1alpha1.RejectionReason.REJECTION_REASON_DATE_TOO_FAR": 10,
	"hawkr.procurement.v1alpha1.RejectionReason.REJECTION_REASON_EMPTY": 1,
	"hawkr.procurement.v1alpha1.RejectionReason.REJECTION_REASON_QUANTITY_NOT_INTEGER": 14,
	"hawkr.procurement.v1alpha1.RejectionReason.REJECTION_REASON_QUANTITY_RANGE": 3,
	"hawkr.procurement.v1alpha1.RejectionReason.REJECTION_REASON_RESOLUTION_NO_ITEM": 11,
	"hawkr.procurement.v1alpha1.RejectionReason.REJECTION_REASON_RESOLUTION_NO_LABEL": 12,
	"hawkr.procurement.v1alpha1.RejectionReason.REJECTION_REASON_RESOLUTION_UNKNOWN_KIND": 13,
	"hawkr.procurement.v1alpha1.RejectionReason.REJECTION_REASON_TRUNCATED": 2,
	"hawkr.procurement.v1alpha1.RejectionReason.REJECTION_REASON_UNIT_NOT_ALLOWED": 5,
	"hawkr.procurement.v1alpha1.RejectionReason.REJECTION_REASON_UNSPECIFIED": 0,
	"hawkr.procurement.v1alpha1.RunFailureReason.RUN_FAILURE_REASON_ANSWER_REJECTED": 7,
	"hawkr.procurement.v1alpha1.RunFailureReason.RUN_FAILURE_REASON_ITEM_CATEGORY_UNAVAILABLE": 6,
	"hawkr.procurement.v1alpha1.RunFailureReason.RUN_FAILURE_REASON_MODEL_UNAVAILABLE": 5,
	"hawkr.procurement.v1alpha1.RunFailureReason.RUN_FAILURE_REASON_SEARCH_FAILED": 2,
	"hawkr.procurement.v1alpha1.RunFailureReason.RUN_FAILURE_REASON_TURN_PIPELINE_ERROR": 3,
	"hawkr.procurement.v1alpha1.RunFailureReason.RUN_FAILURE_REASON_UNSPECIFIED": 0,
	"hawkr.procurement.v1alpha1.RunFailureReason.RUN_FAILURE_REASON_WORKER_LOST": 1,
	"hawkr.procurement.v1alpha1.SellerResponseStatus.SELLER_RESPONSE_STATUS_ACTIVE": 1,
	"hawkr.procurement.v1alpha1.SellerResponseStatus.SELLER_RESPONSE_STATUS_EXPIRED": 4,
	"hawkr.procurement.v1alpha1.SellerResponseStatus.SELLER_RESPONSE_STATUS_SUPERSEDED": 2,
	"hawkr.procurement.v1alpha1.SellerResponseStatus.SELLER_RESPONSE_STATUS_UNSPECIFIED": 0,
	"hawkr.procurement.v1alpha1.SellerResponseStatus.SELLER_RESPONSE_STATUS_WITHDRAWN": 3,
	"hawkr.procurement.v1alpha1.StepStatus.STEP_STATUS_CANCELLED": 7,
	"hawkr.procurement.v1alpha1.StepStatus.STEP_STATUS_FAILED": 5,
	"hawkr.procurement.v1alpha1.StepStatus.STEP_STATUS_PENDING": 1,
	"hawkr.procurement.v1alpha1.StepStatus.STEP_STATUS_RUNNING": 2,
	"hawkr.procurement.v1alpha1.StepStatus.STEP_STATUS_SKIPPED": 6,
	"hawkr.procurement.v1alpha1.StepStatus.STEP_STATUS_SUCCEEDED": 4,
	"hawkr.procurement.v1alpha1.StepStatus.STEP_STATUS_UNSPECIFIED": 0,
	"hawkr.procurement.v1alpha1.StepStatus.STEP_STATUS_WAITING_FOR_INPUT": 3,
	"hawkr.procurement.v1alpha1.WriteClosedReason.WRITE_CLOSED_REASON_ACTIVE_ACCEPTANCE": 3,
	"hawkr.procurement.v1alpha1.WriteClosedReason.WRITE_CLOSED_REASON_DEADLINE_PASSED": 4,
	"hawkr.procurement.v1alpha1.WriteClosedReason.WRITE_CLOSED_REASON_DECLINED": 1,
	"hawkr.procurement.v1alpha1.WriteClosedReason.WRITE_CLOSED_REASON_REQUESTER_DELETED": 2,
	"hawkr.procurement.v1alpha1.WriteClosedReason.WRITE_CLOSED_REASON_REQUEST_CHANGED": 5,
	"hawkr.procurement.v1alpha1.WriteClosedReason.WRITE_CLOSED_REASON_REQUEST_CLOSED": 6,
	"hawkr.procurement.v1alpha1.WriteClosedReason.WRITE_CLOSED_REASON_UNSPECIFIED": 0,
	"hawkr.seller.v1alpha1.InquiryKind.INQUIRY_KIND_EXPLANATION": 2,
	"hawkr.seller.v1alpha1.InquiryKind.INQUIRY_KIND_RECORDS": 1,
	"hawkr.seller.v1alpha1.InquiryKind.INQUIRY_KIND_UNSPECIFIED": 0,
	"hawkr.seller.v1alpha1.InquiryReplyChannel.INQUIRY_REPLY_CHANNEL_EMAIL": 2,
	"hawkr.seller.v1alpha1.InquiryReplyChannel.INQUIRY_REPLY_CHANNEL_MESSAGING": 3,
	"hawkr.seller.v1alpha1.InquiryReplyChannel.INQUIRY_REPLY_CHANNEL_OTHER": 4,
	"hawkr.seller.v1alpha1.InquiryReplyChannel.INQUIRY_REPLY_CHANNEL_PHONE": 1,
	"hawkr.seller.v1alpha1.InquiryReplyChannel.INQUIRY_REPLY_CHANNEL_SELLER_CENTER": 5,
	"hawkr.seller.v1alpha1.InquiryReplyChannel.INQUIRY_REPLY_CHANNEL_UNSPECIFIED": 0,
	"hawkr.seller.v1alpha1.InquiryState.INQUIRY_STATE_OPEN": 1,
	"hawkr.seller.v1alpha1.InquiryState.INQUIRY_STATE_REPLIED": 2,
	"hawkr.seller.v1alpha1.InquiryState.INQUIRY_STATE_UNSPECIFIED": 0,
	"hawkr.seller.v1alpha1.InquiryState.INQUIRY_STATE_WITHDRAWN": 3,
	"hawkr.seller.v1alpha1.KYCField.KYC_FIELD_BUSINESS_COMPANY_ADDRESS": 8,
	"hawkr.seller.v1alpha1.KYCField.KYC_FIELD_BUSINESS_COMPANY_DOCUMENTS": 7,
	"hawkr.seller.v1alpha1.KYCField.KYC_FIELD_BUSINESS_COMPANY_NAME": 3,
	"hawkr.seller.v1alpha1.KYCField.KYC_FIELD_BUSINESS_COMPANY_PHONE": 6,
	"hawkr.seller.v1alpha1.KYCField.KYC_FIELD_BUSINESS_COMPANY_REGISTER_DATE": 5,
	"hawkr.seller.v1alpha1.KYCField.KYC_FIELD_BUSINESS_TAX_ID": 4,
	"hawkr.seller.v1alpha1.KYCField.KYC_FIELD_PRODUCT_TYPE": 1,
	"hawkr.seller.v1alpha1.KYCField.KYC_FIELD_UNSPECIFIED": 0,
	"hawkr.seller.v1alpha1.KYCField.KYC_FIELD_WEBSITE_URL": 2,
	"hawkr.seller.v1alpha1.KYCStatus.KYC_STATUS_APPROVED": 3,
	"hawkr.seller.v1alpha1.KYCStatus.KYC_STATUS_CANCELLED": 5,
	"hawkr.seller.v1alpha1.KYCStatus.KYC_STATUS_DRAFT": 1,
	"hawkr.seller.v1alpha1.KYCStatus.KYC_STATUS_REJECTED": 4,
	"hawkr.seller.v1alpha1.KYCStatus.KYC_STATUS_SUBMITTED": 2,
	"hawkr.seller.v1alpha1.KYCStatus.KYC_STATUS_UNSPECIFIED": 0,
	"hawkr.seller.v1alpha1.MeasureKind.MEASURE_KIND_CONTENT_TAKEDOWN": 4,
	"hawkr.seller.v1alpha1.MeasureKind.MEASURE_KIND_SUSPENSION": 2,
	"hawkr.seller.v1alpha1.MeasureKind.MEASURE_KIND_TERMINATION": 3,
	"hawkr.seller.v1alpha1.MeasureKind.MEASURE_KIND_UNSPECIFIED": 0,
	"hawkr.seller.v1alpha1.MeasureKind.MEASURE_KIND_WARNING": 1,
	"hawkr.seller.v1alpha1.OnboardingAction.ONBOARDING_ACTION_CONTACT_SUPPORT": 5,
	"hawkr.seller.v1alpha1.OnboardingAction.ONBOARDING_ACTION_EDIT_PROFILE": 2,
	"hawkr.seller.v1alpha1.OnboardingAction.ONBOARDING_ACTION_EDIT_SHIPPING_FEE": 6,
	"hawkr.seller.v1alpha1.OnboardingAction.ONBOARDING_ACTION_NONE": 1,
	"hawkr.seller.v1alpha1.OnboardingAction.ONBOARDING_ACTION_START_PAYMENT_ONBOARDING": 4,
	"hawkr.seller.v1alpha1.OnboardingAction.ONBOARDING_ACTION_SUBMIT_CERTIFICATION": 3,
	"hawkr.seller.v1alpha1.OnboardingAction.ONBOARDING_ACTION_UNSPECIFIED": 0,
	"hawkr.seller.v1alpha1.OnboardingTaskId.ONBOARDING_TASK_ID_PAYMENT_ACCOUNT": 3,
	"hawkr.seller.v1alpha1.OnboardingTaskId.ONBOARDING_TASK_ID_PLATFORM_REVIEW": 2,
	"hawkr.seller.v1alpha1.OnboardingTaskId.ONBOARDING_TASK_ID_PROFILE": 1,
	"hawkr.seller.v1alpha1.OnboardingTaskId.ONBOARDING_TASK_ID_SHIPPING_FEE": 4,
	"hawkr.seller.v1alpha1.OnboardingTaskId.ONBOARDING_TASK_ID_UNSPECIFIED": 0,
	"hawkr.seller.v1alpha1.SellerRequirement.SELLER_REQUIREMENT_ADDRESS": 6,
	"hawkr.seller.v1alpha1.SellerRequirement.SELLER_REQUIREMENT_LOGO": 5,
	"hawkr.seller.v1alpha1.SellerRequirement.SELLER_REQUIREMENT_NOT_CLOSING": 7,
	"hawkr.seller.v1alpha1.SellerRequirement.SELLER_REQUIREMENT_NOT_SUSPENDED": 2,
	"hawkr.seller.v1alpha1.SellerRequirement.SELLER_REQUIREMENT_ONBOARDING_COMPLETE": 3,
	"hawkr.seller.v1alpha1.SellerRequirement.SELLER_REQUIREMENT_STORE_ACTIVE": 1,
	"hawkr.seller.v1alpha1.SellerRequirement.SELLER_REQUIREMENT_STORE_NAME": 4,
	"hawkr.seller.v1alpha1.SellerRequirement.SELLER_REQUIREMENT_UNSPECIFIED": 0,
	"hawkr.seller.v1alpha1.ShippingRateKind.SHIPPING_RATE_KIND_FLAT": 1,
	"hawkr.seller.v1alpha1.ShippingRateKind.SHIPPING_RATE_KIND_PER_ITEM": 2,
	"hawkr.seller.v1alpha1.ShippingRateKind.SHIPPING_RATE_KIND_UNSPECIFIED": 0,
	"hawkr.seller.v1alpha1.StoreField.STORE_FIELD_ADDRESS": 1,
	"hawkr.seller.v1alpha1.StoreField.STORE_FIELD_CONTACT_MOBILE": 3,
	"hawkr.seller.v1alpha1.StoreField.STORE_FIELD_CONTACT_NAME": 2,
	"hawkr.seller.v1alpha1.StoreField.STORE_FIELD_CONTACT_PHONE": 5,
	"hawkr.seller.v1alpha1.StoreField.STORE_FIELD_SUPPORT_EMAIL": 4,
	"hawkr.seller.v1alpha1.StoreField.STORE_FIELD_UNSPECIFIED": 0,
	"hawkr.social.v1alpha1.CommentState.COMMENT_STATE_DELETED": 2,
	"hawkr.social.v1alpha1.CommentState.COMMENT_STATE_HIDDEN": 3,
	"hawkr.social.v1alpha1.CommentState.COMMENT_STATE_UNSPECIFIED": 0,
	"hawkr.social.v1alpha1.CommentState.COMMENT_STATE_VISIBLE": 1,
};

const CODES: Readonly<Record<string, Code>> = {
	"UNKNOWN": Code.Unknown,
	"INVALID_ARGUMENT": Code.InvalidArgument,
	"DEADLINE_EXCEEDED": Code.DeadlineExceeded,
	"NOT_FOUND": Code.NotFound,
	"ALREADY_EXISTS": Code.AlreadyExists,
	"PERMISSION_DENIED": Code.PermissionDenied,
	"RESOURCE_EXHAUSTED": Code.ResourceExhausted,
	"FAILED_PRECONDITION": Code.FailedPrecondition,
	"ABORTED": Code.Aborted,
	"OUT_OF_RANGE": Code.OutOfRange,
	"UNIMPLEMENTED": Code.Unimplemented,
	"INTERNAL": Code.Internal,
	"UNAVAILABLE": Code.Unavailable,
	"DATA_LOSS": Code.DataLoss,
	"UNAUTHENTICATED": Code.Unauthenticated,
};

function num(enumName: string, name: string | number | undefined): number {
	const n = typeof name === "string" ? ENUM_NUMBER[enumName + "." + name] : undefined;
	if (n === undefined) throw new Error("unknown enum value " + String(name));
	return n;
}

/** 呼叫 c.fn 對應的生成函式；undefined 表示「沒有文字」。 */
export function goldenMessage(c: GoldenCase): UiMessage | undefined {
	const p = c.params ?? {};
	switch (c.fn) {
	case "admin.catalog.CollectionKind": {
		return adminCatalogCollectionKind(num("hawkr.admin.catalog.v1alpha1.CollectionKind", c.value));
	}
	case "admin.common.ContactRevealReason": {
		return adminCommonContactRevealReason(num("hawkr.admin.common.v1alpha1.ContactRevealReason", c.value));
	}
	case "admin.delegation.AuditOrigin": {
		return adminDelegationAuditOrigin(num("hawkr.admin.delegation.v1alpha1.AuditOrigin", c.value));
	}
	case "admin.delegation.AuthorizationAction": {
		return adminDelegationAuthorizationAction(num("hawkr.admin.delegation.v1alpha1.AuthorizationAction", c.value));
	}
	case "admin.delegation.AuthorizationSource": {
		return adminDelegationAuthorizationSource(num("hawkr.admin.delegation.v1alpha1.AuthorizationSource", c.value));
	}
	case "admin.delegation.AuthorizationSource.reference_hint": {
		return adminDelegationAuthorizationSourceReferenceHint(num("hawkr.admin.delegation.v1alpha1.AuthorizationSource", c.value));
	}
	case "admin.delegation.AuthorizationStatusFilter": {
		return adminDelegationAuthorizationStatusFilter(num("hawkr.admin.delegation.v1alpha1.AuthorizationStatusFilter", c.value));
	}
	case "admin.delegation.GrantOutcome": {
		return adminDelegationGrantOutcome(num("hawkr.admin.delegation.v1alpha1.GrantOutcome", c.value));
	}
	case "admin.delegation.GrantOutcome.saved_notice": {
		return adminDelegationGrantOutcomeSavedNotice(num("hawkr.admin.delegation.v1alpha1.GrantOutcome", c.value));
	}
	case "admin.delegation.PreflightDenial": {
		return adminDelegationPreflightDenial(num("hawkr.admin.delegation.v1alpha1.PreflightDenial", c.value));
	}
	case "admin.moderation.CaseReport.outcome_unset": {
		return adminModerationCaseReportOutcomeUnset();
	}
	case "admin.moderation.CorrectionEntry": {
		return adminModerationCorrectionEntry(num("hawkr.admin.moderation.v1alpha1.CorrectionEntry", c.value));
	}
	case "admin.moderation.LiftReason": {
		return adminModerationLiftReason(num("hawkr.admin.moderation.v1alpha1.LiftReason", c.value));
	}
	case "admin.moderation.LiftReason.hint": {
		return adminModerationLiftReasonHint(num("hawkr.admin.moderation.v1alpha1.LiftReason", c.value));
	}
	case "admin.moderation.MeasureKind.label": {
		return adminModerationMeasureKindLabel(num("hawkr.admin.moderation.v1alpha1.MeasureKind", c.value));
	}
	case "admin.moderation.ReportMark": {
		return adminModerationReportMark(num("hawkr.admin.moderation.v1alpha1.ReportMark", c.value));
	}
	case "admin.ordering.RecipientRevealReason": {
		return adminOrderingRecipientRevealReason(num("hawkr.admin.ordering.v1alpha1.RecipientRevealReason", c.value));
	}
	case "admin.ordering.ReturnRequest.refund_needs_handling": {
		return adminOrderingReturnRequestRefundNeedsHandling();
	}
	case "assistant.AssistantTool": {
		return assistantAssistantTool(num("hawkr.assistant.v1alpha1.AssistantTool", c.value));
	}
	case "buyer.Gender": {
		return buyerGender(num("hawkr.buyer.v1alpha1.Gender", c.value));
	}
	case "buyer.Profile.deleted_name": {
		return buyerProfileDeletedName();
	}
	case "buyer.Profile.gender_unset": {
		return buyerProfileGenderUnset();
	}
	case "catalog.HashtagMatch": {
		return catalogHashtagMatch(num("hawkr.catalog.v1alpha1.HashtagMatch", c.value));
	}
	case "catalog.Product.discontinued_notice": {
		return catalogProductDiscontinuedNotice();
	}
	case "catalog.ProductAvailability": {
		return catalogProductAvailability(num("hawkr.catalog.v1alpha1.ProductAvailability", c.value));
	}
	case "catalog.ProductSort": {
		return catalogProductSort(num("hawkr.catalog.v1alpha1.ProductSort", c.value));
	}
	case "catalog.ProductStatus": {
		return catalogProductStatus(num("hawkr.catalog.v1alpha1.ProductStatus", c.value));
	}
	case "chat.Message.unsupported_kind": {
		return chatMessageUnsupportedKind();
	}
	case "chat.Preview.erased": {
		return chatPreviewErased();
	}
	case "chat.Preview.hidden": {
		return chatPreviewHidden();
	}
	case "chat.Preview.image": {
		return chatPreviewImage();
	}
	case "common.PolicyCategory": {
		return commonPolicyCategory(num("hawkr.common.v1alpha1.PolicyCategory", c.value));
	}
	case "common.StoreCard.closed_store": {
		return commonStoreCardClosedStore();
	}
	case "common.StoreCardStatus": {
		return commonStoreCardStatus(num("hawkr.common.v1alpha1.StoreCardStatus", c.value));
	}
	case "common.SubjectKind": {
		return commonSubjectKind(num("hawkr.common.v1alpha1.SubjectKind", c.value));
	}
	case "common.Unit": {
		return commonUnit(num("hawkr.common.v1alpha1.Unit", c.value));
	}
	case "common.error": {
		return commonError(CODES[c.value ?? ""]);
	}
	case "common.unknown": {
		return commonUnknown();
	}
	case "coupon.CampaignStatus": {
		return couponCampaignStatus(num("hawkr.coupon.v1alpha1.CampaignStatus", c.value));
	}
	case "coupon.DiscountType": {
		return couponDiscountType(num("hawkr.coupon.v1alpha1.DiscountType", c.value));
	}
	case "coupon.TargetType": {
		return couponTargetType(num("hawkr.coupon.v1alpha1.TargetType", c.value));
	}
	case "coupon.VoucherOrigin": {
		return couponVoucherOrigin(num("hawkr.coupon.v1alpha1.VoucherOrigin", c.value));
	}
	case "coupon.VoucherStatus": {
		return couponVoucherStatus(num("hawkr.coupon.v1alpha1.VoucherStatus", c.value));
	}
	case "crm.CustomerSort": {
		return crmCustomerSort(num("hawkr.crm.v1alpha1.CustomerSort", c.value));
	}
	case "crm.CustomerType": {
		return crmCustomerType(num("hawkr.crm.v1alpha1.CustomerType", c.value));
	}
	case "delegation.AuditAction": {
		return delegationAuditAction(num("hawkr.delegation.v1alpha1.AuditAction", c.value));
	}
	case "delegation.AuditResourceType": {
		return delegationAuditResourceType(num("hawkr.delegation.v1alpha1.AuditResourceType", c.value));
	}
	case "delegation.AuditResult": {
		return delegationAuditResult(num("hawkr.delegation.v1alpha1.AuditResult", c.value));
	}
	case "delegation.AuditResult.diff_summary_empty": {
		return delegationAuditResultDiffSummaryEmpty(num("hawkr.delegation.v1alpha1.AuditResult", c.value));
	}
	case "delegation.AuditResult.no_diff_notice": {
		return delegationAuditResultNoDiffNotice(num("hawkr.delegation.v1alpha1.AuditResult", c.value));
	}
	case "delegation.Capability": {
		return delegationCapability(num("hawkr.delegation.v1alpha1.Capability", c.value));
	}
	case "delegation.DelegationReason": {
		return delegationDelegationReason(num("hawkr.delegation.v1alpha1.DelegationReason", c.value));
	}
	case "delegation.DelegationReason.seller_view": {
		return delegationDelegationReasonSellerView(num("hawkr.delegation.v1alpha1.DelegationReason", c.value));
	}
	case "delegation.DelegationStatus": {
		return delegationDelegationStatus(num("hawkr.delegation.v1alpha1.DelegationStatus", c.value));
	}
	case "delegation.DelegationStatus.duration_unknown": {
		return delegationDelegationStatusDurationUnknown(num("hawkr.delegation.v1alpha1.DelegationStatus", c.value));
	}
	case "delegation.DelegationStatus.open_end_text": {
		return delegationDelegationStatusOpenEndText(num("hawkr.delegation.v1alpha1.DelegationStatus", c.value));
	}
	case "delegation.RiskLevel": {
		return delegationRiskLevel(num("hawkr.delegation.v1alpha1.RiskLevel", c.value));
	}
	case "delegation.RiskLevel.operation_badge": {
		return delegationRiskLevelOperationBadge(num("hawkr.delegation.v1alpha1.RiskLevel", c.value));
	}
	case "delegation.SellerDelegationState": {
		return delegationSellerDelegationState(num("hawkr.delegation.v1alpha1.SellerDelegationState", c.value));
	}
	case "discovery.HomeBlockKind": {
		return discoveryHomeBlockKind(num("hawkr.discovery.v1alpha1.HomeBlockKind", c.value));
	}
	case "identity.Role": {
		return identityRole(num("hawkr.identity.v1alpha1.Role", c.value));
	}
	case "media.RejectReason": {
		return mediaRejectReason(num("hawkr.media.v1alpha1.RejectReason", c.value));
	}
	case "moderation.Enforcement.appeal_blocked_appealed": {
		return moderationEnforcementAppealBlockedAppealed();
	}
	case "moderation.Enforcement.appeal_blocked_expired": {
		return moderationEnforcementAppealBlockedExpired();
	}
	case "moderation.Enforcement.appeal_blocked_revoked": {
		return moderationEnforcementAppealBlockedRevoked();
	}
	case "moderation.Enforcement.open_ended": {
		return moderationEnforcementOpenEnded();
	}
	case "moderation.EnforcementKind": {
		return moderationEnforcementKind(num("hawkr.moderation.v1alpha1.EnforcementKind", c.value));
	}
	case "moderation.EnforcementKind.effect": {
		return moderationEnforcementKindEffect(num("hawkr.moderation.v1alpha1.EnforcementKind", c.value));
	}
	case "moderation.EnforcementState": {
		return moderationEnforcementState(num("hawkr.moderation.v1alpha1.EnforcementState", c.value));
	}
	case "moderation.MeasureBasis": {
		return moderationMeasureBasis(num("hawkr.moderation.v1alpha1.MeasureBasis", c.value));
	}
	case "moderation.MeasureRequestKind": {
		return moderationMeasureRequestKind(num("hawkr.moderation.v1alpha1.MeasureRequestKind", c.value));
	}
	case "moderation.MeasureRequestKind.submitted_note": {
		return moderationMeasureRequestKindSubmittedNote(num("hawkr.moderation.v1alpha1.MeasureRequestKind", c.value));
	}
	case "moderation.MeasureRequestState": {
		return moderationMeasureRequestState(num("hawkr.moderation.v1alpha1.MeasureRequestState", c.value));
	}
	case "moderation.MeasureRequestState.with_kind": {
		if (c.audience === "staff") return moderationMeasureRequestStateWithKindStaff(num("hawkr.moderation.v1alpha1.MeasureRequestState", c.value), { kind: num("hawkr.moderation.v1alpha1.MeasureRequestKind", p.kind) });
		return moderationMeasureRequestStateWithKind(num("hawkr.moderation.v1alpha1.MeasureRequestState", c.value), { kind: num("hawkr.moderation.v1alpha1.MeasureRequestKind", p.kind) });
	}
	case "moderation.MeasureState": {
		return moderationMeasureState(num("hawkr.moderation.v1alpha1.MeasureState", c.value), { kind: num("hawkr.seller.v1alpha1.MeasureKind", p.kind) });
	}
	case "moderation.MyReportItem.outcome_unset": {
		return moderationMyReportItemOutcomeUnset();
	}
	case "moderation.ReportOutcome": {
		return moderationReportOutcome(num("hawkr.moderation.v1alpha1.ReportOutcome", c.value));
	}
	case "moderation.RevokeReason": {
		return moderationRevokeReason(num("hawkr.moderation.v1alpha1.RevokeReason", c.value));
	}
	case "moderation.RiskGround": {
		return moderationRiskGround(num("hawkr.moderation.v1alpha1.RiskGround", c.value));
	}
	case "moderation.TerminationGround": {
		return moderationTerminationGround(num("hawkr.moderation.v1alpha1.TerminationGround", c.value));
	}
	case "moderation.ViolationSeverity": {
		return moderationViolationSeverity(num("hawkr.moderation.v1alpha1.ViolationSeverity", c.value));
	}
	case "notification.NotificationCategory": {
		return notificationNotificationCategory(num("hawkr.notification.v1alpha1.NotificationCategory", c.value));
	}
	case "notification.NotificationChannel": {
		return notificationNotificationChannel(num("hawkr.notification.v1alpha1.NotificationChannel", c.value));
	}
	case "ordering.AfterSale.already_open": {
		return orderingAfterSaleAlreadyOpen();
	}
	case "ordering.AfterSale.help_action": {
		return orderingAfterSaleHelpAction();
	}
	case "ordering.AfterSale.not_allowed": {
		return orderingAfterSaleNotAllowed();
	}
	case "ordering.AfterSale.open_badge": {
		return orderingAfterSaleOpenBadge();
	}
	case "ordering.AfterSale.open_banner": {
		return orderingAfterSaleOpenBanner();
	}
	case "ordering.AfterSale.personal_data_removed_notice": {
		return orderingAfterSalePersonalDataRemovedNotice();
	}
	case "ordering.AfterSale.rejected_notice": {
		return orderingAfterSaleRejectedNotice({ reason: p.reason as string });
	}
	case "ordering.AfterSale.reply_deadline_notice": {
		return orderingAfterSaleReplyDeadlineNotice({ time: p.time as string });
	}
	case "ordering.AfterSale.seller_deadline_passed": {
		return orderingAfterSaleSellerDeadlinePassed();
	}
	case "ordering.AfterSale.seller_empty": {
		return orderingAfterSaleSellerEmpty();
	}
	case "ordering.AfterSale.seller_handle_action": {
		return orderingAfterSaleSellerHandleAction();
	}
	case "ordering.AfterSale.seller_reply_badge": {
		return orderingAfterSaleSellerReplyBadge({ days: p.days as number });
	}
	case "ordering.AfterSale.seller_suspended": {
		return orderingAfterSaleSellerSuspended();
	}
	case "ordering.AfterSale.seller_tab": {
		return orderingAfterSaleSellerTab();
	}
	case "ordering.AfterSale.window_closed": {
		return orderingAfterSaleWindowClosed();
	}
	case "ordering.AfterSale.withdraw_action": {
		return orderingAfterSaleWithdrawAction();
	}
	case "ordering.AfterSale.withdraw_confirm": {
		return orderingAfterSaleWithdrawConfirm();
	}
	case "ordering.AfterSale.withdrawn_notice": {
		return orderingAfterSaleWithdrawnNotice();
	}
	case "ordering.AfterSaleType": {
		return orderingAfterSaleType(num("hawkr.ordering.v1alpha1.AfterSaleType", c.value));
	}
	case "ordering.BuyerOrder.cancel_action": {
		return orderingBuyerOrderCancelAction();
	}
	case "ordering.BuyerOrder.cancel_after_shipment": {
		return orderingBuyerOrderCancelAfterShipment();
	}
	case "ordering.BuyerOrder.cancel_already_cancelled": {
		return orderingBuyerOrderCancelAlreadyCancelled();
	}
	case "ordering.BuyerOrder.cancel_paid_body": {
		return orderingBuyerOrderCancelPaidBody({ amount: p.amount as string });
	}
	case "ordering.BuyerOrder.cancel_pending_note": {
		return orderingBuyerOrderCancelPendingNote();
	}
	case "ordering.BuyerOrder.cancel_quote_notice": {
		return orderingBuyerOrderCancelQuoteNotice();
	}
	case "ordering.BuyerOrder.confirm_receipt_action": {
		return orderingBuyerOrderConfirmReceiptAction();
	}
	case "ordering.BuyerOrder.paid_banner": {
		return orderingBuyerOrderPaidBanner({ time: p.time as string });
	}
	case "ordering.BuyerOrder.pay_action": {
		return orderingBuyerOrderPayAction();
	}
	case "ordering.BuyerOrder.pending_payment_banner": {
		return orderingBuyerOrderPendingPaymentBanner({ time: p.time as string });
	}
	case "ordering.BuyerOrder.receipt_confirmed_banner": {
		return orderingBuyerOrderReceiptConfirmedBanner({ time: p.time as string, completion: p.completion as string });
	}
	case "ordering.BuyerOrder.shipped_banner": {
		return orderingBuyerOrderShippedBanner({ time: p.time as string });
	}
	case "ordering.Carrier": {
		return orderingCarrier(num("hawkr.ordering.v1alpha1.Carrier", c.value));
	}
	case "ordering.NotReceivedReport.approve_action": {
		return orderingNotReceivedReportApproveAction();
	}
	case "ordering.NotReceivedReport.reject_hint": {
		return orderingNotReceivedReportRejectHint();
	}
	case "ordering.NotReceivedReport.seller_title": {
		return orderingNotReceivedReportSellerTitle({ time: p.time as string });
	}
	case "ordering.NotReceivedReport.too_early": {
		return orderingNotReceivedReportTooEarly({ date: p.date as string });
	}
	case "ordering.NotReceivedReportStatus": {
		return orderingNotReceivedReportStatus(num("hawkr.ordering.v1alpha1.NotReceivedReportStatus", c.value));
	}
	case "ordering.NotReceivedReportStatus.seller_label": {
		return orderingNotReceivedReportStatusSellerLabel(num("hawkr.ordering.v1alpha1.NotReceivedReportStatus", c.value));
	}
	case "ordering.OrderCancellation.status_changed_notice": {
		return orderingOrderCancellationStatusChangedNotice();
	}
	case "ordering.OrderCancellationReason": {
		return orderingOrderCancellationReason(num("hawkr.ordering.v1alpha1.OrderCancellationReason", c.value));
	}
	case "ordering.OrderCancellationRole": {
		return orderingOrderCancellationRole(num("hawkr.ordering.v1alpha1.OrderCancellationRole", c.value));
	}
	case "ordering.OrderRecipient.removed_notice": {
		return orderingOrderRecipientRemovedNotice();
	}
	case "ordering.OrderRefund.not_completed_notice": {
		return orderingOrderRefundNotCompletedNotice();
	}
	case "ordering.OrderRefund.partially_refunded": {
		return orderingOrderRefundPartiallyRefunded();
	}
	case "ordering.OrderRefund.refunded_amount": {
		return orderingOrderRefundRefundedAmount({ amount: p.amount as string });
	}
	case "ordering.OrderRefund.seller_note": {
		return orderingOrderRefundSellerNote({ reason: p.reason as string });
	}
	case "ordering.OrderRefundState": {
		return orderingOrderRefundState(num("hawkr.ordering.v1alpha1.OrderRefundState", c.value));
	}
	case "ordering.OrderSource": {
		return orderingOrderSource(num("hawkr.ordering.v1alpha1.OrderSource", c.value));
	}
	case "ordering.OrderStatus": {
		return orderingOrderStatus(num("hawkr.ordering.v1alpha1.OrderStatus", c.value));
	}
	case "ordering.ReturnReason": {
		return orderingReturnReason(num("hawkr.ordering.v1alpha1.ReturnReason", c.value));
	}
	case "ordering.ReturnReason.buyer_reply_notice": {
		return orderingReturnReasonBuyerReplyNotice(num("hawkr.ordering.v1alpha1.ReturnReason", c.value), { time: p.time as string });
	}
	case "ordering.ReturnReason.buyer_request_notice": {
		return orderingReturnReasonBuyerRequestNotice(num("hawkr.ordering.v1alpha1.ReturnReason", c.value));
	}
	case "ordering.ReturnReason.seller_deadline_passed": {
		return orderingReturnReasonSellerDeadlinePassed(num("hawkr.ordering.v1alpha1.ReturnReason", c.value));
	}
	case "ordering.ReturnReason.seller_reply_notice": {
		return orderingReturnReasonSellerReplyNotice(num("hawkr.ordering.v1alpha1.ReturnReason", c.value), { time: p.time as string });
	}
	case "ordering.ReturnRequest.approve_action": {
		return orderingReturnRequestApproveAction();
	}
	case "ordering.ReturnRequest.confirm_deadline_notice": {
		return orderingReturnRequestConfirmDeadlineNotice({ time: p.time as string });
	}
	case "ordering.ReturnRequest.confirm_deadline_passed": {
		return orderingReturnRequestConfirmDeadlinePassed();
	}
	case "ordering.ReturnRequest.confirm_receipt_action": {
		return orderingReturnRequestConfirmReceiptAction();
	}
	case "ordering.ReturnRequest.confirm_submit_action": {
		return orderingReturnRequestConfirmSubmitAction();
	}
	case "ordering.ReturnRequest.confirm_warning": {
		return orderingReturnRequestConfirmWarning({ amount: p.amount as string });
	}
	case "ordering.ReturnRequest.extend_action": {
		return orderingReturnRequestExtendAction();
	}
	case "ordering.ReturnRequest.lapsed_notice": {
		return orderingReturnRequestLapsedNotice();
	}
	case "ordering.ReturnRequest.refund_without_return_action": {
		return orderingReturnRequestRefundWithoutReturnAction();
	}
	case "ordering.ReturnRequest.reject_action": {
		return orderingReturnRequestRejectAction();
	}
	case "ordering.ReturnRequest.request_note": {
		return orderingReturnRequestRequestNote();
	}
	case "ordering.ReturnRequest.seller_confirm_deadline": {
		return orderingReturnRequestSellerConfirmDeadline({ time: p.time as string });
	}
	case "ordering.ReturnRequest.seller_title": {
		return orderingReturnRequestSellerTitle({ time: p.time as string });
	}
	case "ordering.ReturnRequest.ship_back_action": {
		return orderingReturnRequestShipBackAction();
	}
	case "ordering.ReturnRequest.ship_by_banner": {
		return orderingReturnRequestShipByBanner({ time: p.time as string, days: p.days as number });
	}
	case "ordering.ReturnRequest.shipped_back_title": {
		return orderingReturnRequestShippedBackTitle({ carrier: p.carrier as string, trackingNo: p.trackingNo as string, time: p.time as string });
	}
	case "ordering.ReturnRequestStatus": {
		return orderingReturnRequestStatus(num("hawkr.ordering.v1alpha1.ReturnRequestStatus", c.value));
	}
	case "ordering.ReturnRequestStatus.seller_label": {
		return orderingReturnRequestStatusSellerLabel(num("hawkr.ordering.v1alpha1.ReturnRequestStatus", c.value));
	}
	case "ordering.ReturnShippingPayer": {
		return orderingReturnShippingPayer(num("hawkr.ordering.v1alpha1.ReturnShippingPayer", c.value));
	}
	case "ordering.ReturnShippingPayer.seller_label": {
		return orderingReturnShippingPayerSellerLabel(num("hawkr.ordering.v1alpha1.ReturnShippingPayer", c.value));
	}
	case "ordering.SellerOrder.cancel_action": {
		return orderingSellerOrderCancelAction();
	}
	case "ordering.SellerOrder.cancel_refund_note": {
		return orderingSellerOrderCancelRefundNote();
	}
	case "ordering.SellerOrder.carrier_name_label": {
		return orderingSellerOrderCarrierNameLabel();
	}
	case "ordering.SellerOrder.open_ship_form_action": {
		return orderingSellerOrderOpenShipFormAction();
	}
	case "ordering.SellerOrder.ship_action": {
		return orderingSellerOrderShipAction();
	}
	case "ordering.SellerOrder.ship_by_banner": {
		return orderingSellerOrderShipByBanner({ time: p.time as string });
	}
	case "ordering.SellerOrder.shipping_title": {
		return orderingSellerOrderShippingTitle();
	}
	case "ordering.SellerRefund.action": {
		return orderingSellerRefundAction();
	}
	case "ordering.SellerRefund.confirm_action": {
		return orderingSellerRefundConfirmAction();
	}
	case "ordering.SellerRefund.note": {
		return orderingSellerRefundNote();
	}
	case "payment.EarningsHoldReason": {
		return paymentEarningsHoldReason(num("hawkr.payment.v1alpha1.EarningsHoldReason", c.value));
	}
	case "payment.PaymentAccountStatus": {
		return paymentPaymentAccountStatus(num("hawkr.payment.v1alpha1.PaymentAccountStatus", c.value));
	}
	case "payment.PaymentAnomalyKind": {
		return paymentPaymentAnomalyKind(num("hawkr.payment.v1alpha1.PaymentAnomalyKind", c.value));
	}
	case "payment.PaymentAnomalyOutcome": {
		return paymentPaymentAnomalyOutcome(num("hawkr.payment.v1alpha1.PaymentAnomalyOutcome", c.value));
	}
	case "payment.PaymentAnomalyResolutionReason": {
		return paymentPaymentAnomalyResolutionReason(num("hawkr.payment.v1alpha1.PaymentAnomalyResolutionReason", c.value));
	}
	case "payment.PaymentDisputeStatus": {
		return paymentPaymentDisputeStatus(num("hawkr.payment.v1alpha1.PaymentDisputeStatus", c.value));
	}
	case "payment.PaymentMovementKind": {
		return paymentPaymentMovementKind(num("hawkr.payment.v1alpha1.PaymentMovementKind", c.value));
	}
	case "payment.PaymentMovementStatus": {
		return paymentPaymentMovementStatus(num("hawkr.payment.v1alpha1.PaymentMovementStatus", c.value));
	}
	case "payment.PaymentRefundStatus": {
		return paymentPaymentRefundStatus(num("hawkr.payment.v1alpha1.PaymentRefundStatus", c.value));
	}
	case "payment.PaymentStatus": {
		return paymentPaymentStatus(num("hawkr.payment.v1alpha1.PaymentStatus", c.value));
	}
	case "payment.RequirementCollection": {
		return paymentRequirementCollection(num("hawkr.payment.v1alpha1.RequirementCollection", c.value));
	}
	case "payment.SettlementBlockedReason": {
		return paymentSettlementBlockedReason(num("hawkr.payment.v1alpha1.SettlementBlockedReason", c.value));
	}
	case "procurement.Activity.seller_count": {
		return procurementActivitySellerCount({ status: num("hawkr.procurement.v1alpha1.StepStatus", p.status), count: p.count as number });
	}
	case "procurement.CancelDisposition": {
		return procurementCancelDisposition(num("hawkr.procurement.v1alpha1.CancelDisposition", c.value));
	}
	case "procurement.QuoteAcceptability": {
		return procurementQuoteAcceptability(num("hawkr.procurement.v1alpha1.QuoteAcceptability", c.value));
	}
	case "procurement.RejectionReason": {
		return procurementRejectionReason(num("hawkr.procurement.v1alpha1.RejectionReason", c.value));
	}
	case "procurement.RunFailureReason": {
		return procurementRunFailureReason(num("hawkr.procurement.v1alpha1.RunFailureReason", c.value));
	}
	case "procurement.SellerResponseStatus": {
		return procurementSellerResponseStatus(num("hawkr.procurement.v1alpha1.SellerResponseStatus", c.value));
	}
	case "procurement.SellerResponseStatus.seller_banner": {
		return procurementSellerResponseStatusSellerBanner(num("hawkr.procurement.v1alpha1.SellerResponseStatus", c.value), { time: p.time as string });
	}
	case "procurement.StepStatus": {
		return procurementStepStatus(num("hawkr.procurement.v1alpha1.StepStatus", c.value));
	}
	case "procurement.WriteClosedReason.seller_banner": {
		return procurementWriteClosedReasonSellerBanner(num("hawkr.procurement.v1alpha1.WriteClosedReason", c.value));
	}
	case "procurement.WriteClosedReason.seller_banner_open_quote": {
		return procurementWriteClosedReasonSellerBannerOpenQuote(num("hawkr.procurement.v1alpha1.WriteClosedReason", c.value), { time: p.time as string });
	}
	case "procurement.WriteClosedReason.seller_label": {
		return procurementWriteClosedReasonSellerLabel(num("hawkr.procurement.v1alpha1.WriteClosedReason", c.value));
	}
	case "review.Review.rating_label_1": {
		return reviewReviewRatingLabel1();
	}
	case "review.Review.rating_label_2": {
		return reviewReviewRatingLabel2();
	}
	case "review.Review.rating_label_3": {
		return reviewReviewRatingLabel3();
	}
	case "review.Review.rating_label_4": {
		return reviewReviewRatingLabel4();
	}
	case "review.Review.rating_label_5": {
		return reviewReviewRatingLabel5();
	}
	case "review.ReviewAuthor.anonymous_name": {
		return reviewReviewAuthorAnonymousName();
	}
	case "seller.InquiryKind": {
		return sellerInquiryKind(num("hawkr.seller.v1alpha1.InquiryKind", c.value));
	}
	case "seller.InquiryReplyChannel": {
		return sellerInquiryReplyChannel(num("hawkr.seller.v1alpha1.InquiryReplyChannel", c.value));
	}
	case "seller.InquiryState": {
		return sellerInquiryState(num("hawkr.seller.v1alpha1.InquiryState", c.value));
	}
	case "seller.KYCApplication.decide_time": {
		return sellerKYCApplicationDecideTime({ time: p.time as string });
	}
	case "seller.KYCApplication.submit_time": {
		return sellerKYCApplicationSubmitTime({ time: p.time as string });
	}
	case "seller.KYCField": {
		return sellerKYCField(num("hawkr.seller.v1alpha1.KYCField", c.value));
	}
	case "seller.KYCStatus": {
		return sellerKYCStatus(num("hawkr.seller.v1alpha1.KYCStatus", c.value));
	}
	case "seller.Measure.appeal_deadline": {
		return sellerMeasureAppealDeadline({ deadline: p.deadline as string });
	}
	case "seller.Measure.meta_kind": {
		return sellerMeasureMetaKind({ kind: num("hawkr.seller.v1alpha1.MeasureKind", p.kind) });
	}
	case "seller.Measure.meta_severity": {
		return sellerMeasureMetaSeverity({ severity: num("hawkr.moderation.v1alpha1.ViolationSeverity", p.severity) });
	}
	case "seller.Measure.meta_termination_ground": {
		return sellerMeasureMetaTerminationGround({ ground: num("hawkr.moderation.v1alpha1.TerminationGround", p.ground) });
	}
	case "seller.Measure.rejection_cooldown_warning": {
		return sellerMeasureRejectionCooldownWarning({ days: p.days as number });
	}
	case "seller.Measure.removed_contents_cleared": {
		return sellerMeasureRemovedContentsCleared();
	}
	case "seller.Measure.removed_contents_heading": {
		return sellerMeasureRemovedContentsHeading();
	}
	case "seller.Measure.suspension_active_open": {
		return sellerMeasureSuspensionActiveOpen();
	}
	case "seller.Measure.suspension_active_until": {
		return sellerMeasureSuspensionActiveUntil({ end: p.end as string });
	}
	case "seller.Measure.suspension_ended": {
		return sellerMeasureSuspensionEnded({ end: p.end as string });
	}
	case "seller.Measure.termination_effective": {
		return sellerMeasureTerminationEffective({ start: p.start as string });
	}
	case "seller.Measure.termination_effective_ended": {
		return sellerMeasureTerminationEffectiveEnded({ start: p.start as string, end: p.end as string });
	}
	case "seller.Measure.termination_notice": {
		return sellerMeasureTerminationNotice({ start: p.start as string });
	}
	case "seller.Measure.title_fallback": {
		return sellerMeasureTitleFallback();
	}
	case "seller.Measure.title_risk": {
		return sellerMeasureTitleRisk({ ground: num("hawkr.moderation.v1alpha1.RiskGround", p.ground) });
	}
	case "seller.Measure.title_risk_fallback": {
		return sellerMeasureTitleRiskFallback();
	}
	case "seller.Measure.view_content_link": {
		return sellerMeasureViewContentLink();
	}
	case "seller.MeasureKind": {
		return sellerMeasureKind(num("hawkr.seller.v1alpha1.MeasureKind", c.value));
	}
	case "seller.MeasureRequest.reply_note": {
		return sellerMeasureRequestReplyNote({ reason: p.reason as string });
	}
	case "seller.OnboardingAction.button": {
		return sellerOnboardingActionButton(num("hawkr.seller.v1alpha1.OnboardingAction", c.value));
	}
	case "seller.OnboardingTaskId.description": {
		return sellerOnboardingTaskIdDescription(num("hawkr.seller.v1alpha1.OnboardingTaskId", c.value));
	}
	case "seller.OnboardingTaskId.panel_description": {
		return sellerOnboardingTaskIdPanelDescription(num("hawkr.seller.v1alpha1.OnboardingTaskId", c.value));
	}
	case "seller.OnboardingTaskId.panel_title": {
		return sellerOnboardingTaskIdPanelTitle(num("hawkr.seller.v1alpha1.OnboardingTaskId", c.value));
	}
	case "seller.PaymentAccount.payouts_inactive_note": {
		return sellerPaymentAccountPayoutsInactiveNote();
	}
	case "seller.SellerRequirement": {
		return sellerSellerRequirement(num("hawkr.seller.v1alpha1.SellerRequirement", c.value));
	}
	case "seller.ShippingRateKind": {
		return sellerShippingRateKind(num("hawkr.seller.v1alpha1.ShippingRateKind", c.value));
	}
	case "seller.StoreField": {
		return sellerStoreField(num("hawkr.seller.v1alpha1.StoreField", c.value));
	}
	case "social.CommentState.placeholder": {
		return socialCommentStatePlaceholder(num("hawkr.social.v1alpha1.CommentState", c.value));
	}
	default:
		throw new Error("unknown golden fn " + c.fn);
	}
}
