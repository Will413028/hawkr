-- name: InsertAccountSuspension :execrows
INSERT INTO identity.account_suspensions (measure_id, account_id, suspended_at, ends_at)
VALUES (sqlc.arg(measure_id), sqlc.arg(account_id), sqlc.arg(now)::timestamptz, sqlc.narg(ends_at))
ON CONFLICT (measure_id) DO NOTHING;

-- name: RescheduleAccountSuspension :execrows
UPDATE identity.account_suspensions
SET ends_at = sqlc.narg(ends_at)
WHERE measure_id = sqlc.arg(measure_id) AND account_id = sqlc.arg(account_id) AND released_at IS NULL;

-- name: ReleaseAccountSuspension :execrows
UPDATE identity.account_suspensions
SET released_at = sqlc.arg(now)::timestamptz
WHERE measure_id = sqlc.arg(measure_id) AND account_id = sqlc.arg(account_id) AND released_at IS NULL;

-- name: ReleaseAllAccountSuspensions :execrows
UPDATE identity.account_suspensions
SET released_at = sqlc.arg(now)::timestamptz
WHERE account_id = sqlc.arg(account_id) AND released_at IS NULL;

-- name: CurrentAccountSuspension :one
SELECT * FROM identity.account_suspensions
WHERE account_id = sqlc.arg(account_id) AND released_at IS NULL AND (ends_at IS NULL OR ends_at > sqlc.arg(now)::timestamptz)
ORDER BY suspended_at, measure_id
LIMIT 1;

-- name: SuspendedAccountIDs :many
SELECT DISTINCT account_id FROM identity.account_suspensions
WHERE account_id = ANY(sqlc.arg(account_ids)::bigint[]) AND released_at IS NULL AND (ends_at IS NULL OR ends_at > sqlc.arg(now)::timestamptz);
