-- name: SubscribeRestock :exec
INSERT INTO buyer.restock_subscriptions (buyer_id, sku_id, product_id, created_at)
VALUES ($1, $2, $3, $4)
ON CONFLICT (buyer_id, sku_id) DO NOTHING;

-- name: UnsubscribeRestock :exec
DELETE FROM buyer.restock_subscriptions
WHERE buyer_id = $1 AND sku_id = $2;

-- name: CancelRestock :exec
DELETE FROM buyer.restock_subscriptions WHERE buyer_id = $1;

-- name: FanOut :many
WITH targets AS (
    SELECT pending.buyer_id, pending.sku_id FROM buyer.restock_subscriptions AS pending
    WHERE pending.sku_id = @sku_id
      AND EXISTS (SELECT 1 FROM buyer.buyers AS b WHERE b.buyer_id = pending.buyer_id AND b.status <> 'CLOSED')
    ORDER BY pending.buyer_id
    LIMIT @batch_limit
    FOR UPDATE SKIP LOCKED
)
DELETE FROM buyer.restock_subscriptions AS subscriptions
USING targets
WHERE subscriptions.buyer_id = targets.buyer_id AND subscriptions.sku_id = targets.sku_id
RETURNING subscriptions.buyer_id;

-- name: HasRestock :one
SELECT EXISTS (
    SELECT 1 FROM buyer.restock_subscriptions AS s
    JOIN buyer.buyers AS b ON b.buyer_id = s.buyer_id AND b.status <> 'CLOSED'
    WHERE s.sku_id = $1
);

-- name: LockRestockSubscribersOfSKUs :many
SELECT buyer_id FROM buyer.restock_subscriptions
WHERE sku_id = ANY(@sku_ids::uuid[])
ORDER BY buyer_id, sku_id
FOR UPDATE;

-- name: PurgeRestockSKUs :exec
DELETE FROM buyer.restock_subscriptions
WHERE sku_id = ANY(@sku_ids::uuid[]) AND buyer_id = ANY(@buyer_ids::bigint[]);

-- name: ListRestock :many
SELECT r.* FROM buyer.restock_subscriptions AS r
WHERE r.buyer_id = @buyer_id
  AND EXISTS (SELECT 1 FROM buyer.buyers AS b WHERE b.buyer_id = r.buyer_id AND b.status <> 'CLOSED')
  AND (NOT @has_after::boolean OR (r.created_at, r.sku_id) < (@after_time::timestamptz, @after_id::uuid))
ORDER BY r.created_at DESC, r.sku_id DESC
LIMIT @page_limit;

-- name: BatchRestock :many
SELECT DISTINCT product_id FROM buyer.restock_subscriptions
WHERE buyer_id = $1 AND product_id = ANY($2::uuid[]);

-- name: ListRestockSubscribedSKUs :many
SELECT DISTINCT sku_id FROM buyer.restock_subscriptions
WHERE sku_id > sqlc.arg(after_sku_id)
ORDER BY sku_id
LIMIT sqlc.arg(max_rows);
