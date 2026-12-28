-- name: TakenDownReplyIDs :many
SELECT review_id FROM review.content_takedowns
WHERE review_id = ANY(sqlc.arg(ids)::uuid[]) AND content_kind = 'REVIEW_REPLY';

-- name: ReviewContentsByIDs :many
SELECT id, store_id, COALESCE(content, '')::text AS body FROM review.reviews
WHERE id = ANY(sqlc.arg(ids)::uuid[]);

-- name: LockReviewsForTakedown :many
SELECT id, store_id, buyer_id, product_id FROM review.reviews
WHERE id = ANY(sqlc.arg(ids)::uuid[])
ORDER BY id
FOR NO KEY UPDATE;

-- name: InsertContentTakedowns :exec
INSERT INTO review.content_takedowns (measure_id, review_id, content_kind)
SELECT sqlc.arg(measure_id)::uuid, r.id, sqlc.arg(content_kind)::text FROM review.reviews AS r
WHERE r.id = ANY(sqlc.arg(ids)::uuid[])
ORDER BY r.id;

-- name: DeleteContentTakedowns :exec
DELETE FROM review.content_takedowns WHERE measure_id = sqlc.arg(measure_id);

-- name: ReviewVisible :one
SELECT EXISTS (SELECT 1 FROM review.reviews AS r
               WHERE r.id = sqlc.arg(id)::uuid
                 AND NOT EXISTS (SELECT 1 FROM buyer.pub_inactive_buyers() AS ib WHERE ib.buyer_id = r.buyer_id));
