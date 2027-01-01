-- name: CurrentStore :one
SELECT *
FROM seller.stores
WHERE account_id = $1 AND status <> 'CLOSED';

-- name: StoreByID :one
SELECT *
FROM seller.stores
WHERE store_id = $1;

-- name: StoresByIDs :many
SELECT *
FROM seller.stores
WHERE store_id = ANY(sqlc.arg(store_ids)::uuid[]);

-- name: StoreIDsByAccount :many
SELECT store_id
FROM seller.stores
WHERE account_id = $1
ORDER BY store_id;

-- name: StoreByCode :one
SELECT *
FROM seller.stores
WHERE store_code = $1;

-- name: ExposedStoresAfter :many
SELECT *
FROM seller.stores s
WHERE (sqlc.narg(after_created_at)::timestamptz IS NULL
       OR (s.created_at, s.store_id) > (sqlc.narg(after_created_at)::timestamptz, sqlc.narg(after_store_id)::uuid))
  AND s.store_id IN (SELECT e.store_id FROM seller.pub_exposable_stores(sqlc.arg(at)::timestamptz) e)
ORDER BY s.created_at, s.store_id
LIMIT sqlc.arg(batch_size)::int;

-- name: LockStore :one
SELECT *
FROM seller.stores
WHERE store_id = $1
FOR NO KEY UPDATE;

-- name: LockStoreShared :one
SELECT *
FROM seller.stores
WHERE store_id = $1
FOR SHARE;

-- name: LockStoreKeyShare :one
SELECT *
FROM seller.stores
WHERE store_id = $1
FOR KEY SHARE;

-- name: CreateStore :one
INSERT INTO seller.stores (
    store_id, store_code, account_id, store_name, currency, description, contact_phone, region_code, postal_code, administrative_area, locality,
    address_line1, address_line2, prize,
    created_at, updated_at
)
VALUES (
    sqlc.arg(store_id), sqlc.arg(store_code), sqlc.arg(account_id), sqlc.arg(store_name)::text, sqlc.arg(currency)::text, sqlc.narg(description), sqlc.narg(contact_phone),
    sqlc.narg(region_code), sqlc.narg(postal_code), sqlc.narg(administrative_area), sqlc.narg(locality),
    sqlc.narg(address_line1), sqlc.narg(address_line2), sqlc.narg(prize), sqlc.arg(now), sqlc.arg(now)
)
ON CONFLICT (store_code) DO NOTHING
RETURNING *;

-- name: UpdateProfile :one
UPDATE seller.stores
SET store_name = sqlc.arg(store_name)::text,
    description = sqlc.narg(description),
    contact_phone = sqlc.narg(contact_phone),
    contact_name = sqlc.narg(contact_name),
    contact_mobile = sqlc.narg(contact_mobile),
    support_email = sqlc.narg(support_email),
    region_code = sqlc.narg(region_code),
    postal_code = sqlc.narg(postal_code),
    administrative_area = sqlc.narg(administrative_area),
    locality = sqlc.narg(locality),
    address_line1 = sqlc.narg(address_line1),
    address_line2 = sqlc.narg(address_line2),
    prize = sqlc.narg(prize),
    website_url = sqlc.narg(website_url),
    onboarding_completed = sqlc.arg(onboarding_completed),
    updated_at = sqlc.arg(now),
    public_updated_at = CASE
        WHEN (store_name, description, region_code, administrative_area, locality, prize, website_url)
            IS DISTINCT FROM (sqlc.arg(store_name)::text, sqlc.narg(description), sqlc.narg(region_code), sqlc.narg(administrative_area), sqlc.narg(locality), sqlc.narg(prize), sqlc.narg(website_url))
        THEN sqlc.arg(now) ELSE public_updated_at END,
    version = version + 1
WHERE store_id = sqlc.arg(store_id) AND version = sqlc.arg(expected_version) AND status <> 'CLOSED'
RETURNING *;

-- name: UpdateLogo :one
UPDATE seller.stores
SET logo_key = sqlc.arg(logo_key),
    logo_asset_id = sqlc.arg(logo_asset_id),
    updated_at = sqlc.arg(now),
    public_updated_at = CASE WHEN logo_key IS DISTINCT FROM sqlc.arg(logo_key) THEN sqlc.arg(now) ELSE public_updated_at END,
    version = version + 1
WHERE store_id = sqlc.arg(store_id) AND version = sqlc.arg(expected_version) AND status <> 'CLOSED'
RETURNING *;

-- name: UpdateCover :one
UPDATE seller.stores
SET cover_key = sqlc.arg(cover_key),
    cover_asset_id = sqlc.arg(cover_asset_id),
    updated_at = sqlc.arg(now),
    public_updated_at = CASE WHEN cover_key IS DISTINCT FROM sqlc.arg(cover_key) THEN sqlc.arg(now) ELSE public_updated_at END,
    version = version + 1
