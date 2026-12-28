
-- name: InsertCommentHide :one
INSERT INTO social.hides (id, comment_id, reason_category, reason_text, admin_id, hidden_at)
VALUES (sqlc.arg(id), sqlc.arg(comment_id), sqlc.arg(reason_category), sqlc.arg(reason_text), sqlc.arg(admin_id), sqlc.arg(now))
ON CONFLICT (comment_id) WHERE restored_at IS NULL AND comment_id IS NOT NULL
DO UPDATE SET comment_id = EXCLUDED.comment_id
RETURNING *;

-- name: InsertForumEntryHide :one
INSERT INTO social.hides (id, forum_entry_id, reason_category, reason_text, admin_id, hidden_at)
VALUES (sqlc.arg(id), sqlc.arg(forum_entry_id), sqlc.arg(reason_category), sqlc.arg(reason_text), sqlc.arg(admin_id), sqlc.arg(now))
ON CONFLICT (forum_entry_id) WHERE restored_at IS NULL AND forum_entry_id IS NOT NULL
DO UPDATE SET forum_entry_id = EXCLUDED.forum_entry_id
RETURNING *;

-- name: RestoreCommentHide :one
UPDATE social.hides
SET restored_at = sqlc.arg(now), restored_by = sqlc.arg(admin_id), restore_reason = sqlc.arg(reason)
WHERE comment_id = sqlc.arg(comment_id) AND restored_at IS NULL AND id = sqlc.arg(hide_id)
RETURNING *;

-- name: RestoreForumEntryHide :one
UPDATE social.hides
SET restored_at = sqlc.arg(now), restored_by = sqlc.arg(admin_id), restore_reason = sqlc.arg(reason)
WHERE forum_entry_id = sqlc.arg(forum_entry_id) AND restored_at IS NULL AND id = sqlc.arg(hide_id)
RETURNING *;

-- name: HiddenContentByHideIDs :many
SELECT h.id AS hide_id, c.id AS content_id, 'COMMENT'::text AS content_kind, c.post_id, 0::bigint AS store_id,
       (CASE WHEN c.deleted_at IS NULL THEN COALESCE(c.body, '') ELSE '' END)::text AS body, h.reason_text
FROM social.hides h
JOIN social.comments c ON c.id = h.comment_id
WHERE h.id = ANY(sqlc.arg(hide_ids)::uuid[])
UNION ALL
SELECT h.id, e.id, 'FORUM_ENTRY'::text, '00000000-0000-0000-0000-000000000000'::uuid, e.store_id,
       (CASE WHEN e.deleted_at IS NULL THEN COALESCE(e.body, '') ELSE '' END)::text, h.reason_text
FROM social.hides h
JOIN social.forum_entries e ON e.id = h.forum_entry_id
WHERE h.id = ANY(sqlc.arg(hide_ids)::uuid[]);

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
