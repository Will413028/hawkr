// 由 backend/cmd/uitext-gen 生成，不得手改；重新生成：在 backend 目錄執行 make uitext。
import type { DefaultErrorText, UiMessage, UiTextKey } from "./keys.gen";
import { SELLER_MEASURE_REQUEST_KIND_NAME, commonError, commonUnknown } from "./keys.gen";
import type { MeasureRequestKind, MeasureRequestState } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";

type Values = Readonly<Record<string, string | number>>;
type Formatter = (v: Values) => string;

const DEFAULT: Readonly<Partial<Record<UiTextKey, Formatter>>> = {
	"admin.catalog.CollectionKind.COLLECTION_KIND_RULE": () => "規則集合",
	"admin.catalog.CollectionKind.COLLECTION_KIND_MANUAL": () => "人工集合",
	"admin.moderation.CaseReport.outcome_unset": () => "審核中",
	"assistant.AssistantTool.ASSISTANT_TOOL_GET_MY_ORDERS": () => "正在查詢你的訂單",
	"assistant.AssistantTool.ASSISTANT_TOOL_GET_BUYER_ORDER_DETAIL": () => "正在查詢訂單詳情",
	"assistant.AssistantTool.ASSISTANT_TOOL_TRACK_MY_PACKAGE": () => "正在查詢包裹物流",
	"buyer.Gender.GENDER_MALE": () => "男性",
	"buyer.Gender.GENDER_FEMALE": () => "女性",
	"buyer.Gender.GENDER_OTHER": () => "其他",
	"buyer.Profile.deleted_name": () => "已刪除帳號",
	"buyer.Profile.gender_unset": () => "尚未設定",
	"catalog.HashtagMatch.HASHTAG_MATCH_ANY": () => "符合任一標籤",
	"catalog.HashtagMatch.HASHTAG_MATCH_ALL": () => "符合全部標籤",
	"catalog.Product.discontinued_notice": () => "此商品已停售",
	"catalog.ProductAvailability.PRODUCT_AVAILABILITY_IN_STOCK": () => "有貨",
	"catalog.ProductAvailability.PRODUCT_AVAILABILITY_OUT_OF_STOCK": () => "已售完",
	"catalog.ProductAvailability.PRODUCT_AVAILABILITY_DISCONTINUED": () => "已停售",
	"catalog.ProductSort.PRODUCT_SORT_LATEST": () => "最新上架",
	"catalog.ProductSort.PRODUCT_SORT_PRICE_ASC": () => "價格低到高",
	"catalog.ProductSort.PRODUCT_SORT_PRICE_DESC": () => "價格高到低",
	"catalog.ProductSort.PRODUCT_SORT_SALES": () => "銷量最高",
	"catalog.ProductSort.PRODUCT_SORT_RATING": () => "評分最高",
	"catalog.ProductSort.PRODUCT_SORT_RELEVANCE": () => "推薦",
	"chat.Message.unsupported_kind": () => "不支援的訊息",
	"chat.Preview.erased": () => "此訊息已被移除",
	"chat.Preview.hidden": () => "此訊息已被隱藏",
	"chat.Preview.image": () => "傳送了一張圖片",
	"common.PolicyCategory.POLICY_CATEGORY_FOOD_SAFETY": () => "食品安全",
	"common.PolicyCategory.POLICY_CATEGORY_PROHIBITED_GOODS": () => "違法或禁售商品",
	"common.PolicyCategory.POLICY_CATEGORY_UNLICENSED_SALE": () => "未經許可販售",
	"common.PolicyCategory.POLICY_CATEGORY_MISLEADING_INFO": () => "不實或誤導資訊",
	"common.PolicyCategory.POLICY_CATEGORY_FAKE_CERTIFICATION": () => "假認證",
	"common.PolicyCategory.POLICY_CATEGORY_COUNTERFEIT": () => "仿冒商品",
	"common.PolicyCategory.POLICY_CATEGORY_IP_INFRINGEMENT": () => "侵害智慧財產權",
	"common.PolicyCategory.POLICY_CATEGORY_FRAUD": () => "詐欺或操縱交易",
	"common.PolicyCategory.POLICY_CATEGORY_OFF_PLATFORM_TRADE": () => "繞過平台交易",
	"common.PolicyCategory.POLICY_CATEGORY_PRIVACY": () => "不當使用個人資料",
	"common.PolicyCategory.POLICY_CATEGORY_IMPERSONATION": () => "冒用或誤導交易主體",
	"common.PolicyCategory.POLICY_CATEGORY_PLATFORM_ABUSE": () => "干擾或濫用平台",
	"common.PolicyCategory.POLICY_CATEGORY_OTHER": () => "其他",
	"common.PolicyCategory.POLICY_CATEGORY_SPAM": () => "垃圾訊息",
	"common.PolicyCategory.POLICY_CATEGORY_HARASSMENT": () => "騷擾或霸凌",
	"common.PolicyCategory.POLICY_CATEGORY_HATE": () => "仇恨或歧視言論",
	"common.PolicyCategory.POLICY_CATEGORY_SEXUAL_CONTENT": () => "色情或性相關內容",
	"common.StoreCard.closed_store": () => "已關閉的店家",
	"common.StoreCardStatus.STORE_CARD_STATUS_OPEN": () => "營業中",
	"common.StoreCardStatus.STORE_CARD_STATUS_PAUSED": () => "暫停營業",
	"common.StoreCardStatus.STORE_CARD_STATUS_CLOSED": () => "已關閉",
	"common.error.ABORTED": () => "資源衝突",
	"common.error.ALREADY_EXISTS": () => "資源衝突",
	"common.error.DATA_LOSS": () => "系統錯誤",
	"common.error.DEADLINE_EXCEEDED": () => "服務暫時不可用",
	"common.error.FAILED_PRECONDITION": () => "資源衝突",
	"common.error.INTERNAL": () => "系統錯誤",
	"common.error.INVALID_ARGUMENT": () => "參數錯誤",
	"common.error.NOT_FOUND": () => "資源不存在",
	"common.error.OUT_OF_RANGE": () => "參數錯誤",
	"common.error.PERMISSION_DENIED": () => "無權操作",
	"common.error.RESOURCE_EXHAUSTED": () => "操作過於頻繁，請稍後再試",
	"common.error.UNAUTHENTICATED": () => "未登入",
	"common.error.UNAVAILABLE": () => "服務暫時不可用",
	"common.error.UNIMPLEMENTED": () => "功能暫不支援",
	"common.error.UNKNOWN": () => "系統錯誤",
	"common.unknown": () => "未知",
	"coupon.CampaignStatus.CAMPAIGN_STATUS_DRAFT": () => "草稿",
	"coupon.CampaignStatus.CAMPAIGN_STATUS_ACTIVE": () => "進行中",
	"coupon.CampaignStatus.CAMPAIGN_STATUS_ENDED": () => "已結束",
	"coupon.DiscountType.DISCOUNT_TYPE_CASH": () => "現金",
	"coupon.DiscountType.DISCOUNT_TYPE_PERCENT": () => "百分比",
	"coupon.TargetType.TARGET_TYPE_ALL": () => "全部",
	"coupon.TargetType.TARGET_TYPE_MEMBER": () => "會員",
	"coupon.TargetType.TARGET_TYPE_DESIGNATED": () => "指定名單",
	"coupon.TargetType.TARGET_TYPE_COMPENSATION": () => "系統補償",
	"coupon.VoucherOrigin.VOUCHER_ORIGIN_CLAIM": () => "買家領取",
	"coupon.VoucherOrigin.VOUCHER_ORIGIN_GRANT": () => "指定發放",
	"coupon.VoucherOrigin.VOUCHER_ORIGIN_COMPENSATION": () => "系統補償",
	"coupon.VoucherStatus.VOUCHER_STATUS_AVAILABLE": () => "可用",
	"coupon.VoucherStatus.VOUCHER_STATUS_LOCKED": () => "鎖定",
	"coupon.VoucherStatus.VOUCHER_STATUS_REDEEMED": () => "已用",
	"coupon.VoucherStatus.VOUCHER_STATUS_VOIDED": () => "作廢",
	"crm.CustomerSort.CUSTOMER_SORT_FIRST_ORDER_TIME": () => "首購時間",
	"crm.CustomerSort.CUSTOMER_SORT_TOTAL_SPENT": () => "消費金額",
	"crm.CustomerSort.CUSTOMER_SORT_ORDER_COUNT": () => "訂單數",
	"crm.CustomerType.CUSTOMER_TYPE_NORMAL": () => "一般客戶",
	"crm.CustomerType.CUSTOMER_TYPE_VIP": () => "VIP",
	"discovery.HomeBlockKind.HOME_BLOCK_KIND_COLLECTION": () => "商品集合",
	"discovery.HomeBlockKind.HOME_BLOCK_KIND_RECOMMENDED_SELLERS": () => "推薦店家",
	"discovery.HomeBlockKind.HOME_BLOCK_KIND_POSTS": () => "店家動態",
	"media.RejectReason.REJECT_REASON_UNRECOGNIZED_FORMAT": () => "無法辨識檔案格式，請改用 JPEG、PNG、WebP 或 GIF 圖片。",
	"media.RejectReason.REJECT_REASON_SIZE_MISMATCH": () => "檔案大小與宣告的不一致，請重新上傳。",
	"media.RejectReason.REJECT_REASON_CHECKSUM_MISMATCH": () => "檔案在上傳過程中損毀，請重新上傳。",
	"media.RejectReason.REJECT_REASON_PROCESSING_FAILED": () => "檔案處理失敗，請換一張圖片再試。",
	"media.RejectReason.REJECT_REASON_EXPIRED": () => "上傳已逾時，請重新上傳。",
	"moderation.CommunityReport.outcome_unset": () => "審核中",
	"moderation.ReportOutcome.REPORT_OUTCOME_VIOLATION": () => "已處理（違規）",
	"moderation.ReportOutcome.REPORT_OUTCOME_NO_VIOLATION": () => "已處理（不違規）",
	"moderation.ReportTargetKind.REPORT_TARGET_KIND_POST": () => "貼文",
	"moderation.ReportTargetKind.REPORT_TARGET_KIND_COMMENT": () => "留言",
	"moderation.ReportTargetKind.REPORT_TARGET_KIND_FORUM_ENTRY": () => "討論區留言",
	"moderation.ReportTargetKind.REPORT_TARGET_KIND_BUYER": () => "使用者",
	"moderation.ReportTargetKind.REPORT_TARGET_KIND_REVIEW": () => "評價",
	"moderation.ReportTargetKind.REPORT_TARGET_KIND_CHAT_MESSAGE": () => "聊天訊息",
	"moderation.ReportTargetKind.REPORT_TARGET_KIND_REVIEW_REPLY": () => "評價回覆",
	"notification.NotificationCategory.NOTIFICATION_CATEGORY_ORDER": () => "訂單",
	"notification.NotificationCategory.NOTIFICATION_CATEGORY_AFTERSALES": () => "退款與售後",
	"notification.NotificationCategory.NOTIFICATION_CATEGORY_PAYOUT": () => "撥款",
	"notification.NotificationCategory.NOTIFICATION_CATEGORY_ACCOUNT": () => "帳號與治理",
	"notification.NotificationCategory.NOTIFICATION_CATEGORY_CHAT": () => "聊天",
	"notification.NotificationCategory.NOTIFICATION_CATEGORY_REVIEW": () => "評價",
	"notification.NotificationCategory.NOTIFICATION_CATEGORY_COMMENT": () => "留言",
	"notification.NotificationCategory.NOTIFICATION_CATEGORY_LIKE": () => "讚",
	"notification.NotificationCategory.NOTIFICATION_CATEGORY_FOLLOW": () => "新的追蹤者",
	"notification.NotificationCategory.NOTIFICATION_CATEGORY_FOLLOWED_STORE_POST": () => "追蹤的店家發文",
	"notification.NotificationCategory.NOTIFICATION_CATEGORY_COUPON": () => "優惠券",
	"notification.NotificationCategory.NOTIFICATION_CATEGORY_RESTOCK": () => "補貨通知",
	"notification.NotificationCategory.NOTIFICATION_CATEGORY_ANNOUNCEMENT": () => "系統公告",
	"notification.NotificationCategory.NOTIFICATION_CATEGORY_PROCUREMENT": () => "詢價邀請",
	"notification.NotificationChannel.NOTIFICATION_CHANNEL_INBOX": () => "收件匣",
	"notification.NotificationChannel.NOTIFICATION_CHANNEL_PUSH": () => "推播",
	"notification.NotificationChannel.NOTIFICATION_CHANNEL_EMAIL": () => "Email",
	"payment.EarningsEntryStatus.EARNINGS_ENTRY_STATUS_PENDING": () => "處理中",
	"payment.EarningsEntryStatus.EARNINGS_ENTRY_STATUS_COMPLETED": () => "已完成",
	"payment.EarningsEntryStatus.EARNINGS_ENTRY_STATUS_FAILED": () => "失敗",
	"payment.EarningsEntryType.EARNINGS_ENTRY_TYPE_TRANSFER": () => "入帳",
	"payment.EarningsEntryType.EARNINGS_ENTRY_TYPE_REVERSAL": () => "扣回",
	"payment.EarningsEntryType.EARNINGS_ENTRY_TYPE_TOP_UP": () => "補差額",
	"payment.PaymentAccountStatus.PAYMENT_ACCOUNT_STATUS_NOT_CREATED": () => "準備中",
	"payment.PaymentAccountStatus.PAYMENT_ACCOUNT_STATUS_UNDER_REVIEW": () => "審核中",
	"payment.PaymentAccountStatus.PAYMENT_ACCOUNT_STATUS_ACTION_REQUIRED": () => "待設定",
	"payment.PaymentAccountStatus.PAYMENT_ACCOUNT_STATUS_ENABLED": () => "已啟用",
	"payment.PaymentAccountStatus.PAYMENT_ACCOUNT_STATUS_DISABLED": () => "無法啟用",
	"payment.PaymentAnomalyKind.PAYMENT_ANOMALY_KIND_PAYMENT": () => "付款",
	"payment.PaymentAnomalyKind.PAYMENT_ANOMALY_KIND_TRANSFER": () => "轉帳",
	"payment.PaymentAnomalyKind.PAYMENT_ANOMALY_KIND_REFUND": () => "退款",
	"payment.PaymentAnomalyKind.PAYMENT_ANOMALY_KIND_REVERSAL": () => "收回",
	"payment.PaymentAnomalyKind.PAYMENT_ANOMALY_KIND_TOPUP": () => "補差額轉帳",
	"payment.PaymentAnomalyOutcome.PAYMENT_ANOMALY_OUTCOME_SUCCEEDED": () => "金流商已執行",
	"payment.PaymentAnomalyOutcome.PAYMENT_ANOMALY_OUTCOME_FAILED": () => "金流商沒有執行",
	"payment.PaymentAnomalyResolutionReason.PAYMENT_ANOMALY_RESOLUTION_REASON_PROVIDER_EXECUTED_NOT_RECORDED": () => "金流商已執行、本地沒記到",
	"payment.PaymentAnomalyResolutionReason.PAYMENT_ANOMALY_RESOLUTION_REASON_PROVIDER_NOT_EXECUTED": () => "金流商沒有執行",
	"payment.PaymentAnomalyResolutionReason.PAYMENT_ANOMALY_RESOLUTION_REASON_DUPLICATE": () => "重複",
	"payment.PaymentAnomalyResolutionReason.PAYMENT_ANOMALY_RESOLUTION_REASON_OTHER": () => "其他",
	"payment.PaymentRefundStatus.PAYMENT_REFUND_STATUS_PENDING": () => "待送出",
	"payment.PaymentRefundStatus.PAYMENT_REFUND_STATUS_REFUNDING": () => "退款中",
	"payment.PaymentRefundStatus.PAYMENT_REFUND_STATUS_SUCCEEDED": () => "已退款",
	"payment.PaymentRefundStatus.PAYMENT_REFUND_STATUS_FAILED": () => "退款失敗",
	"payment.PaymentRefundStatus.PAYMENT_REFUND_STATUS_ANOMALY": () => "待人工處理",
	"payment.PaymentReversalStatus.PAYMENT_REVERSAL_STATUS_NONE": () => "無需收回",
	"payment.PaymentReversalStatus.PAYMENT_REVERSAL_STATUS_WAITING": () => "等待收回",
	"payment.PaymentReversalStatus.PAYMENT_REVERSAL_STATUS_REVERSING": () => "收回中",
	"payment.PaymentReversalStatus.PAYMENT_REVERSAL_STATUS_REVERSED": () => "已收回",
	"payment.PaymentReversalStatus.PAYMENT_REVERSAL_STATUS_RELEASED": () => "不再收回",
	"payment.PaymentReversalStatus.PAYMENT_REVERSAL_STATUS_ANOMALY": () => "待人工處理",
	"payment.PaymentStatus.PAYMENT_STATUS_CREATING": () => "建立中",
	"payment.PaymentStatus.PAYMENT_STATUS_AWAITING_PAYMENT": () => "待付款",
	"payment.PaymentStatus.PAYMENT_STATUS_PROCESSING": () => "處理中",
	"payment.PaymentStatus.PAYMENT_STATUS_SUCCEEDED": () => "已付款",
	"payment.PaymentStatus.PAYMENT_STATUS_CANCELED": () => "已取消",
	"payment.PaymentStatus.PAYMENT_STATUS_CREATE_FAILED": () => "建立失敗",
	"payment.PaymentStatus.PAYMENT_STATUS_ANOMALY": () => "待人工處理",
	"payment.PaymentTopupStatus.PAYMENT_TOPUP_STATUS_NONE": () => "無需補差額",
	"payment.PaymentTopupStatus.PAYMENT_TOPUP_STATUS_WAITING": () => "等待補差額",
	"payment.PaymentTopupStatus.PAYMENT_TOPUP_STATUS_SENDING": () => "補差額中",
	"payment.PaymentTopupStatus.PAYMENT_TOPUP_STATUS_DONE": () => "已補差額",
	"payment.PaymentTopupStatus.PAYMENT_TOPUP_STATUS_RELEASED": () => "不再補差額",
	"payment.PaymentTopupStatus.PAYMENT_TOPUP_STATUS_ANOMALY": () => "待人工處理",
	"payment.PaymentTransferStatus.PAYMENT_TRANSFER_STATUS_PENDING": () => "待轉帳",
	"payment.PaymentTransferStatus.PAYMENT_TRANSFER_STATUS_SUCCEEDED": () => "已轉帳",
	"payment.PaymentTransferStatus.PAYMENT_TRANSFER_STATUS_FAILED": () => "轉帳失敗",
	"payment.PaymentTransferStatus.PAYMENT_TRANSFER_STATUS_ANOMALY": () => "待人工處理",
	"payment.RequirementCollection.REQUIREMENT_COLLECTION_PROVIDER": () => "金流商收件（託管頁面）",
	"payment.RequirementCollection.REQUIREMENT_COLLECTION_PLATFORM": () => "平台收件（內嵌元件）",
	"procurement.CancelDisposition.CANCEL_DISPOSITION_REQUESTED": () => "已送出停止，正在收尾這一輪。",
	"procurement.CancelDisposition.CANCEL_DISPOSITION_ALREADY_CANCELLED": () => "這一輪先前已經停止，這次沒有重複送出。",
	"procurement.CancelDisposition.CANCEL_DISPOSITION_ALREADY_TERMINAL": () => "這一輪已經跑完了，已完成的結果仍然有效，沒有被這次停止作廢。",
	"procurement.CancelDisposition.CANCEL_DISPOSITION_TOO_LATE": () => "這一輪已經完成並送出，來不及停止；已完成的結果仍然有效。",
	"procurement.QuoteAcceptability.QUOTE_ACCEPTABILITY_ACCEPTABLE": () => "可接受",
	"procurement.QuoteAcceptability.QUOTE_ACCEPTABILITY_EXPIRED": () => "已逾有效期",
	"procurement.QuoteAcceptability.QUOTE_ACCEPTABILITY_WITHDRAWN": () => "賣家已撤回",
	"procurement.QuoteAcceptability.QUOTE_ACCEPTABILITY_SUPERSEDED": () => "已被新版本取代",
	"procurement.QuoteAcceptability.QUOTE_ACCEPTABILITY_INELIGIBLE": () => "不符合接受資格",
	"procurement.RejectionReason.REJECTION_REASON_EMPTY": () => "內容是空的",
	"procurement.RejectionReason.REJECTION_REASON_TRUNCATED": () => "超過長度上限，已截斷",
	"procurement.RejectionReason.REJECTION_REASON_QUANTITY_RANGE": () => "數量不在可接受的範圍內",
	"procurement.RejectionReason.REJECTION_REASON_BUDGET_RANGE": () => "單價預算不在可接受的範圍內",
	"procurement.RejectionReason.REJECTION_REASON_UNIT_NOT_ALLOWED": () => "這個單位不支援",
	"procurement.RejectionReason.REJECTION_REASON_CITY_UNRECOGNIZED": () => "無法辨識這個縣市",
	"procurement.RejectionReason.REJECTION_REASON_DATE_FORMAT": () => "日期格式不正確",
	"procurement.RejectionReason.REJECTION_REASON_DATE_MISSING_YEAR": () => "日期缺少西元年份",
	"procurement.RejectionReason.REJECTION_REASON_DATE_PAST": () => "日期已經過了",
	"procurement.RejectionReason.REJECTION_REASON_DATE_TOO_FAR": () => "日期太久以後",
	"procurement.RejectionReason.REJECTION_REASON_RESOLUTION_NO_ITEM": () => "品項未確定，無法指定品項分類",
	"procurement.RejectionReason.REJECTION_REASON_RESOLUTION_NO_LABEL": () => "品項分類沒有名稱",
	"procurement.RejectionReason.REJECTION_REASON_RESOLUTION_UNKNOWN_KIND": () => "品項分類的判定方式不明",
	"procurement.RunFailureReason.RUN_FAILURE_REASON_WORKER_LOST": () => "這一輪處理中斷了，請重新送出。",
	"procurement.RunFailureReason.RUN_FAILURE_REASON_SEARCH_FAILED": () => "候選搜尋失敗，請重新搜尋。",
	"procurement.RunFailureReason.RUN_FAILURE_REASON_TURN_PIPELINE_ERROR": () => "這一輪處理時發生錯誤，請重新送出。",
	"procurement.RunFailureReason.RUN_FAILURE_REASON_MODEL_UNAVAILABLE": () => "Hawkr Agent 暫時無法回覆，請稍後重新送出。",
	"procurement.RunFailureReason.RUN_FAILURE_REASON_ITEM_CATEGORY_UNAVAILABLE": () => "品項分類已調整，請重新選擇品項。",
	"procurement.RunFailureReason.RUN_FAILURE_REASON_ANSWER_REJECTED": () => "這個回答無法採用，請重新回答。",
	"review.Review.rating_label_1": () => "非常不滿意",
	"review.Review.rating_label_2": () => "不滿意",
	"review.Review.rating_label_3": () => "一般",
	"review.Review.rating_label_4": () => "滿意",
	"review.Review.rating_label_5": () => "非常滿意",
	"review.ReviewAuthor.anonymous_name": () => "匿名會員",
	"seller.ContentKind.CONTENT_KIND_POST": () => "貼文",
	"seller.ContentKind.CONTENT_KIND_COMMENT": () => "留言",
	"seller.ContentKind.CONTENT_KIND_FORUM_ENTRY": () => "討論區留言",
	"seller.ContentKind.CONTENT_KIND_CHAT_MESSAGE": () => "聊天訊息",
	"seller.ContentKind.CONTENT_KIND_REVIEW_REPLY": () => "評價回覆",
	"seller.ContentKind.CONTENT_KIND_PRODUCT": () => "商品",
	"seller.InquiryKind.INQUIRY_KIND_RECORDS": () => "提供紀錄",
	"seller.InquiryKind.INQUIRY_KIND_EXPLANATION": () => "請說明",
	"seller.InquiryReplyChannel.INQUIRY_REPLY_CHANNEL_PHONE": () => "電話",
	"seller.InquiryReplyChannel.INQUIRY_REPLY_CHANNEL_EMAIL": () => "電子信箱",
	"seller.InquiryReplyChannel.INQUIRY_REPLY_CHANNEL_MESSAGING": () => "通訊軟體",
	"seller.InquiryReplyChannel.INQUIRY_REPLY_CHANNEL_OTHER": () => "其他管道",
	"seller.InquiryReplyChannel.INQUIRY_REPLY_CHANNEL_SELLER_CENTER": () => "賣家中心",
	"seller.InquiryState.INQUIRY_STATE_OPEN": () => "待回覆",
	"seller.InquiryState.INQUIRY_STATE_REPLIED": () => "已回覆",
	"seller.InquiryState.INQUIRY_STATE_WITHDRAWN": () => "已撤回",
	"seller.KYCApplication.decide_time": (v) => "核准時間：" + String(v.time),
	"seller.KYCApplication.submit_time": (v) => "送出時間：" + String(v.time),
	"seller.KYCField.KYC_FIELD_PRODUCT_TYPE": () => "主要商品類型",
	"seller.KYCField.KYC_FIELD_WEBSITE_URL": () => "官方網站",
	"seller.KYCField.KYC_FIELD_BUSINESS_COMPANY_NAME": () => "公司名稱",
	"seller.KYCField.KYC_FIELD_BUSINESS_TAX_ID": () => "統一編號",
	"seller.KYCField.KYC_FIELD_BUSINESS_COMPANY_REGISTER_DATE": () => "設立日期",
	"seller.KYCField.KYC_FIELD_BUSINESS_COMPANY_PHONE": () => "公司電話",
	"seller.KYCField.KYC_FIELD_BUSINESS_COMPANY_DOCUMENTS": () => "補充文件",
	"seller.KYCField.KYC_FIELD_BUSINESS_COMPANY_ADDRESS": () => "公司地址",
	"seller.KYCStatus.KYC_STATUS_DRAFT": () => "草稿",
	"seller.KYCStatus.KYC_STATUS_SUBMITTED": () => "審核中",
	"seller.KYCStatus.KYC_STATUS_APPROVED": () => "已通過",
	"seller.KYCStatus.KYC_STATUS_REJECTED": () => "需修改",
	"seller.KYCStatus.KYC_STATUS_CANCELLED": () => "已取消",
	"seller.Measure.appeal_deadline": (v) => "申覆期限：" + String(v.deadline),
	"seller.Measure.meta_kind": (v) => "措施：" + String(v.kind),
	"seller.Measure.meta_severity": (v) => "嚴重程度：" + String(v.severity),
	"seller.Measure.meta_termination_ground": (v) => "事由：" + String(v.ground),
	"seller.Measure.rejection_cooldown_warning": (v) => "若本次經駁回，將於 " + String(v.days) + " 日內不得再提出解除請求",
	"seller.Measure.removed_contents_cleared": () => "內容副本已超過保留期限並刪除。",
	"seller.Measure.removed_contents_heading": () => "下架的內容",
	"seller.Measure.suspension_active_open": () => "停權中（未定結束時間，平台定期複審）",
	"seller.Measure.suspension_active_until": (v) => "停權中（至 " + String(v.end) + "）",
	"seller.Measure.suspension_ended": (v) => "已於 " + String(v.end) + " 結束",
	"seller.Measure.termination_effective": (v) => "終止生效：" + String(v.start),
	"seller.Measure.termination_effective_ended": (v) => "終止生效：" + String(v.start) + "，合作已於 " + String(v.end) + " 結束",
	"seller.Measure.termination_notice": (v) => "平台已通知將於 " + String(v.start) + " 終止合作。在此之前店家照常營業；如有異議，可提出申覆。",
	"seller.Measure.title_fallback": () => "措施紀錄",
	"seller.Measure.title_risk": (v) => "風險：" + String(v.ground),
	"seller.Measure.title_risk_fallback": () => "風險措施",
	"seller.Measure.view_content_link": () => "查看貼文",
	"seller.MeasureBasis.MEASURE_BASIS_VIOLATION": () => "違規認定",
	"seller.MeasureBasis.MEASURE_BASIS_RISK": () => "風險",
	"seller.MeasureBasis.MEASURE_BASIS_CONTRACT": () => "契約條款",
	"seller.MeasureKind.MEASURE_KIND_WARNING": () => "警告",
	"seller.MeasureKind.MEASURE_KIND_SUSPENSION": () => "停權",
	"seller.MeasureKind.MEASURE_KIND_TERMINATION": () => "終止合作",
	"seller.MeasureKind.MEASURE_KIND_CONTENT_TAKEDOWN": () => "內容下架",
	"seller.MeasureRequest.reply_note": (v) => "平台回覆：" + String(v.reason),
	"seller.MeasureRequestKind.MEASURE_REQUEST_KIND_APPEAL": () => "申覆",
	"seller.MeasureRequestKind.MEASURE_REQUEST_KIND_REMEDIATION": () => "解除請求",
	"seller.MeasureRequestKind.submitted_note.MEASURE_REQUEST_KIND_APPEAL": () => "已提交申覆，請等候平台複核。",
	"seller.MeasureRequestKind.submitted_note.MEASURE_REQUEST_KIND_REMEDIATION": () => "已提交解除請求，請等候平台複核。",
	"seller.MeasureRequestState.MEASURE_REQUEST_STATE_PENDING": () => "審核中",
	"seller.MeasureRequestState.MEASURE_REQUEST_STATE_ACCEPTED": () => "已通過",
	"seller.MeasureRequestState.MEASURE_REQUEST_STATE_REJECTED": () => "已駁回",
	"seller.MeasureRequestState.MEASURE_REQUEST_STATE_CLOSED": () => "已結案",
	"seller.MeasureRequestState.with_kind.MEASURE_REQUEST_STATE_PENDING": (v) => (() => {
switch (v.kind) {
case "MEASURE_REQUEST_KIND_APPEAL":
return "申覆審核中";
case "MEASURE_REQUEST_KIND_REMEDIATION":
return "解除請求審核中";
default:
return "請求審核中";
}
})(),
	"seller.MeasureRequestState.with_kind.MEASURE_REQUEST_STATE_ACCEPTED": (v) => (() => {
switch (v.kind) {
case "MEASURE_REQUEST_KIND_APPEAL":
return "申覆已通過";
case "MEASURE_REQUEST_KIND_REMEDIATION":
return "解除請求已通過";
default:
return "請求已通過";
}
})(),
	"seller.MeasureRequestState.with_kind.MEASURE_REQUEST_STATE_REJECTED": (v) => (() => {
switch (v.kind) {
case "MEASURE_REQUEST_KIND_APPEAL":
return "申覆已駁回";
case "MEASURE_REQUEST_KIND_REMEDIATION":
return "解除請求已駁回";
default:
return "請求已駁回";
}
})(),
	"seller.MeasureState.MEASURE_STATE_ISSUED": () => "已發出",
	"seller.MeasureState.MEASURE_STATE_ACTIVE": (v) => (() => {
switch (v.kind) {
case "MEASURE_KIND_SUSPENSION":
return "停權中";
case "MEASURE_KIND_TERMINATION":
return "合作已終止";
default:
return "生效中";
}
})(),
	"seller.MeasureState.MEASURE_STATE_ENDED": () => "已結束",
	"seller.MeasureState.MEASURE_STATE_REVOKED": () => "已撤銷",
	"seller.MeasureState.MEASURE_STATE_SCHEDULED": () => "預定生效",
	"seller.OnboardingAction.button.ONBOARDING_ACTION_EDIT_PROFILE": () => "去設定",
	"seller.OnboardingAction.button.ONBOARDING_ACTION_SUBMIT_CERTIFICATION": () => "前往商家認證",
	"seller.OnboardingAction.button.ONBOARDING_ACTION_START_PAYMENT_ONBOARDING": () => "前往設定收款帳戶",
	"seller.OnboardingAction.button.ONBOARDING_ACTION_CONTACT_SUPPORT": () => "聯絡客服",
	"seller.OnboardingAction.button.ONBOARDING_ACTION_EDIT_SHIPPING_FEE": () => "設定運費",
	"seller.OnboardingTaskId.description.ONBOARDING_TASK_ID_PROFILE": () => "店名、logo 與所在地。",
	"seller.OnboardingTaskId.description.ONBOARDING_TASK_ID_PLATFORM_REVIEW": () => "商家資料與統編的平台審核。",
	"seller.OnboardingTaskId.description.ONBOARDING_TASK_ID_PAYMENT_ACCOUNT": () => "向金流商設定身分與銀行資料。",
	"seller.OnboardingTaskId.description.ONBOARDING_TASK_ID_SHIPPING_FEE": () => "設定固定運費與免運門檻。",
	"seller.OnboardingTaskId.panel_description.ONBOARDING_TASK_ID_PROFILE": () => "買家要看得到你的店，需要有店名、logo 與所在地。",
	"seller.OnboardingTaskId.panel_description.ONBOARDING_TASK_ID_PLATFORM_REVIEW": () => "平台審核通過後，店面才能公開，並開放設定收款帳戶。",
	"seller.OnboardingTaskId.panel_description.ONBOARDING_TASK_ID_PAYMENT_ACCOUNT": () => "身分與銀行資料由金流商收集，平台不經手；收款帳戶啟用後才能正式收款。",
	"seller.OnboardingTaskId.panel_description.ONBOARDING_TASK_ID_SHIPPING_FEE": () => "設定固定運費與免運門檻，讓買家結帳前知道運費。",
	"seller.OnboardingTaskId.panel_title.ONBOARDING_TASK_ID_PROFILE": () => "完成商店資料",
	"seller.OnboardingTaskId.panel_title.ONBOARDING_TASK_ID_PLATFORM_REVIEW": () => "完成平台審核",
	"seller.OnboardingTaskId.panel_title.ONBOARDING_TASK_ID_PAYMENT_ACCOUNT": () => "設定收款帳戶",
	"seller.OnboardingTaskId.panel_title.ONBOARDING_TASK_ID_SHIPPING_FEE": () => "設定運費",
	"seller.PaymentAccount.payouts_inactive_note": () => "撥款到銀行帳戶尚未啟用，金流商可能會通知你補件。",
	"seller.ReportOutcome.REPORT_OUTCOME_ACTION_TAKEN": () => "已處理（已採取措施）",
	"seller.ReportOutcome.REPORT_OUTCOME_NO_VIOLATION": () => "已處理（不違規）",
	"seller.ReportOutcome.REPORT_OUTCOME_INSUFFICIENT": () => "已處理（資料不足）",
	"seller.ReportOutcome.REPORT_OUTCOME_DUPLICATE": () => "已處理（重複檢舉）",
	"seller.ReportOutcome.REPORT_OUTCOME_ABUSIVE": () => "已處理（不受理）",
	"seller.RevokeReason.REVOKE_REASON_APPEAL_ACCEPTED": () => "申覆成立",
	"seller.RevokeReason.REVOKE_REASON_ADMIN_CORRECTION": () => "平台更正",
	"seller.RevokeReason.REVOKE_REASON_EXTERNAL_DECISION": () => "主管機關或法院的決定",
	"seller.RevokeReason.REVOKE_REASON_OTHER": () => "其他",
	"seller.RevokeReason.REVOKE_REASON_CASCADED": () => "依據的處分已撤銷",
	"seller.RiskGround.RISK_GROUND_TRANSACTION": () => "交易風險",
	"seller.RiskGround.RISK_GROUND_FOOD_SAFETY": () => "食品安全",
	"seller.RiskGround.RISK_GROUND_FRAUD": () => "詐欺",
	"seller.RiskGround.RISK_GROUND_PERSONAL_DATA": () => "個人資料",
	"seller.RiskGround.RISK_GROUND_INFRINGEMENT": () => "侵權",
	"seller.RiskGround.RISK_GROUND_SECURITY": () => "資安",
	"seller.RiskGround.RISK_GROUND_FULFILLMENT": () => "履約",
	"seller.RiskGround.RISK_GROUND_EXTERNAL_ORDER": () => "主管機關或司法機關的要求",
	"seller.SellerRequirement.SELLER_REQUIREMENT_STORE_ACTIVE": () => "店家未關閉",
	"seller.SellerRequirement.SELLER_REQUIREMENT_NOT_SUSPENDED": () => "帳號未停權",
	"seller.SellerRequirement.SELLER_REQUIREMENT_ONBOARDING_COMPLETE": () => "平台審核與收款帳戶都完成",
	"seller.SellerRequirement.SELLER_REQUIREMENT_STORE_NAME": () => "店名",
	"seller.SellerRequirement.SELLER_REQUIREMENT_LOGO": () => "logo",
	"seller.SellerRequirement.SELLER_REQUIREMENT_TOWN_CODE": () => "所在地",
	"seller.SellerRequirement.SELLER_REQUIREMENT_NOT_PENDING_DELETION": () => "店家未在刪除中",
	"seller.StoreField.STORE_FIELD_ADDRESS": () => "店家地址",
	"seller.StoreField.STORE_FIELD_CONTACT_NAME": () => "聯絡人姓名",
	"seller.StoreField.STORE_FIELD_CONTACT_MOBILE": () => "聯絡人手機",
	"seller.StoreField.STORE_FIELD_SUPPORT_EMAIL": () => "客服電子信箱",
	"seller.StoreField.STORE_FIELD_CONTACT_PHONE": () => "商店電話",
	"seller.StoreReport.outcome_unset": () => "審核中",
	"seller.TerminationGround.TERMINATION_GROUND_NOTICE": () => "預告終止（第 21.2 條）",
	"seller.TerminationGround.TERMINATION_GROUND_MATERIAL_BREACH": () => "重大違約未改善",
	"seller.TerminationGround.TERMINATION_GROUND_CEASED_BUSINESS": () => "停業",
	"seller.TerminationGround.TERMINATION_GROUND_DISSOLUTION": () => "解散",
	"seller.TerminationGround.TERMINATION_GROUND_BANKRUPTCY": () => "破產",
	"seller.TerminationGround.TERMINATION_GROUND_LICENSE_REVOKED": () => "必要許可遭撤銷",
	"seller.TerminationGround.TERMINATION_GROUND_FOOD_SAFETY_INCIDENT": () => "重大食安事件",
	"seller.TerminationGround.TERMINATION_GROUND_FRAUD": () => "詐欺事件",
	"seller.TerminationGround.TERMINATION_GROUND_PLATFORM_SECURITY": () => "危害平台安全",
	"seller.TerminationGround.TERMINATION_GROUND_OTHER_SERIOUS": () => "其他嚴重影響履約的情形",
	"seller.TerminationGround.TERMINATION_GROUND_LINKED_ACCOUNT": () => "關聯帳號",
	"seller.ViolationSeverity.VIOLATION_SEVERITY_LOW": () => "低",
	"seller.ViolationSeverity.VIOLATION_SEVERITY_MEDIUM": () => "中",
	"seller.ViolationSeverity.VIOLATION_SEVERITY_HIGH": () => "高",
	"seller.ViolationSeverity.VIOLATION_SEVERITY_CRITICAL": () => "嚴重",
	"social.CommentState.placeholder.COMMENT_STATE_DELETED": () => "此留言已刪除",
	"social.CommentState.placeholder.COMMENT_STATE_HIDDEN": () => "此留言已被隱藏",
};

