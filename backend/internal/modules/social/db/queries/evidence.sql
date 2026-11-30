-- name: InsertEvidenceSnapshot :execrows
INSERT INTO social.evidence_snapshots (
    id, source, source_id, content_kind, content_id, store_id, author_kind, author_id, captured_at, content, retain_until, created_at
)
VALUES (
    sqlc.arg(id), sqlc.arg(source), sqlc.arg(source_id), sqlc.arg(content_kind), sqlc.arg(content_id), sqlc.arg(store_id),
    sqlc.arg(author_kind), sqlc.arg(author_id), sqlc.arg(captured_at), sqlc.arg(content), sqlc.arg(retain_until), sqlc.arg(created_at)
)
ON CONFLICT (source, source_id, content_kind, content_id) DO NOTHING;

-- name: EvidenceSnapshotExists :one
SELECT EXISTS (
    SELECT 1 FROM social.evidence_snapshots
    WHERE source = sqlc.arg(source) AND source_id = sqlc.arg(source_id) AND content_kind = sqlc.arg(content_kind) AND content_id = sqlc.arg(content_id)
);

-- name: ListEvidenceExcerpts :many
SELECT source::text, source_id::uuid, content_kind::text, content_id::uuid, store_id::bigint, author_kind::text, author_id::bigint, captured_at::timestamptz, coalesce(content->>'authored_at', '')::text AS authored_at,
       left(content->>'body', sqlc.arg(excerpt_runes)::int) AS excerpt,
       jsonb_array_length(coalesce(content->'images', '[]'::jsonb))::int AS image_count, coalesce(content->>'post_id', '')::text AS post_id, coalesce(content->>'thread_id', '')::text AS thread_id
FROM social.evidence_snapshots
WHERE source = sqlc.arg(source) AND source_id = ANY(sqlc.arg(source_ids)::uuid[])
ORDER BY source_id, content_kind COLLATE "C", content_id;

-- name: ListEvidenceSnapshots :many
SELECT source, source_id, content_kind, content_id, store_id, author_kind, author_id, captured_at, content, retain_until
FROM social.evidence_snapshots
WHERE source = sqlc.arg(source) AND source_id = ANY(sqlc.arg(source_ids)::uuid[])
ORDER BY source_id, content_kind COLLATE "C", content_id;

-- name: LockEvidenceSnapshotsForSource :many
SELECT id, content, retain_until
FROM social.evidence_snapshots
WHERE source = sqlc.arg(source) AND source_id = sqlc.arg(source_id)
ORDER BY content_kind COLLATE "C", content_id
FOR UPDATE;

-- name: UpdateEvidenceSnapshotRetention :exec
UPDATE social.evidence_snapshots
SET retain_until = sqlc.arg(retain_until)
WHERE id = sqlc.arg(id);

-- name: ClaimExpiredEvidenceSnapshots :many
SELECT id, content
FROM social.evidence_snapshots
WHERE retain_until <= sqlc.arg(now)
ORDER BY retain_until, id
FOR UPDATE SKIP LOCKED
LIMIT sqlc.arg(max_rows);

-- name: ClaimUnheldEvidenceSnapshotsOfAuthor :many
SELECT id, content
FROM social.evidence_snapshots
WHERE author_kind = sqlc.arg(author_kind) AND author_id = sqlc.arg(author_id) AND retain_until IS NOT NULL AND retain_until <= sqlc.arg(now)
ORDER BY id
FOR UPDATE SKIP LOCKED
LIMIT sqlc.arg(max_rows);

-- name: DeleteEvidenceSnapshot :exec
DELETE FROM social.evidence_snapshots WHERE id = sqlc.arg(id);
-- name: LockHeldEvidenceSnapshotsOfStore :many
SELECT id, content, retain_until
FROM social.evidence_snapshots
WHERE store_id = sqlc.arg(store_id) AND retain_until IS NULL
ORDER BY id
FOR UPDATE;
