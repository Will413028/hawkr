-- name: RefundByID :one
SELECT *
FROM payment.refunds
WHERE id = $1;

-- name: LockRefund :one
SELECT *
FROM payment.refunds
WHERE id = $1
FOR UPDATE;

-- name: RefundByRequestKey :one
SELECT *
FROM payment.refunds
WHERE payment_order_id = sqlc.arg(payment_order_id) AND request_key = sqlc.arg(request_key);

-- name: InsertRefund :one
INSERT INTO payment.refunds (id, payment_order_id, request_key, amount, currency, auto, settlement_currency, settlement_amount, exchange_rate, created_at, updated_at)
VALUES (sqlc.arg(id), sqlc.arg(payment_order_id), sqlc.arg(request_key), sqlc.arg(amount), sqlc.arg(currency), sqlc.arg(auto), sqlc.narg(settlement_currency), sqlc.narg(settlement_amount), sqlc.narg(exchange_rate)::numeric, sqlc.arg(now), sqlc.arg(now))
RETURNING *;

-- name: InsertRefundAttempt :one
INSERT INTO payment.refund_attempts (id, refund_id, created_at)
VALUES (sqlc.arg(id), sqlc.arg(refund_id), sqlc.arg(now))
RETURNING *;

-- name: OpenRefundAttempt :one
SELECT *
FROM payment.refund_attempts
WHERE refund_id = sqlc.arg(refund_id) AND closed_at IS NULL;

-- name: CloseRefundAttempt :one
UPDATE payment.refund_attempts
SET closed_at = sqlc.arg(now)
WHERE id = sqlc.arg(id) AND refund_id = sqlc.arg(refund_id) AND closed_at IS NULL
RETURNING *;

-- name: MarkRefundCalled :one
WITH pending AS (
    UPDATE payment.refunds AS ref
    SET updated_at = sqlc.arg(now)
    WHERE ref.id = sqlc.arg(refund_id) AND ref.status = 'PENDING'
    RETURNING ref.id
)
UPDATE payment.refund_attempts a
SET called_at = COALESCE(a.called_at, sqlc.arg(now)::timestamptz)
FROM pending p
WHERE a.refund_id = p.id AND a.closed_at IS NULL
RETURNING a.*;

-- name: SettleRefundAttempt :exec
UPDATE payment.refund_attempts
SET called_at = COALESCE(called_at, sqlc.arg(now)::timestamptz),
    lookup_failures = 0,
    external_refund_id = sqlc.arg(external_refund_id),
    state = sqlc.arg(state)
WHERE refund_id = sqlc.arg(refund_id) AND closed_at IS NULL;

-- name: ApplyRefundSnapshot :one
UPDATE payment.refunds
SET status = sqlc.arg(status),
    external_refund_id = sqlc.arg(external_refund_id),
    failure_reason = sqlc.narg(failure_reason),
    updated_at = sqlc.arg(now)
WHERE id = sqlc.arg(id) AND status IN ('PENDING', 'REFUNDING')
  AND (external_refund_id IS NULL OR external_refund_id = sqlc.arg(external_refund_id))
RETURNING *;

-- name: FailSucceededRefund :one
UPDATE payment.refunds
SET status = 'FAILED',
    failure_reason = sqlc.arg(failure_reason),
    updated_at = sqlc.arg(now)
WHERE id = sqlc.arg(id) AND status = 'SUCCEEDED' AND external_refund_id = sqlc.arg(external_refund_id)
RETURNING *;

-- name: FailRefundCall :one
UPDATE payment.refunds
SET status = 'FAILED',
    failure_reason = sqlc.arg(failure_reason),
    updated_at = sqlc.arg(now)
WHERE id = sqlc.arg(id) AND status = 'PENDING'
RETURNING *;

-- name: TouchPendingRefund :exec
UPDATE payment.refunds
SET updated_at = sqlc.arg(now)
WHERE id = sqlc.arg(id) AND status = 'PENDING';

-- name: BumpRefundLookupFailures :one
WITH pending AS (
    UPDATE payment.refunds AS ref
    SET updated_at = sqlc.arg(now)
    WHERE ref.id = sqlc.arg(refund_id) AND ref.status = 'PENDING'
    RETURNING ref.id
)
UPDATE payment.refund_attempts a
SET lookup_failures = a.lookup_failures + 1
FROM pending p
WHERE a.refund_id = p.id AND a.closed_at IS NULL
RETURNING a.lookup_failures;

-- name: ClearRefundLookupFailures :exec
UPDATE payment.refund_attempts
SET lookup_failures = 0
WHERE refund_id = sqlc.arg(refund_id) AND closed_at IS NULL AND lookup_failures > 0;

-- name: AnomalyRefund :one
UPDATE payment.refunds
SET status = 'ANOMALY',
    failure_reason = sqlc.arg(reason),
    updated_at = sqlc.arg(now)
WHERE id = sqlc.arg(id) AND status IN ('PENDING', 'REFUNDING')
RETURNING *;

