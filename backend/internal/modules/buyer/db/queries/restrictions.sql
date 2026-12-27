-- name: InsertRestriction :one
INSERT INTO buyer.restrictions (buyer_id, reason_category, reason_text, source_ref, restricted_at)
VALUES (sqlc.arg(buyer_id), sqlc.arg(reason_category), sqlc.arg(reason_text), sqlc.arg(source_ref), sqlc.arg(now)::timestamptz)
RETURNING *;

-- name: ActiveRestrictionBySource :one
SELECT * FROM buyer.restrictions
WHERE buyer_id = sqlc.arg(buyer_id) AND source_ref = sqlc.arg(source_ref) AND released_at IS NULL;

-- name: ReleaseRestriction :one
UPDATE buyer.restrictions
SET released_at = sqlc.arg(now)::timestamptz, release_reason = sqlc.arg(release_reason)
WHERE buyer_id = sqlc.arg(buyer_id) AND source_ref = sqlc.arg(source_ref) AND released_at IS NULL
RETURNING *;

-- name: ReleaseAllRestrictions :exec
UPDATE buyer.restrictions
SET released_at = sqlc.arg(now)::timestamptz, release_reason = sqlc.arg(release_reason)
WHERE buyer_id = sqlc.arg(buyer_id) AND released_at IS NULL;

-- name: IsRestricted :one
SELECT EXISTS (
    SELECT 1 FROM buyer.restrictions
    WHERE buyer_id = sqlc.arg(buyer_id) AND released_at IS NULL
);

-- name: IsRestrictedByAccount :one
SELECT EXISTS (
    SELECT 1 FROM buyer.restrictions r
    JOIN buyer.buyers b ON b.buyer_id = r.buyer_id
    WHERE b.account_id = sqlc.arg(account_id) AND r.released_at IS NULL
);
