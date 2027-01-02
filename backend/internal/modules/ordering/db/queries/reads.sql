-- name: GetOrderForReview :one
SELECT o.id, o.order_no, o.buyer_id, o.store_id, o.status, o.currency, o.completed_at, o.fully_refunded
FROM ordering.order_refunds o
WHERE o.order_no = @order_no;

-- name: ListFullyRefundedOrderIDs :many
SELECT o.id
FROM ordering.order_refunds o
WHERE o.id = ANY (@order_ids::uuid[]) AND o.fully_refunded;

-- name: ListReviewItems :many
SELECT id, product_id, sku_name, unit_price
FROM ordering.order_items
WHERE order_id = @order_id
ORDER BY id ASC;

-- name: ListBuyerMerchantSummaries :many
SELECT o.store_id,
    COALESCE(SUM(o.payable_amount), 0)::bigint AS spent,
    COALESCE(SUM(o.refunded_amount), 0)::bigint AS refunded
FROM ordering.order_refunds o
WHERE o.buyer_id = @buyer_id AND o.has_spending
GROUP BY o.store_id
ORDER BY MAX(o.placed_at) DESC, o.store_id DESC;

-- name: ListBuyerStoresWithSpending :many
SELECT DISTINCT store_id FROM ordering.order_refunds
WHERE buyer_id = @buyer_id AND has_spending
ORDER BY store_id;

-- name: ListBuyerStoreSpendingOrders :many
SELECT o.id, o.order_no, o.placed_at, o.payable_amount, o.discount_amount,
    COALESCE(o.refunded_amount, 0)::bigint AS refunded
FROM ordering.order_refunds o
WHERE o.buyer_id = @buyer_id
  AND o.store_id = @store_id
  AND o.has_spending
  AND (o.placed_at, o.id) < (@after_placed_at::timestamptz, @after_id::uuid)
ORDER BY o.placed_at DESC, o.id DESC
LIMIT @page_limit::int;

-- name: HasOrderInProgressBetween :one
SELECT EXISTS (
    SELECT 1 FROM ordering.orders o
    WHERE o.buyer_id = @buyer_id
      AND o.store_id = @store_id
      AND (o.status IN ('PAID', 'SHIPPED')
        OR EXISTS (SELECT 1 FROM ordering.return_requests r WHERE r.order_id = o.id AND r.status IN ('REQUESTED', 'APPROVED', 'SHIPPED_BACK'))
        OR EXISTS (SELECT 1 FROM ordering.not_received_reports n WHERE n.order_id = o.id AND n.status = 'REPORTED'))
);

-- name: HasPaidOrderBetween :one
SELECT EXISTS (
    SELECT 1 FROM ordering.orders o
    WHERE o.buyer_id = @buyer_id
      AND o.store_id = @store_id
      AND o.paid_at IS NOT NULL
);

-- name: CountUnsettledOrders :one
SELECT COUNT(*)::int AS total FROM ordering.orders o
    WHERE (o.buyer_id = @buyer_id OR o.store_id = @store_id)
      AND (o.status IN ('PENDING_PAYMENT', 'PAID', 'SHIPPED')
        OR EXISTS (SELECT 1 FROM ordering.return_requests r WHERE r.order_id = o.id AND r.status IN ('REQUESTED', 'APPROVED', 'SHIPPED_BACK'))
        OR EXISTS (SELECT 1 FROM ordering.not_received_reports n WHERE n.order_id = o.id AND n.status = 'REPORTED'));

-- name: CountSellerOrderStatuses :one
SELECT
    COUNT(*) FILTER (WHERE o.status = 'PAID' AND NOT open_cases.found) AS pending_shipment,
    COUNT(*) FILTER (WHERE o.status = 'SHIPPED' AND NOT open_cases.found AND NOT settled_cases.found) AS in_progress,
    COUNT(*) FILTER (WHERE (o.status IN ('COMPLETED', 'CANCELLED') OR (o.status = 'SHIPPED' AND settled_cases.found)) AND NOT open_cases.found) AS closed,
    COUNT(*) FILTER (WHERE open_cases.found) AS aftersales
