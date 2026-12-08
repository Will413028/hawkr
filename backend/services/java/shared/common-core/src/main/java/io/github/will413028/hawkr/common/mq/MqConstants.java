package io.github.will413028.hawkr.common.mq;

public final class MqConstants {
    private MqConstants() {}

    public static final String EXCHANGE_ORDER = "hawkr.order";
    public static final String EXCHANGE_PAYMENT = "payment.events";
    public static final String EXCHANGE_MARKETING = "hawkr.marketing";
    public static final String EXCHANGE_DELAYED = "hawkr.delayed";
    public static final String EXCHANGE_SELLER_BIZ = "hawkr.seller";
    public static final String EXCHANGE_USER = "hawkr.user";

    public static final String EXCHANGE_BUYER = "hawkr.buyer";

    public static final String EXCHANGE_ACCOUNT = "hawkr.account";

    public static final String EXCHANGE_PRODUCT = "hawkr.product";

    public static final String EXCHANGE_PRODUCT_DLX = "hawkr.product.dlx";

    public static final String EXCHANGE_ORDER_DLX = "hawkr.order.dlx";
    public static final String EXCHANGE_PAYMENT_DLX = "hawkr.payment.dlx";
    public static final String EXCHANGE_MARKETING_DLX = "hawkr.marketing.dlx";
    public static final String EXCHANGE_SELLER_BIZ_DLX = "hawkr.seller.dlx";
    public static final String EXCHANGE_USER_DLX = "hawkr.user.dlx";
    public static final String EXCHANGE_CART_DLX = "hawkr.cart.dlx";

    public static final String ROUTING_KEY_ORDER_PAID = "order.paid";
    public static final String ROUTING_KEY_ORDER_COMPLETED = "order.completed";
    public static final String ROUTING_KEY_PAYOUT_COMPLETED = "payout.completed";
    public static final String ROUTING_KEY_ORDER_CANCELLED = "order.cancelled";
    public static final String ROUTING_KEY_ORDER_SALES_ACCUMULATED = "order.sales.accumulated";
    public static final String ROUTING_KEY_ORDER_REFUND_FINALIZED = "order.refund.finalized";

    public static final String EXCHANGE_SELLER_WORKSPACE = "hawkr.seller_workspace";
    public static final String ROUTING_KEY_SELLER_ORDER_UPDATED = "seller.order.updated";
    public static final String ROUTING_KEY_SELLER_AFTER_SALE_UPDATED = "seller.after_sale.updated";

    public static final String ROUTING_KEY_BUYER_FAVORITE_ADDED = "buyer.favorite.added";
    public static final String ROUTING_KEY_BUYER_FAVORITE_REMOVED = "buyer.favorite.removed";

    public static final String ROUTING_KEY_PRODUCT_RESTOCK = "product.restock";
    public static final String ROUTING_KEY_PRODUCT_RESTOCK_TARGET = "product.restock.target";

    public static final String ROUTING_KEY_PRODUCT_CERTIFICATION_VERIFY_REQUESTED =
            "product.certification.verify.requested";
    public static final String ROUTING_KEY_PRODUCT_CERTIFICATION_APPROVED = "product.certification.approved";
    public static final String ROUTING_KEY_PRODUCT_CERTIFICATION_REJECTED = "product.certification.rejected";
    public static final String ROUTING_KEY_PRODUCT_CERTIFICATION_REVOKED = "product.certification.revoked";
    public static final String ROUTING_KEY_ACCOUNT_DELETED = "account.deleted";

    public static final String ROUTING_KEY_SELLER_DELETED = "seller.deleted";

    public static final String ROUTING_KEY_BUYER_DELETED = "buyer.deleted";

    public static final String ROUTING_KEY_SELLER_PROFILE_CHANGED = "seller.profile.changed";
    public static final String QUEUE_CART_SELLER_PROFILE_CHANGED = "cart.seller.profile.changed";
    public static final String QUEUE_CART_SELLER_PROFILE_CHANGED_DLQ = "cart.seller.profile.changed.dlq";

    public static final String ROUTING_KEY_SELLER_SUSPENDED = "seller.suspended";
    public static final String ROUTING_KEY_SELLER_UNSUSPENDED = "seller.unsuspended";

    public static final String ROUTING_KEY_SELLER_EXPOSURE_CHANGED = "seller.exposure.changed";
    public static final String QUEUE_PRODUCT_SELLER_EXPOSURE_CHANGED = "product.seller.exposure.changed";
    public static final String QUEUE_PRODUCT_SELLER_EXPOSURE_CHANGED_DLQ = "product.seller.exposure.changed.dlq";

