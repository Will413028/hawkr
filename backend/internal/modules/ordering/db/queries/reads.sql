-- name: GetOrderParties :one
SELECT order_no, buyer_id, store_id, status
FROM ordering.orders
WHERE order_no = @order_no;

-- name: GetOrderForReview :one
SELECT id, order_no, buyer_id, store_id, status, currency, completed_at
FROM ordering.orders
WHERE order_no = @order_no;

-- name: ListReviewItems :many
SELECT id, product_id, sku_name, unit_price
FROM ordering.order_items
WHERE order_id = @order_id
ORDER BY id ASC;

-- name: ListBuyerMerchantSummaries :many
SELECT o.store_id,
    COALESCE(SUM(o.payable_amount), 0)::bigint AS spent,
    COALESCE(SUM(refunds.amount), 0)::bigint AS refunded
FROM ordering.orders o
CROSS JOIN LATERAL (
    SELECT SUM(r.refund_amount) AS amount
    FROM ordering.return_requests r
    WHERE r.order_id = o.id AND r.status = 'RECEIVED'
) refunds
WHERE o.buyer_id = @buyer_id
  AND o.status = 'COMPLETED'
  AND (refunds.amount IS NULL OR refunds.amount < o.payable_amount)
  AND NOT EXISTS (SELECT 1 FROM ordering.not_received_reports n WHERE n.order_id = o.id AND n.status = 'APPROVED')
GROUP BY o.store_id
ORDER BY MAX(o.placed_at) DESC, o.store_id DESC;

-- name: CountBuyerStoreSpendingOrders :one
SELECT COUNT(*)
FROM ordering.orders o
CROSS JOIN LATERAL (
    SELECT SUM(r.refund_amount) AS amount
    FROM ordering.return_requests r
    WHERE r.order_id = o.id AND r.status = 'RECEIVED'
) refunds
WHERE o.buyer_id = @buyer_id
  AND o.store_id = @store_id
  AND o.status = 'COMPLETED'
  AND (refunds.amount IS NULL OR refunds.amount < o.payable_amount)
  AND NOT EXISTS (SELECT 1 FROM ordering.not_received_reports n WHERE n.order_id = o.id AND n.status = 'APPROVED');

-- name: ListBuyerStoreSpendingOrders :many
SELECT o.order_no, o.placed_at, o.payable_amount, o.discount_amount,
    COALESCE(refunds.amount, 0)::bigint AS refunded
FROM ordering.orders o
CROSS JOIN LATERAL (
    SELECT SUM(r.refund_amount) AS amount
    FROM ordering.return_requests r
    WHERE r.order_id = o.id AND r.status = 'RECEIVED'
) refunds
WHERE o.buyer_id = @buyer_id
  AND o.store_id = @store_id
  AND o.status = 'COMPLETED'
  AND (refunds.amount IS NULL OR refunds.amount < o.payable_amount)
  AND NOT EXISTS (SELECT 1 FROM ordering.not_received_reports n WHERE n.order_id = o.id AND n.status = 'APPROVED')
ORDER BY o.placed_at DESC, o.id DESC
LIMIT @page_limit::int OFFSET @page_offset::bigint;

-- name: HasOrderInProgressBetween :one
SELECT EXISTS (
    SELECT 1 FROM ordering.orders o
    WHERE o.buyer_id = @buyer_id
      AND o.store_id = @store_id
      AND (o.status IN ('PAID', 'SHIPPED')
        OR EXISTS (SELECT 1 FROM ordering.return_requests r WHERE r.order_id = o.id AND r.status IN ('REQUESTED', 'APPROVED', 'SHIPPED_BACK'))
        OR EXISTS (SELECT 1 FROM ordering.not_received_reports n WHERE n.order_id = o.id AND n.status = 'REPORTED'))
);

-- name: HasOpenBuyerOrders :one
SELECT EXISTS (
    SELECT 1 FROM ordering.orders o
    WHERE o.buyer_id = @buyer_id
      AND (o.status IN ('PENDING_PAYMENT', 'PAID', 'SHIPPED')
        OR EXISTS (SELECT 1 FROM ordering.return_requests r WHERE r.order_id = o.id AND r.status IN ('REQUESTED', 'APPROVED', 'SHIPPED_BACK'))
        OR EXISTS (SELECT 1 FROM ordering.not_received_reports n WHERE n.order_id = o.id AND n.status = 'REPORTED'))
);

-- name: HasOpenStoreOrders :one
SELECT EXISTS (
    SELECT 1 FROM ordering.orders o
    WHERE o.store_id = @store_id
      AND (o.status IN ('PENDING_PAYMENT', 'PAID', 'SHIPPED')
        OR EXISTS (SELECT 1 FROM ordering.return_requests r WHERE r.order_id = o.id AND r.status IN ('REQUESTED', 'APPROVED', 'SHIPPED_BACK'))
        OR EXISTS (SELECT 1 FROM ordering.not_received_reports n WHERE n.order_id = o.id AND n.status = 'REPORTED'))
);

