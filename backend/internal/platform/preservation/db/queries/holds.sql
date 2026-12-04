-- name: PlaceHold :exec
INSERT INTO preservation.holds (owner_module, snapshot_id, holder_kind, holder_id, until, placed_at)
VALUES ($1, $2, $3, $4, NULL, $5)
ON CONFLICT (owner_module, snapshot_id, holder_kind, holder_id) DO NOTHING;

-- name: SetHoldUntil :exec
UPDATE preservation.holds
SET until = $4
WHERE owner_module = $1 AND holder_kind = $2 AND holder_id = $3;

-- name: ReleaseHolder :exec
DELETE FROM preservation.holds
WHERE owner_module = $1 AND holder_kind = $2 AND holder_id = $3;

-- name: HeldSet :many
SELECT DISTINCT snapshot_id
FROM preservation.holds
WHERE owner_module = sqlc.arg(owner_module)
  AND snapshot_id = ANY(sqlc.arg(snapshot_ids)::uuid[])
  AND (until IS NULL OR until > sqlc.arg(now_at))
ORDER BY snapshot_id;

