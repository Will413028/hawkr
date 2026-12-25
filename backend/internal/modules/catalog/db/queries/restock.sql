
-- name: GetSkuRestockState :one
SELECT s.product_id, p.store_id, p.title, s.stock_qty,
       COALESCE((SELECT i.object_key FROM catalog.product_images i WHERE i.product_id = p.id AND i.kind = 'GALLERY' ORDER BY i.position LIMIT 1), '')::text AS cover_key,
       (s.deleted_at IS NULL AND s.stock_qty > 0
        AND EXISTS (SELECT 1 FROM catalog.products v WHERE v.id = p.id AND v.status = 'ACTIVE' AND v.deleted_at IS NULL AND v.store_id IN (SELECT e.store_id FROM seller.pub_exposable_stores(sqlc.arg(at)::timestamptz) e) AND NOT EXISTS (SELECT 1 FROM seller.pub_content_takedowns() t WHERE t.content_kind = 'PRODUCT' AND t.content_id = v.id) AND NOT EXISTS (SELECT 1 FROM seller.pub_open_match_reviews() r WHERE r.content_kind = 'PRODUCT' AND r.content_id = v.id)))::boolean AS purchasable
FROM catalog.product_skus s JOIN catalog.products p ON p.id = s.product_id
WHERE s.id = sqlc.arg(id);


-- name: EnqueueRestock :exec
INSERT INTO catalog.restock_queue AS q (sku_id, due_at)
VALUES (sqlc.arg(sku_id), sqlc.arg(due_at))
ON CONFLICT (sku_id) DO UPDATE SET
    seq = q.seq + 1,
    due_at = CASE WHEN q.failed_at IS NOT NULL THEN EXCLUDED.due_at ELSE q.due_at END,
    attempts = CASE WHEN q.failed_at IS NOT NULL THEN 0 ELSE q.attempts END,
    last_error = CASE WHEN q.failed_at IS NOT NULL THEN NULL ELSE q.last_error END,
    failed_at = NULL
WHERE q.claimed_until IS NOT NULL OR q.failed_at IS NOT NULL;

-- name: ClaimRestock :many
WITH picked AS (
    SELECT sku_id FROM catalog.restock_queue
    WHERE failed_at IS NULL AND due_at <= sqlc.arg(now)::timestamptz AND (claimed_until IS NULL OR claimed_until < sqlc.arg(now)::timestamptz)
    ORDER BY due_at, sku_id
    LIMIT sqlc.arg(max_rows)
    FOR UPDATE SKIP LOCKED)
UPDATE catalog.restock_queue AS q SET claimed_until = sqlc.arg(lease_until)::timestamptz, claim_token = sqlc.arg(claim_token)::uuid
FROM picked AS p WHERE q.sku_id = p.sku_id
RETURNING q.sku_id, q.seq, q.attempts;

-- name: StartRestock :execrows
UPDATE catalog.restock_queue SET attempts = attempts + 1
WHERE sku_id = sqlc.arg(sku_id) AND claim_token = sqlc.arg(claim_token)::uuid;

-- name: FinishRestock :execrows
DELETE FROM catalog.restock_queue WHERE sku_id = sqlc.arg(sku_id) AND seq = sqlc.arg(seq) AND claim_token = sqlc.arg(claim_token)::uuid;

-- name: RearmRestock :execrows
UPDATE catalog.restock_queue SET claimed_until = NULL, claim_token = NULL, due_at = sqlc.arg(due_at), attempts = sqlc.arg(attempts)
WHERE sku_id = sqlc.arg(sku_id) AND claim_token = sqlc.arg(claim_token)::uuid;

-- name: FailRestock :execrows
UPDATE catalog.restock_queue SET due_at = sqlc.arg(due_at), claimed_until = NULL, claim_token = NULL, last_error = sqlc.arg(last_error), failed_at = sqlc.narg(failed_at)
WHERE sku_id = sqlc.arg(sku_id) AND seq = sqlc.arg(seq) AND claim_token = sqlc.arg(claim_token)::uuid;

-- name: EnqueueRestockOfProduct :exec
INSERT INTO catalog.restock_queue AS q (sku_id, due_at)
SELECT s.id, sqlc.arg(due_at) FROM catalog.product_skus s
WHERE s.product_id = sqlc.arg(product_id) AND s.deleted_at IS NULL
ORDER BY s.id
ON CONFLICT (sku_id) DO UPDATE SET
    seq = q.seq + 1,
    due_at = CASE WHEN q.failed_at IS NOT NULL THEN EXCLUDED.due_at ELSE q.due_at END,
    attempts = CASE WHEN q.failed_at IS NOT NULL THEN 0 ELSE q.attempts END,
    last_error = CASE WHEN q.failed_at IS NOT NULL THEN NULL ELSE q.last_error END,
    failed_at = NULL
WHERE q.claimed_until IS NOT NULL OR q.failed_at IS NOT NULL;

-- name: LockSkuForSubscription :one
SELECT s.id FROM catalog.product_skus s
WHERE s.id = sqlc.arg(sku_id) AND s.product_id = sqlc.arg(product_id) AND s.deleted_at IS NULL
FOR SHARE;

-- name: ListDeletedSkuIDs :many
SELECT id FROM catalog.product_skus WHERE id = ANY(sqlc.arg(ids)::uuid[]) AND deleted_at IS NOT NULL ORDER BY id;
