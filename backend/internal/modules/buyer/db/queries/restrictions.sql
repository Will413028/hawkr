-- name: InsertRestriction :execrows
INSERT INTO buyer.restrictions (measure_id, buyer_id, restricted_at, ends_at)
VALUES (sqlc.arg(measure_id), sqlc.arg(buyer_id), sqlc.arg(now)::timestamptz, sqlc.narg(ends_at))
ON CONFLICT (measure_id) DO NOTHING;

-- name: RescheduleRestriction :execrows
UPDATE buyer.restrictions
SET ends_at = sqlc.narg(ends_at)
WHERE measure_id = sqlc.arg(measure_id) AND buyer_id = sqlc.arg(buyer_id) AND released_at IS NULL;

-- name: ReleaseRestriction :execrows
UPDATE buyer.restrictions
SET released_at = sqlc.arg(now)::timestamptz
WHERE measure_id = sqlc.arg(measure_id) AND buyer_id = sqlc.arg(buyer_id) AND released_at IS NULL;

-- name: ReleaseAllRestrictions :exec
UPDATE buyer.restrictions
SET released_at = sqlc.arg(now)::timestamptz
WHERE buyer_id = sqlc.arg(buyer_id) AND released_at IS NULL;

-- name: CurrentRestriction :one
SELECT r.measure_id, r.restricted_at FROM buyer.restrictions r
JOIN buyer.buyers b ON b.buyer_id = r.buyer_id
WHERE b.account_id = sqlc.arg(account_id) AND r.released_at IS NULL AND (r.ends_at IS NULL OR r.ends_at > sqlc.arg(now)::timestamptz)
ORDER BY r.restricted_at, r.measure_id
LIMIT 1;

-- name: IsRestricted :one
SELECT EXISTS (
    SELECT 1 FROM buyer.restrictions
    WHERE buyer_id = sqlc.arg(buyer_id) AND released_at IS NULL AND (ends_at IS NULL OR ends_at > sqlc.arg(now)::timestamptz)
);

-- name: IsRestrictedByAccount :one
SELECT EXISTS (
    SELECT 1 FROM buyer.restrictions r
    JOIN buyer.buyers b ON b.buyer_id = r.buyer_id
    WHERE b.account_id = sqlc.arg(account_id) AND r.released_at IS NULL AND (r.ends_at IS NULL OR r.ends_at > sqlc.arg(now)::timestamptz)
);
