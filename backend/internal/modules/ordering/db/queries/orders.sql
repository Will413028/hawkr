-- name: OwnsOrder :one
SELECT EXISTS (SELECT 1 FROM ordering.orders WHERE order_no = @order_no);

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
    @receiver_name, @receiver_phone, @region_code, @postal_code, @administrative_area, @locality, @address_line1, @address_line2, @buyer_note,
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

-- name: GetOrderForPayment :one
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
WHERE o.order_no = @order_no;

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
SELECT id, checkout_id, store_id
FROM ordering.orders
WHERE status = 'PENDING_PAYMENT' AND payment_due_at <= @now
ORDER BY payment_due_at ASC, id ASC
LIMIT @batch_size;

-- name: ListPendingOrdersByStoreID :many
SELECT id, checkout_id, store_id
FROM ordering.orders
WHERE store_id = @store_id AND status = 'PENDING_PAYMENT'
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
INSERT INTO ordering.cancellations (id, order_id, role, reason_code, remark, created_at)
VALUES (@id, @order_id, @role, @reason_code, @remark, @created_at)
ON CONFLICT (order_id) DO NOTHING;
