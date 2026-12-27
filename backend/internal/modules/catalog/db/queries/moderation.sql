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

-- name: InsertPendingMatchReview :exec
INSERT INTO catalog.pending_match_reviews (product_id, review_id)
VALUES (sqlc.arg(product_id), sqlc.arg(review_id));

-- name: DeletePendingMatchReview :exec
DELETE FROM catalog.pending_match_reviews WHERE review_id = sqlc.arg(review_id);

-- name: DeleteStorePendingReviews :exec
DELETE FROM catalog.pending_match_reviews WHERE product_id IN (
    SELECT r.product_id FROM catalog.pending_match_reviews r JOIN catalog.products p ON p.id = r.product_id
    WHERE p.store_id = sqlc.arg(store_id) ORDER BY r.product_id FOR UPDATE OF r);

-- name: HasPendingMatchReview :one
SELECT EXISTS (SELECT 1 FROM catalog.pending_match_reviews WHERE product_id = sqlc.arg(product_id));