const STAFF: Readonly<Partial<Record<UiTextKey, Formatter>>> = {
	"admin.moderation.CaseReport.outcome_unset": () => "處理中",
	"moderation.ReportOutcome.REPORT_OUTCOME_VIOLATION": () => "認定違規",
	"moderation.ReportOutcome.REPORT_OUTCOME_NO_VIOLATION": () => "認定不違規",
	"moderation.ReportTargetKind.REPORT_TARGET_KIND_POST": () => "貼文",
	"moderation.ReportTargetKind.REPORT_TARGET_KIND_COMMENT": () => "留言",
	"moderation.ReportTargetKind.REPORT_TARGET_KIND_FORUM_ENTRY": () => "討論區留言",
	"moderation.ReportTargetKind.REPORT_TARGET_KIND_BUYER": () => "買家",
	"moderation.ReportTargetKind.REPORT_TARGET_KIND_REVIEW": () => "評價",
	"moderation.ReportTargetKind.REPORT_TARGET_KIND_CHAT_MESSAGE": () => "聊天訊息",
	"moderation.ReportTargetKind.REPORT_TARGET_KIND_REVIEW_REPLY": () => "評價回覆",
	"seller.KYCStatus.KYC_STATUS_DRAFT": () => "填寫中",
	"seller.KYCStatus.KYC_STATUS_SUBMITTED": () => "待審核",
	"seller.KYCStatus.KYC_STATUS_APPROVED": () => "已核准",
	"seller.KYCStatus.KYC_STATUS_REJECTED": () => "已退回",
	"seller.KYCStatus.KYC_STATUS_CANCELLED": () => "已取消",
	"seller.MeasureRequestState.MEASURE_REQUEST_STATE_PENDING": () => "待裁定",
	"seller.MeasureRequestState.MEASURE_REQUEST_STATE_ACCEPTED": () => "成立",
	"seller.MeasureRequestState.MEASURE_REQUEST_STATE_REJECTED": () => "駁回",
	"seller.MeasureRequestState.MEASURE_REQUEST_STATE_CLOSED": () => "已結案",
	"seller.MeasureRequestState.with_kind.MEASURE_REQUEST_STATE_PENDING": (v) => (() => {
switch (v.kind) {
case "MEASURE_REQUEST_KIND_APPEAL":
return "申覆待裁定";
case "MEASURE_REQUEST_KIND_REMEDIATION":
return "解除請求待裁定";
default:
return "請求待裁定";
}
})(),
	"seller.MeasureRequestState.with_kind.MEASURE_REQUEST_STATE_ACCEPTED": (v) => (() => {
switch (v.kind) {
case "MEASURE_REQUEST_KIND_APPEAL":
return "申覆成立";
case "MEASURE_REQUEST_KIND_REMEDIATION":
return "解除請求成立";
default:
return "請求成立";
}
})(),
	"seller.MeasureRequestState.with_kind.MEASURE_REQUEST_STATE_REJECTED": (v) => (() => {
switch (v.kind) {
case "MEASURE_REQUEST_KIND_APPEAL":
return "申覆駁回";
case "MEASURE_REQUEST_KIND_REMEDIATION":
return "解除請求駁回";
default:
return "請求駁回";
}
})(),
	"seller.MeasureRequestState.with_kind.MEASURE_REQUEST_STATE_CLOSED": (v) => (() => {
switch (v.kind) {
case "MEASURE_REQUEST_KIND_APPEAL":
return "申覆已結案";
case "MEASURE_REQUEST_KIND_REMEDIATION":
return "解除請求已結案";
default:
return "請求已結案";
}
})(),
	"seller.ReportOutcome.REPORT_OUTCOME_ACTION_TAKEN": () => "已採取措施",
	"seller.ReportOutcome.REPORT_OUTCOME_NO_VIOLATION": () => "未違規",
	"seller.ReportOutcome.REPORT_OUTCOME_INSUFFICIENT": () => "內容不足",
	"seller.ReportOutcome.REPORT_OUTCOME_DUPLICATE": () => "重複",
	"seller.ReportOutcome.REPORT_OUTCOME_ABUSIVE": () => "濫報",
};

