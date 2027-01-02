-- name: GetCheckoutByKey :one
SELECT id, buyer_id, idempotency_key, request_hash, created_at
FROM ordering.checkouts
WHERE buyer_id = @buyer_id AND idempotency_key = @idempotency_key;

-- name: InsertCheckout :execrows
INSERT INTO ordering.checkouts (id, buyer_id, idempotency_key, request_hash, created_at)
VALUES (@id, @buyer_id, @idempotency_key, @request_hash, @created_at)
ON CONFLICT (buyer_id, idempotency_key) DO NOTHING;

-- name: ListOrdersByCheckoutID :many
SELECT id, order_no, store_id, status, currency, items_subtotal, shipping_fee, discount_amount, payable_amount, payment_due_at, placed_at
FROM ordering.orders
WHERE checkout_id = @checkout_id
ORDER BY store_id ASC, id ASC;

-- name: InsertOrder :exec
INSERT INTO ordering.orders (
    id, source_kind, checkout_id, quote_acceptance_id, order_no, buyer_id, store_id,
    status, currency, items_subtotal, shipping_fee, discount_amount, payable_amount, voucher_id,
    receiver_name, receiver_phone, region_code, postal_code, administrative_area, locality, address_line1, address_line2, buyer_note,
    shipping_option_handle, shipping_option_name, shipping_option_combined, handling_days,
    placed_at, payment_due_at, paid_at, handling_due_at
) VALUES (
    @id, @source_kind, @checkout_id, @quote_acceptance_id, @order_no, @buyer_id, @store_id,
    @status, @currency, @items_subtotal, @shipping_fee, @discount_amount, @payable_amount, @voucher_id,
    @receiver_name::text, @receiver_phone::text, @region_code, @postal_code::text, @administrative_area, @locality, @address_line1::text, @address_line2, @buyer_note,
    @shipping_option_handle, @shipping_option_name, @shipping_option_combined, @handling_days,
    @placed_at, @payment_due_at, @paid_at, @handling_due_at
);

-- name: InsertOrderShippingProfile :exec
INSERT INTO ordering.order_shipping_profiles (
    id, order_id, profile_id, profile_version, zone_name, is_rest_of_world,
    option_id, option_name, rate_kind, fee, free_shipping_applied,
    handling_days, transit_days_min, transit_days_max
) VALUES (
    @id, @order_id, @profile_id, @profile_version, @zone_name, @is_rest_of_world,
    @option_id, @option_name, @rate_kind, @fee, @free_shipping_applied,
    @handling_days, @transit_days_min, @transit_days_max
);

-- name: InsertOrderItem :exec
INSERT INTO ordering.order_items (
    id, order_id, sku_id, product_id, product_title, sku_name, unit_price, quantity, unit, line_total
) VALUES (
    @id, @order_id, @sku_id, @product_id, @product_title, @sku_name, @unit_price, @quantity, @unit, @line_total
);

-- name: ListOrdersForPayment :many
SELECT
    o.order_no,
    o.buyer_id,
    o.store_id,
    o.status,
    o.currency,
    o.payable_amount,
    o.payment_due_at,
    COALESCE((
        SELECT oi.product_title
        FROM ordering.order_items oi
        WHERE oi.order_id = o.id
        ORDER BY oi.id ASC
        LIMIT 1
    ), '')::text AS first_product_title
FROM ordering.orders o
WHERE o.order_no = ANY(@order_nos::text[]);

-- name: GetOrderForUpdateByOrderNo :one
SELECT id, order_no, checkout_id, buyer_id, store_id, status, currency, payable_amount, handling_days
FROM ordering.orders
WHERE order_no = @order_no
FOR UPDATE;

-- name: MarkOrderPaid :execrows
UPDATE ordering.orders
SET status = 'PAID', paid_at = @paid_at, handling_due_at = @handling_due_at
WHERE id = @id AND status = 'PENDING_PAYMENT';

-- name: ListExpiredPendingOrders :many
SELECT id, checkout_id, store_id, payment_due_at
FROM ordering.orders
WHERE status = 'PENDING_PAYMENT' AND payment_due_at <= @now
  AND (payment_due_at, id) > (@after_payment_due_at::timestamptz, @after_id::uuid)