-- name: ResolveRefundRefunding :one
UPDATE payment.refunds
SET status = 'REFUNDING',
    external_refund_id = sqlc.arg(external_refund_id),
    failure_reason = NULL,
    updated_at = sqlc.arg(now)
WHERE id = sqlc.arg(id) AND status = 'ANOMALY'
RETURNING *;

-- name: ResolveRefundCallFailed :one
UPDATE payment.refunds
SET status = 'FAILED',
    failure_reason = sqlc.arg(failure_reason),
    updated_at = sqlc.arg(now)
WHERE id = sqlc.arg(id) AND status = 'ANOMALY'
RETURNING *;

-- name: RefundByExternal :one
SELECT r.*
FROM payment.refunds r
JOIN payment.payment_orders o ON o.id = r.payment_order_id
JOIN payment.payments p ON p.id = o.payment_id
WHERE p.provider = sqlc.arg(provider) AND r.external_refund_id = sqlc.arg(external_refund_id);

-- name: RefundIDsByExternal :many
SELECT r.id
FROM payment.refunds r
JOIN payment.payment_orders o ON o.id = r.payment_order_id
JOIN payment.payments p ON p.id = o.payment_id
WHERE p.provider = sqlc.arg(provider) AND r.external_refund_id = ANY(sqlc.arg(external_refund_ids)::text[]);

-- name: CallableRefundIDs :many
SELECT id
FROM payment.refunds
WHERE status = 'PENDING' AND updated_at <= sqlc.arg(idle_before) AND id > sqlc.arg(after_id)
ORDER BY id
LIMIT sqlc.arg(batch);

-- name: RefundingRefundIDs :many
SELECT id
FROM payment.refunds
WHERE status = 'REFUNDING' AND updated_at <= sqlc.arg(idle_before) AND id > sqlc.arg(after_id)
ORDER BY id
LIMIT sqlc.arg(batch);

-- name: RefundsByRequestKeys :many
SELECT sqlc.embed(r), o.order_no
FROM payment.refunds r
JOIN payment.payment_orders o ON o.id = r.payment_order_id
WHERE r.request_key = ANY(sqlc.arg(request_keys)::text[]);

-- name: LatestRefundsByOrderNos :many
SELECT DISTINCT ON (o.order_no) sqlc.embed(r), o.order_no
FROM payment.refunds r
JOIN payment.payment_orders o ON o.id = r.payment_order_id
WHERE o.order_no = ANY(sqlc.arg(order_nos)::text[])
ORDER BY o.order_no, r.created_at DESC, r.id DESC;

-- name: ReviveRefund :one
UPDATE payment.refunds
SET status = sqlc.arg(status),
    external_refund_id = sqlc.arg(external_refund_id),
    failure_reason = sqlc.narg(failure_reason),
    updated_at = sqlc.arg(now)
WHERE id = sqlc.arg(id) AND status = 'FAILED' AND failure_reason IN ('provider_not_found', 'admin_resolved')
  AND (external_refund_id IS NULL OR external_refund_id = sqlc.arg(external_refund_id))
RETURNING *;

-- name: AttachFailedRefundExternalID :execrows
UPDATE payment.refunds
SET external_refund_id = sqlc.arg(external_refund_id)
WHERE id = sqlc.arg(id) AND status = 'FAILED' AND external_refund_id IS NULL;

-- name: RecordRefundSettlement :one
UPDATE payment.refunds
SET settlement_currency = sqlc.arg(settlement_currency),
    settlement_amount = sqlc.arg(settlement_amount),
    exchange_rate = sqlc.arg(exchange_rate)::numeric,
    updated_at = sqlc.arg(now)
WHERE id = sqlc.arg(id) AND settlement_amount IS NULL AND status IN ('REFUNDING', 'SUCCEEDED')
RETURNING *;

-- name: MarkRefundSettlementOverdue :one
UPDATE payment.refunds
SET settlement_overdue_at = sqlc.arg(now)
WHERE id = sqlc.arg(id) AND status IN ('REFUNDING', 'SUCCEEDED') AND settlement_amount IS NULL AND settlement_overdue_at IS NULL
RETURNING id;

-- name: SettlementMissingRefundIDs :many
SELECT id
FROM payment.refunds
WHERE status = 'SUCCEEDED' AND settlement_amount IS NULL AND external_refund_id IS NOT NULL AND updated_at <= sqlc.arg(idle_before)::timestamptz AND id > sqlc.arg(after_id)
ORDER BY id
LIMIT sqlc.arg(batch);

-- name: RefundClosureByOrderNos :many
SELECT DISTINCT ON (o.order_no)
       o.order_no,
       (bool_or(r.status <> 'SUCCEEDED') OVER (PARTITION BY o.order_no))::boolean AS has_open,
       s.updated_at AS last_closed_at
FROM payment.payment_orders o
JOIN payment.refunds r ON r.payment_order_id = o.id
LEFT JOIN payment.refunds s ON s.id = r.id AND s.status = 'SUCCEEDED'
WHERE o.order_no = ANY(sqlc.arg(order_nos)::text[])
ORDER BY o.order_no, s.updated_at DESC NULLS LAST;
