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
WHERE a.refund_id = p.id AND a.closed_at IS NULL AND a.state IS NULL
RETURNING a.*;

-- name: RefundAttempts :many
SELECT *
FROM payment.refund_attempts
WHERE refund_id = sqlc.arg(refund_id)
ORDER BY created_at, id;

-- name: RefundAttemptByID :one
SELECT *
FROM payment.refund_attempts
WHERE id = sqlc.arg(id);

-- name: SetRefundAttemptResult :one
UPDATE payment.refund_attempts
SET called_at = COALESCE(called_at, sqlc.narg(called_at)::timestamptz),
    lookup_failures = 0,
    external_refund_id = COALESCE(external_refund_id, sqlc.narg(external_refund_id)::text),
    state = sqlc.narg(state)::text,
    failure_reason = sqlc.narg(failure_reason)::text,
    closed_at = COALESCE(closed_at, sqlc.narg(closed_at)::timestamptz)
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: SetRefundStatus :one
UPDATE payment.refunds
SET status = sqlc.arg(status),
    updated_at = CASE WHEN status = sqlc.arg(status) THEN updated_at ELSE sqlc.arg(now)::timestamptz END
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: ResetRefundSettlement :exec
UPDATE payment.refunds
SET settlement_currency = NULL,
    settlement_amount = NULL,
    exchange_rate = NULL,
    settlement_overdue_at = NULL
WHERE id = sqlc.arg(id) AND settlement_currency IS DISTINCT FROM currency;

-- name: TouchPendingRefund :exec
UPDATE payment.refunds
SET updated_at = sqlc.arg(now)
WHERE id = sqlc.arg(id) AND status = 'PENDING';

-- name: BumpRefundLookupFailures :one
WITH touched AS (
    UPDATE payment.refunds AS ref
    SET updated_at = sqlc.arg(now)
    WHERE ref.id = sqlc.arg(refund_id)
    RETURNING ref.id
)
UPDATE payment.refund_attempts a
SET lookup_failures = a.lookup_failures + 1
FROM touched t
WHERE a.id = sqlc.arg(attempt_id) AND a.refund_id = t.id AND a.state IS NULL
RETURNING a.lookup_failures;

-- name: ClearRefundLookupFailures :exec
UPDATE payment.refund_attempts
SET lookup_failures = 0
WHERE id = sqlc.arg(id) AND lookup_failures > 0;

-- name: RefundAttemptByExternal :one
SELECT a.*
FROM payment.refund_attempts a
JOIN payment.refunds r ON r.id = a.refund_id
JOIN payment.payment_orders o ON o.id = r.payment_order_id
JOIN payment.payments p ON p.id = o.payment_id
WHERE p.provider = sqlc.arg(provider) AND a.external_refund_id = sqlc.arg(external_refund_id);

-- name: RefundIDsByExternal :many
SELECT DISTINCT a.refund_id, a.external_refund_id
FROM payment.refund_attempts a
JOIN payment.refunds r ON r.id = a.refund_id
JOIN payment.payment_orders o ON o.id = r.payment_order_id
JOIN payment.payments p ON p.id = o.payment_id
WHERE p.provider = sqlc.arg(provider) AND a.external_refund_id = ANY(sqlc.arg(external_refund_ids)::text[]);

-- name: CallableRefundIDs :many
SELECT r.id
FROM payment.refunds r
WHERE EXISTS (
        SELECT 1 FROM payment.refund_attempts a
        WHERE a.refund_id = r.id AND a.closed_at IS NULL AND a.state IS NULL AND (r.status = 'PENDING' OR a.called_at IS NOT NULL)
    )
    AND r.updated_at <= sqlc.arg(idle_before) AND r.id > sqlc.arg(after_id)
ORDER BY r.id
LIMIT sqlc.arg(batch);

-- name: RefundingRefundIDs :many
SELECT r.id
FROM payment.refunds r
WHERE EXISTS (SELECT 1 FROM payment.refund_attempts a WHERE a.refund_id = r.id AND a.state = 'REFUNDING')
    AND r.updated_at <= sqlc.arg(idle_before) AND r.id > sqlc.arg(after_id)
ORDER BY r.id
LIMIT sqlc.arg(batch);

-- name: RefundsByRequestKeys :many
SELECT sqlc.embed(r), o.order_no, c.failure_reason
FROM payment.refunds r
JOIN payment.payment_orders o ON o.id = r.payment_order_id
LEFT JOIN payment.refund_current_attempts c ON c.refund_id = r.id
WHERE r.request_key = ANY(sqlc.arg(request_keys)::text[]);