ORDER BY payment_due_at ASC, id ASC
LIMIT @batch_size;

-- name: ListPendingOrdersByStoreID :many
SELECT id, checkout_id, store_id
FROM ordering.orders
WHERE store_id = @store_id AND status = 'PENDING_PAYMENT' AND id > @after_id
ORDER BY id ASC
LIMIT @batch_size;

-- name: ListPendingOrdersByCheckoutID :many
SELECT id, order_no, checkout_id, source_kind, buyer_id, store_id, status, voucher_id, payment_due_at
FROM ordering.orders
WHERE checkout_id = @checkout_id AND status = 'PENDING_PAYMENT'
ORDER BY store_id ASC, id ASC;

-- name: GetPendingOrderByID :one
SELECT id, order_no, checkout_id, source_kind, buyer_id, store_id, status, voucher_id, payment_due_at
FROM ordering.orders
WHERE id = @id AND status = 'PENDING_PAYMENT';

-- name: ListCatalogItemsByOrderIDs :many
SELECT order_id, sku_id, quantity
FROM ordering.order_items
WHERE order_id = ANY(@order_ids::uuid[]) AND sku_id IS NOT NULL
ORDER BY order_id ASC, id ASC;

-- name: CancelPendingOrdersByIDs :many
WITH locked AS (
    SELECT id
    FROM ordering.orders
    WHERE id = ANY(@ids::uuid[]) AND status = 'PENDING_PAYMENT'
    ORDER BY order_no ASC
    FOR UPDATE
)
UPDATE ordering.orders o
SET status = 'CANCELLED', cancelled_at = @cancelled_at
FROM locked
WHERE o.id = locked.id
RETURNING o.id, o.order_no, o.checkout_id, o.buyer_id, o.store_id;

-- name: InsertCancellation :exec
INSERT INTO ordering.cancellations (id, order_id, role, reason_code, remark, created_at, refund_accepted_at)
VALUES (@id, @order_id, @role, @reason_code, @remark, @created_at,
    (SELECT CASE WHEN o.payable_amount <= 0 THEN sqlc.arg(created_at)::timestamptz END FROM ordering.orders o WHERE o.id = @order_id))
ON CONFLICT (order_id) DO NOTHING;

-- name: LockOrderForFulfillmentByOrderNo :one
SELECT id, order_no, checkout_id, source_kind, buyer_id, store_id, status, currency, payable_amount, voucher_id,
       handling_due_at, shipped_at, receipt_confirmed_at, completion_due_at
FROM ordering.orders
WHERE order_no = @order_no
FOR UPDATE;

-- name: LockOrderForFulfillmentByID :one
SELECT id, order_no, checkout_id, source_kind, buyer_id, store_id, status, currency, payable_amount, voucher_id,
       handling_due_at, shipped_at, receipt_confirmed_at, completion_due_at
FROM ordering.orders
WHERE id = @id
FOR UPDATE;

-- name: GetOrderForFulfillmentByOrderNo :one
SELECT id, order_no, checkout_id, source_kind, buyer_id, store_id, status, currency, payable_amount, voucher_id,
       handling_due_at, shipped_at, receipt_confirmed_at, completion_due_at
FROM ordering.orders
WHERE order_no = @order_no;

-- name: ListBuyerCancelledPendingOrderNos :many
SELECT o.order_no
FROM ordering.orders o
JOIN ordering.cancellations c ON c.order_id = o.id
WHERE o.checkout_id = @checkout_id AND o.paid_at IS NULL AND c.role = 'BUYER'
ORDER BY o.order_no ASC;

-- name: ListCancellationIDsByOrderIDs :many
SELECT id, order_id
FROM ordering.cancellations
WHERE order_id = ANY(@order_ids::uuid[])
ORDER BY order_id ASC;

-- name: GetOrderForFulfillmentByID :one
SELECT id, order_no, checkout_id, source_kind, buyer_id, store_id, status, currency, payable_amount, voucher_id,
       handling_due_at, shipped_at, receipt_confirmed_at, completion_due_at
FROM ordering.orders
WHERE id = @id;

-- name: MaxTransitDaysByOrderID :one
SELECT COALESCE(MAX(transit_days_max), 0)::int AS transit_days_max
FROM ordering.order_shipping_profiles
WHERE order_id = @order_id;