    public static final String QUEUE_ORDER_SELLER_SUSPENDED = "order.seller.suspended";
    public static final String QUEUE_ORDER_SELLER_SUSPENDED_DLQ = "order.seller.suspended.dlq";

    public static final String ROUTING_KEY_PAYMENT_SUCCESS = "payment.success";
    public static final String ROUTING_KEY_PAYMENT_FAILED = "payment.failed";
    public static final String ROUTING_KEY_PAYMENT_EXPIRED = "payment.expired";
    public static final String ROUTING_KEY_PAYMENT_CLOSED = "payment.closed";
    public static final String ROUTING_KEY_PAYMENT_CONFLICT = "payment.conflict";

    public static final String EXCHANGE_SELLER = "seller.events";

    public static final String ROUTING_KEY_MEMBER_REGISTERED = "member.registered";
    public static final String ROUTING_KEY_MEMBER_PROFILE_UPDATED = "member.profile.updated";
    public static final String ROUTING_KEY_MEMBER_PASSWORD_CHANGED = "member.password.changed";
    public static final String ROUTING_KEY_MEMBER_ADDRESS_ADDED = "member.address.added";
    public static final String ROUTING_KEY_MEMBER_ADDRESS_UPDATED = "member.address.updated";
    public static final String ROUTING_KEY_MEMBER_AVATAR_CHANGED = "member.avatar.changed";
    public static final String ROUTING_KEY_SELLER_APPROVED = "seller.approved";

    public static final String EXCHANGE_CATALOG = "hawkr.catalog";
    public static final String EXCHANGE_CATALOG_DLX = "hawkr.catalog.dlx";
    public static final String ROUTING_KEY_PRODUCT_CREATED = "product.created";
    public static final String ROUTING_KEY_PRODUCT_UPDATED = "product.updated";
    public static final String ROUTING_KEY_PRODUCT_STATUS_CHANGED = "product.status.changed";
    public static final String ROUTING_KEY_REVIEW_POSTED = "review.posted";

    public static final String ROUTING_KEY_REFUND_SUCCEEDED = "refund.succeeded";
    public static final String ROUTING_KEY_REFUND_FAILED = "refund.failed";

    public static final String ROUTING_KEY_ORDER_DELIVERED = "order.delivered";

    public static final String ROUTING_KEY_ORDER_RECEIPT_CONFIRMED = "order.receipt.confirmed";

    public static final String EXCHANGE_CONTENT = "hawkr.content";
    public static final String EXCHANGE_CONTENT_DLX = "hawkr.content.dlx";
    public static final String ROUTING_KEY_POST_CREATED = "post.created";
    public static final String ROUTING_KEY_POST_UPDATED = "post.updated";
    public static final String ROUTING_KEY_POST_DELETED = "post.deleted";
    public static final String ROUTING_KEY_COMMENT_ADDED = "comment.added";
    public static final String ROUTING_KEY_COMMENT_DELETED = "comment.deleted";
    public static final String ROUTING_KEY_LIKE_ADDED = "like.added";
    public static final String ROUTING_KEY_LIKE_REMOVED = "like.removed";
    public static final String ROUTING_KEY_FOLLOW_ADDED = "follow.added";
    public static final String ROUTING_KEY_FOLLOW_REMOVED = "follow.removed";

    public static final String EXCHANGE_IM = "hawkr.im";
    public static final String EXCHANGE_IM_DLX = "hawkr.im.dlx";
    public static final String ROUTING_KEY_CHAT_MESSAGE_SENT = "chat.message.sent";

    public static final String EXCHANGE_PAYUNI_WEBHOOK = "payuni.events";
    public static final String EVENT_TYPE_PAYUNI_AGENT_NOTIFY = "PAYUNI_AGENT_NOTIFY";

    public static final String QUEUE_ORDER_PAYMENT_RESULT = "order.payment.result";
    public static final String QUEUE_ORDER_REFUND_RESULT = "order.refund.result";

    public static final String QUEUE_ORDER_PAYMENT_RESULT_DLQ = "order.payment.result.dlq";
    public static final String QUEUE_ORDER_REFUND_RESULT_DLQ = "order.refund.result.dlq";

    public static final String QUEUE_ORDER_AFTERSALES_REFUND_COMPLETED_DLQ = "order.aftersales.refund.completed.dlq";
    public static final String QUEUE_ORDER_AFTERSALES_CANCEL_COMPLETED_DLQ = "order.aftersales.cancel.completed.dlq";
    public static final String QUEUE_ORDER_AFTERSALES_COUNTDOWN_DLQ = "order.aftersales.countdown.dlq";
    public static final String QUEUE_ORDER_REVIEW_CREATED_DLQ = "order.review.created.dlq";

