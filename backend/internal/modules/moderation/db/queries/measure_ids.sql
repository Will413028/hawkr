-- name: ActiveMeasureIDs :many
SELECT e.id::uuid AS id
FROM moderation.active_measures(sqlc.arg(now)::timestamptz) e
WHERE sqlc.narg(account_id)::bigint IS NULL OR e.account_id = sqlc.narg(account_id)::bigint;

-- name: ScheduledMeasureIDs :many
WITH timed AS (
  SELECT m.id
  FROM moderation.measures m
  WHERE m.ends_at > sqlc.arg(now)::timestamptz
    AND m.status = 'ENFORCED' AND m.kind IN ('SUSPENSION', 'TERMINATION') AND m.starts_at > sqlc.arg(now)::timestamptz
    AND (sqlc.narg(account_id)::bigint IS NULL OR m.account_id = sqlc.narg(account_id)::bigint)
), open_ended AS (
  SELECT m.id
  FROM moderation.measures m
  WHERE m.ends_at IS NULL
    AND m.status = 'ENFORCED' AND m.kind IN ('SUSPENSION', 'TERMINATION') AND m.starts_at > sqlc.arg(now)::timestamptz
    AND (sqlc.narg(account_id)::bigint IS NULL OR m.account_id = sqlc.narg(account_id)::bigint)
)
SELECT id::uuid AS id FROM (SELECT id FROM timed UNION ALL SELECT id FROM open_ended) e;