-- name: InsertShipment :exec
INSERT INTO ordering.shipments (id, order_id, carrier_code, carrier_name, tracking_no, shipped_at)
VALUES (@id, @order_id, @carrier_code, @carrier_name, @tracking_no, @shipped_at);

-- name: MarkOrderShipped :execrows
UPDATE ordering.orders
SET status = 'SHIPPED', shipped_at = @shipped_at, completion_due_at = @completion_due_at
WHERE id = @id AND status = 'PAID';

-- name: MarkReceiptConfirmed :execrows
UPDATE ordering.orders
SET receipt_confirmed_at = @receipt_confirmed_at, completion_due_at = @completion_due_at
WHERE id = @id AND status = 'SHIPPED' AND receipt_confirmed_at IS NULL;

-- name: ListOverdueUnshippedOrderIDs :many
SELECT id
FROM ordering.orders
WHERE status = 'PAID' AND handling_due_at IS NOT NULL AND handling_due_at <= @now AND id > @after_id
ORDER BY id ASC
LIMIT @batch_size;

-- name: ListPaidStoreOrderIDs :many
SELECT id
FROM ordering.orders
WHERE store_id = @store_id AND status = 'PAID' AND id > @after_id
ORDER BY id ASC
LIMIT @batch_size;

-- name: CancelPaidOrder :execrows
UPDATE ordering.orders
SET status = 'CANCELLED', cancelled_at = @cancelled_at
WHERE id = @id AND status = 'PAID'
  AND (sqlc.narg('overdue_at')::timestamptz IS NULL OR (handling_due_at IS NOT NULL AND handling_due_at <= sqlc.narg('overdue_at')::timestamptz));

-- name: ListCompletionDueOrderIDs :many
SELECT o.id
FROM ordering.orders o
WHERE o.status = 'SHIPPED' AND o.completion_due_at IS NOT NULL AND o.completion_due_at <= @now AND o.id > @after_id
  AND NOT EXISTS (SELECT 1 FROM ordering.return_requests r WHERE r.order_id = o.id AND r.status IN ('REQUESTED', 'APPROVED', 'SHIPPED_BACK'))
  AND NOT EXISTS (SELECT 1 FROM ordering.not_received_reports n WHERE n.order_id = o.id AND n.status = 'REPORTED')
ORDER BY o.id ASC
LIMIT @batch_size;

-- name: ListTransferResubmitCandidates :many
SELECT o.id, o.order_no, r.fully_refunded
FROM ordering.orders o
JOIN ordering.order_refunds r ON r.id = o.id
WHERE o.status = 'COMPLETED' AND o.payable_amount > 0 AND o.transfer_accepted_at IS NULL
  AND o.completed_at <= @completed_until AND o.id < @before_id
ORDER BY o.id DESC
LIMIT @batch_size;

-- name: LockOrdersForTransferMark :many
SELECT id
FROM ordering.orders
WHERE id = ANY(sqlc.arg(order_ids)::uuid[])
ORDER BY id
FOR NO KEY UPDATE;

-- name: MarkFullyRefundedTransfers :exec
UPDATE ordering.orders o
SET transfer_accepted_at = sqlc.arg(accepted_at)::timestamptz
WHERE o.id = ANY(sqlc.arg(order_ids)::uuid[]) AND o.transfer_accepted_at IS NULL
  AND EXISTS (SELECT 1 FROM ordering.order_refunds r WHERE r.id = o.id AND r.fully_refunded);

-- name: MarkTransfersAccepted :exec
UPDATE ordering.orders
SET transfer_accepted_at = sqlc.arg(accepted_at)::timestamptz
WHERE order_no = ANY(sqlc.arg(order_nos)::text[]) AND transfer_accepted_at IS NULL;

-- name: ReopenTransfer :exec
UPDATE ordering.orders
SET transfer_accepted_at = NULL
WHERE order_no = @order_no;

-- name: UnacceptedTransfers :one
SELECT COUNT(*)::bigint AS total, COALESCE(MIN(completed_at), sqlc.arg(committed_until)::timestamptz)::timestamptz AS oldest
FROM ordering.orders
WHERE status = 'COMPLETED' AND payable_amount > 0 AND transfer_accepted_at IS NULL AND completed_at <= sqlc.arg(committed_until)::timestamptz;

