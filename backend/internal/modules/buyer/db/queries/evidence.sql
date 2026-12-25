-- name: BuyerForEvidence :one
SELECT display_name, avatar_asset_id
FROM buyer.buyers
WHERE buyer_id = sqlc.arg(buyer_id) AND status <> 'CLOSED' AND pii_cleared_at IS NULL
FOR NO KEY UPDATE;

-- name: LockEvidenceSnapshotByHash :one
SELECT id, capture_id, content_kind, content_id, buyer_id, captured_at, content
FROM buyer.evidence_snapshots
WHERE capture_id = sqlc.arg(capture_id) AND content_kind = 'BUYER' AND content_id = sqlc.arg(buyer_id) AND content_sha256 = sqlc.arg(content_sha256)
FOR UPDATE;

-- name: InsertEvidenceSnapshot :execrows
INSERT INTO buyer.evidence_snapshots (id, capture_id, content_kind, content_id, buyer_id, captured_at, content, content_sha256, created_at)
VALUES (sqlc.arg(id), sqlc.arg(capture_id), 'BUYER', sqlc.arg(buyer_id), sqlc.arg(buyer_id), sqlc.arg(captured_at), sqlc.arg(content), sqlc.arg(content_sha256), sqlc.arg(created_at))
ON CONFLICT (capture_id, content_kind, content_id, content_sha256) DO NOTHING;

-- name: ListEvidenceSnapshotsByIDs :many
SELECT id, capture_id, content_kind, content_id, buyer_id, captured_at, content FROM buyer.evidence_snapshots WHERE id = ANY(sqlc.arg(ids)::uuid[]) ORDER BY id;

-- name: LockEvidenceSnapshotByID :one
SELECT id, content FROM buyer.evidence_snapshots WHERE id = sqlc.arg(id) FOR UPDATE;

-- name: ClaimOldEvidenceSnapshots :many
SELECT s.id, s.content, s.buyer_id
FROM buyer.evidence_snapshots s
WHERE s.created_at <= sqlc.arg(older_than) AND s.id > sqlc.arg(after_id)
ORDER BY s.id FOR UPDATE OF s SKIP LOCKED LIMIT sqlc.arg(max_rows);

-- name: ClaimEvidenceSnapshotsOfBuyer :many
SELECT s.id, s.content, s.buyer_id
FROM buyer.evidence_snapshots s
WHERE s.buyer_id = sqlc.arg(buyer_id) AND s.id > sqlc.arg(after_id)
ORDER BY s.id FOR UPDATE OF s SKIP LOCKED LIMIT sqlc.arg(max_rows);

-- name: DeleteEvidenceSnapshot :exec
DELETE FROM buyer.evidence_snapshots WHERE id = sqlc.arg(id);
