-- name: InsertEvidenceSnapshot :execrows
INSERT INTO im.evidence_snapshots (
    id, source, source_id, content_kind, content_id, store_id, author_kind, author_id, captured_at, content, retain_until, created_at
)
VALUES (
    sqlc.arg(id), sqlc.arg(source), sqlc.arg(source_id), sqlc.arg(content_kind), sqlc.arg(content_id), sqlc.arg(store_id),
    sqlc.arg(author_kind), sqlc.arg(author_id), sqlc.arg(captured_at), sqlc.arg(content), sqlc.arg(retain_until), sqlc.arg(created_at)
)
ON CONFLICT (source, source_id, content_kind, content_id) DO NOTHING;

-- name: EvidenceSnapshotExists :one
SELECT EXISTS (
    SELECT 1 FROM im.evidence_snapshots
    WHERE source = sqlc.arg(source) AND source_id = sqlc.arg(source_id) AND content_kind = sqlc.arg(content_kind) AND content_id = sqlc.arg(content_id)
);

-- name: ListEvidenceExcerpts :many
SELECT source::text, source_id::uuid, content_kind::text, content_id::uuid, store_id::bigint, author_kind::text, author_id::bigint, captured_at::timestamptz, coalesce(content->>'authored_at', '')::text AS authored_at,
       left(content->>'body', sqlc.arg(excerpt_runes)::int) AS excerpt,
       jsonb_array_length(coalesce(content->'images', '[]'::jsonb))::int AS image_count
FROM im.evidence_snapshots
WHERE source = sqlc.arg(source) AND source_id = ANY(sqlc.arg(source_ids)::uuid[])
ORDER BY source_id, content_kind COLLATE "C", content_id;

-- name: ListEvidenceSnapshots :many
SELECT source, source_id, content_kind, content_id, store_id, author_kind, author_id, captured_at, content, retain_until
FROM im.evidence_snapshots
WHERE source = sqlc.arg(source) AND source_id = ANY(sqlc.arg(source_ids)::uuid[])
ORDER BY source_id, content_kind COLLATE "C", content_id;

-- name: LockEvidenceSnapshotsForSource :many
SELECT id, content, retain_until
FROM im.evidence_snapshots
WHERE source = sqlc.arg(source) AND source_id = sqlc.arg(source_id)
ORDER BY content_kind COLLATE "C", content_id
FOR UPDATE;

-- name: UpdateEvidenceSnapshotRetention :exec
UPDATE im.evidence_snapshots
SET retain_until = sqlc.arg(retain_until)
WHERE id = sqlc.arg(id);

-- name: ClaimExpiredEvidenceSnapshots :many
SELECT id, content
FROM im.evidence_snapshots
WHERE retain_until <= sqlc.arg(now)
ORDER BY retain_until, id
FOR UPDATE SKIP LOCKED
LIMIT sqlc.arg(max_rows);

-- name: ClaimUnheldEvidenceSnapshotsOfAuthor :many
SELECT id, content
FROM im.evidence_snapshots
WHERE author_kind = sqlc.arg(author_kind) AND author_id = sqlc.arg(author_id) AND retain_until IS NOT NULL AND retain_until <= sqlc.arg(now)
ORDER BY id
FOR UPDATE SKIP LOCKED
LIMIT sqlc.arg(max_rows);

-- name: DeleteEvidenceSnapshot :exec
DELETE FROM im.evidence_snapshots WHERE id = sqlc.arg(id);

-- name: MessageForEvidence :one
SELECT m.id, m.sender_kind, m.message_type, m.content, m.image_asset_id, m.created_at, m.erased_at, m.conversation_id, c.buyer_id, c.store_id
FROM im.messages AS m
JOIN im.conversations AS c ON c.id = m.conversation_id
WHERE m.id = sqlc.arg(id);
-- name: LockHeldEvidenceSnapshotsOfStore :many
SELECT id, content, retain_until
FROM im.evidence_snapshots
WHERE store_id = sqlc.arg(store_id) AND retain_until IS NULL
ORDER BY id
FOR UPDATE;
