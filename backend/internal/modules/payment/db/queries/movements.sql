-- name: InsertMovement :one
INSERT INTO payment.movements (id, payment_order_id, kind, target_movement_id, amount, currency, destination_account_id, created_at, updated_at)
VALUES (sqlc.arg(id), sqlc.arg(payment_order_id), sqlc.arg(kind), sqlc.narg(target_movement_id), sqlc.arg(amount), sqlc.arg(currency), sqlc.narg(destination_account_id), sqlc.arg(now), sqlc.arg(now))
RETURNING *;

-- name: InsertAdoptedReversal :one
INSERT INTO payment.movements (id, payment_order_id, kind, target_movement_id, amount, currency, status, external_id, created_at, updated_at)
VALUES (sqlc.arg(id), sqlc.arg(payment_order_id), 'REVERSAL', sqlc.arg(target_movement_id), sqlc.arg(amount), sqlc.arg(currency), 'SUCCEEDED', sqlc.arg(external_id), sqlc.arg(now), sqlc.arg(now))
RETURNING *;

-- name: MovementByID :one
SELECT * FROM payment.movements WHERE id = $1;

-- name: LockMovement :one
SELECT * FROM payment.movements WHERE id = $1 FOR UPDATE;

-- name: UnsettledMovementByOrder :one
SELECT * FROM payment.movements WHERE payment_order_id = $1 AND status IN ('CALLING', 'ANOMALY');

-- name: MovedTotals :one
SELECT COALESCE(SUM(amount) FILTER (WHERE kind = 'TRANSFER'), 0)::bigint AS transferred,
       COALESCE(SUM(amount) FILTER (WHERE kind = 'REVERSAL'), 0)::bigint AS reversed,
       COALESCE((SELECT SUM(e.amount) FROM payment.external_payouts e WHERE e.payment_order_id = $1), 0)::bigint AS external
FROM payment.movements
WHERE payment_order_id = $1 AND status = 'SUCCEEDED';

-- name: ReversibleTransfers :many
SELECT t.id, t.external_id, (t.amount - COALESCE(r.reversed, 0))::bigint AS remaining
FROM payment.movements t
LEFT JOIN LATERAL (
    SELECT SUM(v.amount) AS reversed FROM payment.movements v WHERE v.target_movement_id = t.id AND v.status = 'SUCCEEDED'
) r ON true
WHERE t.payment_order_id = $1 AND t.kind = 'TRANSFER' AND t.status = 'SUCCEEDED' AND t.amount - COALESCE(r.reversed, 0) > 0
ORDER BY t.created_at, t.id;

-- name: TransferRemaining :one
SELECT (t.amount - COALESCE((SELECT SUM(v.amount) FROM payment.movements v WHERE v.target_movement_id = t.id AND v.status = 'SUCCEEDED'), 0))::bigint AS remaining
FROM payment.movements t
WHERE t.id = $1;

-- name: LatestDefiniteMovement :one
SELECT *
FROM payment.movements
WHERE payment_order_id = $1 AND (status = 'SUCCEEDED' OR (status = 'FAILED' AND failure_reason = 'PROVIDER_REFUSED'))
ORDER BY created_at DESC, id DESC
LIMIT 1;

-- name: RefusalStreak :one
SELECT COUNT(*) FILTER (WHERE x.in_streak)::int AS n,
       COALESCE(MAX(x.updated_at) FILTER (WHERE x.in_streak AND x.rn = 1), 'epoch'::timestamptz)::timestamptz AS last_at,
       COALESCE(MAX(x.failure_reason) FILTER (WHERE x.in_streak AND x.rn = 1), '')::text AS last_reason,
       COALESCE((ARRAY_AGG(x.id) FILTER (WHERE x.in_streak AND x.rn = 1))[1], '00000000-0000-0000-0000-000000000000'::uuid)::uuid AS last_id,
       COALESCE(bool_or(x.retry_approved_at IS NOT NULL) FILTER (WHERE x.in_streak AND x.rn = 1), false)::boolean AS last_approved
FROM (
    SELECT m.id, m.updated_at, m.failure_reason, m.retry_approved_at,
           row_number() OVER (ORDER BY m.created_at DESC, m.id DESC) AS rn,
           bool_and(m.status = 'FAILED' AND m.failure_reason IN ('THROTTLED', 'PLATFORM_BALANCE')) OVER (ORDER BY m.created_at DESC, m.id DESC) AS in_streak
    FROM payment.movements m
    WHERE m.payment_order_id = sqlc.arg(payment_order_id) AND m.kind = sqlc.arg(kind) AND m.status <> 'CALLING'
) x;