-- name: CountSellerOrderStatuses :one
SELECT
    COUNT(*) FILTER (WHERE o.status = 'PAID' AND open_cases.total = 0) AS pending_shipment,
    COUNT(*) FILTER (WHERE o.status = 'SHIPPED' AND open_cases.total = 0 AND NOT settled_cases.found) AS in_progress,
    COUNT(*) FILTER (WHERE (o.status IN ('COMPLETED', 'CANCELLED') OR (o.status = 'SHIPPED' AND settled_cases.found)) AND open_cases.total = 0) AS closed,
    COALESCE(SUM(open_cases.total), 0)::bigint AS aftersales
FROM ordering.orders o
CROSS JOIN LATERAL (
    SELECT (SELECT COUNT(*) FROM ordering.return_requests r WHERE r.order_id = o.id AND r.status IN ('REQUESTED', 'APPROVED', 'SHIPPED_BACK'))
         + (SELECT COUNT(*) FROM ordering.not_received_reports n WHERE n.order_id = o.id AND n.status = 'REPORTED') AS total
) open_cases
CROSS JOIN LATERAL (
    SELECT EXISTS (SELECT 1 FROM ordering.return_requests r WHERE r.order_id = o.id AND r.status IN ('RECEIVED', 'LAPSED'))
        OR EXISTS (SELECT 1 FROM ordering.not_received_reports n WHERE n.order_id = o.id AND n.status = 'APPROVED') AS found
) settled_cases
WHERE o.store_id = @store_id;

-- name: ListStoreOrderStats :many
SELECT o.store_id,
    COUNT(DISTINCT o.buyer_id) FILTER (WHERE o.status <> 'CANCELLED') AS distinct_buyers,
    COUNT(*) FILTER (WHERE o.status <> 'CANCELLED') AS qualifying_orders,
    COUNT(*) FILTER (WHERE o.status = 'CANCELLED') AS seller_cancelled_orders
FROM ordering.orders o
WHERE (o.status IN ('PAID', 'SHIPPED', 'COMPLETED')
        AND o.paid_at >= @since::timestamptz
        AND NOT EXISTS (SELECT 1 FROM ordering.return_requests r WHERE r.order_id = o.id AND r.status = 'RECEIVED' HAVING SUM(COALESCE(r.refund_amount, 0)) >= o.payable_amount)
        AND NOT EXISTS (SELECT 1 FROM ordering.not_received_reports n WHERE n.order_id = o.id AND n.status = 'APPROVED'))
    OR (o.status = 'CANCELLED'
        AND o.cancelled_at >= @since::timestamptz
        AND EXISTS (SELECT 1 FROM ordering.cancellations c WHERE c.order_id = o.id AND c.role = 'SELLER'))
GROUP BY o.store_id
ORDER BY o.store_id ASC;

-- name: GetStorePeriodOrderStats :one
SELECT
    COUNT(*) AS qualifying_orders,
    COUNT(DISTINCT o.buyer_id) AS distinct_buyers,
    COALESCE(SUM(o.payable_amount - COALESCE(refunds.amount, 0)), 0)::bigint AS revenue
FROM ordering.orders o
CROSS JOIN LATERAL (
    SELECT SUM(r.refund_amount) AS amount
    FROM ordering.return_requests r
    WHERE r.order_id = o.id AND r.status = 'RECEIVED'
) refunds
WHERE o.store_id = @store_id
  AND o.status IN ('PAID', 'SHIPPED', 'COMPLETED')
  AND o.paid_at >= @window_start::timestamptz
  AND o.paid_at < @window_end::timestamptz
  AND (refunds.amount IS NULL OR refunds.amount < o.payable_amount)
  AND NOT EXISTS (SELECT 1 FROM ordering.not_received_reports n WHERE n.order_id = o.id AND n.status = 'APPROVED');

-- name: ListBuyerOrderSummaries :many
SELECT o.order_no, o.status, o.store_id, o.currency, o.payable_amount, o.placed_at,
    (SELECT COUNT(*) FROM ordering.order_items i WHERE i.order_id = o.id) AS item_count
FROM ordering.orders o
WHERE o.buyer_id = @buyer_id
  AND (cardinality(@statuses::text[]) = 0 OR o.status = ANY (@statuses::text[]))
ORDER BY o.placed_at DESC, o.id DESC
LIMIT @page_limit::int OFFSET @page_offset::bigint;

-- name: GetBuyerOrderSummary :one
SELECT o.order_no, o.status, o.store_id, o.currency, o.payable_amount, o.shipping_fee, o.shipping_option_name, o.receiver_name, o.placed_at
FROM ordering.orders o
WHERE o.buyer_id = @buyer_id AND o.order_no = @order_no;
