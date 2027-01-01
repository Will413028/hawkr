// 由 backend/cmd/uitext-gen 生成，不得手改；重新生成：在 backend 目錄執行 make uitext。
import { Code } from "@connectrpc/connect";
import type { CollectionKind } from "@hawkr/api/gen/hawkr/admin/catalog/v1alpha1/catalog_pb";
import type { ContactRevealReason } from "@hawkr/api/gen/hawkr/admin/common/v1alpha1/contact_reveal_pb";
import type { AuditOrigin, AuthorizationAction, AuthorizationSource, AuthorizationStatusFilter, GrantOutcome, PreflightDenial } from "@hawkr/api/gen/hawkr/admin/delegation/v1alpha1/delegation_pb";
import type { CorrectionEntry, LiftReason, MeasureKind } from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/measure_pb";
import type { ReportMark } from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/moderation_pb";
import type { RecipientRevealReason } from "@hawkr/api/gen/hawkr/admin/ordering/v1alpha1/ordering_pb";
import type { AssistantTool } from "@hawkr/api/gen/hawkr/assistant/v1alpha1/assistant_pb";
import type { Gender } from "@hawkr/api/gen/hawkr/buyer/v1alpha1/buyer_pb";
import type { HashtagMatch, ProductAvailability, ProductSort, ProductStatus } from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import type { PolicyCategory } from "@hawkr/api/gen/hawkr/common/v1alpha1/policy_category_pb";
import type { StoreCardStatus } from "@hawkr/api/gen/hawkr/common/v1alpha1/store_card_pb";
import type { SubjectKind } from "@hawkr/api/gen/hawkr/common/v1alpha1/subject_kind_pb";
import type { Unit } from "@hawkr/api/gen/hawkr/common/v1alpha1/unit_pb";
import type { CampaignStatus, DiscountType, TargetType, VoucherOrigin, VoucherStatus } from "@hawkr/api/gen/hawkr/coupon/v1alpha1/coupon_pb";
import type { CustomerSort, CustomerType } from "@hawkr/api/gen/hawkr/crm/v1alpha1/crm_pb";
import type { SellerDelegationState } from "@hawkr/api/gen/hawkr/delegation/v1alpha1/delegation_app_pb";
import type { AuditAction, AuditResourceType, AuditResult, Capability, DelegationReason, DelegationStatus, RiskLevel } from "@hawkr/api/gen/hawkr/delegation/v1alpha1/delegation_pb";
import type { HomeBlockKind } from "@hawkr/api/gen/hawkr/discovery/v1alpha1/discovery_pb";
import type { Role } from "@hawkr/api/gen/hawkr/identity/v1alpha1/identity_pb";
import type { RejectReason } from "@hawkr/api/gen/hawkr/media/v1alpha1/media_pb";
import type { EnforcementKind, EnforcementState, MeasureBasis, MeasureRequestKind, MeasureRequestState, MeasureState, ReportOutcome, RevokeReason, RiskGround, TerminationGround, ViolationSeverity } from "@hawkr/api/gen/hawkr/moderation/v1alpha1/moderation_pb";
import type { NotificationCategory, NotificationChannel } from "@hawkr/api/gen/hawkr/notification/v1alpha1/notification_pb";
import type { AfterSaleType, Carrier, NotReceivedReportStatus, OrderCancellationReason, OrderCancellationRole, OrderRefundState, OrderSource, OrderStatus, ReturnReason, ReturnRequestStatus, ReturnShippingPayer } from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import type { EarningsHoldReason, PaymentAccountStatus, PaymentAnomalyKind, PaymentAnomalyOutcome, PaymentAnomalyResolutionReason, PaymentDisputeStatus, PaymentMovementKind, PaymentMovementStatus, PaymentRefundStatus, PaymentStatus, RequirementCollection, SettlementBlockedReason } from "@hawkr/api/gen/hawkr/payment/v1alpha1/payment_pb";
import type { CancelDisposition, QuoteAcceptability, RejectionReason, RunFailureReason, SellerResponseStatus, StepStatus, WriteClosedReason } from "@hawkr/api/gen/hawkr/procurement/v1alpha1/procurement_pb";
import type { InquiryKind, InquiryReplyChannel, InquiryState, KYCField, KYCStatus, MeasureKind as SellerMeasureKind, OnboardingAction, OnboardingTaskId, SellerRequirement, ShippingRateKind, StoreField } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import type { CommentState } from "@hawkr/api/gen/hawkr/social/v1alpha1/social_pb";
import type { UiMessage } from "./message";

export type { DefaultErrorText, UiMessage } from "./message";

