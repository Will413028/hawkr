
-- name: GetProductCards :many
SELECT p.id, p.store_id, p.category_id, p.title, p.status, p.first_published_at, p.min_price, p.max_price, p.currency, p.sales_count, p.favorite_count, p.rating_average, p.review_count, p.low_stock_threshold, p.content_version, p.created_at,
       COALESCE((SELECT i.object_key FROM catalog.product_images i WHERE i.product_id = p.id AND i.kind = 'GALLERY' ORDER BY i.position LIMIT 1), '')::text AS cover_key,
       s.total_stock, s.compare_at_min_price, s.compare_at_max_price, s.single_sku_id,
       0::bigint AS sort_key,
       EXISTS (SELECT 1 FROM catalog.products v WHERE v.id = p.id AND v.status IN ('ACTIVE', 'ARCHIVED') AND v.deleted_at IS NULL AND v.store_id IN (SELECT e.store_id FROM seller.pub_exposable_stores(sqlc.arg(at)::timestamptz) e) AND NOT EXISTS (SELECT 1 FROM catalog.content_takedowns t WHERE t.product_id = v.id) AND NOT EXISTS (SELECT 1 FROM catalog.match_holds r WHERE r.product_id = v.id)) AS visible
FROM catalog.products p
CROSS JOIN LATERAL (
    SELECT COALESCE(LEAST(sum(k.stock_qty), 2147483647), 0)::integer AS total_stock,
           COALESCE(min(k.compare_at_price), 0)::bigint AS compare_at_min_price,
           COALESCE(max(k.compare_at_price), 0)::bigint AS compare_at_max_price,
           COALESCE(CASE WHEN count(*) = 1 THEN (array_agg(k.id))[1] END, '00000000-0000-0000-0000-000000000000')::uuid AS single_sku_id
    FROM catalog.product_skus k
    WHERE k.product_id = p.id AND k.deleted_at IS NULL
) AS s
WHERE p.id = ANY(sqlc.arg(ids)::uuid[]) AND p.deleted_at IS NULL
  AND (sqlc.arg(include_inactive)::boolean
       OR EXISTS (SELECT 1 FROM catalog.products v WHERE v.id = p.id AND v.status = 'ACTIVE' AND v.deleted_at IS NULL AND v.store_id IN (SELECT e.store_id FROM seller.pub_exposable_stores(sqlc.arg(at)::timestamptz) e) AND NOT EXISTS (SELECT 1 FROM catalog.content_takedowns t WHERE t.product_id = v.id) AND NOT EXISTS (SELECT 1 FROM catalog.match_holds r WHERE r.product_id = v.id)))
ORDER BY p.id;

-- name: GetProductStoreIDs :many
SELECT p.id, p.store_id FROM catalog.products p
WHERE p.id = ANY(sqlc.arg(ids)::uuid[]) AND p.deleted_at IS NULL
ORDER BY p.id;

-- name: ListStoresWithPublicProducts :many
SELECT DISTINCT p.store_id FROM catalog.products AS p
WHERE p.status = 'ACTIVE' AND p.deleted_at IS NULL AND p.store_id IN (SELECT e.store_id FROM seller.pub_exposable_stores(sqlc.arg(at)::timestamptz) e) AND NOT EXISTS (SELECT 1 FROM catalog.content_takedowns t WHERE t.product_id = p.id) AND NOT EXISTS (SELECT 1 FROM catalog.match_holds r WHERE r.product_id = p.id)
ORDER BY p.store_id;

-- name: GetSkuSnapshots :many
SELECT s.id AS sku_id, s.product_id, p.store_id, p.shipping_profile_id, p.title, p.status,
       (p.deleted_at IS NOT NULL)::boolean AS product_deleted,
       (s.deleted_at IS NOT NULL)::boolean AS sku_deleted,
       EXISTS (SELECT 1 FROM catalog.products v WHERE v.id = p.id AND v.status = 'ACTIVE' AND v.deleted_at IS NULL AND v.store_id IN (SELECT e.store_id FROM seller.pub_exposable_stores(sqlc.arg(at)::timestamptz) e) AND NOT EXISTS (SELECT 1 FROM catalog.content_takedowns t WHERE t.product_id = v.id) AND NOT EXISTS (SELECT 1 FROM catalog.match_holds r WHERE r.product_id = v.id)) AS product_visible,
       EXISTS (SELECT 1 FROM catalog.products v WHERE v.id = p.id AND v.status IN ('ACTIVE', 'ARCHIVED') AND v.deleted_at IS NULL AND v.store_id IN (SELECT e.store_id FROM seller.pub_exposable_stores(sqlc.arg(at)::timestamptz) e) AND NOT EXISTS (SELECT 1 FROM catalog.content_takedowns t WHERE t.product_id = v.id) AND NOT EXISTS (SELECT 1 FROM catalog.match_holds r WHERE r.product_id = v.id)) AS product_public,
       s.option1_value, s.option2_value, s.price, s.compare_at_price, s.currency, s.stock_qty,
       COALESCE((SELECT i.object_key FROM catalog.product_images i WHERE i.product_id = p.id AND i.kind = 'GALLERY' ORDER BY i.position LIMIT 1), '')::text AS cover_key
FROM catalog.product_skus s JOIN catalog.products p ON p.id = s.product_id
WHERE s.id = ANY(sqlc.arg(ids)::uuid[])
ORDER BY s.id;

-- name: IncrementProductFavorites :execrows
UPDATE catalog.products
SET favorite_count = LEAST(favorite_count::bigint + 1, 2147483647)::integer, updated_at = sqlc.arg(now)
WHERE id = sqlc.arg(id) AND deleted_at IS NULL;

-- name: DecrementProductFavorites :execrows
UPDATE catalog.products
SET favorite_count = GREATEST(favorite_count - 1, 0), updated_at = sqlc.arg(now)
WHERE id = sqlc.arg(id);
