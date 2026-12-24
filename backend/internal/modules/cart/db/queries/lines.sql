-- name: OpenCart :exec
INSERT INTO cart.carts (buyer_id, created_at, updated_at)
VALUES (@buyer_id, @now, @now)
ON CONFLICT (buyer_id) DO UPDATE SET updated_at = GREATEST(cart.carts.updated_at, EXCLUDED.updated_at);

-- name: LockCart :many
SELECT buyer_id FROM cart.carts WHERE buyer_id = @buyer_id FOR UPDATE;

-- name: TouchCart :exec
UPDATE cart.carts SET updated_at = GREATEST(updated_at, @now) WHERE buyer_id = @buyer_id;

-- name: ListLines :many
SELECT sku_id, quantity, created_at
FROM cart.cart_lines
WHERE buyer_id = @buyer_id
ORDER BY created_at, sku_id;

-- name: CountLines :one
SELECT count(*)::integer FROM cart.cart_lines WHERE buyer_id = @buyer_id;

-- name: LineQuantity :one
SELECT quantity FROM cart.cart_lines WHERE buyer_id = @buyer_id AND sku_id = @sku_id;

-- name: UpsertLine :exec
INSERT INTO cart.cart_lines (buyer_id, sku_id, quantity, created_at)
VALUES (@buyer_id, @sku_id, @quantity, @now)
ON CONFLICT (buyer_id, sku_id) DO UPDATE SET quantity = EXCLUDED.quantity;

-- name: UpdateLineQuantity :execrows
UPDATE cart.cart_lines SET quantity = @quantity
WHERE buyer_id = @buyer_id AND sku_id = @sku_id;

-- name: DeleteLines :execrows
DELETE FROM cart.cart_lines WHERE buyer_id = @buyer_id AND sku_id = ANY(@sku_ids::uuid[]);

-- name: DeletePurchasedLines :execrows
DELETE FROM cart.cart_lines AS c
USING (SELECT unnest(@sku_ids::uuid[]) AS sku_id, unnest(@quantities::integer[]) AS quantity) AS p
WHERE c.buyer_id = @buyer_id AND c.sku_id = p.sku_id AND c.quantity <= p.quantity;

-- name: DecrementPurchasedLines :execrows
UPDATE cart.cart_lines AS c
SET quantity = c.quantity - p.quantity
FROM (SELECT unnest(@sku_ids::uuid[]) AS sku_id, unnest(@quantities::integer[]) AS quantity) AS p
WHERE c.buyer_id = @buyer_id AND c.sku_id = p.sku_id AND c.quantity > p.quantity;

-- name: ListExpiredCarts :many
SELECT buyer_id, updated_at FROM cart.carts
WHERE updated_at < @cutoff
  AND (updated_at, buyer_id) > (@after_updated_at::timestamptz, @after_buyer_id::bigint)
ORDER BY updated_at, buyer_id
LIMIT @max_rows
FOR UPDATE SKIP LOCKED;

-- name: DeleteCarts :execrows
DELETE FROM cart.carts WHERE buyer_id = ANY(@buyer_ids::bigint[]);

-- name: ListErasableBuyersWithCarts :many
SELECT buyer_id FROM cart.carts
WHERE buyer_id > @after_buyer_id::bigint
  AND buyer_id IN (SELECT buyer_id FROM buyer.pub_erasable_buyers())
ORDER BY buyer_id
LIMIT @max_rows;

-- name: ListShippingSelections :many
SELECT store_id, option_id
FROM cart.cart_shipping_selections
WHERE buyer_id = @buyer_id;

-- name: UpsertShippingSelection :exec
INSERT INTO cart.cart_shipping_selections (buyer_id, store_id, option_id, updated_at)
VALUES (@buyer_id, @store_id, sqlc.narg(option_id), @now)
ON CONFLICT (buyer_id, store_id) DO UPDATE SET option_id = EXCLUDED.option_id, updated_at = EXCLUDED.updated_at;
