
-- name: LockReviewsForTakedown :many
SELECT id, store_id FROM review.reviews
WHERE id = ANY(sqlc.arg(ids)::uuid[])
ORDER BY id
FOR NO KEY UPDATE;

-- name: InsertContentTakedowns :exec
INSERT INTO review.content_takedowns (measure_id, review_id)
SELECT sqlc.arg(measure_id)::uuid, r.id FROM review.reviews AS r
WHERE r.id = ANY(sqlc.arg(ids)::uuid[])
ORDER BY r.id;

-- name: DeleteContentTakedowns :exec
DELETE FROM review.content_takedowns WHERE measure_id = sqlc.arg(measure_id);