WHERE store_id = sqlc.arg(store_id) AND version = sqlc.arg(expected_version) AND status <> 'CLOSED'
RETURNING *;

-- name: MarkClosing :exec
UPDATE seller.stores
SET status = 'CLOSING',
    updated_at = sqlc.arg(now)
WHERE store_id = sqlc.arg(store_id) AND status = 'ACTIVE';

-- name: AddClosingReason :execrows
INSERT INTO seller.store_closing_reasons (store_id, kind, source_id, created_at, cancel_unshipped_orders)
VALUES (sqlc.arg(store_id), sqlc.arg(kind), sqlc.arg(source_id), sqlc.arg(now), sqlc.arg(cancel_unshipped_orders))
ON CONFLICT (store_id, kind, source_id) DO NOTHING;

-- name: ListClosingStoreAccounts :many
SELECT store_id, account_id
FROM seller.stores
WHERE status = 'CLOSING' AND store_id > sqlc.arg(after_store_id)::uuid
ORDER BY store_id
LIMIT sqlc.arg(page_size)::int;

-- name: ClosingCancelsUnshippedOrders :one
SELECT EXISTS (
    SELECT 1 FROM seller.store_closing_reasons
    WHERE store_id = sqlc.arg(store_id)::uuid AND cancel_unshipped_orders
) AS found;

-- name: StoreIsClosing :one
SELECT EXISTS (
    SELECT 1 FROM seller.stores
    WHERE store_id = sqlc.arg(store_id)::uuid AND status = 'CLOSING'
) AS found;

-- name: DeleteClosingReason :exec
DELETE FROM seller.store_closing_reasons
WHERE store_id = sqlc.arg(store_id) AND kind = sqlc.arg(kind) AND source_id = sqlc.arg(source_id);

-- name: ResumeStore :one
UPDATE seller.stores s
SET status = 'ACTIVE',
    updated_at = sqlc.arg(now)
WHERE s.store_id = sqlc.arg(store_id) AND s.status = 'CLOSING'
  AND NOT EXISTS (SELECT 1 FROM seller.store_closing_reasons r WHERE r.store_id = s.store_id)
RETURNING *;

-- name: ArchiveClosingReasons :execrows
WITH taken AS (
    DELETE FROM seller.store_closing_reasons r
    WHERE r.store_id = sqlc.arg(store_id)::uuid
    RETURNING r.*
)
INSERT INTO seller.store_closure_reasons (store_id, closed_at, kind, source_id, requested_at, cancel_unshipped_orders)
SELECT t.store_id, sqlc.arg(now)::timestamptz, t.kind, t.source_id, t.created_at, t.cancel_unshipped_orders
FROM taken t;

-- name: ReleaseClosureReasons :exec
UPDATE seller.store_closure_reasons r
SET released_at = sqlc.arg(now)::timestamptz
FROM seller.stores s
WHERE s.store_id = r.store_id AND s.account_id = sqlc.arg(account_id)::uuid
  AND r.kind = 'TERMINATION' AND r.source_id = sqlc.arg(source_id)::uuid AND r.released_at IS NULL;

-- name: ClosingReasons :many
SELECT *
FROM seller.store_closing_reasons
WHERE store_id = ANY(sqlc.arg(store_ids)::uuid[])
ORDER BY store_id, kind, source_id;

-- name: CloseStore :exec
UPDATE seller.stores
SET status = 'CLOSED',
    current_closed_at = sqlc.arg(now)::timestamptz,
    updated_at = sqlc.arg(now),
    version = version + 1
WHERE store_id = sqlc.arg(store_id) AND status <> 'CLOSED';

-- name: OpenStoreClosure :exec
INSERT INTO seller.store_closures (store_id, closed_at)
VALUES (sqlc.arg(store_id), sqlc.arg(now));

-- name: ReopenStore :one
UPDATE seller.stores
SET status = 'ACTIVE',
    current_closed_at = NULL,
    updated_at = sqlc.arg(now),
    version = version + 1
WHERE store_id = sqlc.arg(store_id) AND status = 'CLOSED' AND retired_at IS NULL
RETURNING *;

-- name: EndStoreClosure :execrows
UPDATE seller.store_closures
SET reopened_at = sqlc.arg(now)
WHERE store_id = sqlc.arg(store_id) AND reopened_at IS NULL;

-- name: CurrentStoreClosures :many
SELECT *
FROM seller.store_closures
WHERE store_id = ANY(sqlc.arg(store_ids)::uuid[]) AND reopened_at IS NULL;

