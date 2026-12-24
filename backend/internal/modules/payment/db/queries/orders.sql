-- name: LockPaymentByOrderNo :one
SELECT p.*
FROM payment.payments p
JOIN payment.payment_orders o ON o.payment_id = p.id
WHERE o.order_no = $1
FOR UPDATE OF p;

-- name: LockPaymentOrderByOrderNo :one
SELECT *
FROM payment.payment_orders
WHERE order_no = $1
FOR UPDATE;

-- name: LockPaymentOrder :one
SELECT *
FROM payment.payment_orders
WHERE id = $1
FOR UPDATE;

-- name: PaymentOrderByID :one
SELECT *
FROM payment.payment_orders
WHERE id = $1;

-- name: PaymentOrderByOrderNo :one
SELECT *
FROM payment.payment_orders
WHERE order_no = $1;

-- name: PaymentOrdersOfPayment :many
SELECT *
FROM payment.payment_orders
WHERE payment_id = $1
ORDER BY id;

-- name: RefundTotals :one
SELECT COALESCE(SUM(r.amount) FILTER (WHERE r.status <> 'WAIVED'), 0)::bigint AS withheld,
       COALESCE(SUM(r.amount) FILTER (WHERE r.status IN ('REFUNDING', 'SUCCEEDED', 'NEEDS_ACTION', 'REFUNDED_EXTERNALLY', 'RECOVERED_BY_DISPUTE')), 0)::bigint AS accepted,
       COALESCE(SUM(r.settlement_amount) FILTER (WHERE r.status <> 'WAIVED'), 0)::bigint AS settle_withheld,
       COALESCE(SUM(r.settlement_amount) FILTER (WHERE r.status IN ('REFUNDING', 'SUCCEEDED', 'NEEDS_ACTION', 'REFUNDED_EXTERNALLY', 'RECOVERED_BY_DISPUTE')), 0)::bigint AS settle_accepted
FROM payment.refund_deductions r
WHERE r.payment_order_id = $1;

-- name: ReleasePaymentOrder :one
UPDATE payment.payment_orders
SET released_at = COALESCE(released_at, sqlc.arg(now)::timestamptz)
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: SetSettleState :exec
UPDATE payment.payment_orders
SET settle_blocked_at = CASE
        WHEN sqlc.narg(reason)::text IS NULL THEN NULL
        WHEN settle_blocked_reason IS DISTINCT FROM sqlc.narg(reason)::text THEN sqlc.arg(now)::timestamptz
        ELSE settle_blocked_at
    END,
    settle_blocked_reason = sqlc.narg(reason)::text,
    settle_retry_at = sqlc.narg(retry_at)::timestamptz
WHERE id = sqlc.arg(id);

-- name: ClearSettleRetry :exec
UPDATE payment.payment_orders SET settle_retry_at = NULL WHERE id = sqlc.arg(id);

-- name: RetryDueOrderIDs :many
SELECT id
FROM payment.payment_orders
WHERE settle_retry_at IS NOT NULL AND settle_retry_at <= sqlc.arg(now)::timestamptz AND id > sqlc.arg(after_id)::uuid
ORDER BY id
LIMIT sqlc.arg(batch);

-- name: CountOrdersWaitingForAccount :one
SELECT COUNT(*)::bigint AS total
FROM payment.payment_orders
WHERE store_id = $1 AND released_at IS NOT NULL AND settle_blocked_reason = 'ACCOUNT_INACTIVE';

-- name: OrderPaymentHasUnsettledRefund :one
SELECT EXISTS (
    SELECT 1
    FROM payment.refund_deductions r
    WHERE r.payment_id = sqlc.arg(payment_id) AND r.status <> 'WAIVED' AND r.settlement_amount IS NULL
) AS found;