export type UiTextKey =
	| "admin.catalog.CollectionKind.COLLECTION_KIND_MANUAL"
	| "admin.catalog.CollectionKind.COLLECTION_KIND_RULE"
	| "admin.common.ContactRevealReason.CONTACT_REVEAL_REASON_BUYER_COMPLAINT"
	| "admin.common.ContactRevealReason.CONTACT_REVEAL_REASON_LEGAL_REQUEST"
	| "admin.common.ContactRevealReason.CONTACT_REVEAL_REASON_REVIEW_FOLLOW_UP"
	| "admin.common.ContactRevealReason.CONTACT_REVEAL_REASON_RISK_INVESTIGATION"
	| "admin.common.ContactRevealReason.CONTACT_REVEAL_REASON_USER_SUPPORT"
	| "admin.delegation.AuditOrigin.AUDIT_ORIGIN_INTERACTIVE"
	| "admin.delegation.AuditOrigin.AUDIT_ORIGIN_SCHEDULED"
	| "admin.delegation.AuthorizationAction.AUTHORIZATION_ACTION_GRANT"
	| "admin.delegation.AuthorizationAction.AUTHORIZATION_ACTION_REINSTATE"
	| "admin.delegation.AuthorizationAction.AUTHORIZATION_ACTION_REVOKE"
	| "admin.delegation.AuthorizationAction.AUTHORIZATION_ACTION_UPDATE"
	| "admin.delegation.AuthorizationSource.AUTHORIZATION_SOURCE_CONTRACT"
	| "admin.delegation.AuthorizationSource.AUTHORIZATION_SOURCE_PLATFORM_POLICY"
	| "admin.delegation.AuthorizationSource.AUTHORIZATION_SOURCE_TICKET"
	| "admin.delegation.AuthorizationSource.reference_hint.AUTHORIZATION_SOURCE_CONTRACT"
	| "admin.delegation.AuthorizationSource.reference_hint.AUTHORIZATION_SOURCE_PLATFORM_POLICY"
	| "admin.delegation.AuthorizationSource.reference_hint.AUTHORIZATION_SOURCE_TICKET"
	| "admin.delegation.AuthorizationStatusFilter.AUTHORIZATION_STATUS_FILTER_EFFECTIVE"
	| "admin.delegation.AuthorizationStatusFilter.AUTHORIZATION_STATUS_FILTER_INEFFECTIVE"
	| "admin.delegation.GrantOutcome.GRANT_OUTCOME_CREATED"
	| "admin.delegation.GrantOutcome.GRANT_OUTCOME_REINSTATED"
	| "admin.delegation.GrantOutcome.saved_notice.GRANT_OUTCOME_CREATED"
	| "admin.delegation.GrantOutcome.saved_notice.GRANT_OUTCOME_REINSTATED"
	| "admin.delegation.PreflightDenial.PREFLIGHT_DENIAL_ACTOR_BUSY"
	| "admin.delegation.PreflightDenial.PREFLIGHT_DENIAL_ADMIN_NOT_ALLOWLISTED"
	| "admin.delegation.PreflightDenial.PREFLIGHT_DENIAL_AUTHORIZATION_NOT_FOUND"
	| "admin.delegation.PreflightDenial.PREFLIGHT_DENIAL_AUTHORIZATION_REVOKED"
	| "admin.delegation.PreflightDenial.PREFLIGHT_DENIAL_CAPABILITY_DENIED"
	| "admin.delegation.PreflightDenial.PREFLIGHT_DENIAL_STORE_BUSY"
	| "admin.delegation.PreflightDenial.PREFLIGHT_DENIAL_STORE_CLOSED"
	| "admin.delegation.PreflightDenial.PREFLIGHT_DENIAL_STORE_NOT_DELEGABLE"
	| "admin.delegation.PreflightDenial.PREFLIGHT_DENIAL_STORE_NOT_OPERABLE"
	| "admin.moderation.CaseReport.outcome_unset"
	| "admin.moderation.CorrectionEntry.CORRECTION_ENTRY_APPEAL_ACCEPTED"
	| "admin.moderation.CorrectionEntry.CORRECTION_ENTRY_REVIEW_RELEASE"
	| "admin.moderation.CorrectionEntry.CORRECTION_ENTRY_REVOKE"
	| "admin.moderation.LiftReason.LIFT_REASON_NO_VIOLATION"
	| "admin.moderation.LiftReason.LIFT_REASON_WRONG_SAMPLE"
	| "admin.moderation.LiftReason.hint.LIFT_REASON_NO_VIOLATION"
	| "admin.moderation.LiftReason.hint.LIFT_REASON_WRONG_SAMPLE"
	| "admin.moderation.MeasureKind.label.MEASURE_KIND_ACCOUNT_SUSPENSION"
	| "admin.moderation.MeasureKind.label.MEASURE_KIND_BUYER_RESTRICTION"
	| "admin.moderation.MeasureKind.label.MEASURE_KIND_CONTENT_TAKEDOWN"
	| "admin.moderation.MeasureKind.label.MEASURE_KIND_SUSPENSION"
	| "admin.moderation.MeasureKind.label.MEASURE_KIND_TERMINATION"
	| "admin.moderation.MeasureKind.label.MEASURE_KIND_WARNING"
	| "admin.moderation.ReportMark.REPORT_MARK_ABUSIVE"
	| "admin.moderation.ReportMark.REPORT_MARK_DUPLICATE"
	| "admin.moderation.ReportMark.REPORT_MARK_INSUFFICIENT"
	| "admin.ordering.RecipientRevealReason.RECIPIENT_REVEAL_REASON_BUYER_COMPLAINT"
	| "admin.ordering.RecipientRevealReason.RECIPIENT_REVEAL_REASON_DELIVERY_DISPUTE"
	| "admin.ordering.RecipientRevealReason.RECIPIENT_REVEAL_REASON_LEGAL_REQUEST"
	| "admin.ordering.RecipientRevealReason.RECIPIENT_REVEAL_REASON_RISK_INVESTIGATION"
	| "admin.ordering.ReturnRequest.refund_needs_handling"
	| "assistant.AssistantTool.ASSISTANT_TOOL_GET_BUYER_ORDER_DETAIL"
	| "assistant.AssistantTool.ASSISTANT_TOOL_GET_MY_ORDERS"
	| "assistant.AssistantTool.ASSISTANT_TOOL_TRACK_MY_PACKAGE"
	| "buyer.Gender.GENDER_FEMALE"
	| "buyer.Gender.GENDER_MALE"
	| "buyer.Gender.GENDER_OTHER"
	| "buyer.Profile.deleted_name"
	| "buyer.Profile.gender_unset"
	| "catalog.HashtagMatch.HASHTAG_MATCH_ALL"
	| "catalog.HashtagMatch.HASHTAG_MATCH_ANY"
	| "catalog.Product.discontinued_notice"
	| "catalog.ProductAvailability.PRODUCT_AVAILABILITY_DISCONTINUED"
	| "catalog.ProductAvailability.PRODUCT_AVAILABILITY_IN_STOCK"
	| "catalog.ProductAvailability.PRODUCT_AVAILABILITY_OUT_OF_STOCK"
	| "catalog.ProductSort.PRODUCT_SORT_LATEST"
	| "catalog.ProductSort.PRODUCT_SORT_PRICE_ASC"
	| "catalog.ProductSort.PRODUCT_SORT_PRICE_DESC"
	| "catalog.ProductSort.PRODUCT_SORT_RATING"
	| "catalog.ProductSort.PRODUCT_SORT_RELEVANCE"
	| "catalog.ProductSort.PRODUCT_SORT_SALES"
	| "catalog.ProductStatus.PRODUCT_STATUS_ACTIVE"
	| "catalog.ProductStatus.PRODUCT_STATUS_ARCHIVED"
	| "catalog.ProductStatus.PRODUCT_STATUS_DRAFT"
	| "chat.Message.unsupported_kind"
	| "chat.Preview.erased"
	| "chat.Preview.hidden"
	| "chat.Preview.image"
	| "common.PolicyCategory.POLICY_CATEGORY_COUNTERFEIT"
	| "common.PolicyCategory.POLICY_CATEGORY_FAKE_CERTIFICATION"
	| "common.PolicyCategory.POLICY_CATEGORY_FOOD_SAFETY"
	| "common.PolicyCategory.POLICY_CATEGORY_FRAUD"
	| "common.PolicyCategory.POLICY_CATEGORY_HARASSMENT"
	| "common.PolicyCategory.POLICY_CATEGORY_HATE"
	| "common.PolicyCategory.POLICY_CATEGORY_IMPERSONATION"
	| "common.PolicyCategory.POLICY_CATEGORY_IP_INFRINGEMENT"
	| "common.PolicyCategory.POLICY_CATEGORY_MISLEADING_INFO"
	| "common.PolicyCategory.POLICY_CATEGORY_OFF_PLATFORM_TRADE"
	| "common.PolicyCategory.POLICY_CATEGORY_OTHER"
	| "common.PolicyCategory.POLICY_CATEGORY_PLATFORM_ABUSE"
	| "common.PolicyCategory.POLICY_CATEGORY_PRIVACY"
	| "common.PolicyCategory.POLICY_CATEGORY_PROHIBITED_GOODS"
	| "common.PolicyCategory.POLICY_CATEGORY_SEXUAL_CONTENT"
	| "common.PolicyCategory.POLICY_CATEGORY_SPAM"
	| "common.PolicyCategory.POLICY_CATEGORY_UNLICENSED_SALE"
	| "common.StoreCard.closed_store"
	| "common.StoreCardStatus.STORE_CARD_STATUS_CLOSED"
	| "common.StoreCardStatus.STORE_CARD_STATUS_OPEN"
	| "common.StoreCardStatus.STORE_CARD_STATUS_PAUSED"
	| "common.SubjectKind.SUBJECT_KIND_BUYER"
	| "common.SubjectKind.SUBJECT_KIND_CHAT_MESSAGE"
	| "common.SubjectKind.SUBJECT_KIND_COMMENT"
	| "common.SubjectKind.SUBJECT_KIND_FORUM_ENTRY"
	| "common.SubjectKind.SUBJECT_KIND_POST"
	| "common.SubjectKind.SUBJECT_KIND_PRODUCT"
	| "common.SubjectKind.SUBJECT_KIND_REVIEW"
	| "common.SubjectKind.SUBJECT_KIND_REVIEW_REPLY"
	| "common.SubjectKind.SUBJECT_KIND_STORE"
	| "common.Unit.UNIT_BOX"
	| "common.Unit.UNIT_KILOGRAM"
	| "common.Unit.UNIT_METER"
	| "common.Unit.UNIT_PACK"
	| "common.Unit.UNIT_PAIR"
	| "common.Unit.UNIT_PIECE"
	| "common.Unit.UNIT_SET"
	| "common.error.ABORTED"
	| "common.error.ALREADY_EXISTS"
	| "common.error.DATA_LOSS"
	| "common.error.DEADLINE_EXCEEDED"
	| "common.error.FAILED_PRECONDITION"
	| "common.error.INTERNAL"
	| "common.error.INVALID_ARGUMENT"
	| "common.error.NOT_FOUND"
	| "common.error.OUT_OF_RANGE"
	| "common.error.PERMISSION_DENIED"
	| "common.error.RESOURCE_EXHAUSTED"
	| "common.error.UNAUTHENTICATED"
	| "common.error.UNAVAILABLE"
	| "common.error.UNIMPLEMENTED"
	| "common.error.UNKNOWN"
	| "common.unknown"
	| "coupon.CampaignStatus.CAMPAIGN_STATUS_ACTIVE"
	| "coupon.CampaignStatus.CAMPAIGN_STATUS_DRAFT"
	| "coupon.CampaignStatus.CAMPAIGN_STATUS_ENDED"
	| "coupon.DiscountType.DISCOUNT_TYPE_CASH"
	| "coupon.DiscountType.DISCOUNT_TYPE_PERCENT"
	| "coupon.TargetType.TARGET_TYPE_ALL"
	| "coupon.TargetType.TARGET_TYPE_DESIGNATED"
	| "coupon.TargetType.TARGET_TYPE_MEMBER"
	| "coupon.VoucherOrigin.VOUCHER_ORIGIN_CLAIM"
	| "coupon.VoucherOrigin.VOUCHER_ORIGIN_GRANT"
	| "coupon.VoucherStatus.VOUCHER_STATUS_AVAILABLE"
	| "coupon.VoucherStatus.VOUCHER_STATUS_LOCKED"
	| "coupon.VoucherStatus.VOUCHER_STATUS_REDEEMED"
	| "coupon.VoucherStatus.VOUCHER_STATUS_VOIDED"
	| "crm.CustomerSort.CUSTOMER_SORT_FIRST_ORDER_TIME"
	| "crm.CustomerSort.CUSTOMER_SORT_ORDER_COUNT"
	| "crm.CustomerSort.CUSTOMER_SORT_TOTAL_SPENT"
	| "crm.CustomerType.CUSTOMER_TYPE_NORMAL"
	| "crm.CustomerType.CUSTOMER_TYPE_VIP"
	| "delegation.AuditAction.AUDIT_ACTION_MEDIA_UPLOAD"
	| "delegation.AuditAction.AUDIT_ACTION_ORDER_CANCEL"
	| "delegation.AuditAction.AUDIT_ACTION_ORDER_PII_REVEAL"
	| "delegation.AuditAction.AUDIT_ACTION_ORDER_READ"
	| "delegation.AuditAction.AUDIT_ACTION_ORDER_REFUND"
	| "delegation.AuditAction.AUDIT_ACTION_ORDER_SHIP"
	| "delegation.AuditAction.AUDIT_ACTION_POST_CREATE"
	| "delegation.AuditAction.AUDIT_ACTION_POST_DELETE"
	| "delegation.AuditAction.AUDIT_ACTION_POST_PUBLISH"
	| "delegation.AuditAction.AUDIT_ACTION_POST_READ"
	| "delegation.AuditAction.AUDIT_ACTION_POST_SCHEDULE"
	| "delegation.AuditAction.AUDIT_ACTION_POST_SCHEDULE_CANCEL"
	| "delegation.AuditAction.AUDIT_ACTION_POST_UNPUBLISH"
	| "delegation.AuditAction.AUDIT_ACTION_POST_UPDATE"
	| "delegation.AuditAction.AUDIT_ACTION_PRODUCT_BATCH_UNPUBLISH"
	| "delegation.AuditAction.AUDIT_ACTION_PRODUCT_CREATE"
	| "delegation.AuditAction.AUDIT_ACTION_PRODUCT_DELETE"
	| "delegation.AuditAction.AUDIT_ACTION_PRODUCT_DRAFT"
	| "delegation.AuditAction.AUDIT_ACTION_PRODUCT_PUBLISH"
	| "delegation.AuditAction.AUDIT_ACTION_PRODUCT_READ"
	| "delegation.AuditAction.AUDIT_ACTION_PRODUCT_STOCK_ADJUST"
	| "delegation.AuditAction.AUDIT_ACTION_PRODUCT_STOCK_SET"
	| "delegation.AuditAction.AUDIT_ACTION_PRODUCT_UNPUBLISH"
	| "delegation.AuditAction.AUDIT_ACTION_PRODUCT_UPDATE"
	| "delegation.AuditAction.AUDIT_ACTION_STOREFRONT_READ"
	| "delegation.AuditAction.AUDIT_ACTION_STOREFRONT_UPDATE"
	| "delegation.AuditResourceType.AUDIT_RESOURCE_TYPE_MEDIA"
	| "delegation.AuditResourceType.AUDIT_RESOURCE_TYPE_ORDER"
	| "delegation.AuditResourceType.AUDIT_RESOURCE_TYPE_POST"
	| "delegation.AuditResourceType.AUDIT_RESOURCE_TYPE_PRODUCT"
	| "delegation.AuditResourceType.AUDIT_RESOURCE_TYPE_STOREFRONT"
	| "delegation.AuditResult.AUDIT_RESULT_FAILED"
	| "delegation.AuditResult.AUDIT_RESULT_REPLAYED"
	| "delegation.AuditResult.AUDIT_RESULT_SUCCEEDED"
	| "delegation.AuditResult.diff_summary_empty.AUDIT_RESULT_FAILED"
	| "delegation.AuditResult.diff_summary_empty.AUDIT_RESULT_REPLAYED"
	| "delegation.AuditResult.diff_summary_empty.AUDIT_RESULT_SUCCEEDED"
	| "delegation.AuditResult.no_diff_notice.AUDIT_RESULT_FAILED"
	| "delegation.AuditResult.no_diff_notice.AUDIT_RESULT_REPLAYED"
	| "delegation.AuditResult.no_diff_notice.AUDIT_RESULT_SUCCEEDED"
	| "delegation.Capability.CAPABILITY_MEDIA_UPLOAD"
	| "delegation.Capability.CAPABILITY_ORDERS_FULFILL"
	| "delegation.Capability.CAPABILITY_ORDERS_READ"
	| "delegation.Capability.CAPABILITY_ORDERS_REFUND"
	| "delegation.Capability.CAPABILITY_POSTS_DELETE"
	| "delegation.Capability.CAPABILITY_POSTS_PUBLISH"
	| "delegation.Capability.CAPABILITY_POSTS_READ"
	| "delegation.Capability.CAPABILITY_POSTS_WRITE"
	| "delegation.Capability.CAPABILITY_PRODUCTS_DELETE"
	| "delegation.Capability.CAPABILITY_PRODUCTS_PUBLISH"
	| "delegation.Capability.CAPABILITY_PRODUCTS_READ"
	| "delegation.Capability.CAPABILITY_PRODUCTS_WRITE"
	| "delegation.Capability.CAPABILITY_STOREFRONT_READ"
	| "delegation.Capability.CAPABILITY_STOREFRONT_WRITE"
	| "delegation.DelegationReason.DELEGATION_REASON_CONTENT_GOVERNANCE"
	| "delegation.DelegationReason.DELEGATION_REASON_PLATFORM_MAINTENANCE"
	| "delegation.DelegationReason.DELEGATION_REASON_SELLER_REQUEST"
	| "delegation.DelegationReason.seller_view.DELEGATION_REASON_CONTENT_GOVERNANCE"
	| "delegation.DelegationReason.seller_view.DELEGATION_REASON_PLATFORM_MAINTENANCE"
	| "delegation.DelegationReason.seller_view.DELEGATION_REASON_SELLER_REQUEST"
	| "delegation.DelegationStatus.DELEGATION_STATUS_ACTIVE"
	| "delegation.DelegationStatus.DELEGATION_STATUS_EXPIRED"
	| "delegation.DelegationStatus.DELEGATION_STATUS_REVOKED"
	| "delegation.DelegationStatus.duration_unknown.DELEGATION_STATUS_REVOKED"
	| "delegation.DelegationStatus.open_end_text.DELEGATION_STATUS_ACTIVE"
	| "delegation.RiskLevel.RISK_LEVEL_HIGH"
	| "delegation.RiskLevel.RISK_LEVEL_LOW"
	| "delegation.RiskLevel.RISK_LEVEL_MEDIUM"
	| "delegation.RiskLevel.operation_badge.RISK_LEVEL_HIGH"
	| "delegation.SellerDelegationState.SELLER_DELEGATION_STATE_ACTIVE"
	| "delegation.SellerDelegationState.SELLER_DELEGATION_STATE_ENDED"
	| "delegation.SellerDelegationState.SELLER_DELEGATION_STATE_EXPIRED"
	| "delegation.SellerDelegationState.SELLER_DELEGATION_STATE_REVOKED"
	| "discovery.HomeBlockKind.HOME_BLOCK_KIND_COLLECTION"
	| "discovery.HomeBlockKind.HOME_BLOCK_KIND_POSTS"
	| "discovery.HomeBlockKind.HOME_BLOCK_KIND_RECOMMENDED_SELLERS"
	| "identity.Role.ROLE_SELLER"
	| "media.RejectReason.REJECT_REASON_CHECKSUM_MISMATCH"
	| "media.RejectReason.REJECT_REASON_EXPIRED"
	| "media.RejectReason.REJECT_REASON_PROCESSING_FAILED"
	| "media.RejectReason.REJECT_REASON_SIZE_MISMATCH"
	| "media.RejectReason.REJECT_REASON_UNRECOGNIZED_FORMAT"
	| "moderation.Enforcement.appeal_blocked_appealed"
	| "moderation.Enforcement.appeal_blocked_expired"
	| "moderation.Enforcement.appeal_blocked_revoked"
	| "moderation.Enforcement.open_ended"
	| "moderation.EnforcementKind.ENFORCEMENT_KIND_ACCOUNT_SUSPENSION"
	| "moderation.EnforcementKind.ENFORCEMENT_KIND_BUYER_RESTRICTION"
	| "moderation.EnforcementKind.ENFORCEMENT_KIND_HIDDEN_CONTENT"
	| "moderation.EnforcementKind.ENFORCEMENT_KIND_WARNING"
	| "moderation.EnforcementKind.effect.ENFORCEMENT_KIND_ACCOUNT_SUSPENSION"
	| "moderation.EnforcementKind.effect.ENFORCEMENT_KIND_BUYER_RESTRICTION"
	| "moderation.EnforcementKind.effect.ENFORCEMENT_KIND_HIDDEN_CONTENT"
	| "moderation.EnforcementKind.effect.ENFORCEMENT_KIND_WARNING"
	| "moderation.EnforcementState.ENFORCEMENT_STATE_ACTIVE"
	| "moderation.EnforcementState.ENFORCEMENT_STATE_ENDED"
	| "moderation.EnforcementState.ENFORCEMENT_STATE_REVOKED"
	| "moderation.MeasureBasis.MEASURE_BASIS_CONTRACT"
	| "moderation.MeasureBasis.MEASURE_BASIS_RISK"
	| "moderation.MeasureBasis.MEASURE_BASIS_VIOLATION"
	| "moderation.MeasureRequestKind.MEASURE_REQUEST_KIND_APPEAL"
	| "moderation.MeasureRequestKind.MEASURE_REQUEST_KIND_REMEDIATION"
	| "moderation.MeasureRequestKind.submitted_note.MEASURE_REQUEST_KIND_APPEAL"
	| "moderation.MeasureRequestKind.submitted_note.MEASURE_REQUEST_KIND_REMEDIATION"
	| "moderation.MeasureRequestState.MEASURE_REQUEST_STATE_ACCEPTED"
	| "moderation.MeasureRequestState.MEASURE_REQUEST_STATE_CLOSED"
	| "moderation.MeasureRequestState.MEASURE_REQUEST_STATE_PENDING"
	| "moderation.MeasureRequestState.MEASURE_REQUEST_STATE_REJECTED"
	| "moderation.MeasureRequestState.with_kind.MEASURE_REQUEST_STATE_ACCEPTED"
	| "moderation.MeasureRequestState.with_kind.MEASURE_REQUEST_STATE_CLOSED"
	| "moderation.MeasureRequestState.with_kind.MEASURE_REQUEST_STATE_PENDING"
	| "moderation.MeasureRequestState.with_kind.MEASURE_REQUEST_STATE_REJECTED"
	| "moderation.MeasureState.MEASURE_STATE_ACTIVE"
	| "moderation.MeasureState.MEASURE_STATE_ENDED"
	| "moderation.MeasureState.MEASURE_STATE_ISSUED"
	| "moderation.MeasureState.MEASURE_STATE_REVOKED"
	| "moderation.MeasureState.MEASURE_STATE_SCHEDULED"
	| "moderation.MyReportItem.outcome_unset"
	| "moderation.ReportOutcome.REPORT_OUTCOME_ABUSIVE"
	| "moderation.ReportOutcome.REPORT_OUTCOME_DUPLICATE"
	| "moderation.ReportOutcome.REPORT_OUTCOME_INSUFFICIENT"
	| "moderation.ReportOutcome.REPORT_OUTCOME_NO_VIOLATION"
	| "moderation.ReportOutcome.REPORT_OUTCOME_VIOLATION"
	| "moderation.RevokeReason.REVOKE_REASON_ADMIN_CORRECTION"
	| "moderation.RevokeReason.REVOKE_REASON_APPEAL_ACCEPTED"
	| "moderation.RevokeReason.REVOKE_REASON_CASCADED"
	| "moderation.RevokeReason.REVOKE_REASON_EXTERNAL_DECISION"
	| "moderation.RevokeReason.REVOKE_REASON_OTHER"
	| "moderation.RiskGround.RISK_GROUND_EXTERNAL_ORDER"
	| "moderation.RiskGround.RISK_GROUND_FOOD_SAFETY"
	| "moderation.RiskGround.RISK_GROUND_FRAUD"
	| "moderation.RiskGround.RISK_GROUND_FULFILLMENT"
	| "moderation.RiskGround.RISK_GROUND_INFRINGEMENT"
	| "moderation.RiskGround.RISK_GROUND_PERSONAL_DATA"
	| "moderation.RiskGround.RISK_GROUND_SECURITY"
	| "moderation.RiskGround.RISK_GROUND_TRANSACTION"
	| "moderation.TerminationGround.TERMINATION_GROUND_BANKRUPTCY"
	| "moderation.TerminationGround.TERMINATION_GROUND_CEASED_BUSINESS"
	| "moderation.TerminationGround.TERMINATION_GROUND_DISSOLUTION"
	| "moderation.TerminationGround.TERMINATION_GROUND_FOOD_SAFETY_INCIDENT"
	| "moderation.TerminationGround.TERMINATION_GROUND_FRAUD"
	| "moderation.TerminationGround.TERMINATION_GROUND_LICENSE_REVOKED"
	| "moderation.TerminationGround.TERMINATION_GROUND_LINKED_ACCOUNT"
	| "moderation.TerminationGround.TERMINATION_GROUND_MATERIAL_BREACH"
	| "moderation.TerminationGround.TERMINATION_GROUND_NOTICE"
	| "moderation.TerminationGround.TERMINATION_GROUND_OTHER_SERIOUS"
	| "moderation.TerminationGround.TERMINATION_GROUND_PLATFORM_SECURITY"
	| "moderation.ViolationSeverity.VIOLATION_SEVERITY_CRITICAL"
	| "moderation.ViolationSeverity.VIOLATION_SEVERITY_HIGH"
	| "moderation.ViolationSeverity.VIOLATION_SEVERITY_LOW"
	| "moderation.ViolationSeverity.VIOLATION_SEVERITY_MEDIUM"
	| "notification.NotificationCategory.NOTIFICATION_CATEGORY_ACCOUNT"
	| "notification.NotificationCategory.NOTIFICATION_CATEGORY_AFTERSALES"
	| "notification.NotificationCategory.NOTIFICATION_CATEGORY_ANNOUNCEMENT"
	| "notification.NotificationCategory.NOTIFICATION_CATEGORY_CHAT"
	| "notification.NotificationCategory.NOTIFICATION_CATEGORY_COMMENT"
	| "notification.NotificationCategory.NOTIFICATION_CATEGORY_COUPON"
	| "notification.NotificationCategory.NOTIFICATION_CATEGORY_FOLLOW"
	| "notification.NotificationCategory.NOTIFICATION_CATEGORY_FOLLOWED_STORE_POST"
	| "notification.NotificationCategory.NOTIFICATION_CATEGORY_LIKE"
	| "notification.NotificationCategory.NOTIFICATION_CATEGORY_ORDER"
	| "notification.NotificationCategory.NOTIFICATION_CATEGORY_PAYOUT"
	| "notification.NotificationCategory.NOTIFICATION_CATEGORY_PROCUREMENT"
	| "notification.NotificationCategory.NOTIFICATION_CATEGORY_RESTOCK"
	| "notification.NotificationCategory.NOTIFICATION_CATEGORY_REVIEW"
	| "notification.NotificationChannel.NOTIFICATION_CHANNEL_EMAIL"
	| "notification.NotificationChannel.NOTIFICATION_CHANNEL_INBOX"
	| "notification.NotificationChannel.NOTIFICATION_CHANNEL_PUSH"
	| "ordering.AfterSale.already_open"
	| "ordering.AfterSale.help_action"
	| "ordering.AfterSale.not_allowed"
	| "ordering.AfterSale.open_badge"
	| "ordering.AfterSale.open_banner"
	| "ordering.AfterSale.personal_data_removed_notice"
	| "ordering.AfterSale.rejected_notice"
	| "ordering.AfterSale.reply_deadline_notice"
	| "ordering.AfterSale.seller_deadline_passed"
	| "ordering.AfterSale.seller_empty"
	| "ordering.AfterSale.seller_handle_action"
	| "ordering.AfterSale.seller_reply_badge"
	| "ordering.AfterSale.seller_suspended"
	| "ordering.AfterSale.seller_tab"
	| "ordering.AfterSale.window_closed"
	| "ordering.AfterSale.withdraw_action"
	| "ordering.AfterSale.withdraw_confirm"
	| "ordering.AfterSale.withdrawn_notice"
	| "ordering.AfterSaleType.AFTER_SALE_TYPE_NOT_RECEIVED"
	| "ordering.AfterSaleType.AFTER_SALE_TYPE_RETURN"
	| "ordering.BuyerOrder.cancel_action"
	| "ordering.BuyerOrder.cancel_after_shipment"
	| "ordering.BuyerOrder.cancel_already_cancelled"
	| "ordering.BuyerOrder.cancel_paid_body"
	| "ordering.BuyerOrder.cancel_pending_note"
	| "ordering.BuyerOrder.cancel_quote_notice"
	| "ordering.BuyerOrder.confirm_receipt_action"
	| "ordering.BuyerOrder.paid_banner"
	| "ordering.BuyerOrder.pay_action"
	| "ordering.BuyerOrder.pending_payment_banner"
	| "ordering.BuyerOrder.receipt_confirmed_banner"
	| "ordering.BuyerOrder.shipped_banner"
	| "ordering.Carrier.CARRIER_BLACK_CAT"
	| "ordering.Carrier.CARRIER_CHUNGHWA_POST"
	| "ordering.Carrier.CARRIER_ECAN"
	| "ordering.Carrier.CARRIER_FAMILY_MART"
	| "ordering.Carrier.CARRIER_HILIFE"
	| "ordering.Carrier.CARRIER_HSINCHU_LOGISTICS"
	| "ordering.Carrier.CARRIER_KERRY_TJ_LOGISTICS"
	| "ordering.Carrier.CARRIER_OK_MART"
	| "ordering.Carrier.CARRIER_OTHER"
	| "ordering.Carrier.CARRIER_SEVEN_ELEVEN"
	| "ordering.NotReceivedReport.approve_action"
	| "ordering.NotReceivedReport.reject_hint"
	| "ordering.NotReceivedReport.seller_title"
	| "ordering.NotReceivedReport.too_early"
	| "ordering.NotReceivedReportStatus.NOT_RECEIVED_REPORT_STATUS_APPROVED"
	| "ordering.NotReceivedReportStatus.NOT_RECEIVED_REPORT_STATUS_REJECTED"
	| "ordering.NotReceivedReportStatus.NOT_RECEIVED_REPORT_STATUS_REPORTED"
	| "ordering.NotReceivedReportStatus.NOT_RECEIVED_REPORT_STATUS_WITHDRAWN"
	| "ordering.NotReceivedReportStatus.seller_label.NOT_RECEIVED_REPORT_STATUS_APPROVED"
	| "ordering.NotReceivedReportStatus.seller_label.NOT_RECEIVED_REPORT_STATUS_REJECTED"
	| "ordering.NotReceivedReportStatus.seller_label.NOT_RECEIVED_REPORT_STATUS_REPORTED"
	| "ordering.NotReceivedReportStatus.seller_label.NOT_RECEIVED_REPORT_STATUS_WITHDRAWN"
	| "ordering.OrderCancellation.status_changed_notice"
	| "ordering.OrderCancellationReason.ORDER_CANCELLATION_REASON_BUYER_REQUESTED"
	| "ordering.OrderCancellationReason.ORDER_CANCELLATION_REASON_CHECKOUT_GROUP_CANCELLED"
	| "ordering.OrderCancellationReason.ORDER_CANCELLATION_REASON_HANDLING_OVERDUE"
	| "ordering.OrderCancellationReason.ORDER_CANCELLATION_REASON_PAYMENT_TIMEOUT"
	| "ordering.OrderCancellationReason.ORDER_CANCELLATION_REASON_SELLER_CANCELLED"
	| "ordering.OrderCancellationReason.ORDER_CANCELLATION_REASON_STORE_SUSPENDED"
	| "ordering.OrderCancellationReason.ORDER_CANCELLATION_REASON_STORE_TERMINATED"
	| "ordering.OrderCancellationRole.ORDER_CANCELLATION_ROLE_BUYER"
	| "ordering.OrderCancellationRole.ORDER_CANCELLATION_ROLE_SELLER"
	| "ordering.OrderCancellationRole.ORDER_CANCELLATION_ROLE_SYSTEM"
	| "ordering.OrderRecipient.removed_notice"
	| "ordering.OrderRefund.not_completed_notice"
	| "ordering.OrderRefund.partially_refunded"
	| "ordering.OrderRefund.refunded_amount"
	| "ordering.OrderRefund.seller_note"
	| "ordering.OrderRefundState.ORDER_REFUND_STATE_IN_PROGRESS"
	| "ordering.OrderRefundState.ORDER_REFUND_STATE_NOT_COMPLETED"
	| "ordering.OrderRefundState.ORDER_REFUND_STATE_REFUNDED"
	| "ordering.OrderRefundState.ORDER_REFUND_STATE_REVOKED"
	| "ordering.OrderSource.ORDER_SOURCE_CATALOG"
	| "ordering.OrderSource.ORDER_SOURCE_QUOTE"
	| "ordering.OrderStatus.ORDER_STATUS_CANCELLED"
	| "ordering.OrderStatus.ORDER_STATUS_COMPLETED"
	| "ordering.OrderStatus.ORDER_STATUS_PAID"
	| "ordering.OrderStatus.ORDER_STATUS_PENDING_PAYMENT"
	| "ordering.OrderStatus.ORDER_STATUS_SHIPPED"
	| "ordering.ReturnReason.RETURN_REASON_CHANGE_OF_MIND"
	| "ordering.ReturnReason.RETURN_REASON_DEFECTIVE"
	| "ordering.ReturnReason.RETURN_REASON_NOT_AS_DESCRIBED"
	| "ordering.ReturnReason.RETURN_REASON_OTHER"
	| "ordering.ReturnReason.RETURN_REASON_WRONG_ITEM"
	| "ordering.ReturnReason.buyer_reply_notice.RETURN_REASON_CHANGE_OF_MIND"
	| "ordering.ReturnReason.buyer_reply_notice.RETURN_REASON_DEFECTIVE"
	| "ordering.ReturnReason.buyer_reply_notice.RETURN_REASON_NOT_AS_DESCRIBED"
	| "ordering.ReturnReason.buyer_reply_notice.RETURN_REASON_OTHER"
	| "ordering.ReturnReason.buyer_reply_notice.RETURN_REASON_WRONG_ITEM"
	| "ordering.ReturnReason.buyer_request_notice.RETURN_REASON_CHANGE_OF_MIND"
	| "ordering.ReturnReason.buyer_request_notice.RETURN_REASON_DEFECTIVE"
	| "ordering.ReturnReason.buyer_request_notice.RETURN_REASON_NOT_AS_DESCRIBED"
	| "ordering.ReturnReason.buyer_request_notice.RETURN_REASON_OTHER"
	| "ordering.ReturnReason.buyer_request_notice.RETURN_REASON_WRONG_ITEM"
	| "ordering.ReturnReason.seller_deadline_passed.RETURN_REASON_CHANGE_OF_MIND"
	| "ordering.ReturnReason.seller_deadline_passed.RETURN_REASON_DEFECTIVE"
	| "ordering.ReturnReason.seller_deadline_passed.RETURN_REASON_NOT_AS_DESCRIBED"
	| "ordering.ReturnReason.seller_deadline_passed.RETURN_REASON_OTHER"
	| "ordering.ReturnReason.seller_deadline_passed.RETURN_REASON_WRONG_ITEM"
	| "ordering.ReturnReason.seller_reply_notice.RETURN_REASON_CHANGE_OF_MIND"
	| "ordering.ReturnReason.seller_reply_notice.RETURN_REASON_DEFECTIVE"
	| "ordering.ReturnReason.seller_reply_notice.RETURN_REASON_NOT_AS_DESCRIBED"
	| "ordering.ReturnReason.seller_reply_notice.RETURN_REASON_OTHER"
	| "ordering.ReturnReason.seller_reply_notice.RETURN_REASON_WRONG_ITEM"
	| "ordering.ReturnRequest.approve_action"
	| "ordering.ReturnRequest.confirm_deadline_notice"
	| "ordering.ReturnRequest.confirm_deadline_passed"
	| "ordering.ReturnRequest.confirm_receipt_action"
	| "ordering.ReturnRequest.confirm_submit_action"
	| "ordering.ReturnRequest.confirm_warning"
	| "ordering.ReturnRequest.extend_action"
	| "ordering.ReturnRequest.lapsed_notice"
	| "ordering.ReturnRequest.refund_without_return_action"
	| "ordering.ReturnRequest.reject_action"
	| "ordering.ReturnRequest.request_note"
	| "ordering.ReturnRequest.seller_confirm_deadline"
	| "ordering.ReturnRequest.seller_title"
	| "ordering.ReturnRequest.ship_back_action"
	| "ordering.ReturnRequest.ship_by_banner"
	| "ordering.ReturnRequest.shipped_back_title"
	| "ordering.ReturnRequestStatus.RETURN_REQUEST_STATUS_APPROVED"
	| "ordering.ReturnRequestStatus.RETURN_REQUEST_STATUS_LAPSED"
	| "ordering.ReturnRequestStatus.RETURN_REQUEST_STATUS_RECEIVED"
	| "ordering.ReturnRequestStatus.RETURN_REQUEST_STATUS_REJECTED"
	| "ordering.ReturnRequestStatus.RETURN_REQUEST_STATUS_REQUESTED"
	| "ordering.ReturnRequestStatus.RETURN_REQUEST_STATUS_SHIPPED_BACK"
	| "ordering.ReturnRequestStatus.RETURN_REQUEST_STATUS_WITHDRAWN"
	| "ordering.ReturnRequestStatus.seller_label.RETURN_REQUEST_STATUS_APPROVED"
	| "ordering.ReturnRequestStatus.seller_label.RETURN_REQUEST_STATUS_LAPSED"
	| "ordering.ReturnRequestStatus.seller_label.RETURN_REQUEST_STATUS_RECEIVED"
	| "ordering.ReturnRequestStatus.seller_label.RETURN_REQUEST_STATUS_REJECTED"
	| "ordering.ReturnRequestStatus.seller_label.RETURN_REQUEST_STATUS_REQUESTED"
	| "ordering.ReturnRequestStatus.seller_label.RETURN_REQUEST_STATUS_SHIPPED_BACK"
	| "ordering.ReturnRequestStatus.seller_label.RETURN_REQUEST_STATUS_WITHDRAWN"
	| "ordering.ReturnShippingPayer.RETURN_SHIPPING_PAYER_BUYER"
	| "ordering.ReturnShippingPayer.RETURN_SHIPPING_PAYER_SELLER"
	| "ordering.ReturnShippingPayer.seller_label.RETURN_SHIPPING_PAYER_BUYER"
	| "ordering.ReturnShippingPayer.seller_label.RETURN_SHIPPING_PAYER_SELLER"
	| "ordering.SellerOrder.cancel_action"
	| "ordering.SellerOrder.cancel_refund_note"
	| "ordering.SellerOrder.carrier_name_label"
	| "ordering.SellerOrder.open_ship_form_action"
	| "ordering.SellerOrder.ship_action"
	| "ordering.SellerOrder.ship_by_banner"
	| "ordering.SellerOrder.shipping_title"
	| "ordering.SellerRefund.action"
	| "ordering.SellerRefund.confirm_action"
	| "ordering.SellerRefund.note"
	| "payment.EarningsHoldReason.EARNINGS_HOLD_REASON_ORDER_NOT_COMPLETED"
	| "payment.EarningsHoldReason.EARNINGS_HOLD_REASON_PAYOUT_ACCOUNT_INACTIVE"
	| "payment.EarningsHoldReason.EARNINGS_HOLD_REASON_PROCESSING"
	| "payment.PaymentAccountStatus.PAYMENT_ACCOUNT_STATUS_ACTION_REQUIRED"
	| "payment.PaymentAccountStatus.PAYMENT_ACCOUNT_STATUS_DISABLED"
	| "payment.PaymentAccountStatus.PAYMENT_ACCOUNT_STATUS_ENABLED"
	| "payment.PaymentAccountStatus.PAYMENT_ACCOUNT_STATUS_NOT_CREATED"
	| "payment.PaymentAccountStatus.PAYMENT_ACCOUNT_STATUS_UNDER_REVIEW"
	| "payment.PaymentAnomalyKind.PAYMENT_ANOMALY_KIND_MOVEMENT"
	| "payment.PaymentAnomalyKind.PAYMENT_ANOMALY_KIND_PAYMENT"
	| "payment.PaymentAnomalyKind.PAYMENT_ANOMALY_KIND_REFUND"
	| "payment.PaymentAnomalyOutcome.PAYMENT_ANOMALY_OUTCOME_FAILED"
	| "payment.PaymentAnomalyOutcome.PAYMENT_ANOMALY_OUTCOME_SUCCEEDED"
	| "payment.PaymentAnomalyResolutionReason.PAYMENT_ANOMALY_RESOLUTION_REASON_DUPLICATE"
	| "payment.PaymentAnomalyResolutionReason.PAYMENT_ANOMALY_RESOLUTION_REASON_OTHER"
	| "payment.PaymentAnomalyResolutionReason.PAYMENT_ANOMALY_RESOLUTION_REASON_PROVIDER_EXECUTED_NOT_RECORDED"
	| "payment.PaymentAnomalyResolutionReason.PAYMENT_ANOMALY_RESOLUTION_REASON_PROVIDER_NOT_EXECUTED"
	| "payment.PaymentDisputeStatus.PAYMENT_DISPUTE_STATUS_CLOSED"
	| "payment.PaymentDisputeStatus.PAYMENT_DISPUTE_STATUS_LOST"
	| "payment.PaymentDisputeStatus.PAYMENT_DISPUTE_STATUS_OPEN"
	| "payment.PaymentDisputeStatus.PAYMENT_DISPUTE_STATUS_WON"
	| "payment.PaymentMovementKind.PAYMENT_MOVEMENT_KIND_REVERSAL"
	| "payment.PaymentMovementKind.PAYMENT_MOVEMENT_KIND_TRANSFER"
	| "payment.PaymentMovementStatus.PAYMENT_MOVEMENT_STATUS_ANOMALY"
	| "payment.PaymentMovementStatus.PAYMENT_MOVEMENT_STATUS_CALLING"
	| "payment.PaymentMovementStatus.PAYMENT_MOVEMENT_STATUS_FAILED"
	| "payment.PaymentMovementStatus.PAYMENT_MOVEMENT_STATUS_SUCCEEDED"
	| "payment.PaymentRefundStatus.PAYMENT_REFUND_STATUS_ANOMALY"
	| "payment.PaymentRefundStatus.PAYMENT_REFUND_STATUS_NEEDS_ACTION"
	| "payment.PaymentRefundStatus.PAYMENT_REFUND_STATUS_PENDING"
	| "payment.PaymentRefundStatus.PAYMENT_REFUND_STATUS_RECOVERED_BY_DISPUTE"
	| "payment.PaymentRefundStatus.PAYMENT_REFUND_STATUS_REFUNDED_EXTERNALLY"
	| "payment.PaymentRefundStatus.PAYMENT_REFUND_STATUS_REFUNDING"
	| "payment.PaymentRefundStatus.PAYMENT_REFUND_STATUS_SUCCEEDED"
	| "payment.PaymentRefundStatus.PAYMENT_REFUND_STATUS_WAIVED"
	| "payment.PaymentStatus.PAYMENT_STATUS_ANOMALY"
	| "payment.PaymentStatus.PAYMENT_STATUS_AWAITING_PAYMENT"
	| "payment.PaymentStatus.PAYMENT_STATUS_CANCELED"
	| "payment.PaymentStatus.PAYMENT_STATUS_CREATE_FAILED"
	| "payment.PaymentStatus.PAYMENT_STATUS_CREATING"
	| "payment.PaymentStatus.PAYMENT_STATUS_PROCESSING"
	| "payment.PaymentStatus.PAYMENT_STATUS_SUCCEEDED"
	| "payment.RequirementCollection.REQUIREMENT_COLLECTION_PLATFORM"
	| "payment.RequirementCollection.REQUIREMENT_COLLECTION_PROVIDER"
	| "payment.SettlementBlockedReason.SETTLEMENT_BLOCKED_REASON_ACCOUNT_INACTIVE"
	| "payment.SettlementBlockedReason.SETTLEMENT_BLOCKED_REASON_FACTS_PENDING"
	| "payment.SettlementBlockedReason.SETTLEMENT_BLOCKED_REASON_PLATFORM_BALANCE"
	| "payment.SettlementBlockedReason.SETTLEMENT_BLOCKED_REASON_PROVIDER_REFUSED"
	| "payment.SettlementBlockedReason.SETTLEMENT_BLOCKED_REASON_PROVIDER_THROTTLED"
	| "payment.SettlementBlockedReason.SETTLEMENT_BLOCKED_REASON_RECONCILE_ERROR"
	| "payment.SettlementBlockedReason.SETTLEMENT_BLOCKED_REASON_SOURCE_CAPACITY"
	| "procurement.Activity.seller_count"
	| "procurement.CancelDisposition.CANCEL_DISPOSITION_ALREADY_CANCELLED"
	| "procurement.CancelDisposition.CANCEL_DISPOSITION_ALREADY_TERMINAL"
	| "procurement.CancelDisposition.CANCEL_DISPOSITION_REQUESTED"
	| "procurement.CancelDisposition.CANCEL_DISPOSITION_TOO_LATE"
	| "procurement.QuoteAcceptability.QUOTE_ACCEPTABILITY_ACCEPTABLE"
	| "procurement.QuoteAcceptability.QUOTE_ACCEPTABILITY_EXPIRED"
	| "procurement.QuoteAcceptability.QUOTE_ACCEPTABILITY_INELIGIBLE"
	| "procurement.QuoteAcceptability.QUOTE_ACCEPTABILITY_REQUEST_CHANGED"
	| "procurement.QuoteAcceptability.QUOTE_ACCEPTABILITY_SUPERSEDED"
	| "procurement.QuoteAcceptability.QUOTE_ACCEPTABILITY_WITHDRAWN"
	| "procurement.RejectionReason.REJECTION_REASON_BUDGET_RANGE"
	| "procurement.RejectionReason.REJECTION_REASON_DATE_FORMAT"
	| "procurement.RejectionReason.REJECTION_REASON_DATE_MISSING_YEAR"
	| "procurement.RejectionReason.REJECTION_REASON_DATE_PAST"
	| "procurement.RejectionReason.REJECTION_REASON_DATE_TOO_FAR"
	| "procurement.RejectionReason.REJECTION_REASON_EMPTY"
	| "procurement.RejectionReason.REJECTION_REASON_QUANTITY_NOT_INTEGER"
	| "procurement.RejectionReason.REJECTION_REASON_QUANTITY_RANGE"
	| "procurement.RejectionReason.REJECTION_REASON_RESOLUTION_NO_ITEM"
	| "procurement.RejectionReason.REJECTION_REASON_RESOLUTION_NO_LABEL"
	| "procurement.RejectionReason.REJECTION_REASON_RESOLUTION_UNKNOWN_KIND"
	| "procurement.RejectionReason.REJECTION_REASON_TRUNCATED"
	| "procurement.RejectionReason.REJECTION_REASON_UNIT_NOT_ALLOWED"
	| "procurement.RunFailureReason.RUN_FAILURE_REASON_ANSWER_REJECTED"
	| "procurement.RunFailureReason.RUN_FAILURE_REASON_ITEM_CATEGORY_UNAVAILABLE"
	| "procurement.RunFailureReason.RUN_FAILURE_REASON_MODEL_UNAVAILABLE"
	| "procurement.RunFailureReason.RUN_FAILURE_REASON_SEARCH_FAILED"
	| "procurement.RunFailureReason.RUN_FAILURE_REASON_TURN_PIPELINE_ERROR"
	| "procurement.RunFailureReason.RUN_FAILURE_REASON_WORKER_LOST"
	| "procurement.SellerResponseStatus.SELLER_RESPONSE_STATUS_ACTIVE"
	| "procurement.SellerResponseStatus.SELLER_RESPONSE_STATUS_EXPIRED"
	| "procurement.SellerResponseStatus.SELLER_RESPONSE_STATUS_SUPERSEDED"
	| "procurement.SellerResponseStatus.SELLER_RESPONSE_STATUS_WITHDRAWN"
	| "procurement.SellerResponseStatus.seller_banner.SELLER_RESPONSE_STATUS_ACTIVE"
	| "procurement.SellerResponseStatus.seller_banner.SELLER_RESPONSE_STATUS_EXPIRED"
	| "procurement.SellerResponseStatus.seller_banner.SELLER_RESPONSE_STATUS_WITHDRAWN"
	| "procurement.StepStatus.STEP_STATUS_CANCELLED"
	| "procurement.StepStatus.STEP_STATUS_FAILED"
	| "procurement.StepStatus.STEP_STATUS_PENDING"
	| "procurement.StepStatus.STEP_STATUS_RUNNING"
	| "procurement.StepStatus.STEP_STATUS_SKIPPED"
	| "procurement.StepStatus.STEP_STATUS_SUCCEEDED"
	| "procurement.StepStatus.STEP_STATUS_WAITING_FOR_INPUT"
	| "procurement.WriteClosedReason.seller_banner.WRITE_CLOSED_REASON_ACTIVE_ACCEPTANCE"
	| "procurement.WriteClosedReason.seller_banner.WRITE_CLOSED_REASON_DEADLINE_PASSED"
	| "procurement.WriteClosedReason.seller_banner.WRITE_CLOSED_REASON_DECLINED"
	| "procurement.WriteClosedReason.seller_banner.WRITE_CLOSED_REASON_REQUESTER_DELETED"
	| "procurement.WriteClosedReason.seller_banner.WRITE_CLOSED_REASON_REQUEST_CHANGED"
	| "procurement.WriteClosedReason.seller_banner.WRITE_CLOSED_REASON_REQUEST_CLOSED"
	| "procurement.WriteClosedReason.seller_banner_open_quote.WRITE_CLOSED_REASON_DEADLINE_PASSED"
	| "procurement.WriteClosedReason.seller_label.WRITE_CLOSED_REASON_ACTIVE_ACCEPTANCE"
	| "procurement.WriteClosedReason.seller_label.WRITE_CLOSED_REASON_DEADLINE_PASSED"
	| "procurement.WriteClosedReason.seller_label.WRITE_CLOSED_REASON_DECLINED"
	| "procurement.WriteClosedReason.seller_label.WRITE_CLOSED_REASON_REQUESTER_DELETED"
	| "procurement.WriteClosedReason.seller_label.WRITE_CLOSED_REASON_REQUEST_CHANGED"
	| "procurement.WriteClosedReason.seller_label.WRITE_CLOSED_REASON_REQUEST_CLOSED"
	| "review.Review.rating_label_1"
	| "review.Review.rating_label_2"
	| "review.Review.rating_label_3"
	| "review.Review.rating_label_4"
	| "review.Review.rating_label_5"
	| "review.ReviewAuthor.anonymous_name"
	| "seller.InquiryKind.INQUIRY_KIND_EXPLANATION"
	| "seller.InquiryKind.INQUIRY_KIND_RECORDS"
	| "seller.InquiryReplyChannel.INQUIRY_REPLY_CHANNEL_EMAIL"
	| "seller.InquiryReplyChannel.INQUIRY_REPLY_CHANNEL_MESSAGING"
	| "seller.InquiryReplyChannel.INQUIRY_REPLY_CHANNEL_OTHER"
	| "seller.InquiryReplyChannel.INQUIRY_REPLY_CHANNEL_PHONE"
	| "seller.InquiryReplyChannel.INQUIRY_REPLY_CHANNEL_SELLER_CENTER"
	| "seller.InquiryState.INQUIRY_STATE_OPEN"
	| "seller.InquiryState.INQUIRY_STATE_REPLIED"
	| "seller.InquiryState.INQUIRY_STATE_WITHDRAWN"
	| "seller.KYCApplication.decide_time"
	| "seller.KYCApplication.submit_time"
	| "seller.KYCField.KYC_FIELD_BUSINESS_COMPANY_ADDRESS"
	| "seller.KYCField.KYC_FIELD_BUSINESS_COMPANY_DOCUMENTS"
	| "seller.KYCField.KYC_FIELD_BUSINESS_COMPANY_NAME"
	| "seller.KYCField.KYC_FIELD_BUSINESS_COMPANY_PHONE"
	| "seller.KYCField.KYC_FIELD_BUSINESS_COMPANY_REGISTER_DATE"
	| "seller.KYCField.KYC_FIELD_BUSINESS_TAX_ID"
	| "seller.KYCField.KYC_FIELD_PRODUCT_TYPE"
	| "seller.KYCField.KYC_FIELD_WEBSITE_URL"
	| "seller.KYCStatus.KYC_STATUS_APPROVED"
	| "seller.KYCStatus.KYC_STATUS_CANCELLED"
	| "seller.KYCStatus.KYC_STATUS_DRAFT"
	| "seller.KYCStatus.KYC_STATUS_REJECTED"
	| "seller.KYCStatus.KYC_STATUS_SUBMITTED"
	| "seller.Measure.appeal_deadline"
	| "seller.Measure.meta_kind"
	| "seller.Measure.meta_severity"
	| "seller.Measure.meta_termination_ground"
	| "seller.Measure.rejection_cooldown_warning"
	| "seller.Measure.removed_contents_cleared"
	| "seller.Measure.removed_contents_heading"
	| "seller.Measure.suspension_active_open"
	| "seller.Measure.suspension_active_until"
	| "seller.Measure.suspension_ended"
	| "seller.Measure.termination_effective"
	| "seller.Measure.termination_effective_ended"
	| "seller.Measure.termination_notice"
	| "seller.Measure.title_fallback"
	| "seller.Measure.title_risk"
	| "seller.Measure.title_risk_fallback"
	| "seller.Measure.view_content_link"
	| "seller.MeasureKind.MEASURE_KIND_CONTENT_TAKEDOWN"
	| "seller.MeasureKind.MEASURE_KIND_SUSPENSION"
	| "seller.MeasureKind.MEASURE_KIND_TERMINATION"
	| "seller.MeasureKind.MEASURE_KIND_WARNING"
	| "seller.MeasureRequest.reply_note"
	| "seller.OnboardingAction.button.ONBOARDING_ACTION_CONTACT_SUPPORT"
	| "seller.OnboardingAction.button.ONBOARDING_ACTION_EDIT_PROFILE"
	| "seller.OnboardingAction.button.ONBOARDING_ACTION_EDIT_SHIPPING_FEE"
	| "seller.OnboardingAction.button.ONBOARDING_ACTION_START_PAYMENT_ONBOARDING"
	| "seller.OnboardingAction.button.ONBOARDING_ACTION_SUBMIT_CERTIFICATION"
	| "seller.OnboardingTaskId.description.ONBOARDING_TASK_ID_PAYMENT_ACCOUNT"
	| "seller.OnboardingTaskId.description.ONBOARDING_TASK_ID_PLATFORM_REVIEW"
	| "seller.OnboardingTaskId.description.ONBOARDING_TASK_ID_PROFILE"
	| "seller.OnboardingTaskId.description.ONBOARDING_TASK_ID_SHIPPING_FEE"
	| "seller.OnboardingTaskId.panel_description.ONBOARDING_TASK_ID_PAYMENT_ACCOUNT"
	| "seller.OnboardingTaskId.panel_description.ONBOARDING_TASK_ID_PLATFORM_REVIEW"
	| "seller.OnboardingTaskId.panel_description.ONBOARDING_TASK_ID_PROFILE"
	| "seller.OnboardingTaskId.panel_description.ONBOARDING_TASK_ID_SHIPPING_FEE"
	| "seller.OnboardingTaskId.panel_title.ONBOARDING_TASK_ID_PAYMENT_ACCOUNT"
	| "seller.OnboardingTaskId.panel_title.ONBOARDING_TASK_ID_PLATFORM_REVIEW"
	| "seller.OnboardingTaskId.panel_title.ONBOARDING_TASK_ID_PROFILE"
	| "seller.OnboardingTaskId.panel_title.ONBOARDING_TASK_ID_SHIPPING_FEE"
	| "seller.PaymentAccount.payouts_inactive_note"
	| "seller.SellerRequirement.SELLER_REQUIREMENT_ADDRESS"
	| "seller.SellerRequirement.SELLER_REQUIREMENT_LOGO"
	| "seller.SellerRequirement.SELLER_REQUIREMENT_NOT_CLOSING"
	| "seller.SellerRequirement.SELLER_REQUIREMENT_NOT_SUSPENDED"
	| "seller.SellerRequirement.SELLER_REQUIREMENT_ONBOARDING_COMPLETE"
	| "seller.SellerRequirement.SELLER_REQUIREMENT_STORE_ACTIVE"
	| "seller.SellerRequirement.SELLER_REQUIREMENT_STORE_NAME"
	| "seller.ShippingRateKind.SHIPPING_RATE_KIND_FLAT"
	| "seller.ShippingRateKind.SHIPPING_RATE_KIND_PER_ITEM"
	| "seller.StoreField.STORE_FIELD_ADDRESS"
	| "seller.StoreField.STORE_FIELD_CONTACT_MOBILE"
	| "seller.StoreField.STORE_FIELD_CONTACT_NAME"
	| "seller.StoreField.STORE_FIELD_CONTACT_PHONE"
	| "seller.StoreField.STORE_FIELD_SUPPORT_EMAIL"
	| "social.CommentState.placeholder.COMMENT_STATE_DELETED"
	| "social.CommentState.placeholder.COMMENT_STATE_HIDDEN"
	;

