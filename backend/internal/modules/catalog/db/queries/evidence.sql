-- name: InsertEvidenceSnapshot :execrows
INSERT INTO catalog.evidence_snapshots (
    id, source, source_id, product_id, store_id, captured_at, content_version, content, created_at
)
VALUES (
    sqlc.arg(id), sqlc.arg(source), sqlc.arg(source_id), sqlc.arg(product_id), sqlc.arg(store_id),
    sqlc.arg(captured_at), sqlc.arg(content_version), sqlc.arg(content), sqlc.arg(created_at)
)
ON CONFLICT (source, source_id, product_id) DO NOTHING;

-- name: GetEvidenceSnapshot :one
SELECT source, source_id, product_id, store_id, captured_at, content_version, content, retain_until
FROM catalog.evidence_snapshots
WHERE source = sqlc.arg(source) AND source_id = sqlc.arg(source_id) AND product_id = sqlc.arg(product_id);

-- name: ListEvidenceSnapshotsForSource :many
SELECT id, content, created_at
FROM catalog.evidence_snapshots
WHERE source = sqlc.arg(source) AND source_id = sqlc.arg(source_id)
ORDER BY product_id
FOR UPDATE;

-- name: UpdateEvidenceSnapshotRetention :exec
UPDATE catalog.evidence_snapshots
SET retain_until = sqlc.arg(retain_until)
WHERE id = sqlc.arg(id);

-- name: ClaimExpiredEvidenceSnapshots :many
SELECT id, content
FROM catalog.evidence_snapshots
WHERE retain_until <= sqlc.arg(now)
ORDER BY retain_until, id
FOR UPDATE SKIP LOCKED
LIMIT sqlc.arg(max_rows);

-- name: DeleteEvidenceSnapshot :exec
DELETE FROM catalog.evidence_snapshots WHERE id = sqlc.arg(id);
-- name: LockHeldEvidenceSnapshotsOfStore :many
SELECT id, content, retain_until
FROM catalog.evidence_snapshots
WHERE store_id = sqlc.arg(store_id) AND retain_until IS NULL
ORDER BY id
FOR UPDATE;
