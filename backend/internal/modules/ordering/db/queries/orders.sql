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
