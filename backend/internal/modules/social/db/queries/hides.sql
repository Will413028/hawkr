
-- name: InsertCommentHide :one
INSERT INTO social.hides (id, comment_id, reason_category, reason_text, source_ref, admin_id, hidden_at)
VALUES (sqlc.arg(id), sqlc.arg(comment_id), sqlc.arg(reason_category), sqlc.arg(reason_text), sqlc.narg(source_ref), sqlc.arg(admin_id), sqlc.arg(now))
ON CONFLICT (comment_id) WHERE restored_at IS NULL AND comment_id IS NOT NULL
DO UPDATE SET comment_id = EXCLUDED.comment_id
RETURNING *;

-- name: InsertForumEntryHide :one
INSERT INTO social.hides (id, forum_entry_id, reason_category, reason_text, source_ref, admin_id, hidden_at)
VALUES (sqlc.arg(id), sqlc.arg(forum_entry_id), sqlc.arg(reason_category), sqlc.arg(reason_text), sqlc.narg(source_ref), sqlc.arg(admin_id), sqlc.arg(now))
ON CONFLICT (forum_entry_id) WHERE restored_at IS NULL AND forum_entry_id IS NOT NULL
DO UPDATE SET forum_entry_id = EXCLUDED.forum_entry_id
RETURNING *;

-- name: RestoreCommentHide :one
UPDATE social.hides
SET restored_at = sqlc.arg(now), restored_by = sqlc.arg(admin_id), restore_reason = sqlc.arg(reason)
WHERE comment_id = sqlc.arg(comment_id) AND restored_at IS NULL AND (sqlc.narg(source_ref)::text IS NULL OR source_ref = sqlc.narg(source_ref)::text)
RETURNING *;

-- name: RestoreForumEntryHide :one
UPDATE social.hides
SET restored_at = sqlc.arg(now), restored_by = sqlc.arg(admin_id), restore_reason = sqlc.arg(reason)
WHERE forum_entry_id = sqlc.arg(forum_entry_id) AND restored_at IS NULL AND (sqlc.narg(source_ref)::text IS NULL OR source_ref = sqlc.narg(source_ref)::text)
RETURNING *;

-- name: HasActiveCommentHide :one
SELECT EXISTS (SELECT 1 FROM social.hides WHERE comment_id = sqlc.arg(comment_id) AND restored_at IS NULL);

-- name: HasActiveForumEntryHide :one
SELECT EXISTS (SELECT 1 FROM social.hides WHERE forum_entry_id = sqlc.arg(forum_entry_id) AND restored_at IS NULL);

-- name: InsertSanction :one
INSERT INTO social.sanctions (id, buyer_id, kind, reason_category, reason_text, source_ref, admin_id, created_at)
VALUES (sqlc.arg(id), sqlc.arg(buyer_id), sqlc.arg(kind), sqlc.arg(reason_category), sqlc.arg(reason_text), sqlc.narg(source_ref), sqlc.arg(admin_id), sqlc.arg(now))
RETURNING *;

-- name: ListSanctions :many
SELECT * FROM social.sanctions
WHERE buyer_id = sqlc.arg(buyer_id)
  AND (created_at, id) < (sqlc.arg(after_created)::timestamptz, sqlc.arg(after_id)::uuid)
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(max_rows);

-- name: ListHiddenContentOf :many
SELECT h.id AS hide_id, c.id AS content_id, 'COMMENT'::text AS content_kind, c.post_id, 0::bigint AS store_id,
       COALESCE(c.body, '')::text AS body, c.created_at, h.reason_category, h.reason_text, h.hidden_at
FROM social.hides h
JOIN social.comments c ON c.id = h.comment_id
WHERE h.restored_at IS NULL AND c.deleted_at IS NULL AND c.actor_kind = 'BUYER' AND c.actor_id = sqlc.arg(buyer_id)
  AND (h.hidden_at, h.id) < (sqlc.arg(after_hidden)::timestamptz, sqlc.arg(after_id)::uuid)
UNION ALL
SELECT h.id, e.id, 'FORUM_ENTRY'::text, '00000000-0000-0000-0000-000000000000'::uuid, e.store_id,
       COALESCE(e.body, '')::text, e.created_at, h.reason_category, h.reason_text, h.hidden_at
FROM social.hides h
JOIN social.forum_entries e ON e.id = h.forum_entry_id
WHERE h.restored_at IS NULL AND e.deleted_at IS NULL AND e.actor_kind = 'BUYER' AND e.actor_id = sqlc.arg(buyer_id)
  AND (h.hidden_at, h.id) < (sqlc.arg(after_hidden)::timestamptz, sqlc.arg(after_id)::uuid)
ORDER BY hidden_at DESC, hide_id DESC
LIMIT sqlc.arg(max_rows);


-- name: ReadPostForEvidence :one
SELECT store_id, body, image_asset_id, COALESCE(published_at, created_at)::timestamptz AS authored_at, (deleted_at IS NULL)::boolean AS exists_now
FROM social.posts
WHERE id = sqlc.arg(id);

-- name: ReadCommentForEvidence :one
SELECT actor_kind, actor_id, body, post_id, created_at AS authored_at, (deleted_at IS NULL)::boolean AS exists_now
FROM social.comments
WHERE id = sqlc.arg(id);

-- name: ReadForumEntryForEvidence :one
SELECT actor_kind, actor_id, body, thread_id, created_at AS authored_at, (deleted_at IS NULL)::boolean AS exists_now
FROM social.forum_entries
WHERE id = sqlc.arg(id);

-- name: AvailableLinkPosts :many
SELECT id FROM social.posts WHERE id = ANY(sqlc.arg(post_ids)::uuid[]) AND deleted_at IS NULL;