    public static final String QUEUE_PRODUCT_ORDER_CANCELLED = "product.order.cancelled";
    public static final String QUEUE_PRODUCT_ORDER_CANCELLED_DLQ = "product.order.cancelled.dlq";

    public static final String QUEUE_PRODUCT_ORDER_SALES_ACCUMULATED = "product.order.sales.accumulated";
    public static final String QUEUE_PRODUCT_ORDER_SALES_ACCUMULATED_DLQ = "product.order.sales.accumulated.dlq";

    public static final String QUEUE_PRODUCT_BUYER_FAVORITE_ADDED = "product.buyer.favorite.added";
    public static final String QUEUE_PRODUCT_BUYER_FAVORITE_ADDED_DLQ = "product.buyer.favorite.added.dlq";

    public static final String QUEUE_PRODUCT_BUYER_FAVORITE_REMOVED = "product.buyer.favorite.removed";
    public static final String QUEUE_PRODUCT_BUYER_FAVORITE_REMOVED_DLQ = "product.buyer.favorite.removed.dlq";

    public static final String QUEUE_PRODUCT_SELLER_DELETED = "product.seller.deleted";
    public static final String QUEUE_PRODUCT_SELLER_DELETED_DLQ = "product.seller.deleted.dlq";
    public static final String EVENT_TYPE_MEMBER_REGISTERED = "MEMBER_REGISTERED";
    public static final String EVENT_TYPE_MEMBER_PROFILE_UPDATED = "MEMBER_PROFILE_UPDATED";
    public static final String EVENT_TYPE_MEMBER_PASSWORD_CHANGED = "MEMBER_PASSWORD_CHANGED";
    public static final String EVENT_TYPE_MEMBER_ADDRESS_ADDED = "MEMBER_ADDRESS_ADDED";
    public static final String EVENT_TYPE_MEMBER_ADDRESS_UPDATED = "MEMBER_ADDRESS_UPDATED";
    public static final String EVENT_TYPE_MEMBER_AVATAR_CHANGED = "MEMBER_AVATAR_CHANGED";
    public static final String EVENT_TYPE_SELLER_APPROVED = "SELLER_APPROVED";

    public static final String EVENT_TYPE_PRODUCT_CREATED = "PRODUCT_CREATED";
    public static final String EVENT_TYPE_PRODUCT_UPDATED = "PRODUCT_UPDATED";
    public static final String EVENT_TYPE_PRODUCT_STATUS_CHANGED = "PRODUCT_STATUS_CHANGED";
    public static final String EVENT_TYPE_REVIEW_POSTED = "REVIEW_POSTED";

    public static final String EVENT_TYPE_POST_CREATED = "POST_CREATED";
    public static final String EVENT_TYPE_POST_UPDATED = "POST_UPDATED";
    public static final String EVENT_TYPE_POST_DELETED = "POST_DELETED";
    public static final String EVENT_TYPE_COMMENT_ADDED = "COMMENT_ADDED";
    public static final String EVENT_TYPE_COMMENT_DELETED = "COMMENT_DELETED";
    public static final String EVENT_TYPE_LIKE_ADDED = "LIKE_ADDED";
    public static final String EVENT_TYPE_LIKE_REMOVED = "LIKE_REMOVED";
    public static final String EVENT_TYPE_FOLLOW_ADDED = "FOLLOW_ADDED";
    public static final String EVENT_TYPE_FOLLOW_REMOVED = "FOLLOW_REMOVED";

    public static final String EVENT_TYPE_CHAT_MESSAGE_SENT = "CHAT_MESSAGE_SENT";

    public static final String EVENT_TYPE_CUSTOMER_STATUS_CHANGED = "CUSTOMER_STATUS_CHANGED";
    public static final String EVENT_TYPE_CUSTOMER_TAGGED = "CUSTOMER_TAGGED";

    public static final String EXCHANGE_AFTERSALES = "aftersales.events";

    public static final String QUEUE_ORDER_AFTERSALES_REFUND_COMPLETED = "order.aftersales.refund.completed";
    public static final String QUEUE_ORDER_AFTERSALES_CANCEL_COMPLETED = "order.aftersales.cancel.completed";
    public static final String QUEUE_ORDER_AFTERSALES_COUNTDOWN = "order.aftersales.countdown";

    public static final String EXCHANGE_AFTERSALES_DLX = "aftersales.events.dlx";

    public static final String EVENT_TYPE_AFTERSALES_REFUND_COMPLETED = "AFTERSALES_REFUND_COMPLETED";
    public static final String EVENT_TYPE_AFTERSALES_CANCEL_COMPLETED = "AFTERSALES_CANCEL_COMPLETED";