export const MODERATION_MEASURE_REQUEST_KIND_NAME: Readonly<Record<number, string>> = {
	1: "MEASURE_REQUEST_KIND_APPEAL",
	2: "MEASURE_REQUEST_KIND_REMEDIATION",
};

export const PROCUREMENT_STEP_STATUS_NAME: Readonly<Record<number, string>> = {
	1: "STEP_STATUS_PENDING",
	2: "STEP_STATUS_RUNNING",
	3: "STEP_STATUS_WAITING_FOR_INPUT",
	4: "STEP_STATUS_SUCCEEDED",
	5: "STEP_STATUS_FAILED",
	6: "STEP_STATUS_SKIPPED",
	7: "STEP_STATUS_CANCELLED",
};

export const SELLER_MEASURE_KIND_NAME: Readonly<Record<number, string>> = {
	1: "MEASURE_KIND_WARNING",
	2: "MEASURE_KIND_SUSPENSION",
	3: "MEASURE_KIND_TERMINATION",
	4: "MEASURE_KIND_CONTENT_TAKEDOWN",
};

const ADMIN_CATALOG_COLLECTION_KIND: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "admin.catalog.CollectionKind.COLLECTION_KIND_RULE",
	2: "admin.catalog.CollectionKind.COLLECTION_KIND_MANUAL",
};

