-- name: StampFirstExposed :execrows
UPDATE seller.stores
SET first_exposed_at = sqlc.arg(at)::timestamptz
WHERE store_id IN (
    SELECT s.store_id
    FROM seller.stores s
    JOIN seller.pub_exposable_stores(sqlc.arg(at)::timestamptz) e ON e.store_id = s.store_id
    WHERE s.first_exposed_at IS NULL
      AND (sqlc.narg(store_ids)::bigint[] IS NULL OR s.store_id = ANY(sqlc.narg(store_ids)::bigint[]))
    ORDER BY s.store_id
    FOR NO KEY UPDATE OF s
);

-- name: LockStoresForExposure :exec
SELECT store_id
FROM seller.stores
WHERE store_id = ANY(sqlc.arg(store_ids)::bigint[])
ORDER BY store_id
FOR NO KEY UPDATE;

-- name: ExposableStoresByCounty :many
SELECT s.store_id, left(s.town_code, 5)::text AS county_code
FROM seller.pub_exposable_stores(sqlc.arg(at)::timestamptz) e
JOIN seller.stores s ON s.store_id = e.store_id
WHERE left(s.town_code, 5) = ANY(sqlc.arg(county_codes)::text[])
ORDER BY s.store_id;

-- name: StoreRequirementFlags :many
SELECT f.store_id, f.active, f.not_pending_deletion, f.kyc_approved, f.transfers_active, f.has_store_name, f.has_logo, f.has_town_code
FROM seller.store_requirement_flags f
WHERE f.store_id = ANY(sqlc.arg(store_ids)::bigint[]);

-- name: ExposableStoreIDs :many
SELECT s.store_id
FROM seller.stores s
WHERE s.store_id = ANY(sqlc.arg(store_ids)::bigint[])
  AND s.store_id IN (SELECT e.store_id FROM seller.pub_exposable_stores(sqlc.arg(at)::timestamptz) e)
ORDER BY s.store_id;