    public static final String EVENT_TYPE_AFTERSALES_APPEAL_SUBMITTED = "AFTER_SALE_APPEALED";
    public static final String EVENT_TYPE_AFTERSALES_PLATFORM_DECISION_MADE = "AFTER_SALE_DECISION_MADE";
    public static final String EVENT_TYPE_AFTERSALES_CASE_AUTO_REJECTED = "AFTERSALES_CASE_AUTO_REJECTED";
    public static final String EVENT_TYPE_AFTERSALES_CASE_AUTO_ESCALATED = "AFTERSALES_CASE_AUTO_ESCALATED";
    public static final String EVENT_TYPE_AFTERSALES_CASE_APPLIED = "AFTERSALES_CASE_APPLIED";
    public static final String EVENT_TYPE_AFTERSALES_CASE_RETURN_APPROVED = "AFTERSALES_CASE_RETURN_APPROVED";
    public static final String EVENT_TYPE_AFTERSALES_CASE_REFUND_APPROVED = "AFTERSALES_CASE_REFUND_APPROVED";
    public static final String EVENT_TYPE_AFTERSALES_CASE_COUPON_COMPENSATED = "AFTERSALES_CASE_COUPON_COMPENSATED";
    public static final String EVENT_TYPE_AFTERSALES_CASE_REJECTED = "AFTERSALES_CASE_REJECTED";
    public static final String EVENT_TYPE_AFTERSALES_CASE_CANCELLED_BY_BUYER = "AFTERSALES_CASE_CANCELLED_BY_BUYER";
    public static final String EVENT_TYPE_AFTERSALES_CASE_CANCELLED_BY_CONFIRM_RECEIPT = "AFTERSALES_CASE_CANCELLED_BY_CONFIRM_RECEIPT";
    public static final String EVENT_TYPE_AFTERSALES_CASE_RETURN_RECEIVED = "AFTERSALES_CASE_RETURN_RECEIVED";
    public static final String EVENT_TYPE_AFTERSALES_CASE_RETURN_IN_TRANSIT = "AFTERSALES_CASE_RETURN_IN_TRANSIT";
    public static final String EVENT_TYPE_AFTERSALES_CASE_RETURN_DELIVERED = "AFTERSALES_CASE_RETURN_DELIVERED";
    public static final String EVENT_TYPE_AFTERSALES_CASE_RETURN_FAILED = "AFTERSALES_CASE_RETURN_FAILED";
    public static final String EVENT_TYPE_AFTERSALES_CASE_RETURN_AT_STORE = "AFTERSALES_CASE_RETURN_AT_STORE";
    public static final String EVENT_TYPE_AFTERSALES_CASE_RETURN_AT_STORE_24H = "AFTERSALES_CASE_RETURN_AT_STORE_24H";
    public static final String EVENT_TYPE_AFTERSALES_CASE_RETURN_DELIVERED_24H = "AFTERSALES_CASE_RETURN_DELIVERED_24H";
    public static final String EVENT_TYPE_AFTERSALES_CASE_AUTO_COMPLETED_STORE_PICKUP_TIMEOUT = "AFTERSALES_CASE_AUTO_COMPLETED_STORE_PICKUP_TIMEOUT";
    public static final String EVENT_TYPE_AFTERSALES_CASE_AUTO_COMPLETED_CONFIRM_RECEIPT_TIMEOUT = "AFTERSALES_CASE_AUTO_COMPLETED_CONFIRM_RECEIPT_TIMEOUT";
    public static final String EVENT_TYPE_AFTERSALES_CASE_RETURN_PENDING_24H = "AFTERSALES_CASE_RETURN_PENDING_24H";
    public static final String EVENT_TYPE_AFTERSALES_CASE_AUTO_COMPLETED_RETURN_PENDING_TIMEOUT = "AFTERSALES_CASE_AUTO_COMPLETED_RETURN_PENDING_TIMEOUT";

    public static final String EXCHANGE_REVIEW = "hawkr.review";
    public static final String ROUTING_KEY_REVIEW_CREATED = "review.created";
    public static final String ROUTING_KEY_REVIEW_HIDDEN = "review.hidden";
    public static final String QUEUE_ORDER_REVIEW_CREATED = "order.review.created";

    public static final String QUEUE_PRODUCT_REVIEW_STATS = "product.review.stats";
    public static final String QUEUE_PRODUCT_REVIEW_STATS_DLQ = "product.review.stats.dlq";

    public static final String QUEUE_PRODUCT_CERTIFICATION_VERIFY = "product.certification.verify";
    public static final String QUEUE_PRODUCT_CERTIFICATION_VERIFY_DLQ = "product.certification.verify.dlq";

    public static final String ROUTING_KEY_CUSTOMER_STATUS_CHANGED = "seller.customer.status.changed";
    public static final String ROUTING_KEY_CUSTOMER_TAGGED = "seller.customer.tagged";
}