export function adminCatalogCollectionKind(v: CollectionKind): UiMessage | undefined {
	const key = ADMIN_CATALOG_COLLECTION_KIND[v];
	if (key === undefined) return undefined;
	return { key };
}

const ADMIN_COMMON_CONTACT_REVEAL_REASON: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "admin.common.ContactRevealReason.CONTACT_REVEAL_REASON_USER_SUPPORT",
	2: "admin.common.ContactRevealReason.CONTACT_REVEAL_REASON_REVIEW_FOLLOW_UP",
	3: "admin.common.ContactRevealReason.CONTACT_REVEAL_REASON_BUYER_COMPLAINT",
	4: "admin.common.ContactRevealReason.CONTACT_REVEAL_REASON_LEGAL_REQUEST",
	5: "admin.common.ContactRevealReason.CONTACT_REVEAL_REASON_RISK_INVESTIGATION",
};

export function adminCommonContactRevealReason(v: ContactRevealReason): UiMessage | undefined {
	const key = ADMIN_COMMON_CONTACT_REVEAL_REASON[v];
	if (key === undefined) return undefined;
	return { key };
}

const ADMIN_DELEGATION_AUDIT_ORIGIN: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "admin.delegation.AuditOrigin.AUDIT_ORIGIN_INTERACTIVE",
	2: "admin.delegation.AuditOrigin.AUDIT_ORIGIN_SCHEDULED",
};

export function adminDelegationAuditOrigin(v: AuditOrigin): UiMessage | undefined {
	const key = ADMIN_DELEGATION_AUDIT_ORIGIN[v];
	if (key === undefined) return undefined;
	return { key };
}

const ADMIN_DELEGATION_AUTHORIZATION_ACTION: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "admin.delegation.AuthorizationAction.AUTHORIZATION_ACTION_GRANT",
	2: "admin.delegation.AuthorizationAction.AUTHORIZATION_ACTION_REINSTATE",
	3: "admin.delegation.AuthorizationAction.AUTHORIZATION_ACTION_UPDATE",
	4: "admin.delegation.AuthorizationAction.AUTHORIZATION_ACTION_REVOKE",
};

export function adminDelegationAuthorizationAction(v: AuthorizationAction): UiMessage | undefined {
	const key = ADMIN_DELEGATION_AUTHORIZATION_ACTION[v];
	if (key === undefined) return undefined;
	return { key };
}

const ADMIN_DELEGATION_AUTHORIZATION_SOURCE: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "admin.delegation.AuthorizationSource.AUTHORIZATION_SOURCE_CONTRACT",
	2: "admin.delegation.AuthorizationSource.AUTHORIZATION_SOURCE_TICKET",
	3: "admin.delegation.AuthorizationSource.AUTHORIZATION_SOURCE_PLATFORM_POLICY",
};

export function adminDelegationAuthorizationSource(v: AuthorizationSource): UiMessage | undefined {
	const key = ADMIN_DELEGATION_AUTHORIZATION_SOURCE[v];
	if (key === undefined) return undefined;
	return { key };
}

const ADMIN_DELEGATION_AUTHORIZATION_SOURCE_REFERENCE_HINT: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "admin.delegation.AuthorizationSource.reference_hint.AUTHORIZATION_SOURCE_CONTRACT",
	2: "admin.delegation.AuthorizationSource.reference_hint.AUTHORIZATION_SOURCE_TICKET",
	3: "admin.delegation.AuthorizationSource.reference_hint.AUTHORIZATION_SOURCE_PLATFORM_POLICY",
};

export function adminDelegationAuthorizationSourceReferenceHint(v: AuthorizationSource): UiMessage | undefined {
	const key = ADMIN_DELEGATION_AUTHORIZATION_SOURCE_REFERENCE_HINT[v];
	if (key === undefined) return undefined;
	return { key };
}

const ADMIN_DELEGATION_AUTHORIZATION_STATUS_FILTER: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "admin.delegation.AuthorizationStatusFilter.AUTHORIZATION_STATUS_FILTER_EFFECTIVE",
	2: "admin.delegation.AuthorizationStatusFilter.AUTHORIZATION_STATUS_FILTER_INEFFECTIVE",
};

export function adminDelegationAuthorizationStatusFilter(v: AuthorizationStatusFilter): UiMessage | undefined {
	const key = ADMIN_DELEGATION_AUTHORIZATION_STATUS_FILTER[v];
	if (key === undefined) return undefined;
	return { key };
}

const ADMIN_DELEGATION_GRANT_OUTCOME: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "admin.delegation.GrantOutcome.GRANT_OUTCOME_CREATED",
	2: "admin.delegation.GrantOutcome.GRANT_OUTCOME_REINSTATED",
};

export function adminDelegationGrantOutcome(v: GrantOutcome): UiMessage | undefined {
	const key = ADMIN_DELEGATION_GRANT_OUTCOME[v];
	if (key === undefined) return undefined;
	return { key };
}

const ADMIN_DELEGATION_GRANT_OUTCOME_SAVED_NOTICE: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "admin.delegation.GrantOutcome.saved_notice.GRANT_OUTCOME_CREATED",
	2: "admin.delegation.GrantOutcome.saved_notice.GRANT_OUTCOME_REINSTATED",
};

export function adminDelegationGrantOutcomeSavedNotice(v: GrantOutcome): UiMessage | undefined {
	const key = ADMIN_DELEGATION_GRANT_OUTCOME_SAVED_NOTICE[v];
	if (key === undefined) return undefined;
	return { key };
}

const ADMIN_DELEGATION_PREFLIGHT_DENIAL: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "admin.delegation.PreflightDenial.PREFLIGHT_DENIAL_ADMIN_NOT_ALLOWLISTED",
	2: "admin.delegation.PreflightDenial.PREFLIGHT_DENIAL_STORE_NOT_DELEGABLE",
	3: "admin.delegation.PreflightDenial.PREFLIGHT_DENIAL_AUTHORIZATION_NOT_FOUND",
	4: "admin.delegation.PreflightDenial.PREFLIGHT_DENIAL_AUTHORIZATION_REVOKED",
	5: "admin.delegation.PreflightDenial.PREFLIGHT_DENIAL_CAPABILITY_DENIED",
	6: "admin.delegation.PreflightDenial.PREFLIGHT_DENIAL_STORE_NOT_OPERABLE",
	7: "admin.delegation.PreflightDenial.PREFLIGHT_DENIAL_STORE_CLOSED",
	8: "admin.delegation.PreflightDenial.PREFLIGHT_DENIAL_ACTOR_BUSY",
	9: "admin.delegation.PreflightDenial.PREFLIGHT_DENIAL_STORE_BUSY",
};

export function adminDelegationPreflightDenial(v: PreflightDenial): UiMessage | undefined {
	const key = ADMIN_DELEGATION_PREFLIGHT_DENIAL[v];
	if (key === undefined) return undefined;
	return { key };
}

export function adminModerationCaseReportOutcomeUnset(): UiMessage {
	return { key: "admin.moderation.CaseReport.outcome_unset" };
}

const ADMIN_MODERATION_CORRECTION_ENTRY: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "admin.moderation.CorrectionEntry.CORRECTION_ENTRY_REVIEW_RELEASE",
	2: "admin.moderation.CorrectionEntry.CORRECTION_ENTRY_APPEAL_ACCEPTED",
	3: "admin.moderation.CorrectionEntry.CORRECTION_ENTRY_REVOKE",
};

export function adminModerationCorrectionEntry(v: CorrectionEntry): UiMessage | undefined {
	const key = ADMIN_MODERATION_CORRECTION_ENTRY[v];
	if (key === undefined) return undefined;
	return { key };
}

const ADMIN_MODERATION_LIFT_REASON: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "admin.moderation.LiftReason.LIFT_REASON_NO_VIOLATION",
	2: "admin.moderation.LiftReason.LIFT_REASON_WRONG_SAMPLE",
};

export function adminModerationLiftReason(v: LiftReason): UiMessage | undefined {
	const key = ADMIN_MODERATION_LIFT_REASON[v];
	if (key === undefined) return undefined;
	return { key };
}

const ADMIN_MODERATION_LIFT_REASON_HINT: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "admin.moderation.LiftReason.hint.LIFT_REASON_NO_VIOLATION",
	2: "admin.moderation.LiftReason.hint.LIFT_REASON_WRONG_SAMPLE",
};

export function adminModerationLiftReasonHint(v: LiftReason): UiMessage | undefined {
	const key = ADMIN_MODERATION_LIFT_REASON_HINT[v];
	if (key === undefined) return undefined;
	return { key };
}

const ADMIN_MODERATION_MEASURE_KIND_LABEL: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "admin.moderation.MeasureKind.label.MEASURE_KIND_WARNING",
	2: "admin.moderation.MeasureKind.label.MEASURE_KIND_SUSPENSION",
	3: "admin.moderation.MeasureKind.label.MEASURE_KIND_TERMINATION",
	4: "admin.moderation.MeasureKind.label.MEASURE_KIND_CONTENT_TAKEDOWN",
	5: "admin.moderation.MeasureKind.label.MEASURE_KIND_BUYER_RESTRICTION",
	6: "admin.moderation.MeasureKind.label.MEASURE_KIND_ACCOUNT_SUSPENSION",
};

export function adminModerationMeasureKindLabel(v: MeasureKind): UiMessage | undefined {
	const key = ADMIN_MODERATION_MEASURE_KIND_LABEL[v];
	if (key === undefined) return undefined;
	return { key };
}

const ADMIN_MODERATION_REPORT_MARK: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "admin.moderation.ReportMark.REPORT_MARK_INSUFFICIENT",
	2: "admin.moderation.ReportMark.REPORT_MARK_DUPLICATE",
	3: "admin.moderation.ReportMark.REPORT_MARK_ABUSIVE",
};

export function adminModerationReportMark(v: ReportMark): UiMessage | undefined {
	const key = ADMIN_MODERATION_REPORT_MARK[v];
	if (key === undefined) return undefined;
	return { key };
}

const ADMIN_ORDERING_RECIPIENT_REVEAL_REASON: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "admin.ordering.RecipientRevealReason.RECIPIENT_REVEAL_REASON_BUYER_COMPLAINT",
	2: "admin.ordering.RecipientRevealReason.RECIPIENT_REVEAL_REASON_DELIVERY_DISPUTE",
	3: "admin.ordering.RecipientRevealReason.RECIPIENT_REVEAL_REASON_LEGAL_REQUEST",
	4: "admin.ordering.RecipientRevealReason.RECIPIENT_REVEAL_REASON_RISK_INVESTIGATION",
};

export function adminOrderingRecipientRevealReason(v: RecipientRevealReason): UiMessage | undefined {
	const key = ADMIN_ORDERING_RECIPIENT_REVEAL_REASON[v];
	if (key === undefined) return undefined;
	return { key };
}

export function adminOrderingReturnRequestRefundNeedsHandling(): UiMessage {
	return { key: "admin.ordering.ReturnRequest.refund_needs_handling" };
}

const ASSISTANT_ASSISTANT_TOOL: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "assistant.AssistantTool.ASSISTANT_TOOL_GET_MY_ORDERS",
	2: "assistant.AssistantTool.ASSISTANT_TOOL_GET_BUYER_ORDER_DETAIL",
	3: "assistant.AssistantTool.ASSISTANT_TOOL_TRACK_MY_PACKAGE",
};

export function assistantAssistantTool(v: AssistantTool): UiMessage | undefined {
	const key = ASSISTANT_ASSISTANT_TOOL[v];
	if (key === undefined) return undefined;
	return { key };
}

const BUYER_GENDER: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "buyer.Gender.GENDER_MALE",
	2: "buyer.Gender.GENDER_FEMALE",
	3: "buyer.Gender.GENDER_OTHER",
};

export function buyerGender(v: Gender): UiMessage | undefined {
	const key = BUYER_GENDER[v];
	if (key === undefined) return undefined;
	return { key };
}

export function buyerProfileDeletedName(): UiMessage {
	return { key: "buyer.Profile.deleted_name" };
}

export function buyerProfileGenderUnset(): UiMessage {
	return { key: "buyer.Profile.gender_unset" };
}

const CATALOG_HASHTAG_MATCH: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "catalog.HashtagMatch.HASHTAG_MATCH_ANY",
	2: "catalog.HashtagMatch.HASHTAG_MATCH_ALL",
};

export function catalogHashtagMatch(v: HashtagMatch): UiMessage | undefined {
	const key = CATALOG_HASHTAG_MATCH[v];
	if (key === undefined) return undefined;
	return { key };
}

export function catalogProductDiscontinuedNotice(): UiMessage {
	return { key: "catalog.Product.discontinued_notice" };
}

const CATALOG_PRODUCT_AVAILABILITY: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "catalog.ProductAvailability.PRODUCT_AVAILABILITY_IN_STOCK",
	2: "catalog.ProductAvailability.PRODUCT_AVAILABILITY_OUT_OF_STOCK",
	3: "catalog.ProductAvailability.PRODUCT_AVAILABILITY_DISCONTINUED",
};

export function catalogProductAvailability(v: ProductAvailability): UiMessage | undefined {
	const key = CATALOG_PRODUCT_AVAILABILITY[v];
	if (key === undefined) return undefined;
	return { key };
}

const CATALOG_PRODUCT_SORT: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "catalog.ProductSort.PRODUCT_SORT_LATEST",
	2: "catalog.ProductSort.PRODUCT_SORT_PRICE_ASC",
	3: "catalog.ProductSort.PRODUCT_SORT_PRICE_DESC",
	4: "catalog.ProductSort.PRODUCT_SORT_SALES",
	5: "catalog.ProductSort.PRODUCT_SORT_RATING",
	6: "catalog.ProductSort.PRODUCT_SORT_RELEVANCE",
};

export function catalogProductSort(v: ProductSort): UiMessage | undefined {
	const key = CATALOG_PRODUCT_SORT[v];
	if (key === undefined) return undefined;
	return { key };
}

const CATALOG_PRODUCT_STATUS: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "catalog.ProductStatus.PRODUCT_STATUS_DRAFT",
	2: "catalog.ProductStatus.PRODUCT_STATUS_ACTIVE",
	3: "catalog.ProductStatus.PRODUCT_STATUS_ARCHIVED",
};

export function catalogProductStatus(v: ProductStatus): UiMessage | undefined {
	const key = CATALOG_PRODUCT_STATUS[v];
	if (key === undefined) return undefined;
	return { key };
}

export function chatMessageUnsupportedKind(): UiMessage {
	return { key: "chat.Message.unsupported_kind" };
}

export function chatPreviewErased(): UiMessage {
	return { key: "chat.Preview.erased" };
}

export function chatPreviewHidden(): UiMessage {
	return { key: "chat.Preview.hidden" };
}

export function chatPreviewImage(): UiMessage {
	return { key: "chat.Preview.image" };
}

const COMMON_POLICY_CATEGORY: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "common.PolicyCategory.POLICY_CATEGORY_FOOD_SAFETY",
	2: "common.PolicyCategory.POLICY_CATEGORY_PROHIBITED_GOODS",
	3: "common.PolicyCategory.POLICY_CATEGORY_UNLICENSED_SALE",
	4: "common.PolicyCategory.POLICY_CATEGORY_MISLEADING_INFO",
	5: "common.PolicyCategory.POLICY_CATEGORY_FAKE_CERTIFICATION",
	6: "common.PolicyCategory.POLICY_CATEGORY_COUNTERFEIT",
	7: "common.PolicyCategory.POLICY_CATEGORY_IP_INFRINGEMENT",
	8: "common.PolicyCategory.POLICY_CATEGORY_FRAUD",
	9: "common.PolicyCategory.POLICY_CATEGORY_OFF_PLATFORM_TRADE",
	10: "common.PolicyCategory.POLICY_CATEGORY_PRIVACY",
	11: "common.PolicyCategory.POLICY_CATEGORY_IMPERSONATION",
	12: "common.PolicyCategory.POLICY_CATEGORY_PLATFORM_ABUSE",
	13: "common.PolicyCategory.POLICY_CATEGORY_OTHER",
	14: "common.PolicyCategory.POLICY_CATEGORY_SPAM",
	15: "common.PolicyCategory.POLICY_CATEGORY_HARASSMENT",
	16: "common.PolicyCategory.POLICY_CATEGORY_HATE",
	17: "common.PolicyCategory.POLICY_CATEGORY_SEXUAL_CONTENT",
};

export function commonPolicyCategory(v: PolicyCategory): UiMessage | undefined {
	const key = COMMON_POLICY_CATEGORY[v];
	if (key === undefined) return undefined;
	return { key };
}

export function commonStoreCardClosedStore(): UiMessage {
	return { key: "common.StoreCard.closed_store" };
}

const COMMON_STORE_CARD_STATUS: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "common.StoreCardStatus.STORE_CARD_STATUS_OPEN",
	2: "common.StoreCardStatus.STORE_CARD_STATUS_PAUSED",
	3: "common.StoreCardStatus.STORE_CARD_STATUS_CLOSED",
};

export function commonStoreCardStatus(v: StoreCardStatus): UiMessage | undefined {
	const key = COMMON_STORE_CARD_STATUS[v];
	if (key === undefined) return undefined;
	return { key };
}

const COMMON_SUBJECT_KIND: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "common.SubjectKind.SUBJECT_KIND_POST",
	2: "common.SubjectKind.SUBJECT_KIND_COMMENT",
	3: "common.SubjectKind.SUBJECT_KIND_FORUM_ENTRY",
	4: "common.SubjectKind.SUBJECT_KIND_CHAT_MESSAGE",
	5: "common.SubjectKind.SUBJECT_KIND_REVIEW_REPLY",
	6: "common.SubjectKind.SUBJECT_KIND_PRODUCT",
	7: "common.SubjectKind.SUBJECT_KIND_REVIEW",
	8: "common.SubjectKind.SUBJECT_KIND_BUYER",
	9: "common.SubjectKind.SUBJECT_KIND_STORE",
};

export function commonSubjectKind(v: SubjectKind): UiMessage | undefined {
	const key = COMMON_SUBJECT_KIND[v];
	if (key === undefined) return undefined;
	return { key };
}

const COMMON_UNIT: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "common.Unit.UNIT_PIECE",
	2: "common.Unit.UNIT_SET",
	3: "common.Unit.UNIT_BOX",
	4: "common.Unit.UNIT_PACK",
	5: "common.Unit.UNIT_PAIR",
	6: "common.Unit.UNIT_KILOGRAM",
	7: "common.Unit.UNIT_METER",
};

export function commonUnit(v: Unit): UiMessage | undefined {
	const key = COMMON_UNIT[v];
	if (key === undefined) return undefined;
	return { key };
}

const COMMON_ERROR: Readonly<Partial<Record<Code, UiTextKey>>> = {
	[Code.Aborted]: "common.error.ABORTED",
	[Code.AlreadyExists]: "common.error.ALREADY_EXISTS",
	[Code.DataLoss]: "common.error.DATA_LOSS",
	[Code.DeadlineExceeded]: "common.error.DEADLINE_EXCEEDED",
	[Code.FailedPrecondition]: "common.error.FAILED_PRECONDITION",
	[Code.Internal]: "common.error.INTERNAL",
	[Code.InvalidArgument]: "common.error.INVALID_ARGUMENT",
	[Code.NotFound]: "common.error.NOT_FOUND",
	[Code.OutOfRange]: "common.error.OUT_OF_RANGE",
	[Code.PermissionDenied]: "common.error.PERMISSION_DENIED",
	[Code.ResourceExhausted]: "common.error.RESOURCE_EXHAUSTED",
	[Code.Unauthenticated]: "common.error.UNAUTHENTICATED",
	[Code.Unavailable]: "common.error.UNAVAILABLE",
	[Code.Unimplemented]: "common.error.UNIMPLEMENTED",
	[Code.Unknown]: "common.error.UNKNOWN",
};

export function commonError(code: Code): UiMessage | undefined {
	const key = COMMON_ERROR[code];
	return key === undefined ? undefined : { key };
}

export function commonUnknown(): UiMessage {
	return { key: "common.unknown" };
}

const COUPON_CAMPAIGN_STATUS: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "coupon.CampaignStatus.CAMPAIGN_STATUS_DRAFT",
	2: "coupon.CampaignStatus.CAMPAIGN_STATUS_ACTIVE",
	3: "coupon.CampaignStatus.CAMPAIGN_STATUS_ENDED",
};

export function couponCampaignStatus(v: CampaignStatus): UiMessage | undefined {
	const key = COUPON_CAMPAIGN_STATUS[v];
	if (key === undefined) return undefined;
	return { key };
}

