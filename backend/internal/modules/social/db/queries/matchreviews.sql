-- name: InsertPendingMatchReview :exec
INSERT INTO social.pending_match_reviews (post_id, review_id)
VALUES (sqlc.arg(post_id), sqlc.arg(review_id));

-- name: DeletePendingMatchReview :exec
DELETE FROM social.pending_match_reviews WHERE review_id = sqlc.arg(review_id);

-- name: HasPendingMatchReview :one
SELECT EXISTS (SELECT 1 FROM social.pending_match_reviews WHERE post_id = sqlc.arg(post_id));
