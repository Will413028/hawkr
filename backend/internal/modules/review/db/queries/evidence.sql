-- name: InsertEvidenceSnapshot :execrows
INSERT INTO review.evidence_snapshots (
    id, capture_id, content_kind, content_id, store_id, author_kind, author_id, captured_at, content, content_sha256, created_at
)
VALUES (
    sqlc.arg(id), sqlc.arg(capture_id), sqlc.arg(content_kind), sqlc.arg(content_id), sqlc.arg(store_id), sqlc.arg(author_kind), sqlc.arg(author_id),
    sqlc.arg(captured_at), sqlc.arg(content), sqlc.arg(content_sha256), sqlc.arg(created_at)
)
ON CONFLICT (capture_id, content_kind, content_id, content_sha256) DO NOTHING;

-- name: LockEvidenceSnapshotByHash :one
SELECT id, capture_id, content_kind, content_id, store_id, author_kind, author_id, captured_at, content
FROM review.evidence_snapshots
WHERE capture_id = sqlc.arg(capture_id) AND content_kind = sqlc.arg(content_kind) AND content_id = sqlc.arg(content_id) AND content_sha256 = sqlc.arg(content_sha256)
FOR UPDATE;

-- name: ListEvidenceExcerptsByIDs :many
SELECT id, content_kind::text, content_id::uuid, store_id::uuid, author_kind::text, author_id::uuid, captured_at::timestamptz, coalesce(content->>'authored_at', '')::text AS authored_at,
       left(content->>'body', sqlc.arg(excerpt_runes)::int) AS excerpt, jsonb_array_length(coalesce(content->'images', '[]'::jsonb))::int AS image_count
FROM review.evidence_snapshots WHERE id = ANY(sqlc.arg(ids)::uuid[]) ORDER BY id;

-- name: ListEvidenceSnapshotsByIDs :many
SELECT id, capture_id, content_kind, content_id, store_id, author_kind, author_id, captured_at, content
FROM review.evidence_snapshots WHERE id = ANY(sqlc.arg(ids)::uuid[]) ORDER BY id;

-- name: LockEvidenceSnapshotByID :one
SELECT id, content FROM review.evidence_snapshots WHERE id = sqlc.arg(id) FOR UPDATE;

-- name: ClaimOldEvidenceSnapshots :many
SELECT s.id, s.content, s.store_id, (CASE WHEN s.author_kind = 'BUYER' THEN s.author_id ELSE '00000000-0000-0000-0000-000000000000'::uuid END)::uuid AS author_buyer_id, COALESCE(r.buyer_id, '00000000-0000-0000-0000-000000000000'::uuid)::uuid AS review_buyer_id
FROM review.evidence_snapshots s
LEFT JOIN review.reviews r ON r.id = s.content_id
WHERE s.created_at <= sqlc.arg(older_than) AND s.id > sqlc.arg(after_id)
ORDER BY s.id FOR UPDATE OF s SKIP LOCKED LIMIT sqlc.arg(max_rows);

-- name: ClaimEvidenceSnapshotsOfAuthor :many
SELECT s.id, s.content, s.store_id, (CASE WHEN s.author_kind = 'BUYER' THEN s.author_id ELSE '00000000-0000-0000-0000-000000000000'::uuid END)::uuid AS author_buyer_id, COALESCE(r.buyer_id, '00000000-0000-0000-0000-000000000000'::uuid)::uuid AS review_buyer_id
FROM review.evidence_snapshots s
LEFT JOIN review.reviews r ON r.id = s.content_id
WHERE s.author_kind = 'BUYER' AND s.author_id = sqlc.arg(author_id) AND s.id > sqlc.arg(after_id)
ORDER BY s.id FOR UPDATE OF s SKIP LOCKED LIMIT sqlc.arg(max_rows);

-- name: DeleteEvidenceSnapshot :exec
DELETE FROM review.evidence_snapshots WHERE id = sqlc.arg(id);

-- name: ReplyForEvidence :one
SELECT id, buyer_id, store_id, product_id, reply_content, replied_at FROM review.reviews WHERE id = sqlc.arg(id);

-- name: LockReviewForEvidence :one
SELECT id FROM review.reviews WHERE id = sqlc.arg(id) FOR NO KEY UPDATE;

-- name: ReviewForEvidence :one
SELECT r.id, r.buyer_id, r.store_id, r.product_id, r.rating, r.content, r.created_at, r.reply_content,
       coalesce(array_agg(ri.asset_id ORDER BY ri.position) FILTER (WHERE ri.asset_id IS NOT NULL), '{}'::uuid[])::uuid[] AS asset_ids
FROM review.reviews r LEFT JOIN review.review_images ri ON ri.review_id = r.id WHERE r.id = sqlc.arg(id) GROUP BY r.id;
