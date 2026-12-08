-- name: LockBuyerCart :exec
SELECT pg_advisory_xact_lock(hashtextextended('cart.lines:' || @buyer_id::bigint, 0));

-- name: ListLines :many
SELECT sku_id, quantity, created_at
FROM cart.cart_lines
WHERE buyer_id = @buyer_id
ORDER BY created_at, sku_id;

-- name: ListSelectedLines :many
SELECT sku_id, quantity, created_at
FROM cart.cart_lines
WHERE buyer_id = @buyer_id AND sku_id = ANY(@sku_ids::uuid[])
ORDER BY created_at, sku_id;

-- name: CountLines :one
SELECT count(*)::integer FROM cart.cart_lines WHERE buyer_id = @buyer_id;

-- name: LineQuantity :one
SELECT quantity FROM cart.cart_lines WHERE buyer_id = @buyer_id AND sku_id = @sku_id;

-- name: UpsertLine :exec
INSERT INTO cart.cart_lines (buyer_id, sku_id, quantity, created_at, updated_at)
VALUES (@buyer_id, @sku_id, @quantity, @now, @now)
ON CONFLICT (buyer_id, sku_id) DO UPDATE SET quantity = EXCLUDED.quantity, updated_at = EXCLUDED.updated_at;

-- name: UpdateLineQuantity :execrows
UPDATE cart.cart_lines SET quantity = @quantity, updated_at = @now
WHERE buyer_id = @buyer_id AND sku_id = @sku_id;

-- name: DeleteLines :execrows
DELETE FROM cart.cart_lines WHERE buyer_id = @buyer_id AND sku_id = ANY(@sku_ids::uuid[]);

-- name: DeleteBuyerLines :execrows
DELETE FROM cart.cart_lines WHERE buyer_id = @buyer_id;
