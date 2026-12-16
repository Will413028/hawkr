-- name: StampFirstExposed :execrows
UPDATE seller.stores
SET first_exposed_at = sqlc.arg(now)
WHERE store_id = ANY(sqlc.arg(store_ids)::bigint[]) AND first_exposed_at IS NULL;

-- name: StampFirstExposedIfExposableByStore :execrows
UPDATE seller.stores s
SET first_exposed_at = sqlc.arg(now)::timestamptz
WHERE s.store_id = sqlc.arg(store_id)::bigint AND s.first_exposed_at IS NULL
  AND s.store_id IN (SELECT e.store_id FROM seller.pub_exposable_stores(sqlc.arg(now)::timestamptz) e);

-- name: StampFirstExposedIfExposableByAccount :execrows
UPDATE seller.stores s
SET first_exposed_at = sqlc.arg(now)::timestamptz
WHERE s.account_id = sqlc.arg(account_id)::bigint AND s.first_exposed_at IS NULL
  AND s.store_id IN (SELECT e.store_id FROM seller.pub_exposable_stores(sqlc.arg(now)::timestamptz) e);

-- name: FirstExposedCandidates :many
SELECT s.store_id
FROM seller.stores s
WHERE s.first_exposed_at IS NULL
  AND s.store_id > sqlc.arg(after_store_id)::bigint
  AND s.store_id IN (SELECT e.store_id FROM seller.pub_exposable_stores(sqlc.arg(at)::timestamptz) e)
ORDER BY s.store_id
LIMIT sqlc.arg(batch_size)::int;

-- name: ExposableStoresByCounty :many
SELECT s.store_id, s.administrative_area::text AS county_code
FROM seller.stores s
WHERE s.store_id IN (SELECT e.store_id FROM seller.pub_exposable_stores(sqlc.arg(at)::timestamptz) e)
  AND s.region_code = 'TW'
  AND s.administrative_area = ANY(sqlc.arg(county_codes)::text[])
ORDER BY s.store_id;

-- name: StoreRequirementFlags :many
SELECT f.store_id, f.active, f.not_pending_deletion, f.kyc_approved, f.transfers_active, f.has_store_name, f.has_logo, f.has_address
FROM seller.store_requirement_flags f
WHERE f.store_id = ANY(sqlc.arg(store_ids)::bigint[]);

-- name: ExposableStoreIDs :many
SELECT s.store_id
FROM seller.stores s
WHERE s.store_id = ANY(sqlc.arg(store_ids)::bigint[])
  AND s.store_id IN (SELECT e.store_id FROM seller.pub_exposable_stores(sqlc.arg(at)::timestamptz) e)
ORDER BY s.store_id;