-- name: ListPaymentCommandCandidates :many
SELECT o.id, o.order_no, o.status, o.currency, o.payable_amount, o.paid_at, o.cancelled_at
FROM ordering.orders o
WHERE o.id IN (
    (SELECT c.order_id FROM ordering.cancellations c
     WHERE c.refund_accepted_at IS NULL AND c.created_at <= sqlc.arg(committed_until)::timestamptz AND c.order_id < sqlc.arg(before_id)::uuid
     ORDER BY c.order_id DESC LIMIT sqlc.arg(batch_size)::int)
    UNION
    (SELECT r.order_id FROM ordering.return_requests r
     WHERE r.status = 'RECEIVED' AND r.refund_revoked_at IS NULL AND r.refund_amount > 0 AND r.refund_accepted_at IS NULL AND r.received_at <= sqlc.arg(committed_until)::timestamptz AND r.order_id < sqlc.arg(before_id)::uuid
     ORDER BY r.order_id DESC LIMIT sqlc.arg(batch_size)::int)
    UNION
    (SELECT n.order_id FROM ordering.not_received_reports n
     WHERE n.status = 'APPROVED' AND n.refund_revoked_at IS NULL AND n.refund_amount > 0 AND n.refund_accepted_at IS NULL AND n.closed_at <= sqlc.arg(committed_until)::timestamptz AND n.order_id < sqlc.arg(before_id)::uuid
     ORDER BY n.order_id DESC LIMIT sqlc.arg(batch_size)::int)
    UNION
    (SELECT DISTINCT s.order_id FROM ordering.seller_refunds s
     WHERE s.refund_revoked_at IS NULL AND s.refund_accepted_at IS NULL AND s.created_at <= sqlc.arg(committed_until)::timestamptz AND s.order_id < sqlc.arg(before_id)::uuid
     ORDER BY s.order_id DESC LIMIT sqlc.arg(batch_size)::int)
)
ORDER BY o.id DESC
LIMIT sqlc.arg(batch_size)::int;

-- name: ListUnacceptedRefundSources :many
SELECT c.id::uuid AS id FROM ordering.cancellations c
WHERE c.order_id = ANY(sqlc.arg(order_ids)::uuid[]) AND c.refund_accepted_at IS NULL
UNION ALL
SELECT r.id FROM ordering.return_requests r
WHERE r.order_id = ANY(sqlc.arg(order_ids)::uuid[]) AND r.status = 'RECEIVED' AND r.refund_revoked_at IS NULL AND r.refund_amount > 0 AND r.refund_accepted_at IS NULL
UNION ALL
SELECT n.id FROM ordering.not_received_reports n
WHERE n.order_id = ANY(sqlc.arg(order_ids)::uuid[]) AND n.status = 'APPROVED' AND n.refund_revoked_at IS NULL AND n.refund_amount > 0 AND n.refund_accepted_at IS NULL
UNION ALL
SELECT s.id FROM ordering.seller_refunds s
WHERE s.order_id = ANY(sqlc.arg(order_ids)::uuid[]) AND s.refund_revoked_at IS NULL AND s.refund_accepted_at IS NULL;

-- name: MarkRefundAccepted :exec
WITH cancellation AS (
    UPDATE ordering.cancellations c
    SET refund_accepted_at = sqlc.arg(accepted_at)::timestamptz
    WHERE c.refund_accepted_at IS NULL AND (
        (sqlc.arg(kind)::text = 'cancel' AND c.id = sqlc.arg(id)::uuid)
        OR (sqlc.arg(kind)::text = 'late_pay' AND c.order_id = (SELECT o.id FROM ordering.orders o WHERE o.order_no = sqlc.arg(order_no)::text AND o.paid_at IS NULL))
    )
), returned AS (
    UPDATE ordering.return_requests r
    SET refund_accepted_at = sqlc.arg(accepted_at)::timestamptz
    WHERE sqlc.arg(kind)::text = 'return' AND r.id = sqlc.arg(id)::uuid AND r.refund_accepted_at IS NULL
), not_received AS (
    UPDATE ordering.not_received_reports n
    SET refund_accepted_at = sqlc.arg(accepted_at)::timestamptz
    WHERE sqlc.arg(kind)::text = 'notreceived' AND n.id = sqlc.arg(id)::uuid AND n.refund_accepted_at IS NULL
)
UPDATE ordering.seller_refunds s
SET refund_accepted_at = sqlc.arg(accepted_at)::timestamptz
WHERE sqlc.arg(kind)::text = 'sellerrefund' AND s.id = sqlc.arg(id)::uuid AND s.refund_accepted_at IS NULL;