/**
 * 後台員工受眾的格式化（admin RPC 固定 zh-TW，ADR D1）：staff 有的 key 用 staff，沒有的用預設受眾；
 * 名詞參數也取 staff 優先。DEFAULT 只放預設受眾有文字的 key，staff 獨有的 key 在 STAFF。
 */
export function formatStaff(m: UiMessage): string {
	const values: Record<string, string | number> = {};
	for (const [name, value] of Object.entries(m.values ?? {})) {
		values[name] = typeof value === "object" ? formatStaff(value) : value;
	}
	const format = STAFF[m.key] ?? DEFAULT[m.key];
	if (format === undefined) {
		throw new Error("uitext: no zh-TW text for " + m.key);
	}
	return format(values);
}

/** Connect code 的預設文字（zh-TW）；Canceled 由呼叫端自己處理。 */
export const defaultErrorTextZhTW: DefaultErrorText = (code) =>
	formatStaff(commonError(code) ?? commonUnknown());

const SELLER_MEASURE_REQUEST_STATE_WITH_KIND_STAFF: Readonly<Partial<Record<number, UiTextKey>>> = {
	1: "seller.MeasureRequestState.with_kind.MEASURE_REQUEST_STATE_PENDING",
	2: "seller.MeasureRequestState.with_kind.MEASURE_REQUEST_STATE_ACCEPTED",
	3: "seller.MeasureRequestState.with_kind.MEASURE_REQUEST_STATE_REJECTED",
	4: "seller.MeasureRequestState.with_kind.MEASURE_REQUEST_STATE_CLOSED",
};

export function sellerMeasureRequestStateWithKindStaff(v: MeasureRequestState, a: { kind: MeasureRequestKind }): UiMessage | undefined {
	const key = SELLER_MEASURE_REQUEST_STATE_WITH_KIND_STAFF[v];
	if (key === undefined) return undefined;
	return { key, values: { kind: SELLER_MEASURE_REQUEST_KIND_NAME[a.kind] ?? "" } };
}

