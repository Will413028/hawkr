-- name: InsertEvidenceSnapshot :execrows
INSERT INTO catalog.evidence_snapshots (
    id, capture_id, content_kind, content_id, product_id, store_id, captured_at, content_version, content, content_sha256, created_at
)
VALUES (
    sqlc.arg(id), sqlc.arg(capture_id), 'PRODUCT', sqlc.arg(product_id), sqlc.arg(product_id), sqlc.arg(store_id),
    sqlc.arg(captured_at), sqlc.arg(content_version), sqlc.arg(content), sqlc.arg(content_sha256), sqlc.arg(created_at)
)
ON CONFLICT (capture_id, content_kind, content_id, content_sha256) DO NOTHING;

-- name: GetEvidenceSnapshot :one
SELECT id, capture_id, content_kind, content_id, product_id, store_id, captured_at, content_version, content, content_sha256, created_at
FROM catalog.evidence_snapshots WHERE id = sqlc.arg(id);

-- name: ListEvidenceSnapshotsByIDs :many
SELECT id, capture_id, content_kind, content_id, product_id, store_id, captured_at, content_version, content, content_sha256, created_at
FROM catalog.evidence_snapshots WHERE id = ANY(sqlc.arg(ids)::uuid[])
ORDER BY id;

-- name: LockEvidenceSnapshotByHash :one
SELECT id, capture_id, content_kind, content_id, product_id, store_id, captured_at, content_version, content
FROM catalog.evidence_snapshots
WHERE capture_id = sqlc.arg(capture_id) AND content_kind = 'PRODUCT' AND content_id = sqlc.arg(product_id) AND content_sha256 = sqlc.arg(content_sha256)
FOR UPDATE;

-- name: LockEvidenceSnapshotByID :one
SELECT id, content FROM catalog.evidence_snapshots WHERE id = sqlc.arg(id) FOR UPDATE;

-- name: LockEvidenceSnapshotsOfCapture :many
SELECT id, content_id
FROM catalog.evidence_snapshots
WHERE capture_id = sqlc.arg(capture_id) AND content_kind = 'PRODUCT' AND content_id = ANY(sqlc.arg(product_ids)::uuid[])
ORDER BY id
FOR UPDATE;

-- name: ClaimOldEvidenceSnapshots :many
SELECT s.id, s.content, s.store_id
FROM catalog.evidence_snapshots s
WHERE s.created_at <= sqlc.arg(older_than) AND s.id > sqlc.arg(after_id)
ORDER BY s.id FOR UPDATE OF s SKIP LOCKED LIMIT sqlc.arg(max_rows);

-- name: DeleteEvidenceSnapshot :exec
DELETE FROM catalog.evidence_snapshots WHERE id = sqlc.arg(id);