const COUPON_DISCOUNT_TYPE: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "coupon.DiscountType.DISCOUNT_TYPE_CASH",
	2: "coupon.DiscountType.DISCOUNT_TYPE_PERCENT",
};

export function couponDiscountType(v: DiscountType): UiMessage | undefined {
	const key = COUPON_DISCOUNT_TYPE[v];
	if (key === undefined) return undefined;
	return { key };
}

const COUPON_TARGET_TYPE: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "coupon.TargetType.TARGET_TYPE_ALL",
	2: "coupon.TargetType.TARGET_TYPE_MEMBER",
	3: "coupon.TargetType.TARGET_TYPE_DESIGNATED",
};

export function couponTargetType(v: TargetType): UiMessage | undefined {
	const key = COUPON_TARGET_TYPE[v];
	if (key === undefined) return undefined;
	return { key };
}

const COUPON_VOUCHER_ORIGIN: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "coupon.VoucherOrigin.VOUCHER_ORIGIN_CLAIM",
	2: "coupon.VoucherOrigin.VOUCHER_ORIGIN_GRANT",
};

export function couponVoucherOrigin(v: VoucherOrigin): UiMessage | undefined {
	const key = COUPON_VOUCHER_ORIGIN[v];
	if (key === undefined) return undefined;
	return { key };
}

const COUPON_VOUCHER_STATUS: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "coupon.VoucherStatus.VOUCHER_STATUS_AVAILABLE",
	2: "coupon.VoucherStatus.VOUCHER_STATUS_LOCKED",
	3: "coupon.VoucherStatus.VOUCHER_STATUS_REDEEMED",
	4: "coupon.VoucherStatus.VOUCHER_STATUS_VOIDED",
};

export function couponVoucherStatus(v: VoucherStatus): UiMessage | undefined {
	const key = COUPON_VOUCHER_STATUS[v];
	if (key === undefined) return undefined;
	return { key };
}

const CRM_CUSTOMER_SORT: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "crm.CustomerSort.CUSTOMER_SORT_FIRST_ORDER_TIME",
	2: "crm.CustomerSort.CUSTOMER_SORT_TOTAL_SPENT",
	3: "crm.CustomerSort.CUSTOMER_SORT_ORDER_COUNT",
};

export function crmCustomerSort(v: CustomerSort): UiMessage | undefined {
	const key = CRM_CUSTOMER_SORT[v];
	if (key === undefined) return undefined;
	return { key };
}

const CRM_CUSTOMER_TYPE: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "crm.CustomerType.CUSTOMER_TYPE_NORMAL",
	2: "crm.CustomerType.CUSTOMER_TYPE_VIP",
};

export function crmCustomerType(v: CustomerType): UiMessage | undefined {
	const key = CRM_CUSTOMER_TYPE[v];
	if (key === undefined) return undefined;
	return { key };
}

const DELEGATION_AUDIT_ACTION: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "delegation.AuditAction.AUDIT_ACTION_STOREFRONT_UPDATE",
	2: "delegation.AuditAction.AUDIT_ACTION_PRODUCT_CREATE",
	3: "delegation.AuditAction.AUDIT_ACTION_PRODUCT_UPDATE",
	4: "delegation.AuditAction.AUDIT_ACTION_PRODUCT_PUBLISH",
	5: "delegation.AuditAction.AUDIT_ACTION_PRODUCT_UNPUBLISH",
	6: "delegation.AuditAction.AUDIT_ACTION_PRODUCT_BATCH_UNPUBLISH",
	7: "delegation.AuditAction.AUDIT_ACTION_PRODUCT_DELETE",
	8: "delegation.AuditAction.AUDIT_ACTION_PRODUCT_STOCK_ADJUST",
	9: "delegation.AuditAction.AUDIT_ACTION_PRODUCT_STOCK_SET",
	10: "delegation.AuditAction.AUDIT_ACTION_PRODUCT_DRAFT",
	11: "delegation.AuditAction.AUDIT_ACTION_POST_CREATE",
	12: "delegation.AuditAction.AUDIT_ACTION_POST_UPDATE",
	13: "delegation.AuditAction.AUDIT_ACTION_POST_PUBLISH",
	14: "delegation.AuditAction.AUDIT_ACTION_POST_UNPUBLISH",
	15: "delegation.AuditAction.AUDIT_ACTION_POST_SCHEDULE",
	16: "delegation.AuditAction.AUDIT_ACTION_ORDER_PII_REVEAL",
	17: "delegation.AuditAction.AUDIT_ACTION_STOREFRONT_READ",
	18: "delegation.AuditAction.AUDIT_ACTION_PRODUCT_READ",
	19: "delegation.AuditAction.AUDIT_ACTION_POST_READ",
	20: "delegation.AuditAction.AUDIT_ACTION_ORDER_READ",
	21: "delegation.AuditAction.AUDIT_ACTION_MEDIA_UPLOAD",
	22: "delegation.AuditAction.AUDIT_ACTION_POST_DELETE",
	23: "delegation.AuditAction.AUDIT_ACTION_POST_SCHEDULE_CANCEL",
	24: "delegation.AuditAction.AUDIT_ACTION_ORDER_SHIP",
	25: "delegation.AuditAction.AUDIT_ACTION_ORDER_CANCEL",
	26: "delegation.AuditAction.AUDIT_ACTION_ORDER_REFUND",
};

export function delegationAuditAction(v: AuditAction): UiMessage | undefined {
	const key = DELEGATION_AUDIT_ACTION[v];
	if (key === undefined) return undefined;
	return { key };
}

const DELEGATION_AUDIT_RESOURCE_TYPE: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "delegation.AuditResourceType.AUDIT_RESOURCE_TYPE_STOREFRONT",
	2: "delegation.AuditResourceType.AUDIT_RESOURCE_TYPE_PRODUCT",
	3: "delegation.AuditResourceType.AUDIT_RESOURCE_TYPE_POST",
	4: "delegation.AuditResourceType.AUDIT_RESOURCE_TYPE_ORDER",
	5: "delegation.AuditResourceType.AUDIT_RESOURCE_TYPE_MEDIA",
};

export function delegationAuditResourceType(v: AuditResourceType): UiMessage | undefined {
	const key = DELEGATION_AUDIT_RESOURCE_TYPE[v];
	if (key === undefined) return undefined;
	return { key };
}

const DELEGATION_AUDIT_RESULT: Readonly<Partial<Record<number, UiTextKey>>> = {
	2: "delegation.AuditResult.AUDIT_RESULT_SUCCEEDED",
	3: "delegation.AuditResult.AUDIT_RESULT_FAILED",
	4: "delegation.AuditResult.AUDIT_RESULT_REPLAYED",
};

export function delegationAuditResult(v: AuditResult): UiMessage | undefined {
	const key = DELEGATION_AUDIT_RESULT[v];
	if (key === undefined) return undefined;
	return { key };
}

const DELEGATION_AUDIT_RESULT_DIFF_SUMMARY_EMPTY: Readonly<Partial<Record<number, UiTextKey>>> = {
	2: "delegation.AuditResult.diff_summary_empty.AUDIT_RESULT_SUCCEEDED",
	3: "delegation.AuditResult.diff_summary_empty.AUDIT_RESULT_FAILED",
	4: "delegation.AuditResult.diff_summary_empty.AUDIT_RESULT_REPLAYED",
};

export function delegationAuditResultDiffSummaryEmpty(v: AuditResult): UiMessage | undefined {
	const key = DELEGATION_AUDIT_RESULT_DIFF_SUMMARY_EMPTY[v];
	if (key === undefined) return undefined;
	return { key };
}

const DELEGATION_AUDIT_RESULT_NO_DIFF_NOTICE: Readonly<Partial<Record<number, UiTextKey>>> = {
	2: "delegation.AuditResult.no_diff_notice.AUDIT_RESULT_SUCCEEDED",
	3: "delegation.AuditResult.no_diff_notice.AUDIT_RESULT_FAILED",
	4: "delegation.AuditResult.no_diff_notice.AUDIT_RESULT_REPLAYED",
};

export function delegationAuditResultNoDiffNotice(v: AuditResult): UiMessage | undefined {
	const key = DELEGATION_AUDIT_RESULT_NO_DIFF_NOTICE[v];
	if (key === undefined) return undefined;
	return { key };
}

const DELEGATION_CAPABILITY: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "delegation.Capability.CAPABILITY_STOREFRONT_READ",
	2: "delegation.Capability.CAPABILITY_STOREFRONT_WRITE",
	3: "delegation.Capability.CAPABILITY_PRODUCTS_READ",
	4: "delegation.Capability.CAPABILITY_PRODUCTS_WRITE",
	5: "delegation.Capability.CAPABILITY_PRODUCTS_PUBLISH",
	6: "delegation.Capability.CAPABILITY_PRODUCTS_DELETE",
	7: "delegation.Capability.CAPABILITY_POSTS_READ",
	8: "delegation.Capability.CAPABILITY_POSTS_WRITE",
	9: "delegation.Capability.CAPABILITY_POSTS_PUBLISH",
	10: "delegation.Capability.CAPABILITY_ORDERS_READ",
	11: "delegation.Capability.CAPABILITY_MEDIA_UPLOAD",
	12: "delegation.Capability.CAPABILITY_POSTS_DELETE",
	13: "delegation.Capability.CAPABILITY_ORDERS_FULFILL",
	14: "delegation.Capability.CAPABILITY_ORDERS_REFUND",
};

export function delegationCapability(v: Capability): UiMessage | undefined {
	const key = DELEGATION_CAPABILITY[v];
	if (key === undefined) return undefined;
	return { key };
}

const DELEGATION_DELEGATION_REASON: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "delegation.DelegationReason.DELEGATION_REASON_SELLER_REQUEST",
	2: "delegation.DelegationReason.DELEGATION_REASON_PLATFORM_MAINTENANCE",
	3: "delegation.DelegationReason.DELEGATION_REASON_CONTENT_GOVERNANCE",
};

export function delegationDelegationReason(v: DelegationReason): UiMessage | undefined {
	const key = DELEGATION_DELEGATION_REASON[v];
	if (key === undefined) return undefined;
	return { key };
}

const DELEGATION_DELEGATION_REASON_SELLER_VIEW: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "delegation.DelegationReason.seller_view.DELEGATION_REASON_SELLER_REQUEST",
	2: "delegation.DelegationReason.seller_view.DELEGATION_REASON_PLATFORM_MAINTENANCE",
	3: "delegation.DelegationReason.seller_view.DELEGATION_REASON_CONTENT_GOVERNANCE",
};

export function delegationDelegationReasonSellerView(v: DelegationReason): UiMessage | undefined {
	const key = DELEGATION_DELEGATION_REASON_SELLER_VIEW[v];
	if (key === undefined) return undefined;
	return { key };
}

const DELEGATION_DELEGATION_STATUS: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "delegation.DelegationStatus.DELEGATION_STATUS_ACTIVE",
	2: "delegation.DelegationStatus.DELEGATION_STATUS_EXPIRED",
	3: "delegation.DelegationStatus.DELEGATION_STATUS_REVOKED",
};

export function delegationDelegationStatus(v: DelegationStatus): UiMessage | undefined {
	const key = DELEGATION_DELEGATION_STATUS[v];
	if (key === undefined) return undefined;
	return { key };
}

const DELEGATION_DELEGATION_STATUS_DURATION_UNKNOWN: Readonly<Partial<Record<number, UiTextKey>>> = {
	3: "delegation.DelegationStatus.duration_unknown.DELEGATION_STATUS_REVOKED",
};

export function delegationDelegationStatusDurationUnknown(v: DelegationStatus): UiMessage | undefined {
	const key = DELEGATION_DELEGATION_STATUS_DURATION_UNKNOWN[v];
	if (key === undefined) return undefined;
	return { key };
}

const DELEGATION_DELEGATION_STATUS_OPEN_END_TEXT: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "delegation.DelegationStatus.open_end_text.DELEGATION_STATUS_ACTIVE",
};

export function delegationDelegationStatusOpenEndText(v: DelegationStatus): UiMessage | undefined {
	const key = DELEGATION_DELEGATION_STATUS_OPEN_END_TEXT[v];
	if (key === undefined) return undefined;
	return { key };
}

const DELEGATION_RISK_LEVEL: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "delegation.RiskLevel.RISK_LEVEL_LOW",
	2: "delegation.RiskLevel.RISK_LEVEL_MEDIUM",
	3: "delegation.RiskLevel.RISK_LEVEL_HIGH",
};

export function delegationRiskLevel(v: RiskLevel): UiMessage | undefined {
	const key = DELEGATION_RISK_LEVEL[v];
	if (key === undefined) return undefined;
	return { key };
}

const DELEGATION_RISK_LEVEL_OPERATION_BADGE: Readonly<Partial<Record<number, UiTextKey>>> = {
	3: "delegation.RiskLevel.operation_badge.RISK_LEVEL_HIGH",
};

export function delegationRiskLevelOperationBadge(v: RiskLevel): UiMessage | undefined {
	const key = DELEGATION_RISK_LEVEL_OPERATION_BADGE[v];
	if (key === undefined) return undefined;
	return { key };
}

const DELEGATION_SELLER_DELEGATION_STATE: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "delegation.SellerDelegationState.SELLER_DELEGATION_STATE_ACTIVE",
	2: "delegation.SellerDelegationState.SELLER_DELEGATION_STATE_ENDED",
	3: "delegation.SellerDelegationState.SELLER_DELEGATION_STATE_EXPIRED",
	4: "delegation.SellerDelegationState.SELLER_DELEGATION_STATE_REVOKED",
};

export function delegationSellerDelegationState(v: SellerDelegationState): UiMessage | undefined {
	const key = DELEGATION_SELLER_DELEGATION_STATE[v];
	if (key === undefined) return undefined;
	return { key };
}

const DISCOVERY_HOME_BLOCK_KIND: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "discovery.HomeBlockKind.HOME_BLOCK_KIND_COLLECTION",
	2: "discovery.HomeBlockKind.HOME_BLOCK_KIND_RECOMMENDED_SELLERS",
	3: "discovery.HomeBlockKind.HOME_BLOCK_KIND_POSTS",
};

export function discoveryHomeBlockKind(v: HomeBlockKind): UiMessage | undefined {
	const key = DISCOVERY_HOME_BLOCK_KIND[v];
	if (key === undefined) return undefined;
	return { key };
}

const IDENTITY_ROLE: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "identity.Role.ROLE_SELLER",
};

export function identityRole(v: Role): UiMessage | undefined {
	const key = IDENTITY_ROLE[v];
	if (key === undefined) return undefined;
	return { key };
}

const MEDIA_REJECT_REASON: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "media.RejectReason.REJECT_REASON_UNRECOGNIZED_FORMAT",
	2: "media.RejectReason.REJECT_REASON_SIZE_MISMATCH",
	3: "media.RejectReason.REJECT_REASON_CHECKSUM_MISMATCH",
	4: "media.RejectReason.REJECT_REASON_PROCESSING_FAILED",
	5: "media.RejectReason.REJECT_REASON_EXPIRED",
};

export function mediaRejectReason(v: RejectReason): UiMessage | undefined {
	const key = MEDIA_REJECT_REASON[v];
	if (key === undefined) return undefined;
	return { key };
}

export function moderationEnforcementAppealBlockedAppealed(): UiMessage {
	return { key: "moderation.Enforcement.appeal_blocked_appealed" };
}

export function moderationEnforcementAppealBlockedExpired(): UiMessage {
	return { key: "moderation.Enforcement.appeal_blocked_expired" };
}

export function moderationEnforcementAppealBlockedRevoked(): UiMessage {
	return { key: "moderation.Enforcement.appeal_blocked_revoked" };
}

export function moderationEnforcementOpenEnded(): UiMessage {
	return { key: "moderation.Enforcement.open_ended" };
}

const MODERATION_ENFORCEMENT_KIND: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "moderation.EnforcementKind.ENFORCEMENT_KIND_WARNING",
	2: "moderation.EnforcementKind.ENFORCEMENT_KIND_BUYER_RESTRICTION",
	3: "moderation.EnforcementKind.ENFORCEMENT_KIND_ACCOUNT_SUSPENSION",
	4: "moderation.EnforcementKind.ENFORCEMENT_KIND_HIDDEN_CONTENT",
};

export function moderationEnforcementKind(v: EnforcementKind): UiMessage | undefined {
	const key = MODERATION_ENFORCEMENT_KIND[v];
	if (key === undefined) return undefined;
	return { key };
}

const MODERATION_ENFORCEMENT_KIND_EFFECT: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "moderation.EnforcementKind.effect.ENFORCEMENT_KIND_WARNING",
	2: "moderation.EnforcementKind.effect.ENFORCEMENT_KIND_BUYER_RESTRICTION",
	3: "moderation.EnforcementKind.effect.ENFORCEMENT_KIND_ACCOUNT_SUSPENSION",
	4: "moderation.EnforcementKind.effect.ENFORCEMENT_KIND_HIDDEN_CONTENT",
};

export function moderationEnforcementKindEffect(v: EnforcementKind): UiMessage | undefined {
	const key = MODERATION_ENFORCEMENT_KIND_EFFECT[v];
	if (key === undefined) return undefined;
	return { key };
}

const MODERATION_ENFORCEMENT_STATE: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "moderation.EnforcementState.ENFORCEMENT_STATE_ACTIVE",
	2: "moderation.EnforcementState.ENFORCEMENT_STATE_ENDED",
	3: "moderation.EnforcementState.ENFORCEMENT_STATE_REVOKED",
};

export function moderationEnforcementState(v: EnforcementState): UiMessage | undefined {
	const key = MODERATION_ENFORCEMENT_STATE[v];
	if (key === undefined) return undefined;
	return { key };
}

const MODERATION_MEASURE_BASIS: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "moderation.MeasureBasis.MEASURE_BASIS_VIOLATION",
	2: "moderation.MeasureBasis.MEASURE_BASIS_RISK",
	3: "moderation.MeasureBasis.MEASURE_BASIS_CONTRACT",
};

export function moderationMeasureBasis(v: MeasureBasis): UiMessage | undefined {
	const key = MODERATION_MEASURE_BASIS[v];
	if (key === undefined) return undefined;
	return { key };
}

const MODERATION_MEASURE_REQUEST_KIND: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "moderation.MeasureRequestKind.MEASURE_REQUEST_KIND_APPEAL",
	2: "moderation.MeasureRequestKind.MEASURE_REQUEST_KIND_REMEDIATION",
};

export function moderationMeasureRequestKind(v: MeasureRequestKind): UiMessage | undefined {
	const key = MODERATION_MEASURE_REQUEST_KIND[v];
	if (key === undefined) return undefined;
	return { key };
}

const MODERATION_MEASURE_REQUEST_KIND_SUBMITTED_NOTE: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "moderation.MeasureRequestKind.submitted_note.MEASURE_REQUEST_KIND_APPEAL",
	2: "moderation.MeasureRequestKind.submitted_note.MEASURE_REQUEST_KIND_REMEDIATION",
};

export function moderationMeasureRequestKindSubmittedNote(v: MeasureRequestKind): UiMessage | undefined {
	const key = MODERATION_MEASURE_REQUEST_KIND_SUBMITTED_NOTE[v];
	if (key === undefined) return undefined;
	return { key };
}

const MODERATION_MEASURE_REQUEST_STATE: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "moderation.MeasureRequestState.MEASURE_REQUEST_STATE_PENDING",
	2: "moderation.MeasureRequestState.MEASURE_REQUEST_STATE_ACCEPTED",
	3: "moderation.MeasureRequestState.MEASURE_REQUEST_STATE_REJECTED",
	4: "moderation.MeasureRequestState.MEASURE_REQUEST_STATE_CLOSED",
};

export function moderationMeasureRequestState(v: MeasureRequestState): UiMessage | undefined {
	const key = MODERATION_MEASURE_REQUEST_STATE[v];
	if (key === undefined) return undefined;
	return { key };
}

const MODERATION_MEASURE_REQUEST_STATE_WITH_KIND: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "moderation.MeasureRequestState.with_kind.MEASURE_REQUEST_STATE_PENDING",
	2: "moderation.MeasureRequestState.with_kind.MEASURE_REQUEST_STATE_ACCEPTED",
	3: "moderation.MeasureRequestState.with_kind.MEASURE_REQUEST_STATE_REJECTED",
};

export function moderationMeasureRequestStateWithKind(v: MeasureRequestState, a: { kind: MeasureRequestKind }): UiMessage | undefined {
	const key = MODERATION_MEASURE_REQUEST_STATE_WITH_KIND[v];
	if (key === undefined) return undefined;
	return { key, values: { kind: MODERATION_MEASURE_REQUEST_KIND_NAME[a.kind] ?? "" } };
}

const MODERATION_MEASURE_STATE: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "moderation.MeasureState.MEASURE_STATE_ISSUED",
	2: "moderation.MeasureState.MEASURE_STATE_ACTIVE",
	3: "moderation.MeasureState.MEASURE_STATE_ENDED",
	4: "moderation.MeasureState.MEASURE_STATE_REVOKED",
	5: "moderation.MeasureState.MEASURE_STATE_SCHEDULED",
};

export function moderationMeasureState(v: MeasureState, a: { kind: SellerMeasureKind }): UiMessage | undefined {
	const key = MODERATION_MEASURE_STATE[v];
	if (key === undefined) return undefined;
	return { key, values: { kind: SELLER_MEASURE_KIND_NAME[a.kind] ?? "" } };
}

