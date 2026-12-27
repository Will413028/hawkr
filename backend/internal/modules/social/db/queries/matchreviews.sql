-- name: InsertPendingMatchReview :exec
INSERT INTO social.pending_match_reviews (post_id, review_id)
VALUES (sqlc.arg(post_id), sqlc.arg(review_id));

-- name: DeletePendingMatchReview :exec
DELETE FROM social.pending_match_reviews WHERE review_id = sqlc.arg(review_id);

-- name: DeleteStorePendingReviews :many
DELETE FROM social.pending_match_reviews WHERE post_id IN (
    SELECT r.post_id FROM social.pending_match_reviews r JOIN social.posts p ON p.id = r.post_id
    WHERE p.store_id = sqlc.arg(store_id) ORDER BY r.post_id FOR UPDATE OF r)
RETURNING post_id;

-- name: HasPendingMatchReview :one
SELECT EXISTS (SELECT 1 FROM social.pending_match_reviews WHERE post_id = sqlc.arg(post_id));