-- name: MarkMovementCalled :one
UPDATE payment.movements
SET send_count = send_count + 1,
    called_at = COALESCE(called_at, sqlc.arg(now)::timestamptz),
    updated_at = sqlc.arg(now)
WHERE id = sqlc.arg(id) AND status = 'CALLING'
RETURNING *;

-- name: SucceedMovement :one
UPDATE payment.movements
SET status = 'SUCCEEDED', external_id = sqlc.arg(external_id), failure_reason = NULL, provider_error_code = NULL, lookup_failures = 0, updated_at = sqlc.arg(now)
WHERE id = sqlc.arg(id) AND status = 'CALLING'
RETURNING *;

-- name: SucceedLateMovement :one
UPDATE payment.movements
SET status = 'SUCCEEDED', external_id = sqlc.arg(external_id), failure_reason = NULL, provider_error_code = NULL, retry_approved_at = NULL, lookup_failures = 0, updated_at = sqlc.arg(now)
WHERE id = sqlc.arg(id) AND status IN ('FAILED', 'ANOMALY')
RETURNING *;

-- name: FailMovement :one
UPDATE payment.movements
SET status = 'FAILED', failure_reason = sqlc.arg(failure_reason), provider_error_code = sqlc.narg(provider_error_code), updated_at = sqlc.arg(now)
WHERE id = sqlc.arg(id) AND status = 'CALLING'
RETURNING *;

-- name: AnomalyMovement :one
UPDATE payment.movements
SET status = 'ANOMALY', failure_reason = sqlc.arg(reason), updated_at = sqlc.arg(now)
WHERE id = sqlc.arg(id) AND status = 'CALLING'
RETURNING *;

-- name: BumpMovementLookupFailures :one
UPDATE payment.movements
SET lookup_failures = lookup_failures + 1, updated_at = sqlc.arg(now)
WHERE id = sqlc.arg(id) AND status = 'CALLING'
RETURNING lookup_failures;

-- name: ClearMovementLookupFailures :exec
UPDATE payment.movements SET lookup_failures = 0 WHERE id = sqlc.arg(id) AND status = 'CALLING' AND lookup_failures > 0;

-- name: ResolveMovementSucceeded :one
UPDATE payment.movements
SET status = 'SUCCEEDED', external_id = sqlc.arg(external_id), failure_reason = NULL, provider_error_code = NULL, lookup_failures = 0, updated_at = sqlc.arg(now)
WHERE id = sqlc.arg(id) AND status = 'ANOMALY'
RETURNING *;

-- name: ResolveMovementFailed :one
UPDATE payment.movements
SET status = 'FAILED', failure_reason = 'RESOLVED_FAILED', provider_error_code = NULL, updated_at = sqlc.arg(now)
WHERE id = sqlc.arg(id) AND status = 'ANOMALY'
RETURNING *;

-- name: ApproveMovementRetry :execrows
UPDATE payment.movements
SET retry_approved_at = sqlc.arg(now)::timestamptz, updated_at = sqlc.arg(now)
WHERE id = sqlc.arg(id) AND status = 'FAILED' AND failure_reason IN ('PROVIDER_REFUSED', 'THROTTLED', 'PLATFORM_BALANCE') AND retry_approved_at IS NULL;

-- name: ReversalExternalIDs :many
SELECT external_id FROM payment.movements WHERE kind = 'REVERSAL' AND external_id = ANY(sqlc.arg(external_ids)::text[]);

-- name: CallingMovementIDs :many
SELECT id
FROM payment.movements
WHERE status = 'CALLING' AND updated_at <= sqlc.arg(idle_before) AND id > sqlc.arg(after_id)
ORDER BY id
LIMIT sqlc.arg(batch);

-- name: LastRefusedMovements :many
SELECT DISTINCT ON (payment_order_id) *
FROM payment.movements
WHERE payment_order_id = ANY(sqlc.arg(order_ids)::uuid[]) AND status = 'FAILED' AND failure_reason IN ('PROVIDER_REFUSED', 'THROTTLED', 'PLATFORM_BALANCE')
ORDER BY payment_order_id, created_at DESC, id DESC;
