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

-- name: ListBuyerOrderPage :many
SELECT sqlc.embed(o)
FROM ordering.orders o
WHERE o.buyer_id = @buyer_id
  AND (cardinality(@statuses::text[]) = 0 OR o.status = ANY (@statuses::text[]))
  AND (o.placed_at, o.id) < (@after_placed_at::timestamptz, @after_id::uuid)
ORDER BY o.placed_at DESC, o.id DESC
LIMIT @page_limit::int;

-- name: ListStoreOrderPage :many
SELECT sqlc.embed(o)
FROM ordering.orders o
WHERE o.store_id = @store_id
  AND (cardinality(@statuses::text[]) = 0 OR o.status = ANY (@statuses::text[]))
  AND (@buyer_id::bigint = 0 OR o.buyer_id = @buyer_id::bigint)
  AND o.placed_at >= @placed_from::timestamptz
  AND o.placed_at < @placed_to::timestamptz
  AND (@keyword_pattern::text = ''
    OR o.order_no ILIKE @keyword_pattern::text
    OR o.receiver_name ILIKE @keyword_pattern::text
    OR EXISTS (SELECT 1 FROM ordering.order_items i WHERE i.order_id = o.id AND (i.product_title ILIKE @keyword_pattern::text OR i.sku_name ILIKE @keyword_pattern::text)))
  AND (o.placed_at, o.id) < (@after_placed_at::timestamptz, @after_id::uuid)
ORDER BY o.placed_at DESC, o.id DESC
LIMIT @page_limit::int;

-- name: SearchOrderPage :many
SELECT sqlc.embed(o)
FROM ordering.orders o
WHERE (@order_no::text = '' OR o.order_no = @order_no::text)
  AND (@buyer_id::bigint = 0 OR o.buyer_id = @buyer_id::bigint)
  AND (@store_id::bigint = 0 OR o.store_id = @store_id::bigint)
  AND (cardinality(@statuses::text[]) = 0 OR o.status = ANY (@statuses::text[]))
  AND (o.placed_at, o.id) < (@after_placed_at::timestamptz, @after_id::uuid)
ORDER BY o.placed_at DESC, o.id DESC
LIMIT @page_limit::int;

-- name: GetBuyerOrder :one
SELECT sqlc.embed(o)
FROM ordering.orders o
WHERE o.order_no = @order_no AND o.buyer_id = @buyer_id;

-- name: GetStoreOrder :one
SELECT sqlc.embed(o)
FROM ordering.orders o
WHERE o.order_no = @order_no AND o.store_id = @store_id;

-- name: GetAnyOrder :one
SELECT sqlc.embed(o)
FROM ordering.orders o
WHERE o.order_no = @order_no;

-- name: ListOrderLines :many
SELECT id, order_id, sku_id, product_id, product_title, sku_name, unit_price, quantity, unit, line_total
FROM ordering.order_items
WHERE order_id = ANY (@order_ids::uuid[])
ORDER BY order_id ASC, id ASC;

-- name: ListOrderShipments :many
SELECT carrier_code, carrier_name, tracking_no, shipped_at
FROM ordering.shipments
WHERE order_id = @order_id
ORDER BY shipped_at ASC, id ASC;

-- name: GetOrderCancellation :one
SELECT role, reason_code, remark, created_at
FROM ordering.cancellations
WHERE order_id = @order_id;

-- name: ListOrderReturnRequests :many
SELECT id, status, reason_code, description, requested_at, respond_due_at, responded_at, reject_reason, ship_back_due_at,
    return_carrier_code, return_tracking_no, shipped_back_at, confirm_due_at, received_at, refund_amount, short_refund_reason, closed_at
FROM ordering.return_requests
WHERE order_id = @order_id
ORDER BY requested_at ASC, id ASC;

-- name: ListOrderNotReceivedReports :many
SELECT id, status, reason_code, description, reported_at, respond_due_at, responded_at, reject_reason, closed_at
FROM ordering.not_received_reports
WHERE order_id = @order_id
ORDER BY reported_at ASC, id ASC;

-- name: CountBuyerOrderStatuses :many
SELECT status, COUNT(*) AS total
FROM ordering.orders
WHERE buyer_id = @buyer_id
GROUP BY status;
