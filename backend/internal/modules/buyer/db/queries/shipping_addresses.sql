-- name: Addresses :many
SELECT *
FROM buyer.shipping_addresses
WHERE buyer_id = @buyer_id
  AND (NOT @has_cursor::boolean OR
       (is_default, updated_at, address_id) < (@cursor_default::boolean, @cursor_time::timestamptz, @cursor_id::uuid))
ORDER BY is_default DESC, updated_at DESC, address_id DESC
LIMIT @page_limit;

-- name: AllAddresses :many
SELECT * FROM buyer.shipping_addresses WHERE buyer_id = $1
ORDER BY is_default DESC, updated_at DESC, address_id DESC;

-- name: Address :one
SELECT *
FROM buyer.shipping_addresses
WHERE buyer_id = $1 AND address_id = $2;

-- name: ClearDefault :exec
UPDATE buyer.shipping_addresses
SET is_default = false
  , version = version + 1
  , updated_at = $3
WHERE buyer_id = $1 AND is_default AND address_id <> $2;

-- name: AddAddress :one
INSERT INTO buyer.shipping_addresses (address_id, buyer_id, receiver_name, receiver_phone, region_code, postal_code, administrative_area, locality, address_line1, address_line2, is_default, created_at, updated_at)
VALUES (@address_id, @buyer_id, @receiver_name, @receiver_phone, @region_code, @postal_code, @administrative_area, @locality, @address_line1, @address_line2, @is_default, @now, @now)
RETURNING *;

-- name: UpdateAddress :one
UPDATE buyer.shipping_addresses
SET receiver_name = $3,
    receiver_phone = $4,
    region_code = $5,
    postal_code = $6,
    administrative_area = $7,
    locality = $8,
    address_line1 = $9,
    address_line2 = $10,
    is_default = $11,
    updated_at = $12,
    version = version + 1
WHERE buyer_id = $1 AND address_id = $2 AND version = $13
RETURNING *;

-- name: DeleteAddress :one
DELETE
FROM buyer.shipping_addresses
WHERE buyer_id = $1 AND address_id = $2 AND (NOT @check_version::boolean OR version = @expected_version::bigint)
RETURNING address_id;

-- name: PromoteDefault :exec
UPDATE buyer.shipping_addresses
SET is_default = true
  , version = version + 1
  , updated_at = $2
WHERE address_id = (SELECT a.address_id
FROM buyer.shipping_addresses a
WHERE a.buyer_id = $1
ORDER BY a.updated_at DESC, a.address_id DESC
LIMIT 1) AND NOT EXISTS (SELECT 1
FROM buyer.shipping_addresses d
WHERE d.buyer_id = $1 AND d.is_default);

-- name: DeleteAddresses :exec
DELETE
FROM buyer.shipping_addresses
WHERE buyer_id = $1;
