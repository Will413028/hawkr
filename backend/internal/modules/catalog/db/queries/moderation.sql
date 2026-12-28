-- name: LockProductsForTakedown :many
SELECT p.id FROM catalog.products p
WHERE p.id = ANY(sqlc.arg(ids)::uuid[])
ORDER BY p.id
FOR NO KEY UPDATE;

-- name: InsertContentTakedowns :exec
INSERT INTO catalog.content_takedowns (measure_id, product_id)
SELECT sqlc.arg(measure_id)::uuid, p.id FROM catalog.products p
WHERE p.id = ANY(sqlc.arg(ids)::uuid[])
ORDER BY p.id;

-- name: DeleteContentTakedowns :exec
DELETE FROM catalog.content_takedowns WHERE measure_id = sqlc.arg(measure_id);

-- name: HasContentTakedown :one
SELECT EXISTS (SELECT 1 FROM catalog.content_takedowns WHERE product_id = sqlc.arg(product_id));

-- name: InsertMatchHold :exec
INSERT INTO catalog.match_holds (product_id, created_at)
VALUES (sqlc.arg(product_id), sqlc.arg(created_at))
ON CONFLICT (product_id) DO NOTHING;

-- name: DeleteMatchHold :exec
DELETE FROM catalog.match_holds WHERE product_id = sqlc.arg(product_id);

-- name: DeleteStoreMatchHolds :exec
DELETE FROM catalog.match_holds WHERE product_id IN (
    SELECT h.product_id FROM catalog.match_holds h JOIN catalog.products p ON p.id = h.product_id
    WHERE p.store_id = sqlc.arg(store_id) ORDER BY h.product_id FOR UPDATE OF h);

-- name: ListScreenableProducts :many
SELECT p.id
FROM catalog.products p
WHERE p.store_id = ANY(sqlc.arg(store_ids)::bigint[])
  AND p.id > sqlc.arg(after_id)::uuid
  AND p.status <> 'DRAFT'
  AND p.deleted_at IS NULL
  AND EXISTS (SELECT 1 FROM catalog.product_images i WHERE i.product_id = p.id)
ORDER BY p.id
LIMIT sqlc.arg(page_size)::int;
