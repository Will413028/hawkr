-- name: InsertMatchHold :execrows
INSERT INTO social.match_holds (post_id, created_at)
VALUES (sqlc.arg(post_id), sqlc.arg(created_at))
ON CONFLICT (post_id) DO NOTHING;

-- name: DeleteMatchHold :execrows
DELETE FROM social.match_holds WHERE post_id = sqlc.arg(post_id);

-- name: DeleteStoreMatchHolds :many
DELETE FROM social.match_holds WHERE post_id IN (
    SELECT h.post_id FROM social.match_holds h JOIN social.posts p ON p.id = h.post_id
    WHERE p.store_id = sqlc.arg(store_id) ORDER BY h.post_id FOR UPDATE OF h)
RETURNING post_id;

-- name: ListScreenablePosts :many
SELECT p.id
FROM social.posts p
WHERE p.store_id = ANY(sqlc.arg(store_ids)::bigint[])
  AND p.id > sqlc.arg(after_id)::uuid
  AND p.status <> 'DRAFT'
  AND p.deleted_at IS NULL
  AND p.image_asset_id IS NOT NULL
ORDER BY p.id
LIMIT sqlc.arg(page_size)::int;
