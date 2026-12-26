-- name: InsertProductView :execrows
INSERT INTO catalog.product_views (store_id, view_day, product_id, viewer_key)
SELECT p.store_id, sqlc.arg(view_day)::date, p.id, sqlc.arg(viewer_key)::bytea
FROM catalog.products p
WHERE p.id = sqlc.arg(product_id) AND p.store_id <> sqlc.arg(own_store_id)::bigint AND p.status = 'ACTIVE' AND p.deleted_at IS NULL AND p.store_id IN (SELECT e.store_id FROM seller.pub_exposable_stores(sqlc.arg(at)::timestamptz) e) AND NOT EXISTS (SELECT 1 FROM seller.pub_content_takedowns() t WHERE t.content_kind = 'PRODUCT' AND t.content_id = p.id) AND NOT EXISTS (SELECT 1 FROM seller.pub_open_match_reviews() r WHERE r.content_kind = 'PRODUCT' AND r.content_id = p.id)
ON CONFLICT DO NOTHING;

-- name: CountProductViews :one
SELECT count(*)::bigint FROM catalog.product_views
WHERE store_id = sqlc.arg(store_id) AND view_day >= sqlc.arg(first_day)::date AND view_day < sqlc.arg(end_day)::date;

-- name: PurgeProductViews :execrows
WITH doomed AS (
    SELECT store_id, view_day, product_id, viewer_key
    FROM catalog.product_views
    WHERE view_day < sqlc.arg(cutoff)::date
    LIMIT sqlc.arg(max_rows)
    FOR UPDATE SKIP LOCKED
)
DELETE FROM catalog.product_views v USING doomed d
WHERE v.store_id = d.store_id AND v.view_day = d.view_day AND v.product_id = d.product_id AND v.viewer_key = d.viewer_key;

-- name: DeleteStoreProductViews :exec
DELETE FROM catalog.product_views
WHERE store_id = sqlc.arg(store_id) AND product_id = ANY(sqlc.arg(product_ids)::uuid[]);