-- name: MarkCancellationClosed :exec
UPDATE ordering.cancellations
SET refund_accepted_at = sqlc.arg(accepted_at)::timestamptz
WHERE order_id = @order_id AND refund_accepted_at IS NULL;

-- name: ReopenCancellationRefund :exec
UPDATE ordering.cancellations
SET refund_accepted_at = NULL
WHERE order_id = @order_id;

-- name: UnacceptedRefunds :one
SELECT COUNT(*)::bigint AS total, COALESCE(MIN(x.committed_at), sqlc.arg(committed_until)::timestamptz)::timestamptz AS oldest
FROM (
    SELECT c.created_at AS committed_at FROM ordering.cancellations c
    WHERE c.refund_accepted_at IS NULL AND c.created_at <= sqlc.arg(committed_until)::timestamptz
    UNION ALL
    SELECT r.received_at FROM ordering.return_requests r
    WHERE r.status = 'RECEIVED' AND r.refund_revoked_at IS NULL AND r.refund_amount > 0 AND r.refund_accepted_at IS NULL AND r.received_at <= sqlc.arg(committed_until)::timestamptz
    UNION ALL
    SELECT n.closed_at FROM ordering.not_received_reports n
    WHERE n.status = 'APPROVED' AND n.refund_revoked_at IS NULL AND n.refund_amount > 0 AND n.refund_accepted_at IS NULL AND n.closed_at <= sqlc.arg(committed_until)::timestamptz
    UNION ALL
    SELECT s.created_at FROM ordering.seller_refunds s
    WHERE s.refund_revoked_at IS NULL AND s.refund_accepted_at IS NULL AND s.created_at <= sqlc.arg(committed_until)::timestamptz
) x;

-- name: HasOpenAfterSale :one
SELECT EXISTS (SELECT 1 FROM ordering.return_requests r WHERE r.order_id = @order_id AND r.status IN ('REQUESTED', 'APPROVED', 'SHIPPED_BACK'))
    OR EXISTS (SELECT 1 FROM ordering.not_received_reports n WHERE n.order_id = @order_id AND n.status = 'REPORTED');

-- name: IsOrderFullyRefunded :one
SELECT EXISTS (SELECT 1 FROM ordering.order_refunds o WHERE o.id = @order_id AND o.fully_refunded);

-- name: ListSalesItemsByOrderID :many
SELECT product_id, SUM(quantity)::numeric AS quantity
FROM ordering.order_items
WHERE order_id = @order_id AND product_id IS NOT NULL
GROUP BY product_id
ORDER BY product_id ASC;

-- name: MarkOrderCompleted :execrows
UPDATE ordering.orders
SET status = 'COMPLETED', completed_at = @completed_at
WHERE id = @id AND status = 'SHIPPED';

-- name: LockCheckout :one
SELECT id, buyer_id
FROM ordering.checkouts
WHERE id = @id
FOR UPDATE;

-- name: ListLiveCheckoutOrders :many
SELECT id, order_no, status, currency, payable_amount
FROM ordering.orders
WHERE checkout_id = @checkout_id AND status <> 'CANCELLED'
ORDER BY order_no ASC;

-- name: ListHandlingWarningCandidates :many
SELECT id, order_no, store_id, paid_at, handling_days, handling_due_at
FROM ordering.orders
WHERE status = 'PAID' AND handling_warned_at IS NULL AND handling_due_at IS NOT NULL AND paid_at IS NOT NULL
  AND handling_due_at > @now AND id > @after_id
ORDER BY id ASC
LIMIT @batch_size;

-- name: MarkHandlingWarned :execrows
UPDATE ordering.orders
SET handling_warned_at = @warned_at
WHERE id = @id AND status = 'PAID' AND handling_warned_at IS NULL AND handling_due_at IS NOT NULL AND handling_due_at > @warned_at;
