-- name: InsertCollection :one
INSERT INTO catalog.product_collections (id, kind, name, category_ids, price_min, price_max, currency, hashtags, hashtag_all, store_ids, on_sale, sort, created_at, updated_at)
VALUES (sqlc.arg(id), sqlc.arg(kind), sqlc.arg(name), sqlc.arg(category_ids)::uuid[], sqlc.narg(price_min), sqlc.narg(price_max), sqlc.narg(currency), sqlc.arg(hashtags)::text[], sqlc.arg(hashtag_all), sqlc.arg(store_ids)::bigint[], sqlc.arg(on_sale), sqlc.narg(sort), sqlc.arg(at), sqlc.arg(at))
RETURNING *;

-- name: UpdateCollection :one
UPDATE catalog.product_collections
SET name = sqlc.arg(name), category_ids = sqlc.arg(category_ids)::uuid[], price_min = sqlc.narg(price_min), price_max = sqlc.narg(price_max), currency = sqlc.narg(currency),
    hashtags = sqlc.arg(hashtags)::text[], hashtag_all = sqlc.arg(hashtag_all), store_ids = sqlc.arg(store_ids)::bigint[], on_sale = sqlc.arg(on_sale),
    sort = sqlc.narg(sort), version = version + 1, updated_at = sqlc.arg(at)
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: LockCollection :one
SELECT * FROM catalog.product_collections WHERE id = sqlc.arg(id) FOR UPDATE;

-- name: GetCollection :one
SELECT * FROM catalog.product_collections WHERE id = sqlc.arg(id);

-- name: ListCollections :many
SELECT * FROM catalog.product_collections
WHERE (sqlc.narg(after_at)::timestamptz IS NULL OR (created_at, id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(row_limit);

-- name: DeleteCollection :execrows
DELETE FROM catalog.product_collections WHERE id = sqlc.arg(id);

-- name: DeleteCollectionItems :exec
DELETE FROM catalog.product_collection_items WHERE collection_id = sqlc.arg(collection_id);

-- name: InsertCollectionItems :execrows
INSERT INTO catalog.product_collection_items (collection_id, product_id, position)
SELECT sqlc.arg(collection_id)::uuid, u.product_id, (u.ord - 1)::integer
FROM unnest(sqlc.arg(product_ids)::uuid[]) WITH ORDINALITY AS u(product_id, ord)
JOIN catalog.products AS p ON p.id = u.product_id AND p.deleted_at IS NULL;

-- name: ListCollectionItemIDs :many
SELECT ci.product_id FROM catalog.product_collection_items AS ci
JOIN catalog.products AS p ON p.id = ci.product_id AND p.deleted_at IS NULL
WHERE ci.collection_id = sqlc.arg(collection_id) ORDER BY ci.position;

-- name: ListPublicCollectionProducts :many
SELECT p.id, p.store_id, p.category_id, p.title, p.status, p.first_published_at, p.min_price, p.max_price, p.currency, p.sales_count, p.favorite_count, p.rating_average, p.review_count, p.low_stock_threshold, p.content_version, p.created_at,
       COALESCE((SELECT i.object_key FROM catalog.product_images i WHERE i.product_id = p.id AND i.kind = 'GALLERY' ORDER BY i.position LIMIT 1), '')::text AS cover_key,
       s.total_stock, s.compare_at_min_price, s.compare_at_max_price, s.single_sku_id,
       ci.position::bigint AS sort_key
FROM catalog.product_collection_items AS ci
JOIN catalog.products AS p ON p.id = ci.product_id
CROSS JOIN LATERAL (
    SELECT COALESCE(LEAST(sum(k.stock_qty), 2147483647), 0)::integer AS total_stock,
           COALESCE(min(k.compare_at_price), 0)::bigint AS compare_at_min_price,
           COALESCE(max(k.compare_at_price), 0)::bigint AS compare_at_max_price,
           COALESCE(CASE WHEN count(*) = 1 THEN (array_agg(k.id))[1] END, '00000000-0000-0000-0000-000000000000')::uuid AS single_sku_id
    FROM catalog.product_skus k
    WHERE k.product_id = p.id AND k.deleted_at IS NULL
) AS s
WHERE p.status = 'ACTIVE' AND p.deleted_at IS NULL AND p.store_id IN (SELECT e.store_id FROM seller.pub_exposable_stores(sqlc.arg(at)::timestamptz) e) AND NOT EXISTS (SELECT 1 FROM seller.pub_content_takedowns() t WHERE t.content_kind = 'PRODUCT' AND t.content_id = p.id) AND NOT EXISTS (SELECT 1 FROM seller.pub_open_match_reviews() r WHERE r.content_kind = 'PRODUCT' AND r.content_id = p.id)
  AND ci.collection_id = sqlc.arg(collection_id)
  AND (sqlc.narg(after_key)::bigint IS NULL OR ci.position > sqlc.narg(after_key)::bigint)
ORDER BY ci.position
LIMIT sqlc.arg(row_limit);

-- name: CountPublicCollectionProducts :one
SELECT count(*)::integer
FROM (
    SELECT 1
    FROM catalog.product_collection_items AS ci
    JOIN catalog.products AS p ON p.id = ci.product_id
    WHERE p.status = 'ACTIVE' AND p.deleted_at IS NULL AND p.store_id IN (SELECT e.store_id FROM seller.pub_exposable_stores(sqlc.arg(at)::timestamptz) e) AND NOT EXISTS (SELECT 1 FROM seller.pub_content_takedowns() t WHERE t.content_kind = 'PRODUCT' AND t.content_id = p.id) AND NOT EXISTS (SELECT 1 FROM seller.pub_open_match_reviews() r WHERE r.content_kind = 'PRODUCT' AND r.content_id = p.id)
      AND ci.collection_id = sqlc.arg(collection_id)
    LIMIT sqlc.arg(count_limit)
) t;
