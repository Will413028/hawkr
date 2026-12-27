-- name: LockEvidenceSnapshotByHash :one
SELECT id, store_id, captured_at, content
FROM seller.evidence_snapshots
WHERE capture_id = sqlc.arg(capture_id) AND content_kind = 'STORE' AND content_id = sqlc.arg(store_id) AND content_sha256 = sqlc.arg(content_sha256)
FOR UPDATE;

-- name: InsertEvidenceSnapshot :execrows
INSERT INTO seller.evidence_snapshots (id, capture_id, content_kind, content_id, store_id, captured_at, content, content_sha256, created_at)
VALUES (sqlc.arg(id), sqlc.arg(capture_id), 'STORE', sqlc.arg(store_id), sqlc.arg(store_id), sqlc.arg(captured_at), sqlc.arg(content), sqlc.arg(content_sha256), sqlc.arg(created_at))
ON CONFLICT (capture_id, content_kind, content_id, content_sha256) DO NOTHING;

-- name: ListEvidenceSnapshotsByIDs :many
SELECT id, store_id, captured_at, content FROM seller.evidence_snapshots WHERE id = ANY(sqlc.arg(ids)::uuid[]) ORDER BY id;

-- name: LockEvidenceSnapshotByID :one
SELECT id FROM seller.evidence_snapshots WHERE id = sqlc.arg(id) FOR UPDATE;

-- name: ClaimOldEvidenceSnapshots :many
SELECT s.id, s.content, s.store_id
FROM seller.evidence_snapshots s
WHERE s.created_at <= sqlc.arg(older_than) AND s.id > sqlc.arg(after_id)
ORDER BY s.id FOR UPDATE OF s SKIP LOCKED LIMIT sqlc.arg(max_rows);

-- name: DeleteEvidenceSnapshot :exec
DELETE FROM seller.evidence_snapshots WHERE id = sqlc.arg(id);
