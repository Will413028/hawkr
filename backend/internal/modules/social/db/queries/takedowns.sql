
-- name: InsertTakedowns :many
INSERT INTO social.content_takedowns (measure_id, post_id, comment_id, forum_entry_id)
SELECT sqlc.arg(measure_id)::uuid, p, NULL::uuid, NULL::uuid FROM unnest(sqlc.arg(post_ids)::uuid[]) AS p
UNION ALL
SELECT sqlc.arg(measure_id)::uuid, NULL::uuid, c, NULL::uuid FROM unnest(sqlc.arg(comment_ids)::uuid[]) AS c
UNION ALL
SELECT sqlc.arg(measure_id)::uuid, NULL::uuid, NULL::uuid, f FROM unnest(sqlc.arg(forum_entry_ids)::uuid[]) AS f
RETURNING post_id, comment_id, forum_entry_id;

-- name: InvalidTakedownContents :many
SELECT 'POST'::text AS content_kind, p::uuid AS content_id FROM unnest(sqlc.arg(post_ids)::uuid[]) AS p
WHERE EXISTS (SELECT 1 FROM social.posts AS x WHERE x.id = p AND x.store_id <> sqlc.arg(store_id)::bigint)
UNION ALL
SELECT 'COMMENT'::text, c::uuid FROM unnest(sqlc.arg(comment_ids)::uuid[]) AS c
WHERE EXISTS (SELECT 1 FROM social.comments AS x WHERE x.id = c AND NOT (x.actor_kind = 'STORE' AND x.actor_id = sqlc.arg(store_id)::bigint))
UNION ALL
SELECT 'FORUM_ENTRY'::text, f::uuid FROM unnest(sqlc.arg(forum_entry_ids)::uuid[]) AS f
WHERE EXISTS (SELECT 1 FROM social.forum_entries AS x WHERE x.id = f AND NOT (x.actor_kind = 'STORE' AND x.actor_id = sqlc.arg(store_id)::bigint))
ORDER BY 1, 2;

-- name: InvalidBuyerTakedownContents :many
SELECT 'COMMENT'::text AS content_kind, c::uuid AS content_id FROM unnest(sqlc.arg(comment_ids)::uuid[]) AS c
WHERE EXISTS (SELECT 1 FROM social.comments AS x WHERE x.id = c AND NOT (x.actor_kind = 'BUYER' AND x.actor_id = sqlc.arg(buyer_id)::bigint))
UNION ALL
SELECT 'FORUM_ENTRY'::text, f::uuid FROM unnest(sqlc.arg(forum_entry_ids)::uuid[]) AS f
WHERE EXISTS (SELECT 1 FROM social.forum_entries AS x WHERE x.id = f AND NOT (x.actor_kind = 'BUYER' AND x.actor_id = sqlc.arg(buyer_id)::bigint))
ORDER BY 1, 2;

-- name: ContentPreviewsByIDs :many
SELECT c.id AS content_id, 'COMMENT'::text AS content_kind, c.post_id, 0::bigint AS store_id,
       (CASE WHEN c.deleted_at IS NULL THEN COALESCE(c.body, '') ELSE '' END)::text AS body
FROM social.comments c
WHERE c.id = ANY(sqlc.arg(ids)::uuid[])
UNION ALL
SELECT e.id, 'FORUM_ENTRY'::text, '00000000-0000-0000-0000-000000000000'::uuid, e.store_id,
       (CASE WHEN e.deleted_at IS NULL THEN COALESCE(e.body, '') ELSE '' END)::text
FROM social.forum_entries e
WHERE e.id = ANY(sqlc.arg(ids)::uuid[]);

-- name: GoneTakedownContents :many
SELECT 'POST'::text AS content_kind, p::uuid AS content_id FROM unnest(sqlc.arg(post_ids)::uuid[]) AS p
WHERE NOT EXISTS (SELECT 1 FROM social.posts AS x WHERE x.id = p AND x.deleted_at IS NULL)
UNION ALL
SELECT 'COMMENT'::text, c::uuid FROM unnest(sqlc.arg(comment_ids)::uuid[]) AS c
WHERE NOT EXISTS (SELECT 1 FROM social.comments AS x WHERE x.id = c AND x.deleted_at IS NULL)
UNION ALL
SELECT 'FORUM_ENTRY'::text, f::uuid FROM unnest(sqlc.arg(forum_entry_ids)::uuid[]) AS f
WHERE NOT EXISTS (SELECT 1 FROM social.forum_entries AS x WHERE x.id = f AND x.deleted_at IS NULL)
ORDER BY 1, 2;

-- name: TakedownsOfMeasure :many
SELECT post_id, comment_id, forum_entry_id FROM social.content_takedowns
WHERE measure_id = sqlc.arg(measure_id);

-- name: TakedownMeasuresOfPosts :many
SELECT post_id, measure_id FROM social.content_takedowns
WHERE post_id = ANY(sqlc.arg(post_ids)::uuid[])
ORDER BY post_id;

-- name: DeleteTakedownsOfMeasure :execrows
DELETE FROM social.content_takedowns WHERE measure_id = sqlc.arg(measure_id);

-- name: LockCommentsByID :many
SELECT id FROM social.comments WHERE id = ANY(sqlc.arg(ids)::uuid[]) ORDER BY id FOR NO KEY UPDATE;

-- name: LockForumEntriesByID :many
SELECT id FROM social.forum_entries WHERE id = ANY(sqlc.arg(ids)::uuid[]) ORDER BY id FOR NO KEY UPDATE;

-- name: TakedownPostStores :many
SELECT p.id, p.store_id FROM social.posts AS p WHERE p.id = ANY(sqlc.arg(post_ids)::uuid[])
UNION
SELECT p.id, p.store_id FROM social.comments AS c JOIN social.posts AS p ON p.id = c.post_id WHERE c.id = ANY(sqlc.arg(comment_ids)::uuid[])
ORDER BY 1;

-- name: TakedownForumStores :many
SELECT DISTINCT store_id FROM social.forum_entries WHERE id = ANY(sqlc.arg(ids)::uuid[]) ORDER BY store_id;

-- name: TakedownContentVisible :one
SELECT (EXISTS (SELECT 1 FROM social.comments AS c JOIN social.posts AS p ON p.id = c.post_id
                WHERE c.id = sqlc.arg(id)::uuid AND c.counted AND p.deleted_at IS NULL)
        OR EXISTS (SELECT 1 FROM social.forum_entries AS e WHERE e.id = sqlc.arg(id)::uuid AND e.counted))::boolean;
