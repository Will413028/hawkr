-- name: InsertEvidenceSnapshot :execrows
INSERT INTO im.evidence_snapshots (
    id, capture_id, content_kind, content_id, store_id, author_kind, author_id, captured_at, content, content_sha256, created_at
)
VALUES (
    sqlc.arg(id), sqlc.arg(capture_id), sqlc.arg(content_kind), sqlc.arg(content_id), sqlc.arg(store_id), sqlc.arg(author_kind), sqlc.arg(author_id),
    sqlc.arg(captured_at), sqlc.arg(content), sqlc.arg(content_sha256), sqlc.arg(created_at)
)
ON CONFLICT (capture_id, content_kind, content_id, content_sha256) DO NOTHING;

-- name: LockReportTarget :one
SELECT id FROM im.messages WHERE id = sqlc.arg(id) FOR NO KEY UPDATE;

-- name: LockEvidenceSnapshotByHash :one
SELECT id, capture_id, content_kind, content_id, store_id, author_kind, author_id, captured_at, content
FROM im.evidence_snapshots
WHERE capture_id = sqlc.arg(capture_id) AND content_kind = sqlc.arg(content_kind) AND content_id = sqlc.arg(content_id) AND content_sha256 = sqlc.arg(content_sha256)
FOR UPDATE;

-- name: ListEvidenceExcerptsByIDs :many
SELECT id, content_kind::text, content_id::uuid, store_id::uuid, author_kind::text, author_id::uuid, captured_at::timestamptz, coalesce(content->>'authored_at', '')::text AS authored_at,
       left(content->>'body', sqlc.arg(excerpt_runes)::int) AS excerpt,
       jsonb_array_length(coalesce(content->'images', '[]'::jsonb))::int AS image_count
FROM im.evidence_snapshots
WHERE id = ANY(sqlc.arg(ids)::uuid[])
ORDER BY id;

-- name: ListEvidenceSnapshotsByIDs :many
SELECT id, capture_id, content_kind, content_id, store_id, author_kind, author_id, captured_at, content
FROM im.evidence_snapshots WHERE id = ANY(sqlc.arg(ids)::uuid[]) ORDER BY id;

-- name: LockEvidenceSnapshotByID :one
SELECT id, content FROM im.evidence_snapshots WHERE id = sqlc.arg(id) FOR UPDATE;

-- name: ClaimOldEvidenceSnapshots :many
SELECT s.id, s.content, s.store_id, (CASE WHEN s.author_kind = 'BUYER' THEN s.author_id ELSE '00000000-0000-0000-0000-000000000000'::uuid END)::uuid AS author_buyer_id, COALESCE(c.buyer_id, '00000000-0000-0000-0000-000000000000'::uuid)::uuid AS conversation_buyer_id
FROM im.evidence_snapshots s
LEFT JOIN im.conversations c ON c.id = (s.content ->> 'conversation_id')::uuid
WHERE s.created_at <= sqlc.arg(older_than) AND s.id > sqlc.arg(after_id)
ORDER BY s.id FOR UPDATE OF s SKIP LOCKED LIMIT sqlc.arg(max_rows);

-- name: ClaimEvidenceSnapshotsOfAuthor :many
SELECT s.id, s.content, s.store_id, (CASE WHEN s.author_kind = 'BUYER' THEN s.author_id ELSE '00000000-0000-0000-0000-000000000000'::uuid END)::uuid AS author_buyer_id, COALESCE(c.buyer_id, '00000000-0000-0000-0000-000000000000'::uuid)::uuid AS conversation_buyer_id
FROM im.evidence_snapshots s
LEFT JOIN im.conversations c ON c.id = (s.content ->> 'conversation_id')::uuid
WHERE s.author_kind = sqlc.arg(author_kind) AND s.author_id = sqlc.arg(author_id) AND s.id > sqlc.arg(after_id)
ORDER BY s.id FOR UPDATE OF s SKIP LOCKED LIMIT sqlc.arg(max_rows);

-- name: DeleteEvidenceSnapshot :exec
DELETE FROM im.evidence_snapshots WHERE id = sqlc.arg(id);

-- name: MessageForEvidence :one
SELECT m.id, m.seq, m.sender_kind, m.message_type, m.content, m.image_asset_id, m.created_at, m.erased_at, m.conversation_id, c.buyer_id, c.store_id,
       CASE WHEN m.sender_kind = 'BUYER'
            THEN EXISTS (SELECT 1 FROM buyer.pub_closed_buyers() AS cb WHERE cb.buyer_id = c.buyer_id)
            ELSE EXISTS (SELECT 1 FROM seller.pub_retired_stores() AS rs WHERE rs.store_id = c.store_id)
       END::boolean AS author_gone
FROM im.messages AS m JOIN im.conversations AS c ON c.id = m.conversation_id WHERE m.id = sqlc.arg(id);
