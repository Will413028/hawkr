-- name: InsertEvidenceSnapshot :execrows
INSERT INTO social.evidence_snapshots (
    id, capture_id, content_kind, content_id, store_id, author_kind, author_id, captured_at, content, content_sha256, created_at
)
VALUES (
    sqlc.arg(id), sqlc.arg(capture_id), sqlc.arg(content_kind), sqlc.arg(content_id), sqlc.arg(store_id), sqlc.arg(author_kind), sqlc.arg(author_id),
    sqlc.arg(captured_at), sqlc.arg(content), sqlc.arg(content_sha256), sqlc.arg(created_at)
)
ON CONFLICT (capture_id, content_kind, content_id, content_sha256) DO NOTHING;

-- name: LockEvidenceSnapshotByHash :one
SELECT id, capture_id, content_kind, content_id, store_id, author_kind, author_id, captured_at, content
FROM social.evidence_snapshots
WHERE capture_id = sqlc.arg(capture_id) AND content_kind = sqlc.arg(content_kind) AND content_id = sqlc.arg(content_id) AND content_sha256 = sqlc.arg(content_sha256)
FOR UPDATE;

-- name: ListEvidenceExcerptsByIDs :many
SELECT id, content_kind::text, content_id::uuid, store_id::uuid, author_kind::text, author_id::uuid, captured_at::timestamptz, coalesce(content->>'authored_at', '')::text AS authored_at,
       left(content->>'body', sqlc.arg(excerpt_runes)::int) AS excerpt,
       jsonb_array_length(coalesce(content->'images', '[]'::jsonb))::int AS image_count, coalesce(content->>'post_id', '')::text AS post_id, coalesce(content->>'thread_id', '')::text AS thread_id
FROM social.evidence_snapshots
WHERE id = ANY(sqlc.arg(ids)::uuid[])
ORDER BY id;

-- name: ListEvidenceSnapshotsByIDs :many
SELECT id, capture_id, content_kind, content_id, store_id, author_kind, author_id, captured_at, content
FROM social.evidence_snapshots
WHERE id = ANY(sqlc.arg(ids)::uuid[])
ORDER BY id;

-- name: LockEvidenceSnapshotByID :one
SELECT id, content
FROM social.evidence_snapshots
WHERE id = sqlc.arg(id)
FOR UPDATE;

-- name: ClaimOldEvidenceSnapshots :many
SELECT s.id, s.content, s.store_id, (CASE WHEN s.author_kind = 'BUYER' THEN s.author_id ELSE '00000000-0000-0000-0000-000000000000'::uuid END)::uuid AS author_buyer_id
FROM social.evidence_snapshots s
WHERE s.created_at <= sqlc.arg(older_than) AND s.id > sqlc.arg(after_id)
ORDER BY s.id
FOR UPDATE OF s SKIP LOCKED
LIMIT sqlc.arg(max_rows);

-- name: ClaimEvidenceSnapshotsOfAuthor :many
SELECT s.id, s.content, s.store_id, (CASE WHEN s.author_kind = 'BUYER' THEN s.author_id ELSE '00000000-0000-0000-0000-000000000000'::uuid END)::uuid AS author_buyer_id
FROM social.evidence_snapshots s
WHERE s.author_kind = sqlc.arg(author_kind) AND s.author_id = sqlc.arg(author_id) AND s.id > sqlc.arg(after_id)
ORDER BY s.id
FOR UPDATE OF s SKIP LOCKED
LIMIT sqlc.arg(max_rows);

-- name: DeleteEvidenceSnapshot :exec
DELETE FROM social.evidence_snapshots WHERE id = sqlc.arg(id);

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