export function moderationMyReportItemOutcomeUnset(): UiMessage {
	return { key: "moderation.MyReportItem.outcome_unset" };
}

const MODERATION_REPORT_OUTCOME: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "moderation.ReportOutcome.REPORT_OUTCOME_VIOLATION",
	2: "moderation.ReportOutcome.REPORT_OUTCOME_NO_VIOLATION",
	3: "moderation.ReportOutcome.REPORT_OUTCOME_INSUFFICIENT",
	4: "moderation.ReportOutcome.REPORT_OUTCOME_DUPLICATE",
	5: "moderation.ReportOutcome.REPORT_OUTCOME_ABUSIVE",
};

export function moderationReportOutcome(v: ReportOutcome): UiMessage | undefined {
	const key = MODERATION_REPORT_OUTCOME[v];
	if (key === undefined) return undefined;
	return { key };
}

const MODERATION_REVOKE_REASON: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "moderation.RevokeReason.REVOKE_REASON_APPEAL_ACCEPTED",
	2: "moderation.RevokeReason.REVOKE_REASON_ADMIN_CORRECTION",
	3: "moderation.RevokeReason.REVOKE_REASON_EXTERNAL_DECISION",
	4: "moderation.RevokeReason.REVOKE_REASON_OTHER",
	5: "moderation.RevokeReason.REVOKE_REASON_CASCADED",
};

export function moderationRevokeReason(v: RevokeReason): UiMessage | undefined {
	const key = MODERATION_REVOKE_REASON[v];
	if (key === undefined) return undefined;
	return { key };
}

const MODERATION_RISK_GROUND: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "moderation.RiskGround.RISK_GROUND_TRANSACTION",
	2: "moderation.RiskGround.RISK_GROUND_FOOD_SAFETY",
	3: "moderation.RiskGround.RISK_GROUND_FRAUD",
	4: "moderation.RiskGround.RISK_GROUND_PERSONAL_DATA",
	5: "moderation.RiskGround.RISK_GROUND_INFRINGEMENT",
	6: "moderation.RiskGround.RISK_GROUND_SECURITY",
	7: "moderation.RiskGround.RISK_GROUND_FULFILLMENT",
	8: "moderation.RiskGround.RISK_GROUND_EXTERNAL_ORDER",
};

export function moderationRiskGround(v: RiskGround): UiMessage | undefined {
	const key = MODERATION_RISK_GROUND[v];
	if (key === undefined) return undefined;
	return { key };
}

const MODERATION_TERMINATION_GROUND: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "moderation.TerminationGround.TERMINATION_GROUND_NOTICE",
	2: "moderation.TerminationGround.TERMINATION_GROUND_MATERIAL_BREACH",
	3: "moderation.TerminationGround.TERMINATION_GROUND_CEASED_BUSINESS",
	4: "moderation.TerminationGround.TERMINATION_GROUND_DISSOLUTION",
	5: "moderation.TerminationGround.TERMINATION_GROUND_BANKRUPTCY",
	6: "moderation.TerminationGround.TERMINATION_GROUND_LICENSE_REVOKED",
	7: "moderation.TerminationGround.TERMINATION_GROUND_FOOD_SAFETY_INCIDENT",
	8: "moderation.TerminationGround.TERMINATION_GROUND_FRAUD",
	9: "moderation.TerminationGround.TERMINATION_GROUND_PLATFORM_SECURITY",
	10: "moderation.TerminationGround.TERMINATION_GROUND_OTHER_SERIOUS",
	11: "moderation.TerminationGround.TERMINATION_GROUND_LINKED_ACCOUNT",
};

export function moderationTerminationGround(v: TerminationGround): UiMessage | undefined {
	const key = MODERATION_TERMINATION_GROUND[v];
	if (key === undefined) return undefined;
	return { key };
}

const MODERATION_VIOLATION_SEVERITY: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "moderation.ViolationSeverity.VIOLATION_SEVERITY_LOW",
	2: "moderation.ViolationSeverity.VIOLATION_SEVERITY_MEDIUM",
	3: "moderation.ViolationSeverity.VIOLATION_SEVERITY_HIGH",
	4: "moderation.ViolationSeverity.VIOLATION_SEVERITY_CRITICAL",
};

export function moderationViolationSeverity(v: ViolationSeverity): UiMessage | undefined {
	const key = MODERATION_VIOLATION_SEVERITY[v];
	if (key === undefined) return undefined;
	return { key };
}

const NOTIFICATION_NOTIFICATION_CATEGORY: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "notification.NotificationCategory.NOTIFICATION_CATEGORY_ORDER",
	4: "notification.NotificationCategory.NOTIFICATION_CATEGORY_AFTERSALES",
	5: "notification.NotificationCategory.NOTIFICATION_CATEGORY_PAYOUT",
	6: "notification.NotificationCategory.NOTIFICATION_CATEGORY_ACCOUNT",
	7: "notification.NotificationCategory.NOTIFICATION_CATEGORY_CHAT",
	8: "notification.NotificationCategory.NOTIFICATION_CATEGORY_REVIEW",
	9: "notification.NotificationCategory.NOTIFICATION_CATEGORY_COMMENT",
	10: "notification.NotificationCategory.NOTIFICATION_CATEGORY_LIKE",
	11: "notification.NotificationCategory.NOTIFICATION_CATEGORY_FOLLOW",
	12: "notification.NotificationCategory.NOTIFICATION_CATEGORY_FOLLOWED_STORE_POST",
	13: "notification.NotificationCategory.NOTIFICATION_CATEGORY_COUPON",
	14: "notification.NotificationCategory.NOTIFICATION_CATEGORY_RESTOCK",
	15: "notification.NotificationCategory.NOTIFICATION_CATEGORY_ANNOUNCEMENT",
	16: "notification.NotificationCategory.NOTIFICATION_CATEGORY_PROCUREMENT",
};

export function notificationNotificationCategory(v: NotificationCategory): UiMessage | undefined {
	const key = NOTIFICATION_NOTIFICATION_CATEGORY[v];
	if (key === undefined) return undefined;
	return { key };
}

const NOTIFICATION_NOTIFICATION_CHANNEL: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "notification.NotificationChannel.NOTIFICATION_CHANNEL_INBOX",
	2: "notification.NotificationChannel.NOTIFICATION_CHANNEL_PUSH",
	3: "notification.NotificationChannel.NOTIFICATION_CHANNEL_EMAIL",
};

export function notificationNotificationChannel(v: NotificationChannel): UiMessage | undefined {
	const key = NOTIFICATION_NOTIFICATION_CHANNEL[v];
	if (key === undefined) return undefined;
	return { key };
}

export function orderingAfterSaleAlreadyOpen(): UiMessage {
	return { key: "ordering.AfterSale.already_open" };
}

export function orderingAfterSaleHelpAction(): UiMessage {
	return { key: "ordering.AfterSale.help_action" };
}

export function orderingAfterSaleNotAllowed(): UiMessage {
	return { key: "ordering.AfterSale.not_allowed" };
}

export function orderingAfterSaleOpenBadge(): UiMessage {
	return { key: "ordering.AfterSale.open_badge" };
}

export function orderingAfterSaleOpenBanner(): UiMessage {
	return { key: "ordering.AfterSale.open_banner" };
}

export function orderingAfterSalePersonalDataRemovedNotice(): UiMessage {
	return { key: "ordering.AfterSale.personal_data_removed_notice" };
}

export function orderingAfterSaleRejectedNotice(a: { reason: string }): UiMessage {
	return { key: "ordering.AfterSale.rejected_notice", values: { reason: a.reason } };
}

export function orderingAfterSaleReplyDeadlineNotice(a: { time: string }): UiMessage {
	return { key: "ordering.AfterSale.reply_deadline_notice", values: { time: a.time } };
}

export function orderingAfterSaleSellerDeadlinePassed(): UiMessage {
	return { key: "ordering.AfterSale.seller_deadline_passed" };
}

export function orderingAfterSaleSellerEmpty(): UiMessage {
	return { key: "ordering.AfterSale.seller_empty" };
}

export function orderingAfterSaleSellerHandleAction(): UiMessage {
	return { key: "ordering.AfterSale.seller_handle_action" };
}

export function orderingAfterSaleSellerReplyBadge(a: { days: number }): UiMessage {
	return { key: "ordering.AfterSale.seller_reply_badge", values: { days: a.days } };
}

export function orderingAfterSaleSellerSuspended(): UiMessage {
	return { key: "ordering.AfterSale.seller_suspended" };
}

export function orderingAfterSaleSellerTab(): UiMessage {
	return { key: "ordering.AfterSale.seller_tab" };
}

export function orderingAfterSaleWindowClosed(): UiMessage {
	return { key: "ordering.AfterSale.window_closed" };
}

export function orderingAfterSaleWithdrawAction(): UiMessage {
	return { key: "ordering.AfterSale.withdraw_action" };
}

export function orderingAfterSaleWithdrawConfirm(): UiMessage {
	return { key: "ordering.AfterSale.withdraw_confirm" };
}

export function orderingAfterSaleWithdrawnNotice(): UiMessage {
	return { key: "ordering.AfterSale.withdrawn_notice" };
}

const ORDERING_AFTER_SALE_TYPE: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "ordering.AfterSaleType.AFTER_SALE_TYPE_RETURN",
	2: "ordering.AfterSaleType.AFTER_SALE_TYPE_NOT_RECEIVED",
};

export function orderingAfterSaleType(v: AfterSaleType): UiMessage | undefined {
	const key = ORDERING_AFTER_SALE_TYPE[v];
	if (key === undefined) return undefined;
	return { key };
}

export function orderingBuyerOrderCancelAction(): UiMessage {
	return { key: "ordering.BuyerOrder.cancel_action" };
}

export function orderingBuyerOrderCancelAfterShipment(): UiMessage {
	return { key: "ordering.BuyerOrder.cancel_after_shipment" };
}

export function orderingBuyerOrderCancelAlreadyCancelled(): UiMessage {
	return { key: "ordering.BuyerOrder.cancel_already_cancelled" };
}

export function orderingBuyerOrderCancelPaidBody(a: { amount: string }): UiMessage {
	return { key: "ordering.BuyerOrder.cancel_paid_body", values: { amount: a.amount } };
}

export function orderingBuyerOrderCancelPendingNote(): UiMessage {
	return { key: "ordering.BuyerOrder.cancel_pending_note" };
}

export function orderingBuyerOrderCancelQuoteNotice(): UiMessage {
	return { key: "ordering.BuyerOrder.cancel_quote_notice" };
}

export function orderingBuyerOrderConfirmReceiptAction(): UiMessage {
	return { key: "ordering.BuyerOrder.confirm_receipt_action" };
}

export function orderingBuyerOrderPaidBanner(a: { time: string }): UiMessage {
	return { key: "ordering.BuyerOrder.paid_banner", values: { time: a.time } };
}

export function orderingBuyerOrderPayAction(): UiMessage {
	return { key: "ordering.BuyerOrder.pay_action" };
}

export function orderingBuyerOrderPendingPaymentBanner(a: { time: string }): UiMessage {
	return { key: "ordering.BuyerOrder.pending_payment_banner", values: { time: a.time } };
}

export function orderingBuyerOrderReceiptConfirmedBanner(a: { time: string; completion: string }): UiMessage {
	return { key: "ordering.BuyerOrder.receipt_confirmed_banner", values: { time: a.time, completion: a.completion } };
}

export function orderingBuyerOrderShippedBanner(a: { time: string }): UiMessage {
	return { key: "ordering.BuyerOrder.shipped_banner", values: { time: a.time } };
}

const ORDERING_CARRIER: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "ordering.Carrier.CARRIER_BLACK_CAT",
	2: "ordering.Carrier.CARRIER_HSINCHU_LOGISTICS",
	3: "ordering.Carrier.CARRIER_CHUNGHWA_POST",
	4: "ordering.Carrier.CARRIER_KERRY_TJ_LOGISTICS",
	5: "ordering.Carrier.CARRIER_ECAN",
	6: "ordering.Carrier.CARRIER_SEVEN_ELEVEN",
	7: "ordering.Carrier.CARRIER_FAMILY_MART",
	8: "ordering.Carrier.CARRIER_HILIFE",
	9: "ordering.Carrier.CARRIER_OK_MART",
	10: "ordering.Carrier.CARRIER_OTHER",
};

export function orderingCarrier(v: Carrier): UiMessage | undefined {
	const key = ORDERING_CARRIER[v];
	if (key === undefined) return undefined;
	return { key };
}

export function orderingNotReceivedReportApproveAction(): UiMessage {
	return { key: "ordering.NotReceivedReport.approve_action" };
}

export function orderingNotReceivedReportRejectHint(): UiMessage {
	return { key: "ordering.NotReceivedReport.reject_hint" };
}

export function orderingNotReceivedReportSellerTitle(a: { time: string }): UiMessage {
	return { key: "ordering.NotReceivedReport.seller_title", values: { time: a.time } };
}

export function orderingNotReceivedReportTooEarly(a: { date: string }): UiMessage {
	return { key: "ordering.NotReceivedReport.too_early", values: { date: a.date } };
}

const ORDERING_NOT_RECEIVED_REPORT_STATUS: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "ordering.NotReceivedReportStatus.NOT_RECEIVED_REPORT_STATUS_REPORTED",
	2: "ordering.NotReceivedReportStatus.NOT_RECEIVED_REPORT_STATUS_APPROVED",
	3: "ordering.NotReceivedReportStatus.NOT_RECEIVED_REPORT_STATUS_REJECTED",
	4: "ordering.NotReceivedReportStatus.NOT_RECEIVED_REPORT_STATUS_WITHDRAWN",
};

export function orderingNotReceivedReportStatus(v: NotReceivedReportStatus): UiMessage | undefined {
	const key = ORDERING_NOT_RECEIVED_REPORT_STATUS[v];
	if (key === undefined) return undefined;
	return { key };
}

const ORDERING_NOT_RECEIVED_REPORT_STATUS_SELLER_LABEL: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "ordering.NotReceivedReportStatus.seller_label.NOT_RECEIVED_REPORT_STATUS_REPORTED",
	2: "ordering.NotReceivedReportStatus.seller_label.NOT_RECEIVED_REPORT_STATUS_APPROVED",
	3: "ordering.NotReceivedReportStatus.seller_label.NOT_RECEIVED_REPORT_STATUS_REJECTED",
	4: "ordering.NotReceivedReportStatus.seller_label.NOT_RECEIVED_REPORT_STATUS_WITHDRAWN",
};

export function orderingNotReceivedReportStatusSellerLabel(v: NotReceivedReportStatus): UiMessage | undefined {
	const key = ORDERING_NOT_RECEIVED_REPORT_STATUS_SELLER_LABEL[v];
	if (key === undefined) return undefined;
	return { key };
}

export function orderingOrderCancellationStatusChangedNotice(): UiMessage {
	return { key: "ordering.OrderCancellation.status_changed_notice" };
}

const ORDERING_ORDER_CANCELLATION_REASON: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "ordering.OrderCancellationReason.ORDER_CANCELLATION_REASON_PAYMENT_TIMEOUT",
	2: "ordering.OrderCancellationReason.ORDER_CANCELLATION_REASON_STORE_SUSPENDED",
	3: "ordering.OrderCancellationReason.ORDER_CANCELLATION_REASON_CHECKOUT_GROUP_CANCELLED",
	4: "ordering.OrderCancellationReason.ORDER_CANCELLATION_REASON_HANDLING_OVERDUE",
	5: "ordering.OrderCancellationReason.ORDER_CANCELLATION_REASON_SELLER_CANCELLED",
	6: "ordering.OrderCancellationReason.ORDER_CANCELLATION_REASON_BUYER_REQUESTED",
	7: "ordering.OrderCancellationReason.ORDER_CANCELLATION_REASON_STORE_TERMINATED",
};

export function orderingOrderCancellationReason(v: OrderCancellationReason): UiMessage | undefined {
	const key = ORDERING_ORDER_CANCELLATION_REASON[v];
	if (key === undefined) return undefined;
	return { key };
}

const ORDERING_ORDER_CANCELLATION_ROLE: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "ordering.OrderCancellationRole.ORDER_CANCELLATION_ROLE_BUYER",
	2: "ordering.OrderCancellationRole.ORDER_CANCELLATION_ROLE_SELLER",
	3: "ordering.OrderCancellationRole.ORDER_CANCELLATION_ROLE_SYSTEM",
};

export function orderingOrderCancellationRole(v: OrderCancellationRole): UiMessage | undefined {
	const key = ORDERING_ORDER_CANCELLATION_ROLE[v];
	if (key === undefined) return undefined;
	return { key };
}

export function orderingOrderRecipientRemovedNotice(): UiMessage {
	return { key: "ordering.OrderRecipient.removed_notice" };
}

export function orderingOrderRefundNotCompletedNotice(): UiMessage {
	return { key: "ordering.OrderRefund.not_completed_notice" };
}

export function orderingOrderRefundPartiallyRefunded(): UiMessage {
	return { key: "ordering.OrderRefund.partially_refunded" };
}

export function orderingOrderRefundRefundedAmount(a: { amount: string }): UiMessage {
	return { key: "ordering.OrderRefund.refunded_amount", values: { amount: a.amount } };
}

export function orderingOrderRefundSellerNote(a: { reason: string }): UiMessage {
	return { key: "ordering.OrderRefund.seller_note", values: { reason: a.reason } };
}

const ORDERING_ORDER_REFUND_STATE: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "ordering.OrderRefundState.ORDER_REFUND_STATE_IN_PROGRESS",
	2: "ordering.OrderRefundState.ORDER_REFUND_STATE_REFUNDED",
	3: "ordering.OrderRefundState.ORDER_REFUND_STATE_NOT_COMPLETED",
	4: "ordering.OrderRefundState.ORDER_REFUND_STATE_REVOKED",
};

export function orderingOrderRefundState(v: OrderRefundState): UiMessage | undefined {
	const key = ORDERING_ORDER_REFUND_STATE[v];
	if (key === undefined) return undefined;
	return { key };
}

const ORDERING_ORDER_SOURCE: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "ordering.OrderSource.ORDER_SOURCE_CATALOG",
	2: "ordering.OrderSource.ORDER_SOURCE_QUOTE",
};

export function orderingOrderSource(v: OrderSource): UiMessage | undefined {
	const key = ORDERING_ORDER_SOURCE[v];
	if (key === undefined) return undefined;
	return { key };
}

const ORDERING_ORDER_STATUS: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "ordering.OrderStatus.ORDER_STATUS_PENDING_PAYMENT",
	2: "ordering.OrderStatus.ORDER_STATUS_PAID",
	3: "ordering.OrderStatus.ORDER_STATUS_SHIPPED",
	4: "ordering.OrderStatus.ORDER_STATUS_COMPLETED",
	5: "ordering.OrderStatus.ORDER_STATUS_CANCELLED",
};

export function orderingOrderStatus(v: OrderStatus): UiMessage | undefined {
	const key = ORDERING_ORDER_STATUS[v];
	if (key === undefined) return undefined;
	return { key };
}

const ORDERING_RETURN_REASON: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "ordering.ReturnReason.RETURN_REASON_DEFECTIVE",
	2: "ordering.ReturnReason.RETURN_REASON_WRONG_ITEM",
	3: "ordering.ReturnReason.RETURN_REASON_NOT_AS_DESCRIBED",
	4: "ordering.ReturnReason.RETURN_REASON_CHANGE_OF_MIND",
	5: "ordering.ReturnReason.RETURN_REASON_OTHER",
};

export function orderingReturnReason(v: ReturnReason): UiMessage | undefined {
	const key = ORDERING_RETURN_REASON[v];
	if (key === undefined) return undefined;
	return { key };
}

const ORDERING_RETURN_REASON_BUYER_REPLY_NOTICE: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "ordering.ReturnReason.buyer_reply_notice.RETURN_REASON_DEFECTIVE",
	2: "ordering.ReturnReason.buyer_reply_notice.RETURN_REASON_WRONG_ITEM",
	3: "ordering.ReturnReason.buyer_reply_notice.RETURN_REASON_NOT_AS_DESCRIBED",
	4: "ordering.ReturnReason.buyer_reply_notice.RETURN_REASON_CHANGE_OF_MIND",
	5: "ordering.ReturnReason.buyer_reply_notice.RETURN_REASON_OTHER",
};

export function orderingReturnReasonBuyerReplyNotice(v: ReturnReason, a: { time: string }): UiMessage | undefined {
	const key = ORDERING_RETURN_REASON_BUYER_REPLY_NOTICE[v];
	if (key === undefined) return undefined;
	return { key, values: { time: a.time } };
}

const ORDERING_RETURN_REASON_BUYER_REQUEST_NOTICE: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "ordering.ReturnReason.buyer_request_notice.RETURN_REASON_DEFECTIVE",
	2: "ordering.ReturnReason.buyer_request_notice.RETURN_REASON_WRONG_ITEM",
	3: "ordering.ReturnReason.buyer_request_notice.RETURN_REASON_NOT_AS_DESCRIBED",
	4: "ordering.ReturnReason.buyer_request_notice.RETURN_REASON_CHANGE_OF_MIND",
	5: "ordering.ReturnReason.buyer_request_notice.RETURN_REASON_OTHER",
};