FROM ordering.orders o
CROSS JOIN LATERAL (
    SELECT EXISTS (SELECT 1 FROM ordering.after_sale_cases a WHERE a.order_id = o.id AND a.is_open) AS found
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
FROM ordering.order_refunds o
WHERE (o.status IN ('PAID', 'SHIPPED', 'COMPLETED')
        AND o.paid_at >= @since::timestamptz
        AND NOT o.fully_refunded)
    OR (o.status = 'CANCELLED'
        AND o.cancelled_at >= @since::timestamptz
        AND EXISTS (SELECT 1 FROM ordering.cancellations c WHERE c.order_id = o.id AND c.role = 'SELLER'))
GROUP BY o.store_id
ORDER BY o.store_id ASC;

-- name: GetStorePeriodOrderStats :one
SELECT
    COUNT(*) AS qualifying_orders,
    COUNT(DISTINCT o.buyer_id) AS distinct_buyers,
    COALESCE(SUM(o.net_amount), 0)::bigint AS revenue
FROM ordering.order_refunds o
WHERE o.store_id = @store_id
  AND o.status IN ('PAID', 'SHIPPED', 'COMPLETED')
  AND o.paid_at >= @window_start::timestamptz
  AND o.paid_at < @window_end::timestamptz
  AND NOT o.fully_refunded;

-- name: ListBuyerOrderPage :many
SELECT sqlc.embed(o)
FROM ordering.orders o
WHERE o.buyer_id = @buyer_id
  AND (cardinality(@statuses::text[]) = 0 OR o.status = ANY (@statuses::text[]))
  AND o.placed_at >= @placed_from::timestamptz
  AND (@keyword_pattern::text = ''
    OR o.order_no ILIKE @keyword_pattern::text
    OR EXISTS (SELECT 1 FROM ordering.order_items i WHERE i.order_id = o.id AND (i.product_title ILIKE @keyword_pattern::text OR i.sku_name ILIKE @keyword_pattern::text)))
  AND (o.placed_at, o.id) < (@after_placed_at::timestamptz, @after_id::uuid)
ORDER BY o.placed_at DESC, o.id DESC
LIMIT @page_limit::int;

-- name: ListStoreOrderPage :many
SELECT sqlc.embed(o)
FROM ordering.orders o
WHERE o.store_id = @store_id
  AND (cardinality(@statuses::text[]) = 0 OR o.status = ANY (@statuses::text[]))
  AND (sqlc.narg(buyer_id)::uuid IS NULL OR o.buyer_id = sqlc.narg(buyer_id)::uuid)
  AND o.placed_at >= @placed_from::timestamptz
  AND o.placed_at < @placed_to::timestamptz
  AND (@keyword_pattern::text = ''
    OR o.order_no ILIKE @keyword_pattern::text
    OR (@match_recipient::boolean AND o.recipient_hidden_at IS NULL AND o.receiver_name ILIKE @keyword_pattern::text)
    OR EXISTS (SELECT 1 FROM ordering.order_items i WHERE i.order_id = o.id AND (i.product_title ILIKE @keyword_pattern::text OR i.sku_name ILIKE @keyword_pattern::text)))
  AND (o.placed_at, o.id) < (@after_placed_at::timestamptz, @after_id::uuid)
ORDER BY o.placed_at DESC, o.id DESC
LIMIT @page_limit::int;

-- name: SearchOrderPage :many
SELECT sqlc.embed(o)
FROM ordering.orders o
WHERE (@order_no::text = '' OR o.order_no = @order_no::text)
  AND (sqlc.narg(buyer_id)::uuid IS NULL OR o.buyer_id = sqlc.narg(buyer_id)::uuid)
  AND (sqlc.narg(store_id)::uuid IS NULL OR o.store_id = sqlc.narg(store_id)::uuid)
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
SELECT order_id, carrier_code, carrier_name, tracking_no, shipped_at
FROM ordering.shipments
WHERE order_id = ANY (@order_ids::uuid[])
ORDER BY order_id ASC, shipped_at ASC, id ASC;

-- name: GetOrderCancellation :one
SELECT role, reason_code, remark, created_at
FROM ordering.cancellations
WHERE order_id = @order_id;

-- name: ListOrderReturnRequests :many
SELECT order_id, id, status, reason_code, description, requested_at, respond_due_at, responded_at, reject_reason, ship_back_due_at,
    return_carrier_code, return_tracking_no, shipped_back_at, confirm_due_at, received_at, refund_amount, short_refund_reason, closed_at,
    return_receiver_name, return_receiver_phone, return_region_code, return_postal_code, return_administrative_area, return_locality,
    return_address_line1, return_address_line2, return_shipping_payer, return_carrier_name, confirm_extended_at, received_by,
    (refund_revoked_at IS NOT NULL)::boolean AS refund_revoked
FROM ordering.return_requests
WHERE order_id = ANY (@order_ids::uuid[])
ORDER BY order_id ASC, requested_at ASC, id ASC;

-- name: ListOrderNotReceivedReports :many
SELECT order_id, id, status, reason_code, description, reported_at, respond_due_at, responded_at, reject_reason, closed_at, refund_amount,
    (refund_revoked_at IS NOT NULL)::boolean AS refund_revoked
FROM ordering.not_received_reports
WHERE order_id = ANY (@order_ids::uuid[])
ORDER BY order_id ASC, reported_at ASC, id ASC;

-- name: CountBuyerOrderStatuses :many
SELECT status, COUNT(*) AS total
FROM ordering.orders
WHERE buyer_id = @buyer_id
GROUP BY status;

-- name: ListOrderSellerRefunds :many
SELECT order_id, id, amount, reason, created_at
FROM ordering.seller_refunds
WHERE order_id = ANY (@order_ids::uuid[])
ORDER BY order_id ASC, created_at ASC, id ASC;

-- name: ListOrderAfterSaleEvidence :many
SELECT COALESCE(e.return_request_id, e.not_received_report_id)::uuid AS after_sale_id, e.id, e.asset_id, e.role
FROM ordering.after_sale_evidence e
LEFT JOIN ordering.return_requests r ON r.id = e.return_request_id
LEFT JOIN ordering.not_received_reports n ON n.id = e.not_received_report_id
WHERE COALESCE(r.order_id, n.order_id) = ANY (@order_ids::uuid[])
ORDER BY e.id ASC;

-- name: GetAfterSaleEvidenceOwner :one
SELECT e.asset_id, o.id AS order_id, o.buyer_id, o.store_id
FROM ordering.after_sale_evidence e
LEFT JOIN ordering.return_requests r ON r.id = e.return_request_id
LEFT JOIN ordering.not_received_reports n ON n.id = e.not_received_report_id
JOIN ordering.orders o ON o.id = COALESCE(r.order_id, n.order_id)
WHERE e.id = @id;

-- name: GetAfterSaleOrder :one
SELECT o.order_no, o.id AS order_id, o.buyer_id, o.store_id
FROM ordering.orders o
WHERE o.id = (SELECT r.order_id FROM ordering.return_requests r WHERE r.id = @id::uuid
    UNION ALL SELECT n.order_id FROM ordering.not_received_reports n WHERE n.id = @id::uuid);

-- name: ListBuyerAfterSalePage :many
SELECT a.id::uuid AS id, a.order_id, a.created_at
FROM ordering.after_sale_cases a
JOIN ordering.orders o ON o.id = a.order_id
WHERE o.buyer_id = @buyer_id AND (NOT @open_only::boolean OR a.is_open)
  AND (a.created_at, a.id) < (@after_created_at::timestamptz, @after_id::uuid)
ORDER BY a.created_at DESC, a.id DESC
LIMIT @page_limit::int;

-- name: ListStoreAfterSalePage :many
SELECT a.id::uuid AS id, a.order_id, a.created_at
FROM ordering.after_sale_cases a
JOIN ordering.orders o ON o.id = a.order_id
WHERE o.store_id = @store_id AND (NOT @open_only::boolean OR a.is_open)
  AND (a.created_at, a.id) < (@after_created_at::timestamptz, @after_id::uuid)
ORDER BY a.created_at DESC, a.id DESC
LIMIT @page_limit::int;

-- name: ListOrdersByIDs :many
SELECT sqlc.embed(o)
FROM ordering.orders o
WHERE o.id = ANY (@order_ids::uuid[]);

-- name: ReportableOrder :one
SELECT o.id
FROM ordering.orders o
WHERE o.buyer_id = @buyer_id AND o.store_id = @store_id AND o.order_no = @order_no
  AND (sqlc.narg(product_id)::uuid IS NULL
    OR EXISTS (SELECT 1 FROM ordering.order_items i WHERE i.order_id = o.id AND i.product_id = sqlc.narg(product_id)::uuid));
