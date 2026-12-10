-- name: LockBuyerCart :exec
SELECT pg_advisory_xact_lock(hashtextextended('cart.lines:' || @buyer_id::bigint, 0));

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

-- name: DeletePurchasedLines :execrows
DELETE FROM cart.cart_lines AS c
USING (SELECT unnest(@sku_ids::uuid[]) AS sku_id, unnest(@quantities::integer[]) AS quantity) AS p
WHERE c.buyer_id = @buyer_id AND c.sku_id = p.sku_id AND c.quantity <= p.quantity;

-- name: DecrementPurchasedLines :execrows
UPDATE cart.cart_lines AS c
SET quantity = c.quantity - p.quantity, updated_at = @now
FROM (SELECT unnest(@sku_ids::uuid[]) AS sku_id, unnest(@quantities::integer[]) AS quantity) AS p
WHERE c.buyer_id = @buyer_id AND c.sku_id = p.sku_id AND c.quantity > p.quantity;

-- name: TouchBuyerLines :exec
UPDATE cart.cart_lines SET updated_at = @now WHERE buyer_id = @buyer_id;

-- name: ListExpiredBuyers :many
SELECT buyer_id
FROM cart.cart_lines
WHERE buyer_id > @after_buyer_id
GROUP BY buyer_id
HAVING max(updated_at) < @cutoff
ORDER BY buyer_id
LIMIT @max_rows;

-- name: DeleteExpiredBuyerLines :execrows
DELETE FROM cart.cart_lines AS c
WHERE c.buyer_id = sqlc.arg(buyer_id)::bigint
  AND NOT EXISTS (SELECT 1 FROM cart.cart_lines AS r WHERE r.buyer_id = sqlc.arg(buyer_id)::bigint AND r.updated_at >= sqlc.arg(cutoff)::timestamptz);