export function orderingReturnReasonBuyerRequestNotice(v: ReturnReason): UiMessage | undefined {
	const key = ORDERING_RETURN_REASON_BUYER_REQUEST_NOTICE[v];
	if (key === undefined) return undefined;
	return { key };
}

const ORDERING_RETURN_REASON_SELLER_DEADLINE_PASSED: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "ordering.ReturnReason.seller_deadline_passed.RETURN_REASON_DEFECTIVE",
	2: "ordering.ReturnReason.seller_deadline_passed.RETURN_REASON_WRONG_ITEM",
	3: "ordering.ReturnReason.seller_deadline_passed.RETURN_REASON_NOT_AS_DESCRIBED",
	4: "ordering.ReturnReason.seller_deadline_passed.RETURN_REASON_CHANGE_OF_MIND",
	5: "ordering.ReturnReason.seller_deadline_passed.RETURN_REASON_OTHER",
};

export function orderingReturnReasonSellerDeadlinePassed(v: ReturnReason): UiMessage | undefined {
	const key = ORDERING_RETURN_REASON_SELLER_DEADLINE_PASSED[v];
	if (key === undefined) return undefined;
	return { key };
}

const ORDERING_RETURN_REASON_SELLER_REPLY_NOTICE: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "ordering.ReturnReason.seller_reply_notice.RETURN_REASON_DEFECTIVE",
	2: "ordering.ReturnReason.seller_reply_notice.RETURN_REASON_WRONG_ITEM",
	3: "ordering.ReturnReason.seller_reply_notice.RETURN_REASON_NOT_AS_DESCRIBED",
	4: "ordering.ReturnReason.seller_reply_notice.RETURN_REASON_CHANGE_OF_MIND",
	5: "ordering.ReturnReason.seller_reply_notice.RETURN_REASON_OTHER",
};

export function orderingReturnReasonSellerReplyNotice(v: ReturnReason, a: { time: string }): UiMessage | undefined {
	const key = ORDERING_RETURN_REASON_SELLER_REPLY_NOTICE[v];
	if (key === undefined) return undefined;
	return { key, values: { time: a.time } };
}

export function orderingReturnRequestApproveAction(): UiMessage {
	return { key: "ordering.ReturnRequest.approve_action" };
}

export function orderingReturnRequestConfirmDeadlineNotice(a: { time: string }): UiMessage {
	return { key: "ordering.ReturnRequest.confirm_deadline_notice", values: { time: a.time } };
}

export function orderingReturnRequestConfirmDeadlinePassed(): UiMessage {
	return { key: "ordering.ReturnRequest.confirm_deadline_passed" };
}

export function orderingReturnRequestConfirmReceiptAction(): UiMessage {
	return { key: "ordering.ReturnRequest.confirm_receipt_action" };
}

export function orderingReturnRequestConfirmSubmitAction(): UiMessage {
	return { key: "ordering.ReturnRequest.confirm_submit_action" };
}

export function orderingReturnRequestConfirmWarning(a: { amount: string }): UiMessage {
	return { key: "ordering.ReturnRequest.confirm_warning", values: { amount: a.amount } };
}

export function orderingReturnRequestExtendAction(): UiMessage {
	return { key: "ordering.ReturnRequest.extend_action" };
}

export function orderingReturnRequestLapsedNotice(): UiMessage {
	return { key: "ordering.ReturnRequest.lapsed_notice" };
}

export function orderingReturnRequestRefundWithoutReturnAction(): UiMessage {
	return { key: "ordering.ReturnRequest.refund_without_return_action" };
}

export function orderingReturnRequestRejectAction(): UiMessage {
	return { key: "ordering.ReturnRequest.reject_action" };
}

export function orderingReturnRequestRequestNote(): UiMessage {
	return { key: "ordering.ReturnRequest.request_note" };
}

export function orderingReturnRequestSellerConfirmDeadline(a: { time: string }): UiMessage {
	return { key: "ordering.ReturnRequest.seller_confirm_deadline", values: { time: a.time } };
}

export function orderingReturnRequestSellerTitle(a: { time: string }): UiMessage {
	return { key: "ordering.ReturnRequest.seller_title", values: { time: a.time } };
}

export function orderingReturnRequestShipBackAction(): UiMessage {
	return { key: "ordering.ReturnRequest.ship_back_action" };
}

export function orderingReturnRequestShipByBanner(a: { time: string; days: number }): UiMessage {
	return { key: "ordering.ReturnRequest.ship_by_banner", values: { time: a.time, days: a.days } };
}

export function orderingReturnRequestShippedBackTitle(a: { carrier: string; trackingNo: string; time: string }): UiMessage {
	return { key: "ordering.ReturnRequest.shipped_back_title", values: { carrier: a.carrier, trackingNo: a.trackingNo, time: a.time } };
}

const ORDERING_RETURN_REQUEST_STATUS: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "ordering.ReturnRequestStatus.RETURN_REQUEST_STATUS_REQUESTED",
	2: "ordering.ReturnRequestStatus.RETURN_REQUEST_STATUS_APPROVED",
	3: "ordering.ReturnRequestStatus.RETURN_REQUEST_STATUS_SHIPPED_BACK",
	4: "ordering.ReturnRequestStatus.RETURN_REQUEST_STATUS_RECEIVED",
	5: "ordering.ReturnRequestStatus.RETURN_REQUEST_STATUS_REJECTED",
	6: "ordering.ReturnRequestStatus.RETURN_REQUEST_STATUS_WITHDRAWN",
	7: "ordering.ReturnRequestStatus.RETURN_REQUEST_STATUS_LAPSED",
};

export function orderingReturnRequestStatus(v: ReturnRequestStatus): UiMessage | undefined {
	const key = ORDERING_RETURN_REQUEST_STATUS[v];
	if (key === undefined) return undefined;
	return { key };
}

const ORDERING_RETURN_REQUEST_STATUS_SELLER_LABEL: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "ordering.ReturnRequestStatus.seller_label.RETURN_REQUEST_STATUS_REQUESTED",
	2: "ordering.ReturnRequestStatus.seller_label.RETURN_REQUEST_STATUS_APPROVED",
	3: "ordering.ReturnRequestStatus.seller_label.RETURN_REQUEST_STATUS_SHIPPED_BACK",
	4: "ordering.ReturnRequestStatus.seller_label.RETURN_REQUEST_STATUS_RECEIVED",
	5: "ordering.ReturnRequestStatus.seller_label.RETURN_REQUEST_STATUS_REJECTED",
	6: "ordering.ReturnRequestStatus.seller_label.RETURN_REQUEST_STATUS_WITHDRAWN",
	7: "ordering.ReturnRequestStatus.seller_label.RETURN_REQUEST_STATUS_LAPSED",
};

export function orderingReturnRequestStatusSellerLabel(v: ReturnRequestStatus): UiMessage | undefined {
	const key = ORDERING_RETURN_REQUEST_STATUS_SELLER_LABEL[v];
	if (key === undefined) return undefined;
	return { key };
}

const ORDERING_RETURN_SHIPPING_PAYER: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "ordering.ReturnShippingPayer.RETURN_SHIPPING_PAYER_BUYER",
	2: "ordering.ReturnShippingPayer.RETURN_SHIPPING_PAYER_SELLER",
};

export function orderingReturnShippingPayer(v: ReturnShippingPayer): UiMessage | undefined {
	const key = ORDERING_RETURN_SHIPPING_PAYER[v];
	if (key === undefined) return undefined;
	return { key };
}

const ORDERING_RETURN_SHIPPING_PAYER_SELLER_LABEL: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "ordering.ReturnShippingPayer.seller_label.RETURN_SHIPPING_PAYER_BUYER",
	2: "ordering.ReturnShippingPayer.seller_label.RETURN_SHIPPING_PAYER_SELLER",
};

export function orderingReturnShippingPayerSellerLabel(v: ReturnShippingPayer): UiMessage | undefined {
	const key = ORDERING_RETURN_SHIPPING_PAYER_SELLER_LABEL[v];
	if (key === undefined) return undefined;
	return { key };
}

export function orderingSellerOrderCancelAction(): UiMessage {
	return { key: "ordering.SellerOrder.cancel_action" };
}

export function orderingSellerOrderCancelRefundNote(): UiMessage {
	return { key: "ordering.SellerOrder.cancel_refund_note" };
}

export function orderingSellerOrderCarrierNameLabel(): UiMessage {
	return { key: "ordering.SellerOrder.carrier_name_label" };
}

export function orderingSellerOrderOpenShipFormAction(): UiMessage {
	return { key: "ordering.SellerOrder.open_ship_form_action" };
}

export function orderingSellerOrderShipAction(): UiMessage {
	return { key: "ordering.SellerOrder.ship_action" };
}

export function orderingSellerOrderShipByBanner(a: { time: string }): UiMessage {
	return { key: "ordering.SellerOrder.ship_by_banner", values: { time: a.time } };
}

export function orderingSellerOrderShippingTitle(): UiMessage {
	return { key: "ordering.SellerOrder.shipping_title" };
}

export function orderingSellerRefundAction(): UiMessage {
	return { key: "ordering.SellerRefund.action" };
}

export function orderingSellerRefundConfirmAction(): UiMessage {
	return { key: "ordering.SellerRefund.confirm_action" };
}

export function orderingSellerRefundNote(): UiMessage {
	return { key: "ordering.SellerRefund.note" };
}

const PAYMENT_EARNINGS_HOLD_REASON: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "payment.EarningsHoldReason.EARNINGS_HOLD_REASON_PAYOUT_ACCOUNT_INACTIVE",
	2: "payment.EarningsHoldReason.EARNINGS_HOLD_REASON_PROCESSING",
	3: "payment.EarningsHoldReason.EARNINGS_HOLD_REASON_ORDER_NOT_COMPLETED",
};

export function paymentEarningsHoldReason(v: EarningsHoldReason): UiMessage | undefined {
	const key = PAYMENT_EARNINGS_HOLD_REASON[v];
	if (key === undefined) return undefined;
	return { key };
}

const PAYMENT_PAYMENT_ACCOUNT_STATUS: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "payment.PaymentAccountStatus.PAYMENT_ACCOUNT_STATUS_NOT_CREATED",
	2: "payment.PaymentAccountStatus.PAYMENT_ACCOUNT_STATUS_UNDER_REVIEW",
	3: "payment.PaymentAccountStatus.PAYMENT_ACCOUNT_STATUS_ACTION_REQUIRED",
	4: "payment.PaymentAccountStatus.PAYMENT_ACCOUNT_STATUS_ENABLED",
	5: "payment.PaymentAccountStatus.PAYMENT_ACCOUNT_STATUS_DISABLED",
};

export function paymentPaymentAccountStatus(v: PaymentAccountStatus): UiMessage | undefined {
	const key = PAYMENT_PAYMENT_ACCOUNT_STATUS[v];
	if (key === undefined) return undefined;
	return { key };
}

const PAYMENT_PAYMENT_ANOMALY_KIND: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "payment.PaymentAnomalyKind.PAYMENT_ANOMALY_KIND_PAYMENT",
	2: "payment.PaymentAnomalyKind.PAYMENT_ANOMALY_KIND_REFUND",
	3: "payment.PaymentAnomalyKind.PAYMENT_ANOMALY_KIND_MOVEMENT",
};

export function paymentPaymentAnomalyKind(v: PaymentAnomalyKind): UiMessage | undefined {
	const key = PAYMENT_PAYMENT_ANOMALY_KIND[v];
	if (key === undefined) return undefined;
	return { key };
}

const PAYMENT_PAYMENT_ANOMALY_OUTCOME: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "payment.PaymentAnomalyOutcome.PAYMENT_ANOMALY_OUTCOME_SUCCEEDED",
	2: "payment.PaymentAnomalyOutcome.PAYMENT_ANOMALY_OUTCOME_FAILED",
};

export function paymentPaymentAnomalyOutcome(v: PaymentAnomalyOutcome): UiMessage | undefined {
	const key = PAYMENT_PAYMENT_ANOMALY_OUTCOME[v];
	if (key === undefined) return undefined;
	return { key };
}

const PAYMENT_PAYMENT_ANOMALY_RESOLUTION_REASON: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "payment.PaymentAnomalyResolutionReason.PAYMENT_ANOMALY_RESOLUTION_REASON_PROVIDER_EXECUTED_NOT_RECORDED",
	2: "payment.PaymentAnomalyResolutionReason.PAYMENT_ANOMALY_RESOLUTION_REASON_PROVIDER_NOT_EXECUTED",
	3: "payment.PaymentAnomalyResolutionReason.PAYMENT_ANOMALY_RESOLUTION_REASON_DUPLICATE",
	4: "payment.PaymentAnomalyResolutionReason.PAYMENT_ANOMALY_RESOLUTION_REASON_OTHER",
};

export function paymentPaymentAnomalyResolutionReason(v: PaymentAnomalyResolutionReason): UiMessage | undefined {
	const key = PAYMENT_PAYMENT_ANOMALY_RESOLUTION_REASON[v];
	if (key === undefined) return undefined;
	return { key };
}

const PAYMENT_PAYMENT_DISPUTE_STATUS: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "payment.PaymentDisputeStatus.PAYMENT_DISPUTE_STATUS_OPEN",
	2: "payment.PaymentDisputeStatus.PAYMENT_DISPUTE_STATUS_WON",
	3: "payment.PaymentDisputeStatus.PAYMENT_DISPUTE_STATUS_LOST",
	4: "payment.PaymentDisputeStatus.PAYMENT_DISPUTE_STATUS_CLOSED",
};

export function paymentPaymentDisputeStatus(v: PaymentDisputeStatus): UiMessage | undefined {
	const key = PAYMENT_PAYMENT_DISPUTE_STATUS[v];
	if (key === undefined) return undefined;
	return { key };
}

const PAYMENT_PAYMENT_MOVEMENT_KIND: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "payment.PaymentMovementKind.PAYMENT_MOVEMENT_KIND_TRANSFER",
	2: "payment.PaymentMovementKind.PAYMENT_MOVEMENT_KIND_REVERSAL",
};

export function paymentPaymentMovementKind(v: PaymentMovementKind): UiMessage | undefined {
	const key = PAYMENT_PAYMENT_MOVEMENT_KIND[v];
	if (key === undefined) return undefined;
	return { key };
}

const PAYMENT_PAYMENT_MOVEMENT_STATUS: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "payment.PaymentMovementStatus.PAYMENT_MOVEMENT_STATUS_CALLING",
	2: "payment.PaymentMovementStatus.PAYMENT_MOVEMENT_STATUS_SUCCEEDED",
	3: "payment.PaymentMovementStatus.PAYMENT_MOVEMENT_STATUS_FAILED",
	4: "payment.PaymentMovementStatus.PAYMENT_MOVEMENT_STATUS_ANOMALY",
};

export function paymentPaymentMovementStatus(v: PaymentMovementStatus): UiMessage | undefined {
	const key = PAYMENT_PAYMENT_MOVEMENT_STATUS[v];
	if (key === undefined) return undefined;
	return { key };
}

const PAYMENT_PAYMENT_REFUND_STATUS: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "payment.PaymentRefundStatus.PAYMENT_REFUND_STATUS_PENDING",
	2: "payment.PaymentRefundStatus.PAYMENT_REFUND_STATUS_REFUNDING",
	3: "payment.PaymentRefundStatus.PAYMENT_REFUND_STATUS_SUCCEEDED",
	4: "payment.PaymentRefundStatus.PAYMENT_REFUND_STATUS_NEEDS_ACTION",
	5: "payment.PaymentRefundStatus.PAYMENT_REFUND_STATUS_ANOMALY",
	6: "payment.PaymentRefundStatus.PAYMENT_REFUND_STATUS_REFUNDED_EXTERNALLY",
	7: "payment.PaymentRefundStatus.PAYMENT_REFUND_STATUS_RECOVERED_BY_DISPUTE",
	8: "payment.PaymentRefundStatus.PAYMENT_REFUND_STATUS_WAIVED",
};

export function paymentPaymentRefundStatus(v: PaymentRefundStatus): UiMessage | undefined {
	const key = PAYMENT_PAYMENT_REFUND_STATUS[v];
	if (key === undefined) return undefined;
	return { key };
}

const PAYMENT_PAYMENT_STATUS: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "payment.PaymentStatus.PAYMENT_STATUS_CREATING",
	2: "payment.PaymentStatus.PAYMENT_STATUS_AWAITING_PAYMENT",
	3: "payment.PaymentStatus.PAYMENT_STATUS_PROCESSING",
	4: "payment.PaymentStatus.PAYMENT_STATUS_SUCCEEDED",
	5: "payment.PaymentStatus.PAYMENT_STATUS_CANCELED",
	6: "payment.PaymentStatus.PAYMENT_STATUS_CREATE_FAILED",
	7: "payment.PaymentStatus.PAYMENT_STATUS_ANOMALY",
};

export function paymentPaymentStatus(v: PaymentStatus): UiMessage | undefined {
	const key = PAYMENT_PAYMENT_STATUS[v];
	if (key === undefined) return undefined;
	return { key };
}

const PAYMENT_REQUIREMENT_COLLECTION: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "payment.RequirementCollection.REQUIREMENT_COLLECTION_PROVIDER",
	2: "payment.RequirementCollection.REQUIREMENT_COLLECTION_PLATFORM",
};

export function paymentRequirementCollection(v: RequirementCollection): UiMessage | undefined {
	const key = PAYMENT_REQUIREMENT_COLLECTION[v];
	if (key === undefined) return undefined;
	return { key };
}

const PAYMENT_SETTLEMENT_BLOCKED_REASON: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "payment.SettlementBlockedReason.SETTLEMENT_BLOCKED_REASON_FACTS_PENDING",
	2: "payment.SettlementBlockedReason.SETTLEMENT_BLOCKED_REASON_ACCOUNT_INACTIVE",
	3: "payment.SettlementBlockedReason.SETTLEMENT_BLOCKED_REASON_PROVIDER_REFUSED",
	4: "payment.SettlementBlockedReason.SETTLEMENT_BLOCKED_REASON_PLATFORM_BALANCE",
	5: "payment.SettlementBlockedReason.SETTLEMENT_BLOCKED_REASON_PROVIDER_THROTTLED",
	6: "payment.SettlementBlockedReason.SETTLEMENT_BLOCKED_REASON_RECONCILE_ERROR",
	7: "payment.SettlementBlockedReason.SETTLEMENT_BLOCKED_REASON_SOURCE_CAPACITY",
};

export function paymentSettlementBlockedReason(v: SettlementBlockedReason): UiMessage | undefined {
	const key = PAYMENT_SETTLEMENT_BLOCKED_REASON[v];
	if (key === undefined) return undefined;
	return { key };
}

export function procurementActivitySellerCount(a: { status: StepStatus; count: number }): UiMessage {
	return { key: "procurement.Activity.seller_count", values: { status: PROCUREMENT_STEP_STATUS_NAME[a.status] ?? "", count: a.count } };
}

const PROCUREMENT_CANCEL_DISPOSITION: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "procurement.CancelDisposition.CANCEL_DISPOSITION_REQUESTED",
	2: "procurement.CancelDisposition.CANCEL_DISPOSITION_ALREADY_CANCELLED",
	3: "procurement.CancelDisposition.CANCEL_DISPOSITION_ALREADY_TERMINAL",
	4: "procurement.CancelDisposition.CANCEL_DISPOSITION_TOO_LATE",
};

export function procurementCancelDisposition(v: CancelDisposition): UiMessage | undefined {
	const key = PROCUREMENT_CANCEL_DISPOSITION[v];
	if (key === undefined) return undefined;
	return { key };
}

const PROCUREMENT_QUOTE_ACCEPTABILITY: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "procurement.QuoteAcceptability.QUOTE_ACCEPTABILITY_ACCEPTABLE",
	2: "procurement.QuoteAcceptability.QUOTE_ACCEPTABILITY_EXPIRED",
	3: "procurement.QuoteAcceptability.QUOTE_ACCEPTABILITY_WITHDRAWN",
	4: "procurement.QuoteAcceptability.QUOTE_ACCEPTABILITY_SUPERSEDED",
	5: "procurement.QuoteAcceptability.QUOTE_ACCEPTABILITY_INELIGIBLE",
	6: "procurement.QuoteAcceptability.QUOTE_ACCEPTABILITY_REQUEST_CHANGED",
};

export function procurementQuoteAcceptability(v: QuoteAcceptability): UiMessage | undefined {
	const key = PROCUREMENT_QUOTE_ACCEPTABILITY[v];
	if (key === undefined) return undefined;
	return { key };
}

