-- name: ShippingFeeSettings :one
SELECT store_id, flat_fee, free_shipping_threshold, handling_days, version, created_at, updated_at
FROM seller.shipping_fee_settings
WHERE store_id = $1;

-- name: ShippingFeeConfigured :one
SELECT EXISTS (
    SELECT 1
    FROM seller.shipping_fee_settings
    WHERE store_id = $1
);

-- name: InsertShippingFeeSettings :one
INSERT INTO seller.shipping_fee_settings (store_id, flat_fee, free_shipping_threshold, handling_days, version, created_at, updated_at)
VALUES (@store_id, @flat_fee, @free_shipping_threshold, @handling_days, 1, @now, @now)
RETURNING store_id, flat_fee, free_shipping_threshold, handling_days, version, created_at, updated_at;

-- name: UpdateShippingFeeSettings :one
UPDATE seller.shipping_fee_settings
SET flat_fee = @flat_fee,
    free_shipping_threshold = @free_shipping_threshold,
    handling_days = @handling_days,
    version = version + 1,
    updated_at = @now
WHERE store_id = @store_id AND version = @expected_version
RETURNING store_id, flat_fee, free_shipping_threshold, handling_days, version, created_at, updated_at;