-- name: LatestRefundsByOrderNos :many
SELECT DISTINCT ON (o.order_no) sqlc.embed(r), o.order_no, c.failure_reason
FROM payment.refunds r
JOIN payment.payment_orders o ON o.id = r.payment_order_id
LEFT JOIN payment.refund_current_attempts c ON c.refund_id = r.id
WHERE o.order_no = ANY(sqlc.arg(order_nos)::text[])
ORDER BY o.order_no, r.created_at DESC, r.id DESC;

-- name: RecordRefundSettlement :one
UPDATE payment.refunds
SET settlement_currency = sqlc.arg(settlement_currency),
    settlement_amount = sqlc.arg(settlement_amount),
    exchange_rate = sqlc.arg(exchange_rate)::numeric,
    updated_at = sqlc.arg(now)
WHERE id = sqlc.arg(id) AND settlement_amount IS NULL
RETURNING *;

-- name: MarkRefundSettlementOverdue :one
UPDATE payment.refunds
SET settlement_overdue_at = sqlc.arg(now)
WHERE id = sqlc.arg(id) AND status IN ('REFUNDING', 'SUCCEEDED') AND settlement_amount IS NULL AND settlement_overdue_at IS NULL
RETURNING id;

-- name: SettlementMissingRefundIDs :many
SELECT id
FROM payment.refunds
WHERE status = 'SUCCEEDED' AND settlement_amount IS NULL AND updated_at <= sqlc.arg(idle_before)::timestamptz AND id > sqlc.arg(after_id)
ORDER BY id
LIMIT sqlc.arg(batch);

-- name: RefundClosureByOrderNos :many
SELECT DISTINCT ON (o.order_no)
       o.order_no,
       (bool_or(r.status NOT IN ('SUCCEEDED', 'REFUNDED_EXTERNALLY', 'RECOVERED_BY_DISPUTE', 'WAIVED')) OVER (PARTITION BY o.order_no))::boolean AS has_open,
       c.created_at AS closed_at,
       d.updated_at AS succeeded_at
FROM payment.payment_orders o
JOIN payment.refunds r ON r.payment_order_id = o.id
LEFT JOIN payment.refund_closures c ON c.refund_id = r.id AND c.voided_at IS NULL
LEFT JOIN payment.refunds d ON d.id = r.id AND d.status = 'SUCCEEDED'
WHERE o.order_no = ANY(sqlc.arg(order_nos)::text[])
ORDER BY o.order_no, COALESCE(c.created_at, d.updated_at) DESC NULLS LAST;

-- name: ActiveRefundClosure :one
SELECT *
FROM payment.refund_closures
WHERE refund_id = sqlc.arg(refund_id) AND voided_at IS NULL;

-- name: InsertRefundClosure :exec
INSERT INTO payment.refund_closures (id, refund_id, kind, admin_id, reason, reference, transferred_on, created_at)
VALUES (sqlc.arg(id), sqlc.arg(refund_id), sqlc.arg(kind), sqlc.arg(admin_id), sqlc.narg(reason), sqlc.narg(reference), sqlc.narg(transferred_on), sqlc.arg(now));

-- name: VoidRefundClosure :exec
UPDATE payment.refund_closures
SET voided_at = sqlc.arg(now)::timestamptz
WHERE id = sqlc.arg(id) AND voided_at IS NULL;

-- name: RefundIDsClosedByDispute :many
SELECT refund_id
FROM payment.refund_closures
WHERE kind = 'RECOVERED_BY_DISPUTE' AND voided_at IS NULL AND reference = sqlc.arg(reference)::text
ORDER BY refund_id;

-- name: InsertRefundDuplicate :exec
INSERT INTO payment.refund_duplicates (id, refund_id, attempt_id, found_at)
VALUES (sqlc.arg(id), sqlc.arg(refund_id), sqlc.arg(attempt_id), sqlc.arg(now))
ON CONFLICT (attempt_id) DO NOTHING;

-- name: RefundDuplicates :many
SELECT *
FROM payment.refund_duplicates
WHERE refund_id = sqlc.arg(refund_id)
ORDER BY found_at, id;

-- name: DeleteOpenRefundDuplicate :exec
DELETE FROM payment.refund_duplicates
WHERE id = sqlc.arg(id) AND resolution IS NULL;

-- name: ResolveRefundDuplicate :one
UPDATE payment.refund_duplicates
SET resolution = sqlc.arg(resolution)::text,
    resolved_at = sqlc.arg(now)::timestamptz
WHERE id = sqlc.arg(id) AND resolution IS NULL
RETURNING *;

-- name: PaymentHasOpenDispute :one
SELECT EXISTS (SELECT 1 FROM payment.disputes WHERE payment_id = sqlc.arg(payment_id) AND closed_at IS NULL) AS found;

-- name: DisputeByExternal :one
SELECT *
FROM payment.disputes
WHERE provider = sqlc.arg(provider) AND external_dispute_id = sqlc.arg(external_dispute_id);