const PROCUREMENT_REJECTION_REASON: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "procurement.RejectionReason.REJECTION_REASON_EMPTY",
	2: "procurement.RejectionReason.REJECTION_REASON_TRUNCATED",
	3: "procurement.RejectionReason.REJECTION_REASON_QUANTITY_RANGE",
	4: "procurement.RejectionReason.REJECTION_REASON_BUDGET_RANGE",
	5: "procurement.RejectionReason.REJECTION_REASON_UNIT_NOT_ALLOWED",
	7: "procurement.RejectionReason.REJECTION_REASON_DATE_FORMAT",
	8: "procurement.RejectionReason.REJECTION_REASON_DATE_MISSING_YEAR",
	9: "procurement.RejectionReason.REJECTION_REASON_DATE_PAST",
	10: "procurement.RejectionReason.REJECTION_REASON_DATE_TOO_FAR",
	11: "procurement.RejectionReason.REJECTION_REASON_RESOLUTION_NO_ITEM",
	12: "procurement.RejectionReason.REJECTION_REASON_RESOLUTION_NO_LABEL",
	13: "procurement.RejectionReason.REJECTION_REASON_RESOLUTION_UNKNOWN_KIND",
	14: "procurement.RejectionReason.REJECTION_REASON_QUANTITY_NOT_INTEGER",
};

export function procurementRejectionReason(v: RejectionReason): UiMessage | undefined {
	const key = PROCUREMENT_REJECTION_REASON[v];
	if (key === undefined) return undefined;
	return { key };
}

const PROCUREMENT_RUN_FAILURE_REASON: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "procurement.RunFailureReason.RUN_FAILURE_REASON_WORKER_LOST",
	2: "procurement.RunFailureReason.RUN_FAILURE_REASON_SEARCH_FAILED",
	3: "procurement.RunFailureReason.RUN_FAILURE_REASON_TURN_PIPELINE_ERROR",
	5: "procurement.RunFailureReason.RUN_FAILURE_REASON_MODEL_UNAVAILABLE",
	6: "procurement.RunFailureReason.RUN_FAILURE_REASON_ITEM_CATEGORY_UNAVAILABLE",
	7: "procurement.RunFailureReason.RUN_FAILURE_REASON_ANSWER_REJECTED",
};

export function procurementRunFailureReason(v: RunFailureReason): UiMessage | undefined {
	const key = PROCUREMENT_RUN_FAILURE_REASON[v];
	if (key === undefined) return undefined;
	return { key };
}

const PROCUREMENT_SELLER_RESPONSE_STATUS: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "procurement.SellerResponseStatus.SELLER_RESPONSE_STATUS_ACTIVE",
	2: "procurement.SellerResponseStatus.SELLER_RESPONSE_STATUS_SUPERSEDED",
	3: "procurement.SellerResponseStatus.SELLER_RESPONSE_STATUS_WITHDRAWN",
	4: "procurement.SellerResponseStatus.SELLER_RESPONSE_STATUS_EXPIRED",
};

export function procurementSellerResponseStatus(v: SellerResponseStatus): UiMessage | undefined {
	const key = PROCUREMENT_SELLER_RESPONSE_STATUS[v];
	if (key === undefined) return undefined;
	return { key };
}

const PROCUREMENT_SELLER_RESPONSE_STATUS_SELLER_BANNER: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "procurement.SellerResponseStatus.seller_banner.SELLER_RESPONSE_STATUS_ACTIVE",
	3: "procurement.SellerResponseStatus.seller_banner.SELLER_RESPONSE_STATUS_WITHDRAWN",
	4: "procurement.SellerResponseStatus.seller_banner.SELLER_RESPONSE_STATUS_EXPIRED",
};

export function procurementSellerResponseStatusSellerBanner(v: SellerResponseStatus, a: { time: string }): UiMessage | undefined {
	const key = PROCUREMENT_SELLER_RESPONSE_STATUS_SELLER_BANNER[v];
	if (key === undefined) return undefined;
	return { key, values: { time: a.time } };
}

const PROCUREMENT_STEP_STATUS: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "procurement.StepStatus.STEP_STATUS_PENDING",
	2: "procurement.StepStatus.STEP_STATUS_RUNNING",
	3: "procurement.StepStatus.STEP_STATUS_WAITING_FOR_INPUT",
	4: "procurement.StepStatus.STEP_STATUS_SUCCEEDED",
	5: "procurement.StepStatus.STEP_STATUS_FAILED",
	6: "procurement.StepStatus.STEP_STATUS_SKIPPED",
	7: "procurement.StepStatus.STEP_STATUS_CANCELLED",
};

export function procurementStepStatus(v: StepStatus): UiMessage | undefined {
	const key = PROCUREMENT_STEP_STATUS[v];
	if (key === undefined) return undefined;
	return { key };
}

const PROCUREMENT_WRITE_CLOSED_REASON_SELLER_BANNER: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "procurement.WriteClosedReason.seller_banner.WRITE_CLOSED_REASON_DECLINED",
	2: "procurement.WriteClosedReason.seller_banner.WRITE_CLOSED_REASON_REQUESTER_DELETED",
	3: "procurement.WriteClosedReason.seller_banner.WRITE_CLOSED_REASON_ACTIVE_ACCEPTANCE",
	4: "procurement.WriteClosedReason.seller_banner.WRITE_CLOSED_REASON_DEADLINE_PASSED",
	5: "procurement.WriteClosedReason.seller_banner.WRITE_CLOSED_REASON_REQUEST_CHANGED",
	6: "procurement.WriteClosedReason.seller_banner.WRITE_CLOSED_REASON_REQUEST_CLOSED",
};

export function procurementWriteClosedReasonSellerBanner(v: WriteClosedReason): UiMessage | undefined {
	const key = PROCUREMENT_WRITE_CLOSED_REASON_SELLER_BANNER[v];
	if (key === undefined) return undefined;
	return { key };
}

const PROCUREMENT_WRITE_CLOSED_REASON_SELLER_BANNER_OPEN_QUOTE: Readonly<Partial<Record<number, UiTextKey>>> = {
	4: "procurement.WriteClosedReason.seller_banner_open_quote.WRITE_CLOSED_REASON_DEADLINE_PASSED",
};

export function procurementWriteClosedReasonSellerBannerOpenQuote(v: WriteClosedReason, a: { time: string }): UiMessage | undefined {
	const key = PROCUREMENT_WRITE_CLOSED_REASON_SELLER_BANNER_OPEN_QUOTE[v];
	if (key === undefined) return undefined;
	return { key, values: { time: a.time } };
}

const PROCUREMENT_WRITE_CLOSED_REASON_SELLER_LABEL: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "procurement.WriteClosedReason.seller_label.WRITE_CLOSED_REASON_DECLINED",
	2: "procurement.WriteClosedReason.seller_label.WRITE_CLOSED_REASON_REQUESTER_DELETED",
	3: "procurement.WriteClosedReason.seller_label.WRITE_CLOSED_REASON_ACTIVE_ACCEPTANCE",
	4: "procurement.WriteClosedReason.seller_label.WRITE_CLOSED_REASON_DEADLINE_PASSED",
	5: "procurement.WriteClosedReason.seller_label.WRITE_CLOSED_REASON_REQUEST_CHANGED",
	6: "procurement.WriteClosedReason.seller_label.WRITE_CLOSED_REASON_REQUEST_CLOSED",
};

export function procurementWriteClosedReasonSellerLabel(v: WriteClosedReason): UiMessage | undefined {
	const key = PROCUREMENT_WRITE_CLOSED_REASON_SELLER_LABEL[v];
	if (key === undefined) return undefined;
	return { key };
}

export function reviewReviewRatingLabel1(): UiMessage {
	return { key: "review.Review.rating_label_1" };
}

export function reviewReviewRatingLabel2(): UiMessage {
	return { key: "review.Review.rating_label_2" };
}

export function reviewReviewRatingLabel3(): UiMessage {
	return { key: "review.Review.rating_label_3" };
}

export function reviewReviewRatingLabel4(): UiMessage {
	return { key: "review.Review.rating_label_4" };
}

export function reviewReviewRatingLabel5(): UiMessage {
	return { key: "review.Review.rating_label_5" };
}

export function reviewReviewAuthorAnonymousName(): UiMessage {
	return { key: "review.ReviewAuthor.anonymous_name" };
}

const SELLER_INQUIRY_KIND: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "seller.InquiryKind.INQUIRY_KIND_RECORDS",
	2: "seller.InquiryKind.INQUIRY_KIND_EXPLANATION",
};

export function sellerInquiryKind(v: InquiryKind): UiMessage | undefined {
	const key = SELLER_INQUIRY_KIND[v];
	if (key === undefined) return undefined;
	return { key };
}

const SELLER_INQUIRY_REPLY_CHANNEL: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "seller.InquiryReplyChannel.INQUIRY_REPLY_CHANNEL_PHONE",
	2: "seller.InquiryReplyChannel.INQUIRY_REPLY_CHANNEL_EMAIL",
	3: "seller.InquiryReplyChannel.INQUIRY_REPLY_CHANNEL_MESSAGING",
	4: "seller.InquiryReplyChannel.INQUIRY_REPLY_CHANNEL_OTHER",
	5: "seller.InquiryReplyChannel.INQUIRY_REPLY_CHANNEL_SELLER_CENTER",
};

export function sellerInquiryReplyChannel(v: InquiryReplyChannel): UiMessage | undefined {
	const key = SELLER_INQUIRY_REPLY_CHANNEL[v];
	if (key === undefined) return undefined;
	return { key };
}

const SELLER_INQUIRY_STATE: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "seller.InquiryState.INQUIRY_STATE_OPEN",
	2: "seller.InquiryState.INQUIRY_STATE_REPLIED",
	3: "seller.InquiryState.INQUIRY_STATE_WITHDRAWN",
};

export function sellerInquiryState(v: InquiryState): UiMessage | undefined {
	const key = SELLER_INQUIRY_STATE[v];
	if (key === undefined) return undefined;
	return { key };
}

export function sellerKYCApplicationDecideTime(a: { time: string }): UiMessage {
	return { key: "seller.KYCApplication.decide_time", values: { time: a.time } };
}

export function sellerKYCApplicationSubmitTime(a: { time: string }): UiMessage {
	return { key: "seller.KYCApplication.submit_time", values: { time: a.time } };
}

const SELLER_KYCFIELD: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "seller.KYCField.KYC_FIELD_PRODUCT_TYPE",
	2: "seller.KYCField.KYC_FIELD_WEBSITE_URL",
	3: "seller.KYCField.KYC_FIELD_BUSINESS_COMPANY_NAME",
	4: "seller.KYCField.KYC_FIELD_BUSINESS_TAX_ID",
	5: "seller.KYCField.KYC_FIELD_BUSINESS_COMPANY_REGISTER_DATE",
	6: "seller.KYCField.KYC_FIELD_BUSINESS_COMPANY_PHONE",
	7: "seller.KYCField.KYC_FIELD_BUSINESS_COMPANY_DOCUMENTS",
	8: "seller.KYCField.KYC_FIELD_BUSINESS_COMPANY_ADDRESS",
};

export function sellerKYCField(v: KYCField): UiMessage | undefined {
	const key = SELLER_KYCFIELD[v];
	if (key === undefined) return undefined;
	return { key };
}

const SELLER_KYCSTATUS: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "seller.KYCStatus.KYC_STATUS_DRAFT",
	2: "seller.KYCStatus.KYC_STATUS_SUBMITTED",
	3: "seller.KYCStatus.KYC_STATUS_APPROVED",
	4: "seller.KYCStatus.KYC_STATUS_REJECTED",
	5: "seller.KYCStatus.KYC_STATUS_CANCELLED",
};

export function sellerKYCStatus(v: KYCStatus): UiMessage | undefined {
	const key = SELLER_KYCSTATUS[v];
	if (key === undefined) return undefined;
	return { key };
}

export function sellerMeasureAppealDeadline(a: { deadline: string }): UiMessage {
	return { key: "seller.Measure.appeal_deadline", values: { deadline: a.deadline } };
}

export function sellerMeasureMetaKind(a: { kind: SellerMeasureKind }): UiMessage | undefined {
	const kindKey = SELLER_MEASURE_KIND[a.kind];
	if (kindKey === undefined) return undefined;
	return { key: "seller.Measure.meta_kind", values: { kind: { key: kindKey } } };
}

export function sellerMeasureMetaSeverity(a: { severity: ViolationSeverity }): UiMessage | undefined {
	const severityKey = MODERATION_VIOLATION_SEVERITY[a.severity];
	if (severityKey === undefined) return undefined;
	return { key: "seller.Measure.meta_severity", values: { severity: { key: severityKey } } };
}

export function sellerMeasureMetaTerminationGround(a: { ground: TerminationGround }): UiMessage | undefined {
	const groundKey = MODERATION_TERMINATION_GROUND[a.ground];
	if (groundKey === undefined) return undefined;
	return { key: "seller.Measure.meta_termination_ground", values: { ground: { key: groundKey } } };
}

export function sellerMeasureRejectionCooldownWarning(a: { days: number }): UiMessage {
	return { key: "seller.Measure.rejection_cooldown_warning", values: { days: a.days } };
}

export function sellerMeasureRemovedContentsCleared(): UiMessage {
	return { key: "seller.Measure.removed_contents_cleared" };
}

export function sellerMeasureRemovedContentsHeading(): UiMessage {
	return { key: "seller.Measure.removed_contents_heading" };
}

export function sellerMeasureSuspensionActiveOpen(): UiMessage {
	return { key: "seller.Measure.suspension_active_open" };
}

export function sellerMeasureSuspensionActiveUntil(a: { end: string }): UiMessage {
	return { key: "seller.Measure.suspension_active_until", values: { end: a.end } };
}

export function sellerMeasureSuspensionEnded(a: { end: string }): UiMessage {
	return { key: "seller.Measure.suspension_ended", values: { end: a.end } };
}

export function sellerMeasureTerminationEffective(a: { start: string }): UiMessage {
	return { key: "seller.Measure.termination_effective", values: { start: a.start } };
}

export function sellerMeasureTerminationEffectiveEnded(a: { start: string; end: string }): UiMessage {
	return { key: "seller.Measure.termination_effective_ended", values: { start: a.start, end: a.end } };
}

export function sellerMeasureTerminationNotice(a: { start: string }): UiMessage {
	return { key: "seller.Measure.termination_notice", values: { start: a.start } };
}

export function sellerMeasureTitleFallback(): UiMessage {
	return { key: "seller.Measure.title_fallback" };
}

export function sellerMeasureTitleRisk(a: { ground: RiskGround }): UiMessage | undefined {
	const groundKey = MODERATION_RISK_GROUND[a.ground];
	if (groundKey === undefined) return undefined;
	return { key: "seller.Measure.title_risk", values: { ground: { key: groundKey } } };
}

export function sellerMeasureTitleRiskFallback(): UiMessage {
	return { key: "seller.Measure.title_risk_fallback" };
}

export function sellerMeasureViewContentLink(): UiMessage {
	return { key: "seller.Measure.view_content_link" };
}

const SELLER_MEASURE_KIND: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "seller.MeasureKind.MEASURE_KIND_WARNING",
	2: "seller.MeasureKind.MEASURE_KIND_SUSPENSION",
	3: "seller.MeasureKind.MEASURE_KIND_TERMINATION",
	4: "seller.MeasureKind.MEASURE_KIND_CONTENT_TAKEDOWN",
};

export function sellerMeasureKind(v: SellerMeasureKind): UiMessage | undefined {
	const key = SELLER_MEASURE_KIND[v];
	if (key === undefined) return undefined;
	return { key };
}

export function sellerMeasureRequestReplyNote(a: { reason: string }): UiMessage {
	return { key: "seller.MeasureRequest.reply_note", values: { reason: a.reason } };
}

const SELLER_ONBOARDING_ACTION_BUTTON: Readonly<Partial<Record<number, UiTextKey>>> = {
	2: "seller.OnboardingAction.button.ONBOARDING_ACTION_EDIT_PROFILE",
	3: "seller.OnboardingAction.button.ONBOARDING_ACTION_SUBMIT_CERTIFICATION",
	4: "seller.OnboardingAction.button.ONBOARDING_ACTION_START_PAYMENT_ONBOARDING",
	5: "seller.OnboardingAction.button.ONBOARDING_ACTION_CONTACT_SUPPORT",
	6: "seller.OnboardingAction.button.ONBOARDING_ACTION_EDIT_SHIPPING_FEE",
};

export function sellerOnboardingActionButton(v: OnboardingAction): UiMessage | undefined {
	const key = SELLER_ONBOARDING_ACTION_BUTTON[v];
	if (key === undefined) return undefined;
	return { key };
}

const SELLER_ONBOARDING_TASK_ID_DESCRIPTION: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "seller.OnboardingTaskId.description.ONBOARDING_TASK_ID_PROFILE",
	2: "seller.OnboardingTaskId.description.ONBOARDING_TASK_ID_PLATFORM_REVIEW",
	3: "seller.OnboardingTaskId.description.ONBOARDING_TASK_ID_PAYMENT_ACCOUNT",
	4: "seller.OnboardingTaskId.description.ONBOARDING_TASK_ID_SHIPPING_FEE",
};

export function sellerOnboardingTaskIdDescription(v: OnboardingTaskId): UiMessage | undefined {
	const key = SELLER_ONBOARDING_TASK_ID_DESCRIPTION[v];
	if (key === undefined) return undefined;
	return { key };
}

const SELLER_ONBOARDING_TASK_ID_PANEL_DESCRIPTION: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "seller.OnboardingTaskId.panel_description.ONBOARDING_TASK_ID_PROFILE",
	2: "seller.OnboardingTaskId.panel_description.ONBOARDING_TASK_ID_PLATFORM_REVIEW",
	3: "seller.OnboardingTaskId.panel_description.ONBOARDING_TASK_ID_PAYMENT_ACCOUNT",
	4: "seller.OnboardingTaskId.panel_description.ONBOARDING_TASK_ID_SHIPPING_FEE",
};

export function sellerOnboardingTaskIdPanelDescription(v: OnboardingTaskId): UiMessage | undefined {
	const key = SELLER_ONBOARDING_TASK_ID_PANEL_DESCRIPTION[v];
	if (key === undefined) return undefined;
	return { key };
}

const SELLER_ONBOARDING_TASK_ID_PANEL_TITLE: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "seller.OnboardingTaskId.panel_title.ONBOARDING_TASK_ID_PROFILE",
	2: "seller.OnboardingTaskId.panel_title.ONBOARDING_TASK_ID_PLATFORM_REVIEW",
	3: "seller.OnboardingTaskId.panel_title.ONBOARDING_TASK_ID_PAYMENT_ACCOUNT",
	4: "seller.OnboardingTaskId.panel_title.ONBOARDING_TASK_ID_SHIPPING_FEE",
};

export function sellerOnboardingTaskIdPanelTitle(v: OnboardingTaskId): UiMessage | undefined {
	const key = SELLER_ONBOARDING_TASK_ID_PANEL_TITLE[v];
	if (key === undefined) return undefined;
	return { key };
}

export function sellerPaymentAccountPayoutsInactiveNote(): UiMessage {
	return { key: "seller.PaymentAccount.payouts_inactive_note" };
}

const SELLER_SELLER_REQUIREMENT: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "seller.SellerRequirement.SELLER_REQUIREMENT_STORE_ACTIVE",
	2: "seller.SellerRequirement.SELLER_REQUIREMENT_NOT_SUSPENDED",
	3: "seller.SellerRequirement.SELLER_REQUIREMENT_ONBOARDING_COMPLETE",
	4: "seller.SellerRequirement.SELLER_REQUIREMENT_STORE_NAME",
	5: "seller.SellerRequirement.SELLER_REQUIREMENT_LOGO",
	6: "seller.SellerRequirement.SELLER_REQUIREMENT_ADDRESS",
	7: "seller.SellerRequirement.SELLER_REQUIREMENT_NOT_CLOSING",
};

export function sellerSellerRequirement(v: SellerRequirement): UiMessage | undefined {
	const key = SELLER_SELLER_REQUIREMENT[v];
	if (key === undefined) return undefined;
	return { key };
}

const SELLER_SHIPPING_RATE_KIND: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "seller.ShippingRateKind.SHIPPING_RATE_KIND_FLAT",
	2: "seller.ShippingRateKind.SHIPPING_RATE_KIND_PER_ITEM",
};

export function sellerShippingRateKind(v: ShippingRateKind): UiMessage | undefined {
	const key = SELLER_SHIPPING_RATE_KIND[v];
	if (key === undefined) return undefined;
	return { key };
}

const SELLER_STORE_FIELD: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "seller.StoreField.STORE_FIELD_ADDRESS",
	2: "seller.StoreField.STORE_FIELD_CONTACT_NAME",
	3: "seller.StoreField.STORE_FIELD_CONTACT_MOBILE",
	4: "seller.StoreField.STORE_FIELD_SUPPORT_EMAIL",
	5: "seller.StoreField.STORE_FIELD_CONTACT_PHONE",
};

export function sellerStoreField(v: StoreField): UiMessage | undefined {
	const key = SELLER_STORE_FIELD[v];
	if (key === undefined) return undefined;
	return { key };
}

const SOCIAL_COMMENT_STATE_PLACEHOLDER: Readonly<Partial<Record<number, UiTextKey>>> = {
	2: "social.CommentState.placeholder.COMMENT_STATE_DELETED",
	3: "social.CommentState.placeholder.COMMENT_STATE_HIDDEN",
};

export function socialCommentStatePlaceholder(v: CommentState): UiMessage | undefined {
	const key = SOCIAL_COMMENT_STATE_PLACEHOLDER[v];
	if (key === undefined) return undefined;
	return { key };
}

