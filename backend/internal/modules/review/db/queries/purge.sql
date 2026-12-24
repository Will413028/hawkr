
-- name: LockBuyerReviewBatch :many
SELECT id, store_id, product_id FROM review.reviews
WHERE buyer_id = sqlc.arg(buyer_id) AND id > sqlc.arg(after_id)::uuid
ORDER BY id
LIMIT sqlc.arg(max_rows)
FOR NO KEY UPDATE;

-- name: DeleteReviewsByID :execrows
DELETE FROM review.reviews WHERE id = ANY(sqlc.arg(ids)::uuid[]);

-- name: RepointReviewImage :exec
UPDATE review.review_images SET asset_id = sqlc.arg(kept_asset_id)::uuid, public_withdrawn = TRUE
WHERE review_id = sqlc.arg(review_id) AND asset_id = sqlc.arg(asset_id)::uuid;

-- name: ListErasableBuyersWithReviews :many
SELECT eb.buyer_id FROM buyer.pub_erasable_buyers() AS eb
WHERE eb.buyer_id > sqlc.arg(after_id)::bigint
  AND EXISTS (SELECT 1 FROM review.reviews AS r WHERE r.buyer_id = eb.buyer_id)
ORDER BY eb.buyer_id
LIMIT sqlc.arg(max_rows);

-- name: MarkReviewImageWithdrawn :exec
UPDATE review.review_images SET public_withdrawn = TRUE
WHERE review_id = sqlc.arg(review_id) AND asset_id = sqlc.arg(asset_id)::uuid;

-- name: ListDeactivatedBuyersWithPublicImages :many
SELECT ib.buyer_id FROM buyer.pub_inactive_buyers() AS ib
WHERE ib.buyer_id > sqlc.arg(after_id)::bigint
  AND EXISTS (
    SELECT 1 FROM review.reviews r JOIN review.review_images i ON i.review_id = r.id
    WHERE r.buyer_id = ib.buyer_id AND NOT i.public_withdrawn
  )
ORDER BY ib.buyer_id
LIMIT sqlc.arg(max_rows);