-- name: StoreClosures :many
SELECT *
FROM seller.store_closures
WHERE store_id = $1
ORDER BY closed_at;

-- name: CurrentStoreClosureReasons :many
SELECT r.*
FROM seller.store_closure_reasons r
JOIN seller.store_closures c ON c.store_id = r.store_id AND c.closed_at = r.closed_at
WHERE r.store_id = ANY(sqlc.arg(store_ids)::uuid[]) AND c.reopened_at IS NULL
ORDER BY r.store_id, r.kind, r.source_id;

-- name: StoresOfAccount :many
SELECT *
FROM seller.stores
WHERE account_id = $1
ORDER BY created_at DESC, store_id DESC;

-- name: LatestStoreOfAccount :one
SELECT *
FROM seller.stores
WHERE account_id = $1
ORDER BY created_at DESC, store_id DESC
LIMIT 1;

-- name: LockAccountStores :many
SELECT *
FROM seller.stores
WHERE account_id = $1
ORDER BY store_id
FOR UPDATE;

-- name: AdminStores :many
SELECT st.*
FROM seller.stores st
WHERE st.status = ANY(sqlc.arg(statuses)::text[])
  AND (sqlc.narg(account_id)::uuid IS NULL OR st.account_id = sqlc.narg(account_id)::uuid)
  AND (
    sqlc.narg(query_pattern)::text IS NULL OR
    st.store_name ILIKE sqlc.narg(query_pattern)::text ESCAPE '\' OR
    st.store_code = sqlc.narg(store_code)::bigint
  )
  AND (
    sqlc.narg(kyc_status)::text IS NULL OR
    EXISTS (
      SELECT 1 FROM seller.kyc_applications k
      WHERE k.store_id = st.store_id AND k.status <> 'CANCELLED' AND k.status = sqlc.narg(kyc_status)::text
    )
  )
  AND (
    NOT sqlc.arg(kyc_awaiting_review)::bool OR
    EXISTS (SELECT 1 FROM seller.review_kyc_application(sqlc.arg(now)::timestamptz) r WHERE r.store_id = st.store_id)
  )
  AND (
    sqlc.narg(suspended)::bool IS NULL OR
    (st.account_id = ANY(sqlc.arg(suspended_accounts)::uuid[])) = sqlc.narg(suspended)::bool
  )
  AND (
    sqlc.narg(after_created_at)::timestamptz IS NULL OR
    (st.created_at, st.store_id) < (sqlc.narg(after_created_at)::timestamptz, sqlc.narg(after_id)::uuid)
  )
ORDER BY st.created_at DESC, st.store_id DESC
LIMIT sqlc.arg(page_size);

-- name: AdminStoreStats :one
SELECT
  count(*)::int AS total,
  (count(*) FILTER (WHERE EXISTS (SELECT 1 FROM seller.review_kyc_application(sqlc.arg(now)::timestamptz) r WHERE r.store_id = st.store_id)))::int AS kyc_awaiting_review,
  (count(*) FILTER (WHERE k.status = 'APPROVED'))::int AS kyc_approved,
  (count(*) FILTER (WHERE k.status = 'REJECTED'))::int AS kyc_rejected,
  (count(*) FILTER (WHERE st.created_at >= sqlc.arg(month_start)::timestamptz AND st.created_at < sqlc.arg(month_end)::timestamptz))::int AS new_this_month
FROM seller.stores st
LEFT JOIN seller.kyc_applications k ON k.store_id = st.store_id AND k.status <> 'CANCELLED'
WHERE st.status <> 'CLOSED';

-- name: ListLiveStoreAccounts :many
SELECT store_id, account_id
FROM seller.stores
WHERE retired_at IS NULL AND store_id > sqlc.arg(after_store_id)
ORDER BY store_id
LIMIT sqlc.arg(page_size);

-- name: AccountIDsByStoreIDs :many
SELECT store_id, account_id FROM seller.stores WHERE store_id = ANY (@store_ids::uuid[]);

-- name: CurrentStoreExists :one
SELECT EXISTS (SELECT 1 FROM seller.stores WHERE store_id = $1 AND status <> 'CLOSED');

-- name: OpenStoresByTaxIDs :many
SELECT DISTINCT ON (k.tax_id, s.store_id)
       k.tax_id::text AS tax_id, s.store_id, s.store_name, k.company_name, k.status AS kyc_status
FROM seller.kyc_applications k
JOIN seller.stores s ON s.store_id = k.store_id AND s.status <> 'CLOSED'
WHERE k.tax_id = ANY(sqlc.arg(tax_ids)::text[])
ORDER BY k.tax_id, s.store_id, k.created_at DESC;
