-- name: PlaceHold :exec
INSERT INTO preservation.holds (subject_kind, owner_module, subject_id, holder_kind, holder_id, until, placed_at)
VALUES (sqlc.arg(subject_kind), sqlc.arg(owner_module), sqlc.arg(subject_id), sqlc.arg(holder_kind), sqlc.arg(holder_id), sqlc.narg(until), sqlc.arg(placed_at))
ON CONFLICT (subject_kind, owner_module, subject_id, holder_kind, holder_id) DO NOTHING;

-- name: SetHoldUntil :exec
UPDATE preservation.holds
SET until = sqlc.arg(until)
WHERE owner_module = sqlc.arg(owner_module) AND holder_kind = sqlc.arg(holder_kind) AND holder_id = sqlc.arg(holder_id);

-- name: ShortenHoldUntil :exec
UPDATE preservation.holds
SET until = sqlc.arg(until)
WHERE owner_module = sqlc.arg(owner_module) AND holder_kind = sqlc.arg(holder_kind) AND holder_id = sqlc.arg(holder_id)
  AND (until IS NULL OR until > sqlc.arg(until));

-- name: ReleaseHolder :exec
DELETE FROM preservation.holds
WHERE owner_module = sqlc.arg(owner_module) AND holder_kind = sqlc.arg(holder_kind) AND holder_id = sqlc.arg(holder_id);

-- name: ReleaseSubjectExcept :exec
DELETE FROM preservation.holds
WHERE subject_kind = sqlc.arg(subject_kind) AND owner_module = sqlc.arg(owner_module) AND subject_id = sqlc.arg(subject_id)
  AND holder_kind = sqlc.arg(holder_kind) AND NOT (holder_id = ANY(sqlc.arg(keep_holder_ids)::uuid[]));

-- name: ReleaseSnapshots :exec
DELETE FROM preservation.holds
WHERE subject_kind = sqlc.arg(subject_kind) AND owner_module = sqlc.arg(owner_module) AND subject_id = ANY(sqlc.arg(subject_ids)::text[]);

-- name: HeldSet :many
SELECT DISTINCT subject_id
FROM preservation.holds
WHERE subject_kind = sqlc.arg(subject_kind)
  AND owner_module = sqlc.arg(owner_module)
  AND subject_id = ANY(sqlc.arg(subject_ids)::text[])
  AND (sqlc.narg(holder_kinds)::text[] IS NULL OR holder_kind = ANY(sqlc.narg(holder_kinds)::text[]))
  AND (until IS NULL OR until > sqlc.arg(now_at)::timestamptz)
ORDER BY subject_id;

-- name: SetHoldIndefinite :exec
UPDATE preservation.holds
SET until = NULL
WHERE owner_module = sqlc.arg(owner_module) AND holder_kind = sqlc.arg(holder_kind) AND holder_id = sqlc.arg(holder_id);
